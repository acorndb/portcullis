// Package diagnostics implements the database-scoped SQL performance
// diagnostics surface on /api/v1: configuration, overview and statement
// details, manual snapshots and change-order links. Collection and aggregation
// read the MySQL metadata store; the v4 AI diagnosis endpoints are retired.
package diagnostics

import (
	"context"
	"sync"
	"time"

	"github.com/acorndb/portcullis/backend/internal/authorization/auditlog"
	"github.com/acorndb/portcullis/backend/internal/crypto"
	"github.com/acorndb/portcullis/backend/internal/database"
	"github.com/acorndb/portcullis/backend/internal/models/diagnostics"

	"golang.org/x/sync/singleflight"
)

// DatabaseRow is a metadata projection of a diagnostics target read from the datasources table.
type DatabaseRow = diagnostics.DatabaseRow

// StatsCollectorBackend abstracts read-only native statistics probing, snapshots, on-demand templates, and single-table metadata reads on target databases.
type StatsCollectorBackend interface {
	Probe(ctx context.Context, ds DatabaseRow) (*database.StatsProbeResult, error)
	ReadSnapshot(ctx context.Context, ds DatabaseRow, topN int) ([]database.NativeStatementStatRow, error)
	ReadTemplate(ctx context.Context, ds DatabaseRow, engineFingerprint, databaseOrSchema string) (string, error)
	ListColumns(ctx context.Context, ds DatabaseRow, schema, table string) ([]database.MetadataColumn, error)
	ListIndexes(ctx context.Context, ds DatabaseRow, schema, table string) ([]database.MetadataIndex, error)
}

// Services aggregates the application services for the SQL performance diagnostics diagnostics.
type Services struct {
	repo *diagnostics.Repository
	// metadataRepo is the MySQL database identity store used for datasource rows
	// and read-only credentials. Nil falls back to repo for tests.
	metadataRepo *diagnostics.Repository
	Crypter      *crypto.Crypter
	Audit        *auditlog.Recorder
	Collector    StatsCollectorBackend
	HolderID     string
}

// SetMetadataDB points the datasource/credential reads at the MySQL metadata
// store. Diagnostics storage uses repo, which is the same store in production.
func (s *Services) SetMetadataDB(repo *diagnostics.Repository) {
	s.metadataRepo = repo
	if c, ok := s.Collector.(*LiveStatsCollectorBackend); ok {
		c.metadataRepo = repo
	}
}

func (s *Services) metadataRepository() *diagnostics.Repository {
	if s.metadataRepo != nil {
		return s.metadataRepo
	}
	return s.repo
}

// sharedReadPoolEntry caches the per-datasource shared read-only connection pool (MaxOpenConns=2, satisfying the D5 <= 2 active diagnostics connection budget).
type sharedReadPoolEntry struct {
	adapter database.Adapter
	pool    *database.PurposePool
}

// LiveStatsCollectorBackend reads native statistics using the datasource's configured query/review read-only credentials and a shared PurposePool.
type LiveStatsCollectorBackend struct {
	repo    *diagnostics.Repository
	Crypter *crypto.Crypter
	// metadataRepo is the MySQL database identity store (t_databases and the
	// t_database_* credential/TLS tables). Nil falls back to repo for tests.
	metadataRepo *diagnostics.Repository

	mu         sync.Mutex
	closed     bool
	pools      map[int64]*sharedReadPoolEntry
	poolGroup  singleflight.Group
	openPoolFn func(ctx context.Context, ds DatabaseRow) (*sharedReadPoolEntry, error)
}

func (s *Services) persistSnapshotAndBuckets(
	ctx context.Context,
	ds *DatabaseRow,
	cfg *diagnostics.DatabaseDiagnosticsConfigModel,
	triggerKind string,
	probeState string,
	rows []database.NativeStatementStatRow,
	sampledAt time.Time,
	durationMS int,
) (*diagnostics.DiagnosticsSnapshotSummaryView, error) {
	bucketStart, gapDetected := resolveSnapshotBucketWindow(cfg, sampledAt)
	rows = mergeSnapshotStatRows(rows)

	var snapshotID int64
	var anyReset bool
	err := s.repo.Transaction(ctx, func(tx *diagnostics.Tx) error {
		var txErr error
		snapshotID, anyReset, txErr = s.persistSnapshotTx(
			ctx, tx, ds, cfg, triggerKind, probeState, rows, bucketStart, sampledAt, durationMS, gapDetected,
		)
		return txErr
	})
	if err != nil {
		return nil, err
	}

	return &diagnostics.DiagnosticsSnapshotSummaryView{
		SnapshotID:     snapshotID,
		DatabaseID:     ds.ID,
		TriggerKind:    triggerKind,
		ProbeState:     probeState,
		StatementCount: len(rows),
		DurationMS:     durationMS,
		ResetDetected:  anyReset,
		GapDetected:    gapDetected,
		SampledAt:      sampledAt,
	}, nil
}

// resolveSnapshotBucketWindow derives the bucket start and gap flag from the collection cadence.
func resolveSnapshotBucketWindow(cfg *diagnostics.DatabaseDiagnosticsConfigModel, sampledAt time.Time) (time.Time, bool) {
	intervalSec := cfg.IntervalSeconds
	if intervalSec <= 0 {
		intervalSec = diagnostics.DefaultIntervalSeconds
	}
	bucketStart := sampledAt.Add(-time.Duration(intervalSec) * time.Second)
	if cfg.LastCollectedAt == nil {
		return bucketStart, false
	}
	elapsed := sampledAt.Sub(*cfg.LastCollectedAt)
	if elapsed > 3*time.Duration(intervalSec)*time.Second {
		return bucketStart, true
	}
	if elapsed > 0 {
		return *cfg.LastCollectedAt, false
	}
	return bucketStart, false
}

// persistSnapshotTx persists the snapshot, statement upserts, bucket metrics and success marker in one transaction.
func (s *Services) persistSnapshotTx(
	ctx context.Context,
	tx *diagnostics.Tx,
	ds *DatabaseRow,
	cfg *diagnostics.DatabaseDiagnosticsConfigModel,
	triggerKind string,
	probeState string,
	rows []database.NativeStatementStatRow,
	bucketStart time.Time,
	sampledAt time.Time,
	durationMS int,
	gapDetected bool,
) (int64, bool, error) {
	snap := diagnostics.SQLDiagnosticsSnapshotModel{
		DatabaseID: ds.ID, Engine: ds.Engine, TriggerKind: triggerKind, ProbeState: probeState,
		TopN: cfg.TopN, StatementCount: len(rows), DurationMS: durationMS,
		GapDetected: gapDetected, SampledAt: sampledAt, CreatedAt: sampledAt,
	}
	if err := tx.CreateSnapshot(ctx, &snap); err != nil {
		return 0, false, err
	}
	snapshotID := snap.ID
	stmtMap, err := statementsByFingerprint(ctx, tx, ds.ID)
	if err != nil {
		return 0, false, err
	}

	var anyReset bool
	buckets := make([]diagnostics.SQLDiagnosticsBucketMetricModel, 0, len(rows))
	for _, r := range rows {
		prev, exists := stmtMap[r.EngineFingerprint]
		if !exists {
			bucket, err := createFirstObservedStatement(ctx, tx, ds, r, snapshotID, bucketStart, sampledAt)
			if err != nil {
				return 0, false, err
			}
			buckets = append(buckets, bucket)
			continue
		}
		delta := computeBucketDelta(r, prev, gapDetected)
		if delta.reset {
			anyReset = true
		}
		if err := tx.UpdateStatementLatest(ctx, prev.ID, statementLatestUpdate(r, snapshotID, sampledAt)); err != nil {
			return 0, false, err
		}
		buckets = append(buckets, existingStatementBucket(ds, prev.ID, snapshotID, r, delta, bucketStart, sampledAt))
	}

	if err := tx.UpdateSnapshotResetDetected(ctx, snapshotID, anyReset); err != nil {
		return 0, false, err
	}
	if err := tx.CreateBucketMetrics(ctx, buckets); err != nil {
		return 0, false, err
	}
	if err := tx.MarkCollectionSuccess(ctx, cfg.ID, diagnostics.SnapshotSuccessUpdate{
		ProbeState:               probeState,
		SampledAt:                sampledAt,
		EffectiveIntervalSeconds: cfg.IntervalSeconds,
		Manual:                   triggerKind == "manual",
	}); err != nil {
		return 0, false, err
	}
	return snapshotID, anyReset, nil
}

func statementsByFingerprint(ctx context.Context, tx *diagnostics.Tx, databaseID int64) (map[string]diagnostics.SQLDiagnosticsStatementModel, error) {
	existingStmts, err := tx.ListStatementsByDatabase(ctx, databaseID)
	if err != nil {
		return nil, err
	}
	stmtMap := make(map[string]diagnostics.SQLDiagnosticsStatementModel, len(existingStmts))
	for _, st := range existingStmts {
		stmtMap[st.EngineFingerprint] = st
	}
	return stmtMap, nil
}

func statementLatestUpdate(r database.NativeStatementStatRow, snapshotID int64, sampledAt time.Time) diagnostics.StatementLatestUpdate {
	return diagnostics.StatementLatestUpdate{
		SnapshotID:                        snapshotID,
		CallsTotal:                        r.CallsTotal,
		TotalExecTimeMS:                   r.TotalExecTimeMS,
		RowsExaminedOrSharedBlksReadTotal: r.RowsExaminedOrSharedBlksReadTotal,
		RowsSentOrRowsReturnedTotal:       r.RowsSentOrRowsReturnedTotal,
		LockTimeMSOrTempBlksWrittenTotal:  r.LockTimeMSOrTempBlksWrittenTotal,
		PlansTotal:                        r.PlansTotal,
		TotalPlanTimeMS:                   r.TotalPlanTimeMS,
		TempBlksReadTotal:                 r.TempBlksReadTotal,
		SharedBlksHitTotal:                r.SharedBlksHitTotal,
		LastSeenAt:                        sampledAt,
	}
}

func createFirstObservedStatement(
	ctx context.Context,
	tx *diagnostics.Tx,
	ds *DatabaseRow,
	r database.NativeStatementStatRow,
	snapshotID int64,
	bucketStart time.Time,
	sampledAt time.Time,
) (diagnostics.SQLDiagnosticsBucketMetricModel, error) {
	stmt := diagnostics.SQLDiagnosticsStatementModel{
		DatabaseID:                              ds.ID,
		Engine:                                  ds.Engine,
		EngineFingerprint:                       r.EngineFingerprint,
		DatabaseOrSchema:                        r.DatabaseOrSchema,
		TemplateStatus:                          "not_fetched",
		LatestSnapshotID:                        &snapshotID,
		LatestCallsTotal:                        r.CallsTotal,
		LatestTotalExecTimeMS:                   r.TotalExecTimeMS,
		LatestRowsExaminedOrSharedBlksReadTotal: r.RowsExaminedOrSharedBlksReadTotal,
		LatestRowsSentOrRowsReturnedTotal:       r.RowsSentOrRowsReturnedTotal,
		LatestLockTimeMSOrTempBlksWrittenTotal:  r.LockTimeMSOrTempBlksWrittenTotal,
		LatestPlansTotal:                        r.PlansTotal,
		LatestTotalPlanTimeMS:                   r.TotalPlanTimeMS,
		LatestTempBlksReadTotal:                 r.TempBlksReadTotal,
		LatestSharedBlksHitTotal:                r.SharedBlksHitTotal,
		FirstSeenAt:                             sampledAt,
		LastSeenAt:                              sampledAt,
		Version:                                 1,
		CreatedAt:                               sampledAt,
		UpdatedAt:                               sampledAt,
	}
	if err := tx.CreateStatement(ctx, &stmt); err != nil {
		return diagnostics.SQLDiagnosticsBucketMetricModel{}, err
	}
	avgMS := 0.0
	if r.CallsTotal > 0 {
		avgMS = r.TotalExecTimeMS / float64(r.CallsTotal)
	}
	return diagnostics.SQLDiagnosticsBucketMetricModel{
		DatabaseID:                        ds.ID,
		StatementID:                       stmt.ID,
		SnapshotID:                        snapshotID,
		BucketStart:                       bucketStart,
		BucketEnd:                         sampledAt,
		CoverageMode:                      "cumulative_only",
		CallsTotal:                        r.CallsTotal,
		TotalExecTimeMS:                   r.TotalExecTimeMS,
		RowsExaminedOrSharedBlksReadTotal: r.RowsExaminedOrSharedBlksReadTotal,
		RowsSentOrRowsReturnedTotal:       r.RowsSentOrRowsReturnedTotal,
		LockTimeMSOrTempBlksWrittenTotal:  r.LockTimeMSOrTempBlksWrittenTotal,
		DeltaCalls:                        0,
		DeltaExecTimeMS:                   0,
		AvgExecTimeMS:                     avgMS,
		DeltaRowsExaminedOrSharedBlksRead: 0,
		DeltaRowsSentOrRowsReturned:       0,
		DeltaLockTimeMSOrTempBlksWritten:  0,
		ResetDetected:                     false,
		FirstObserved:                     true,
		CreatedAt:                         sampledAt,
	}, nil
}

func existingStatementBucket(
	ds *DatabaseRow,
	stmtID int64,
	snapshotID int64,
	r database.NativeStatementStatRow,
	delta bucketDeltaResult,
	bucketStart time.Time,
	sampledAt time.Time,
) diagnostics.SQLDiagnosticsBucketMetricModel {
	return diagnostics.SQLDiagnosticsBucketMetricModel{
		DatabaseID:                        ds.ID,
		StatementID:                       stmtID,
		SnapshotID:                        snapshotID,
		BucketStart:                       bucketStart,
		BucketEnd:                         sampledAt,
		CoverageMode:                      delta.coverageMode,
		CallsTotal:                        r.CallsTotal,
		TotalExecTimeMS:                   r.TotalExecTimeMS,
		RowsExaminedOrSharedBlksReadTotal: r.RowsExaminedOrSharedBlksReadTotal,
		RowsSentOrRowsReturnedTotal:       r.RowsSentOrRowsReturnedTotal,
		LockTimeMSOrTempBlksWrittenTotal:  r.LockTimeMSOrTempBlksWrittenTotal,
		DeltaCalls:                        delta.calls,
		DeltaExecTimeMS:                   delta.execMS,
		AvgExecTimeMS:                     delta.avgMS,
		DeltaRowsExaminedOrSharedBlksRead: delta.rowsExamined,
		DeltaRowsSentOrRowsReturned:       delta.rowsSent,
		DeltaLockTimeMSOrTempBlksWritten:  delta.lockOrTemp,
		DeltaPlans:                        delta.plans,
		DeltaPlanTimeMS:                   delta.planMS,
		DeltaTempBlksRead:                 delta.tempRead,
		DeltaSharedBlksHit:                delta.sharedHit,
		ResetDetected:                     delta.reset,
		FirstObserved:                     false,
		CreatedAt:                         sampledAt,
	}
}

type bucketDeltaResult struct {
	coverageMode string
	calls        int64
	execMS       float64
	avgMS        float64
	rowsExamined int64
	rowsSent     int64
	lockOrTemp   float64
	plans        *int64
	planMS       *float64
	tempRead     *int64
	sharedHit    *int64
	reset        bool
}
