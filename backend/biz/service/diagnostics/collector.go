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
	"gorm.io/gorm"
)

// DatabaseRow is a metadata projection of a diagnostics target read from the datasources table.
type DatabaseRow struct {
	ID                        int64   `gorm:"column:id"`
	Name                      string  `gorm:"column:name"`
	Engine                    string  `gorm:"column:engine"`
	CompatibilityMode         string  `gorm:"column:compatibility_mode"`
	DeploymentKind            string  `gorm:"column:deployment_kind"`
	Host                      string  `gorm:"column:host"`
	Port                      int     `gorm:"column:port"`
	DatabaseName              *string `gorm:"column:database_name"`
	ServerIdentityFingerprint *string `gorm:"column:server_identity_fingerprint"`
	Enabled                   bool    `gorm:"column:enabled"`
}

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
	DB *gorm.DB
	// MetadataDB is the MySQL database identity store used for datasource rows
	// and read-only credentials. Nil falls back to DB for tests.
	MetadataDB *gorm.DB
	Crypter    *crypto.Crypter
	Audit      *auditlog.Recorder
	Collector  StatsCollectorBackend
	HolderID   string
}

// SetMetadataDB points the datasource/credential reads at the MySQL metadata
// store. Diagnostics storage uses DB, which is the same store in production.
func (s *Services) SetMetadataDB(db *gorm.DB) {
	s.MetadataDB = db
	if c, ok := s.Collector.(*LiveStatsCollectorBackend); ok {
		c.MetadataDB = db
	}
}

func (s *Services) metadataDB() *gorm.DB {
	if s.MetadataDB != nil {
		return s.MetadataDB
	}
	return s.DB
}

// sharedReadPoolEntry caches the per-datasource shared read-only connection pool (MaxOpenConns=2, satisfying the D5 <= 2 active diagnostics connection budget).
type sharedReadPoolEntry struct {
	adapter database.Adapter
	pool    *database.PurposePool
}

// LiveStatsCollectorBackend reads native statistics using the datasource's configured query/review read-only credentials and a shared PurposePool.
type LiveStatsCollectorBackend struct {
	DB      *gorm.DB
	Crypter *crypto.Crypter
	// MetadataDB is the MySQL database identity store (t_databases and the
	// t_database_* credential/TLS tables). Nil falls back to DB for tests.
	MetadataDB *gorm.DB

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
	var anyReset bool
	var snapshotID int64
	var gapDetected bool

	intervalSec := cfg.IntervalSeconds
	if intervalSec <= 0 {
		intervalSec = diagnostics.DefaultIntervalSeconds
	}
	bucketStart := sampledAt.Add(-time.Duration(intervalSec) * time.Second)
	if cfg.LastCollectedAt != nil {
		elapsed := sampledAt.Sub(*cfg.LastCollectedAt)
		if elapsed > 0 && elapsed <= 3*time.Duration(intervalSec)*time.Second {
			bucketStart = *cfg.LastCollectedAt
		} else if elapsed > 3*time.Duration(intervalSec)*time.Second {
			gapDetected = true
		}
	}

	rows = mergeSnapshotStatRows(rows)

	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		snap := diagnostics.SQLDiagnosticsSnapshotModel{
			DatabaseID: ds.ID, Engine: ds.Engine, TriggerKind: triggerKind, ProbeState: probeState,
			TopN: cfg.TopN, StatementCount: len(rows), DurationMS: durationMS,
			GapDetected: gapDetected, SampledAt: sampledAt, CreatedAt: sampledAt,
		}
		if err := tx.Create(&snap).Error; err != nil {
			return err
		}
		snapshotID = snap.ID
		var existingStmts []diagnostics.SQLDiagnosticsStatementModel
		if err := tx.Where("datasource_id = ?", ds.ID).Find(&existingStmts).Error; err != nil {
			return err
		}
		stmtMap := make(map[string]diagnostics.SQLDiagnosticsStatementModel, len(existingStmts))
		for _, st := range existingStmts {
			stmtMap[st.EngineFingerprint] = st
		}

		buckets := make([]diagnostics.SQLDiagnosticsBucketMetricModel, 0, len(rows))
		for _, r := range rows {
			prev, exists := stmtMap[r.EngineFingerprint]

			if !exists {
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
				if err := tx.Create(&stmt).Error; err != nil {
					return err
				}
				stmtID := stmt.ID
				avgMS := 0.0
				if r.CallsTotal > 0 {
					avgMS = r.TotalExecTimeMS / float64(r.CallsTotal)
				}
				buckets = append(buckets, diagnostics.SQLDiagnosticsBucketMetricModel{
					DatabaseID:                        ds.ID,
					StatementID:                       stmtID,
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
				})
				continue
			}

			delta := computeBucketDelta(r, prev, gapDetected)
			if delta.reset {
				anyReset = true
			}

			if err := tx.Model(&diagnostics.SQLDiagnosticsStatementModel{}).
				Where("id = ?", prev.ID).
				Updates(map[string]any{
					"latest_snapshot_id":                             &snapshotID,
					"latest_calls_total":                             r.CallsTotal,
					"latest_total_exec_time_ms":                      r.TotalExecTimeMS,
					"latest_rows_examined_or_shared_blks_read_total": r.RowsExaminedOrSharedBlksReadTotal,
					"latest_rows_sent_or_rows_returned_total":        r.RowsSentOrRowsReturnedTotal,
					"latest_lock_time_ms_or_temp_blks_written_total": r.LockTimeMSOrTempBlksWrittenTotal,
					"latest_plans_total":                             r.PlansTotal,
					"latest_total_plan_time_ms":                      r.TotalPlanTimeMS,
					"latest_temp_blks_read_total":                    r.TempBlksReadTotal,
					"latest_shared_blks_hit_total":                   r.SharedBlksHitTotal,
					"last_seen_at":                                   sampledAt,
					"version":                                        gorm.Expr("version + 1"),
					"updated_at":                                     sampledAt,
				}).Error; err != nil {
				return err
			}

			buckets = append(buckets, diagnostics.SQLDiagnosticsBucketMetricModel{
				DatabaseID:                        ds.ID,
				StatementID:                       prev.ID,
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
			})
		}

		if err := tx.Model(&snap).Update("reset_detected", anyReset).Error; err != nil {
			return err
		}
		if len(buckets) > 0 {
			if err := tx.Create(&buckets).Error; err != nil {
				return err
			}
		}

		cfgUpdates := map[string]any{
			"state":                      "active",
			"last_probe_state":           probeState,
			"last_probe_at":              sampledAt,
			"last_collected_at":          sampledAt,
			"effective_interval_seconds": cfg.IntervalSeconds,
			"consecutive_failures":       0,
			"paused_reason":              nil,
			"version":                    gorm.Expr("version + 1"),
			"updated_at":                 sampledAt,
		}
		if triggerKind == "manual" {
			cfgUpdates["last_manual_snapshot_at"] = sampledAt
		}
		return tx.Model(&diagnostics.DatabaseDiagnosticsConfigModel{}).
			Where("id = ?", cfg.ID).
			Updates(cfgUpdates).Error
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
