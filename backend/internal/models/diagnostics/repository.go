// repository.go owns every MySQL statement backing the SQL performance
// diagnostics domain; service code orchestrates through Repository and Tx.
package diagnostics

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	databasemodel "github.com/acorndb/portcullis/backend/internal/models/database"
)

// DatabaseRow is a metadata projection of a diagnostics target read from the
// datasources table.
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

// CandidateOrderRow is a completed change order projection used for
// before/after comparison.
type CandidateOrderRow struct {
	ID          int64     `gorm:"column:id"`
	DisplayNo   string    `gorm:"column:display_no"`
	Title       string    `gorm:"column:title"`
	State       string    `gorm:"column:state"`
	CompletedAt time.Time `gorm:"column:completed_at"`
}

// OrderRow is a change order projection used to resolve execution timestamps.
type OrderRow struct {
	ID          int64      `gorm:"column:id"`
	DisplayNo   string     `gorm:"column:display_no"`
	CompletedAt *time.Time `gorm:"column:completed_at"`
	UpdatedAt   time.Time  `gorm:"column:updated_at"`
}

// ConfigUpdate carries the optimistic-lock configuration replacement fields.
type ConfigUpdate struct {
	Enabled                  bool
	IntervalSeconds          int
	EffectiveIntervalSeconds int
	TopN                     int
	State                    string
	LastProbeState           string
	LastProbeAt              *time.Time
	ConsecutiveFailures      int
	PausedReason             *string
	UpdatedAt                time.Time
}

// StatementTemplateUpdate carries the sealed template columns persisted on demand.
type StatementTemplateUpdate struct {
	TemplateCiphertext    []byte
	TemplateNonce         []byte
	TemplateKeyID         string
	TemplateAlgorithm     string
	TemplateFetchedAt     time.Time
	PortcullisFingerprint *string
	UpdatedAt             time.Time
}

// Repository owns every MySQL statement backing the SQL performance diagnostics
// domain.
type Repository struct {
	db *gorm.DB
}

// NewRepository binds the diagnostics repository to the metadata MySQL handle.
func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

// IsNotFound reports whether err is a GORM record-not-found error.
func IsNotFound(err error) bool {
	return errors.Is(err, gorm.ErrRecordNotFound)
}

// DatabaseRepository returns a database-domain repository over the same handle
// for shared credential and TLS-material resolution.
func (r *Repository) DatabaseRepository() *databasemodel.Repo {
	return databasemodel.NewRepository(r.db)
}

// Transaction runs fn with a transaction-scoped repository.
func (r *Repository) Transaction(ctx context.Context, fn func(tx *Tx) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(&Tx{db: tx})
	})
}

// LoadDatabaseRow reads one datasource projection by id.
func (r *Repository) LoadDatabaseRow(ctx context.Context, datasourceID int64) (*DatabaseRow, error) {
	var ds DatabaseRow
	err := r.db.WithContext(ctx).Raw(`
		select id as id, name, engine, compatibility_mode, deployment_kind,
		       host, port, database_name, identity_fingerprint as server_identity_fingerprint, enabled
		from t_databases where id = ?`, datasourceID).Scan(&ds).Error
	if err != nil {
		return nil, err
	}
	return &ds, nil
}

// ListDatabaseRows lists datasource projections in creation order.
func (r *Repository) ListDatabaseRows(ctx context.Context) ([]DatabaseRow, error) {
	var rows []DatabaseRow
	err := r.db.WithContext(ctx).Raw(`
		select id as id, name, engine, compatibility_mode, deployment_kind,
		       host, port, database_name, identity_fingerprint as server_identity_fingerprint, enabled
		from t_databases
		order by created_at asc, id asc`).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// ListConfigs lists all diagnostics configuration rows.
func (r *Repository) ListConfigs(ctx context.Context) ([]DatabaseDiagnosticsConfigModel, error) {
	var rows []DatabaseDiagnosticsConfigModel
	err := r.db.WithContext(ctx).Find(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// LoadConfigByDatabase reads the diagnostics configuration for one datasource.
func (r *Repository) LoadConfigByDatabase(ctx context.Context, databaseID int64) (*DatabaseDiagnosticsConfigModel, error) {
	var cfg DatabaseDiagnosticsConfigModel
	if err := r.db.WithContext(ctx).Where("datasource_id = ?", databaseID).First(&cfg).Error; err != nil {
		return nil, err
	}
	return &cfg, nil
}

// CreateConfigIfAbsent inserts a default configuration row unless the datasource
// already has one.
func (r *Repository) CreateConfigIfAbsent(ctx context.Context, cfg *DatabaseDiagnosticsConfigModel) error {
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "datasource_id"}},
		DoNothing: true,
	}).Create(cfg).Error
}

// LoadConfigByID reads one diagnostics configuration row by primary key.
func (r *Repository) LoadConfigByID(ctx context.Context, id int64) (*DatabaseDiagnosticsConfigModel, error) {
	var cfg DatabaseDiagnosticsConfigModel
	if err := r.db.WithContext(ctx).Where("id = ?", id).First(&cfg).Error; err != nil {
		return nil, err
	}
	return &cfg, nil
}

// UpdateConfig replaces the editable configuration fields under an optimistic
// version check and reports whether a row matched.
func (r *Repository) UpdateConfig(ctx context.Context, id, expectedVersion int64, update ConfigUpdate) (bool, error) {
	res := r.db.WithContext(ctx).Model(&DatabaseDiagnosticsConfigModel{}).
		Where("id = ? and version = ?", id, expectedVersion).
		Updates(map[string]any{
			"enabled":                    update.Enabled,
			"interval_seconds":           update.IntervalSeconds,
			"effective_interval_seconds": update.EffectiveIntervalSeconds,
			"top_n":                      update.TopN,
			"state":                      update.State,
			"last_probe_state":           update.LastProbeState,
			"last_probe_at":              update.LastProbeAt,
			"consecutive_failures":       update.ConsecutiveFailures,
			"paused_reason":              update.PausedReason,
			"version":                    gorm.Expr("version + 1"),
			"updated_at":                 update.UpdatedAt,
		})
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

// CountReadOnlyCredentials counts enabled query/review credentials for a
// datasource.
func (r *Repository) CountReadOnlyCredentials(ctx context.Context, datasourceID int64) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Table("t_database_credentials").
		Where("database_id = ? and purpose in ('query', 'review') and enabled = true", datasourceID).
		Count(&count).Error
	if err != nil {
		return 0, err
	}
	return count, nil
}

// ListCollectableConfigs lists enabled configurations not paused by the circuit
// breaker.
func (r *Repository) ListCollectableConfigs(ctx context.Context) ([]DatabaseDiagnosticsConfigModel, error) {
	var configs []DatabaseDiagnosticsConfigModel
	err := r.db.WithContext(ctx).
		Where("enabled = true and state != 'paused_on_failure'").
		Find(&configs).Error
	if err != nil {
		return nil, err
	}
	return configs, nil
}

// UpdateProbeState persists the latest probe state without bumping the version.
func (r *Repository) UpdateProbeState(ctx context.Context, configID int64, probeState string, now time.Time) error {
	return r.db.WithContext(ctx).Model(&DatabaseDiagnosticsConfigModel{}).
		Where("id = ?", configID).
		Updates(map[string]any{
			"last_probe_state": probeState,
			"last_probe_at":    now,
			"updated_at":       now,
		}).Error
}

// ReleaseInstanceLease marks the held lease expired and records the last
// collection timestamp.
func (r *Repository) ReleaseInstanceLease(ctx context.Context, fingerprint, holderID string, collectedAt, now time.Time) error {
	return r.db.WithContext(ctx).Model(&DiagnosticsInstanceLeaseModel{}).
		Where("server_identity_fingerprint = ? and holder_id = ?", fingerprint, holderID).
		Updates(map[string]any{
			"lease_expires_at":  now,
			"last_collected_at": collectedAt,
			"version":           gorm.Expr("version + 1"),
			"updated_at":        now,
		}).Error
}

// PruneExpired deletes buckets, snapshots, and statements older than the
// supplied cutoffs in retention order.
func (r *Repository) PruneExpired(ctx context.Context, bucketCutoff, artifactCutoff time.Time) error {
	if err := r.db.WithContext(ctx).
		Where("bucket_end < ?", bucketCutoff).
		Delete(&SQLDiagnosticsBucketMetricModel{}).Error; err != nil {
		return err
	}
	if err := r.db.WithContext(ctx).
		Where("sampled_at < ?", bucketCutoff).
		Delete(&SQLDiagnosticsSnapshotModel{}).Error; err != nil {
		return err
	}
	return r.db.WithContext(ctx).
		Where("last_seen_at < ?", artifactCutoff).
		Delete(&SQLDiagnosticsStatementModel{}).Error
}

// ListReadySnapshots lists collected snapshots in a window.
func (r *Repository) ListReadySnapshots(ctx context.Context, databaseID int64, from, to time.Time) ([]SQLDiagnosticsSnapshotModel, error) {
	var rows []SQLDiagnosticsSnapshotModel
	err := r.db.WithContext(ctx).
		Where("datasource_id = ? and sampled_at >= ? and sampled_at <= ? and probe_state in ('ready', 'no_samples')", databaseID, from, to).
		Order("sampled_at asc, id asc").
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// ListBuckets lists diagnostic bucket metrics ordered by bucket end in a window.
func (r *Repository) ListBuckets(ctx context.Context, databaseID int64, from, to time.Time) ([]SQLDiagnosticsBucketMetricModel, error) {
	var rows []SQLDiagnosticsBucketMetricModel
	err := r.db.WithContext(ctx).
		Where("datasource_id = ? and bucket_end >= ? and bucket_end <= ?", databaseID, from, to).
		Order("bucket_end asc, id asc").
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// ListBaselineBuckets lists bucket metrics in the half-open baseline window.
func (r *Repository) ListBaselineBuckets(ctx context.Context, databaseID int64, from, to time.Time) ([]SQLDiagnosticsBucketMetricModel, error) {
	var rows []SQLDiagnosticsBucketMetricModel
	err := r.db.WithContext(ctx).
		Where("datasource_id = ? and bucket_end >= ? and bucket_end < ?", databaseID, from, to).
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// ListStatementBuckets lists bucket metrics for one statement ordered by bucket
// end in a window.
func (r *Repository) ListStatementBuckets(ctx context.Context, databaseID, statementID int64, from, to time.Time) ([]SQLDiagnosticsBucketMetricModel, error) {
	var rows []SQLDiagnosticsBucketMetricModel
	err := r.db.WithContext(ctx).
		Where("datasource_id = ? and statement_id = ? and bucket_end >= ? and bucket_end <= ?", databaseID, statementID, from, to).
		Order("bucket_end asc, id asc").
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// ListWindowDeltaBuckets lists non-first-observed bucket metrics for one
// statement in a window.
func (r *Repository) ListWindowDeltaBuckets(ctx context.Context, databaseID, statementID int64, from, to time.Time) ([]SQLDiagnosticsBucketMetricModel, error) {
	var rows []SQLDiagnosticsBucketMetricModel
	err := r.db.WithContext(ctx).
		Where("datasource_id = ? and statement_id = ? and bucket_end >= ? and bucket_end <= ? and first_observed = false",
			databaseID, statementID, from, to).
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// ListStatementsByDatabase lists every statement row for a datasource.
func (r *Repository) ListStatementsByDatabase(ctx context.Context, databaseID int64) ([]SQLDiagnosticsStatementModel, error) {
	var rows []SQLDiagnosticsStatementModel
	err := r.db.WithContext(ctx).Where("datasource_id = ?", databaseID).Find(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// GetStatement reads one statement row scoped to a datasource.
func (r *Repository) GetStatement(ctx context.Context, statementID, databaseID int64) (*SQLDiagnosticsStatementModel, error) {
	var stmt SQLDiagnosticsStatementModel
	if err := r.db.WithContext(ctx).
		Where("id = ? and datasource_id = ?", statementID, databaseID).
		First(&stmt).Error; err != nil {
		return nil, err
	}
	return &stmt, nil
}

// ListOrderLinks lists confirmed change order links for a statement, newest
// first.
func (r *Repository) ListOrderLinks(ctx context.Context, databaseID, statementID int64) ([]SQLDiagnosticsOrderLinkModel, error) {
	var rows []SQLDiagnosticsOrderLinkModel
	err := r.db.WithContext(ctx).
		Where("datasource_id = ? and statement_id = ?", databaseID, statementID).
		Order("created_at desc").
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// ListCandidateOrders lists recent completed change orders on a datasource.
func (r *Repository) ListCandidateOrders(ctx context.Context, databaseID int64) ([]CandidateOrderRow, error) {
	var rows []CandidateOrderRow
	err := r.db.WithContext(ctx).Raw(`
		select id, coalesce(display_number, '') as display_no, coalesce(reason, '') as title, state,
		       coalesce(end_time, create_time) as completed_at
		from t_work_orders
		where primary_database_id = ? and state = 'completed'
		order by completed_at desc
		limit 10`, databaseID).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// GetOrderRow reads the change order display number and timestamps by id.
func (r *Repository) GetOrderRow(ctx context.Context, orderID int64) (*OrderRow, error) {
	var row OrderRow
	err := r.db.WithContext(ctx).Raw(`
		select id, coalesce(display_number, '') as display_no, end_time as completed_at, update_time as updated_at
		from t_work_orders where id = ?`, orderID).Scan(&row).Error
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// GetOrderLink reads a confirmed link for a statement and change order.
func (r *Repository) GetOrderLink(ctx context.Context, statementID, changeOrderID int64) (*SQLDiagnosticsOrderLinkModel, error) {
	var link SQLDiagnosticsOrderLinkModel
	if err := r.db.WithContext(ctx).
		Where("statement_id = ? and change_order_id = ?", statementID, changeOrderID).
		First(&link).Error; err != nil {
		return nil, err
	}
	return &link, nil
}

// UpdateOrderLink refreshes a confirmed link's mutable fields.
func (r *Repository) UpdateOrderLink(ctx context.Context, existing *SQLDiagnosticsOrderLinkModel, targetStatementID *int64, relationKind string, execAt *time.Time, confirmedByUserID int64) error {
	return r.db.WithContext(ctx).Model(existing).Updates(map[string]any{
		"target_statement_id":  targetStatementID,
		"relation_kind":        relationKind,
		"order_executed_at":    execAt,
		"confirmed_by_user_id": confirmedByUserID,
	}).Error
}

// CreateOrderLink inserts a confirmed order link.
func (r *Repository) CreateOrderLink(ctx context.Context, link *SQLDiagnosticsOrderLinkModel) error {
	return r.db.WithContext(ctx).Create(link).Error
}

// MarkStatementTemplateUnavailable records that the target returned no usable
// template.
func (r *Repository) MarkStatementTemplateUnavailable(ctx context.Context, statementID int64, now time.Time) error {
	return r.db.WithContext(ctx).Model(&SQLDiagnosticsStatementModel{}).
		Where("id = ?", statementID).
		Updates(map[string]any{
			"template_status": "unavailable",
			"version":         gorm.Expr("version + 1"),
			"updated_at":      now,
		}).Error
}

// SaveStatementTemplate persists the sealed SQL template for a statement.
func (r *Repository) SaveStatementTemplate(ctx context.Context, statementID int64, update StatementTemplateUpdate) error {
	return r.db.WithContext(ctx).Model(&SQLDiagnosticsStatementModel{}).
		Where("id = ?", statementID).
		Updates(map[string]any{
			"template_status":        "available",
			"template_ciphertext":    update.TemplateCiphertext,
			"template_nonce":         update.TemplateNonce,
			"template_key_id":        update.TemplateKeyID,
			"template_algorithm":     update.TemplateAlgorithm,
			"template_fetched_at":    update.TemplateFetchedAt,
			"portcullis_fingerprint": update.PortcullisFingerprint,
			"version":                gorm.Expr("version + 1"),
			"updated_at":             update.UpdatedAt,
		}).Error
}
