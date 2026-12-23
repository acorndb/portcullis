// tx.go exposes diagnostics persistence operations scoped to one metadata
// transaction.
package diagnostics

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// StatementLatestUpdate carries the monotonic latest counters of one statement.
type StatementLatestUpdate struct {
	SnapshotID                        int64
	CallsTotal                        int64
	TotalExecTimeMS                   float64
	RowsExaminedOrSharedBlksReadTotal int64
	RowsSentOrRowsReturnedTotal       int64
	LockTimeMSOrTempBlksWrittenTotal  float64
	PlansTotal                        *int64
	TotalPlanTimeMS                   *float64
	TempBlksReadTotal                 *int64
	SharedBlksHitTotal                *int64
	LastSeenAt                        time.Time
}

// SnapshotSuccessUpdate carries the config fields written after a successful
// snapshot collection.
type SnapshotSuccessUpdate struct {
	ProbeState               string
	SampledAt                time.Time
	EffectiveIntervalSeconds int
	Manual                   bool
}

// ConfigFailureUpdate carries the circuit-breaker config fields written after a
// failed collection.
type ConfigFailureUpdate struct {
	State                    string
	LastProbeState           string
	SampledAt                time.Time
	EffectiveIntervalSeconds int
	ConsecutiveFailures      int
	PausedReason             *string
}

// Tx exposes diagnostics persistence operations within one metadata
// transaction.
type Tx struct {
	db *gorm.DB
}

// CreateSnapshot inserts a snapshot row and populates its id.
func (tx *Tx) CreateSnapshot(ctx context.Context, snap *SQLDiagnosticsSnapshotModel) error {
	return tx.db.WithContext(ctx).Create(snap).Error
}

// ListStatementsByDatabase lists every statement row for a datasource inside
// the transaction.
func (tx *Tx) ListStatementsByDatabase(ctx context.Context, databaseID int64) ([]SQLDiagnosticsStatementModel, error) {
	var rows []SQLDiagnosticsStatementModel
	err := tx.db.WithContext(ctx).Where("datasource_id = ?", databaseID).Find(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// CreateStatement inserts a statement row and populates its id.
func (tx *Tx) CreateStatement(ctx context.Context, stmt *SQLDiagnosticsStatementModel) error {
	return tx.db.WithContext(ctx).Create(stmt).Error
}

// UpdateStatementLatest overwrites the latest counters of an existing statement
// and bumps its version.
func (tx *Tx) UpdateStatementLatest(ctx context.Context, id int64, update StatementLatestUpdate) error {
	return tx.db.WithContext(ctx).Model(&SQLDiagnosticsStatementModel{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"latest_snapshot_id":                             update.SnapshotID,
			"latest_calls_total":                             update.CallsTotal,
			"latest_total_exec_time_ms":                      update.TotalExecTimeMS,
			"latest_rows_examined_or_shared_blks_read_total": update.RowsExaminedOrSharedBlksReadTotal,
			"latest_rows_sent_or_rows_returned_total":        update.RowsSentOrRowsReturnedTotal,
			"latest_lock_time_ms_or_temp_blks_written_total": update.LockTimeMSOrTempBlksWrittenTotal,
			"latest_plans_total":                             update.PlansTotal,
			"latest_total_plan_time_ms":                      update.TotalPlanTimeMS,
			"latest_temp_blks_read_total":                    update.TempBlksReadTotal,
			"latest_shared_blks_hit_total":                   update.SharedBlksHitTotal,
			"last_seen_at":                                   update.LastSeenAt,
			"version":                                        gorm.Expr("version + 1"),
			"updated_at":                                     update.LastSeenAt,
		}).Error
}

// UpdateSnapshotResetDetected sets whether any statement counter reset in the
// snapshot.
func (tx *Tx) UpdateSnapshotResetDetected(ctx context.Context, snapshotID int64, reset bool) error {
	return tx.db.WithContext(ctx).Model(&SQLDiagnosticsSnapshotModel{}).
		Where("id = ?", snapshotID).
		Update("reset_detected", reset).Error
}

// CreateBucketMetrics inserts bucket metric rows when any exist.
func (tx *Tx) CreateBucketMetrics(ctx context.Context, buckets []SQLDiagnosticsBucketMetricModel) error {
	if len(buckets) == 0 {
		return nil
	}
	return tx.db.WithContext(ctx).Create(&buckets).Error
}

// MarkCollectionSuccess updates the datasource config after a successful
// snapshot collection.
func (tx *Tx) MarkCollectionSuccess(ctx context.Context, configID int64, update SnapshotSuccessUpdate) error {
	updates := map[string]any{
		"state":                      "active",
		"last_probe_state":           update.ProbeState,
		"last_probe_at":              update.SampledAt,
		"last_collected_at":          update.SampledAt,
		"effective_interval_seconds": update.EffectiveIntervalSeconds,
		"consecutive_failures":       0,
		"paused_reason":              nil,
		"version":                    gorm.Expr("version + 1"),
		"updated_at":                 update.SampledAt,
	}
	if update.Manual {
		updates["last_manual_snapshot_at"] = update.SampledAt
	}
	return tx.db.WithContext(ctx).Model(&DatabaseDiagnosticsConfigModel{}).
		Where("id = ?", configID).
		Updates(updates).Error
}

// LockInstanceLease reads the physical-instance lease row FOR UPDATE.
func (tx *Tx) LockInstanceLease(ctx context.Context, fingerprint string) (*DiagnosticsInstanceLeaseModel, error) {
	var lease DiagnosticsInstanceLeaseModel
	err := tx.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("server_identity_fingerprint = ?", fingerprint).
		First(&lease).Error
	if err != nil {
		return nil, err
	}
	return &lease, nil
}

// CreateInstanceLease inserts a new physical-instance lease.
func (tx *Tx) CreateInstanceLease(ctx context.Context, lease *DiagnosticsInstanceLeaseModel) error {
	return tx.db.WithContext(ctx).Create(lease).Error
}

// RenewInstanceLease reassigns a physical-instance lease to the current holder
// and extends its expiry.
func (tx *Tx) RenewInstanceLease(ctx context.Context, leaseID, databaseID int64, holderID string, expiresAt, now time.Time) error {
	return tx.db.WithContext(ctx).Model(&DiagnosticsInstanceLeaseModel{}).
		Where("id = ?", leaseID).
		Updates(map[string]any{
			"datasource_id":    databaseID,
			"holder_id":        holderID,
			"lease_expires_at": expiresAt,
			"version":          gorm.Expr("version + 1"),
			"updated_at":       now,
		}).Error
}

// UpdateConfigFailure records a failed collection and the resulting
// backoff/circuit-breaker state.
func (tx *Tx) UpdateConfigFailure(ctx context.Context, configID int64, update ConfigFailureUpdate) error {
	return tx.db.WithContext(ctx).Model(&DatabaseDiagnosticsConfigModel{}).
		Where("id = ?", configID).
		Updates(map[string]any{
			"state":                      update.State,
			"last_probe_state":           update.LastProbeState,
			"last_probe_at":              update.SampledAt,
			"effective_interval_seconds": update.EffectiveIntervalSeconds,
			"consecutive_failures":       update.ConsecutiveFailures,
			"paused_reason":              update.PausedReason,
			"version":                    gorm.Expr("version + 1"),
			"updated_at":                 update.SampledAt,
		}).Error
}
