package database

import (
	"context"
	"errors"
	"strconv"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	bizerr "github.com/acorndb/portcullis/backend/internal/errors"
	"github.com/acorndb/portcullis/backend/internal/tasks"
)

// ListFilters holds per-column filters for the admin datasource list.
// Zero values mean the filter was omitted; all active filters narrow results via AND and compose with search.
type ListFilters struct {
	Engine            string // mysql|postgresql|tidb|oceanbase|polardb
	CompatibilityMode string // mysql|postgresql
	CredentialMode    string // read_write = has enabled execution credential; read_only = none
	Referenced        *bool  // true = referenced by >= 1 flow stage; false = unreferenced
}

const credentialExecutionExists = `exists (select 1 from t_database_credentials dc
 where dc.database_id = t_databases.id and dc.enabled = true and dc.purpose = 'execution')`

const workOrderReferenceExists = `exists (select 1 from t_work_orders wo where wo.primary_database_id = t_databases.id)`

// DatabaseUpdate describes the fields of an optimistic-lock datasource replacement.
type DatabaseUpdate struct {
	Name              string
	Engine            string
	CompatibilityMode string
	DeploymentKind    string
	Host              string
	Port              int
	DatabaseName      *string
	VersionConstraint string
	Enabled           bool
	TestPurpose       string
	ClearIdentity     bool
	Now               time.Time
}

// Tx exposes repository operations inside one metadata transaction.
type Tx struct {
	db *gorm.DB
}

// Transaction runs fn with a transaction-scoped repository.
func (r *Repo) Transaction(ctx context.Context, fn func(tx *Tx) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(&Tx{db: tx})
	})
}

// LockDatabase loads a datasource row FOR UPDATE.
func (tx *Tx) LockDatabase(ctx context.Context, id int64) (*DatabaseModel, error) {
	var row DatabaseModel
	if err := tx.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ?", id).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, bizerr.ErrNotFound
		}
		return nil, err
	}
	return &row, nil
}

// CreateDatabase inserts a datasource row.
func (tx *Tx) CreateDatabase(ctx context.Context, row *DatabaseModel) error {
	return tx.db.WithContext(ctx).Create(row).Error
}

// UpdateDatabase updates a datasource with an optimistic version bump.
func (tx *Tx) UpdateDatabase(ctx context.Context, id int64, u DatabaseUpdate) error {
	updates := map[string]any{
		"name": u.Name, "engine": u.Engine,
		"compatibility_mode": u.CompatibilityMode, "deployment_kind": u.DeploymentKind,
		"host": u.Host, "port": u.Port, "database_name": u.DatabaseName,
		"version_constraint": u.VersionConstraint, "enabled": u.Enabled,
		"test_purpose": u.TestPurpose,
		"version":      gorm.Expr("version + 1"), "updated_at": u.Now,
	}
	if u.ClearIdentity {
		updates["identity_fingerprint"] = nil
		updates["metadata"] = []byte("{}")
	}
	return tx.db.WithContext(ctx).Model(&DatabaseModel{}).Where("id = ?", id).Updates(updates).Error
}

// ListEnabledCredentials lists the currently enabled credential rows of a datasource.
func (tx *Tx) ListEnabledCredentials(ctx context.Context, databaseID int64) ([]CredentialModel, error) {
	var rows []CredentialModel
	err := tx.db.WithContext(ctx).Where("database_id = ? and enabled = true", databaseID).Find(&rows).Error
	return rows, err
}

// DisableEnabledCredentials marks all enabled credentials of a datasource disabled.
func (tx *Tx) DisableEnabledCredentials(ctx context.Context, databaseID int64) error {
	return tx.db.WithContext(ctx).Model(&CredentialModel{}).
		Where("database_id = ? and enabled = true", databaseID).Update("enabled", false).Error
}

// CreateCredential inserts a credential row.
func (tx *Tx) CreateCredential(ctx context.Context, row *CredentialModel) error {
	return tx.db.WithContext(ctx).Create(row).Error
}

// ListTLSMaterials lists the TLS material rows of a datasource.
func (tx *Tx) ListTLSMaterials(ctx context.Context, databaseID int64) ([]TLSMaterialModel, error) {
	var rows []TLSMaterialModel
	err := tx.db.WithContext(ctx).Where("database_id = ?", databaseID).Find(&rows).Error
	return rows, err
}

// DeleteTLSMaterials deletes every TLS material row of a datasource.
func (tx *Tx) DeleteTLSMaterials(ctx context.Context, databaseID int64) error {
	return tx.db.WithContext(ctx).Where("database_id = ?", databaseID).Delete(&TLSMaterialModel{}).Error
}

// CreateTLSMaterial inserts a TLS material row.
func (tx *Tx) CreateTLSMaterial(ctx context.Context, row *TLSMaterialModel) error {
	return tx.db.WithContext(ctx).Create(row).Error
}

// CountWorkOrders counts work orders referencing the datasource.
func (tx *Tx) CountWorkOrders(ctx context.Context, databaseID int64) (int64, error) {
	var count int64
	err := tx.db.WithContext(ctx).Table("t_work_orders").
		Where("primary_database_id = ?", databaseID).Count(&count).Error
	return count, err
}

// CountRunningWorkOrders counts work orders referencing the datasource in the given states.
func (tx *Tx) CountRunningWorkOrders(ctx context.Context, databaseID int64, states []string) (int64, error) {
	var count int64
	err := tx.db.WithContext(ctx).Table("t_work_orders").
		Where("primary_database_id = ? and state in ?", databaseID, states).Count(&count).Error
	return count, err
}

// DeleteDatabaseCascade deletes a datasource together with its credentials, TLS material and diagnostics data.
func (tx *Tx) DeleteDatabaseCascade(ctx context.Context, id int64) error {
	if err := tx.db.WithContext(ctx).Where("database_id = ?", id).Delete(&CredentialModel{}).Error; err != nil {
		return err
	}
	if err := tx.db.WithContext(ctx).Where("database_id = ?", id).Delete(&TLSMaterialModel{}).Error; err != nil {
		return err
	}
	for _, stmt := range []string{
		"delete from t_sql_diagnostics_order_links where datasource_id = ?",
		"delete from t_sql_diagnostics_ai_reports where datasource_id = ?",
		"delete from t_sql_diagnostics_bucket_metrics where datasource_id = ?",
		"delete from t_sql_diagnostics_statements where datasource_id = ?",
		"delete from t_sql_diagnostics_snapshots where datasource_id = ?",
		"delete from t_diagnostics_instance_leases where datasource_id = ?",
		"delete from t_database_diagnostics_configs where datasource_id = ?",
	} {
		if err := tx.db.WithContext(ctx).Exec(stmt, id).Error; err != nil {
			return err
		}
	}
	return tx.db.WithContext(ctx).Where("id = ?", id).Delete(&DatabaseModel{}).Error
}

// StoredTestPurpose reads the persisted connection-test purpose.
func (r *Repo) StoredTestPurpose(ctx context.Context, id int64) (string, error) {
	var purpose string
	err := r.db.WithContext(ctx).Model(&DatabaseModel{}).
		Where("id = ?", id).Select("test_purpose").Scan(&purpose).Error
	if err != nil {
		return "", err
	}
	if purpose == "" {
		return "review", nil
	}
	return purpose, nil
}

// AdminList returns a keyset page of admin views matching the filters.
func (r *Repo) AdminList(ctx context.Context, limit int, after, search string, filters ListFilters) ([]DatabaseModel, *string, error) {
	q := r.db.WithContext(ctx).Model(&DatabaseModel{}).
		Order("created_at asc, id asc").Limit(limit + 1)
	if after != "" {
		var cursor DatabaseModel
		if err := r.db.WithContext(ctx).Select("created_at", "id").
			Where("id = ?", after).First(&cursor).Error; err != nil {
			return nil, nil, bizerr.ErrNotFound
		}
		q = q.Where("(created_at, id) > (?, ?)", cursor.CreatedAt, cursor.ID)
	}
	if filters.Engine != "" {
		q = q.Where("engine = ?", filters.Engine)
	}
	if filters.CompatibilityMode != "" {
		q = q.Where("compatibility_mode = ?", filters.CompatibilityMode)
	}
	switch filters.CredentialMode {
	case "read_write":
		q = q.Where(credentialExecutionExists)
	case "read_only":
		q = q.Where("not " + credentialExecutionExists)
	}
	if filters.Referenced != nil {
		if *filters.Referenced {
			q = q.Where(workOrderReferenceExists)
		} else {
			q = q.Where("not " + workOrderReferenceExists)
		}
	}
	if search != "" {
		needle := "%" + search + "%"
		q = q.Where("name like ? or host like ?", needle, needle)
	}
	var rows []DatabaseModel
	if err := q.Find(&rows).Error; err != nil {
		return nil, nil, err
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	var next *string
	if hasMore && len(rows) > 0 {
		cursor := strconv.FormatInt(rows[len(rows)-1].ID, 10)
		next = &cursor
	}
	return rows, next, nil
}

// WorkOrderReferenceCount counts work orders referencing a datasource.
func (r *Repo) WorkOrderReferenceCount(ctx context.Context, databaseID int64) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Table("t_work_orders").
		Where("primary_database_id = ?", databaseID).Count(&count).Error
	return count, err
}

// TLSMaterialForPurpose returns the TLS material row for one purpose, or nil when absent.
func (r *Repo) TLSMaterialForPurpose(ctx context.Context, databaseID int64, purpose string) (*TLSMaterialModel, error) {
	var rows []TLSMaterialModel
	if err := r.db.WithContext(ctx).
		Where("database_id = ? and purpose = ?", databaseID, purpose).Limit(1).Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

// UpdateDatabaseFingerprint persists the probed identity fingerprint and metadata snapshot.
func (r *Repo) UpdateDatabaseFingerprint(ctx context.Context, id int64, fingerprint string, metadata []byte, now time.Time) error {
	return r.db.WithContext(ctx).Model(&DatabaseModel{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"identity_fingerprint": fingerprint,
			"metadata":             metadata,
			"updated_at":           now,
		}).Error
}

// CountPendingTasks counts queued and running async tasks, capped by limit.
func (r *Repo) CountPendingTasks(ctx context.Context, limit int64) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Raw(
		`select count(*) from (select 1 from t_async_tasks where state in ('queued', 'running') limit ?) pending`, limit,
	).Scan(&count).Error
	return count, err
}

// CreateTask inserts an async task row.
func (r *Repo) CreateTask(ctx context.Context, task *tasks.AsyncTaskModel) error {
	return r.db.WithContext(ctx).Table(task.TableName()).Create(task).Error
}

// FinishTask records the terminal state of an async task.
func (r *Repo) FinishTask(ctx context.Context, id int64, state string, code *int32, failure *string, resultRef *string, now time.Time) error {
	return r.db.WithContext(ctx).Table(tasks.AsyncTaskModel{}.TableName()).
		Where("id = ?", id).
		Updates(map[string]any{
			"state": state, "business_err_code": code, "failure_name": failure,
			"result_ref": resultRef, "finished_at": now, "updated_at": now,
			"progress_completed": 1,
		}).Error
}

// TaskByID loads an async task row; nil means not found.
func (r *Repo) TaskByID(ctx context.Context, id int64) (*tasks.AsyncTaskModel, error) {
	var task tasks.AsyncTaskModel
	if err := r.db.WithContext(ctx).Table(task.TableName()).Where("id = ?", id).First(&task).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &task, nil
}
