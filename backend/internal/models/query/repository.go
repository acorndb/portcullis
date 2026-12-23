// repository.go owns the GORM statements for the Query domain
// (t_query_sessions, t_query_session_capabilities, t_query_executions,
// t_query_cursors) and the read-only datasource/settings lookups the query
// service needs. Statements execute against Repo or the transaction-scoped Tx.
package query

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	databasemodel "github.com/acorndb/portcullis/backend/internal/models/database"
	settingsmodel "github.com/acorndb/portcullis/backend/internal/models/settings"
	"github.com/acorndb/portcullis/backend/pkg/dbtx"
)

// ErrNotFound reports that a requested row does not exist.
var ErrNotFound = errors.New("query: not found")

// ops carries the shared statement set used by both Repo and Tx.
type ops struct {
	db *gorm.DB
}

// DB returns the underlying GORM handle for collaborators that require one
// (the audit recorder and the database model repository).
func (o ops) DB() *gorm.DB { return o.db }

// Repo binds the Query domain statements to one metadata MySQL handle.
type Repo struct {
	ops
}

// Tx is a transaction-scoped repository; every method runs on the transaction.
type Tx struct {
	ops
}

// NewRepository binds the query repository to the metadata MySQL handle.
func NewRepository(db *gorm.DB) *Repo {
	return &Repo{ops: ops{db: db}}
}

// Transaction runs fn in a single transaction on the bound database.
func (r *Repo) Transaction(ctx context.Context, fn func(tx *Tx) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(&Tx{ops: ops{db: tx}})
	})
}

// Serializable runs fn in a SERIALIZABLE transaction with transient retries.
func (r *Repo) Serializable(ctx context.Context, fn func(tx *Tx) error) error {
	return dbtx.Serializable(ctx, r.db, func(tx *gorm.DB) error {
		return fn(&Tx{ops: ops{db: tx}})
	})
}

func mapNotFound(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	}
	return err
}

// ---- Sessions and capabilities ----

// FindSession loads a query session by id.
func (o ops) FindSession(ctx context.Context, sessionID int64) (*QuerySessionModel, error) {
	var row QuerySessionModel
	if err := o.db.WithContext(ctx).Where("id = ?", sessionID).First(&row).Error; err != nil {
		return nil, mapNotFound(err)
	}
	return &row, nil
}

// SessionCapabilities lists the capabilities of one session ordered by datasource name.
func (o ops) SessionCapabilities(ctx context.Context, sessionID int64) ([]QuerySessionCapabilityModel, error) {
	var caps []QuerySessionCapabilityModel
	err := o.db.WithContext(ctx).Where("session_id = ?", sessionID).
		Order("datasource_name_snapshot").Find(&caps).Error
	return caps, err
}

// TouchSessionLastSeen updates the session's last_seen_at timestamp.
func (o ops) TouchSessionLastSeen(ctx context.Context, sessionID int64, now time.Time) error {
	return o.db.WithContext(ctx).Exec(
		`update t_query_sessions set last_seen_at = ? where id = ?`, now, sessionID).Error
}

// ActiveSessionByLastSeen returns the most recently seen active session for the user/database pair.
func (o ops) ActiveSessionByLastSeen(ctx context.Context, userID, databaseID int64) (*QuerySessionModel, error) {
	var row QuerySessionModel
	err := o.db.WithContext(ctx).
		Where("user_id_snapshot = ? and database_id = ? and state = ?",
			userID, databaseID, string(SessionActive)).
		Order("last_seen_at desc").First(&row).Error
	if err != nil {
		return nil, mapNotFound(err)
	}
	return &row, nil
}

// ActiveSessionByCreatedAt returns the most recently created active session for the user/database pair.
func (o ops) ActiveSessionByCreatedAt(ctx context.Context, userID, databaseID int64) (*QuerySessionModel, error) {
	var row QuerySessionModel
	err := o.db.WithContext(ctx).
		Where("user_id_snapshot = ? and database_id = ? and state = ?",
			userID, databaseID, string(SessionActive)).
		Order("created_at desc").First(&row).Error
	if err != nil {
		return nil, mapNotFound(err)
	}
	return &row, nil
}

// CreateSession inserts a query session row and populates its id.
func (o ops) CreateSession(ctx context.Context, row *QuerySessionModel) error {
	return o.db.WithContext(ctx).Create(row).Error
}

// CreateSessionCapability inserts a session capability row.
func (o ops) CreateSessionCapability(ctx context.Context, row *QuerySessionCapabilityModel) error {
	return o.db.WithContext(ctx).Create(row).Error
}

// FindCapability loads one frozen capability row for a session/datasource pair.
func (o ops) FindCapability(ctx context.Context, sessionID, dsID int64) (*QuerySessionCapabilityModel, error) {
	var row QuerySessionCapabilityModel
	err := o.db.WithContext(ctx).Where(
		"session_id = ? and datasource_id = ?", sessionID, dsID).First(&row).Error
	if err != nil {
		return nil, mapNotFound(err)
	}
	return &row, nil
}

// UpdateCapabilityState persists the resolved capability state.
func (o ops) UpdateCapabilityState(ctx context.Context, sessionID, dsID int64, state string) error {
	return o.db.WithContext(ctx).Exec(
		`update t_query_session_capabilities set state = ? where session_id = ? and datasource_id = ?`,
		state, sessionID, dsID).Error
}

// ---- Executions ----

// CreateExecution inserts an execution row and populates its id.
func (o ops) CreateExecution(ctx context.Context, row *QueryExecutionModel) error {
	return o.db.WithContext(ctx).Create(row).Error
}

// FindExecution loads an execution by id.
func (o ops) FindExecution(ctx context.Context, execID int64) (*QueryExecutionModel, error) {
	var row QueryExecutionModel
	if err := o.db.WithContext(ctx).Where("id = ?", execID).First(&row).Error; err != nil {
		return nil, mapNotFound(err)
	}
	return &row, nil
}

// ListDatabaseExecutions returns up to limit+1 database-scoped executions of the
// actor, newest first, optionally filtered by database and keyset cursor.
func (o ops) ListDatabaseExecutions(ctx context.Context, userID, databaseID int64, limit int, after string) ([]QueryExecutionModel, error) {
	q := o.db.WithContext(ctx).Table("t_query_executions e").
		Select("e.*").
		Joins("join t_query_sessions s on s.id = e.session_id").
		Where("e.user_id_snapshot = ? and s.database_id is not null", userID)
	if databaseID != 0 {
		q = q.Where("s.database_id = ?", databaseID)
	}
	if after != "" {
		q = q.Where(`(e.created_at, e.id) < (
			select created_at, id from t_query_executions where id = ? and user_id_snapshot = ?)`,
			after, userID)
	}
	var rows []QueryExecutionModel
	if err := q.Order("e.created_at desc, e.id desc").Limit(limit + 1).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// CancelRunningExecution finalizes a running execution as cancelled and returns
// the number of affected rows.
func (o ops) CancelRunningExecution(ctx context.Context, executionID int64, now time.Time) (int64, error) {
	res := o.db.WithContext(ctx).Exec(`
		update t_query_executions set state = 'cancelled',
		    business_err_code = 4006, failure_name = 'QUERY_EXECUTION_CANCELLED',
		    finished_at = ?,
		    elapsed_ms = greatest(0, timestampdiff(microsecond, created_at, ?) div 1000)
		where id = ? and state = 'running'`, now, now, executionID)
	if res.Error != nil {
		return 0, res.Error
	}
	return res.RowsAffected, nil
}

// UpdateExecutionTerminal writes the terminal state of a running execution.
func (o ops) UpdateExecutionTerminal(ctx context.Context, execID int64, state string, elapsed int, now time.Time, code *int, name *string) error {
	return o.db.WithContext(ctx).Exec(`
		update t_query_executions set state = ?, elapsed_ms = ?, finished_at = ?,
		    business_err_code = ?, failure_name = ?
		where id = ? and state = 'running'`, state, elapsed, now, code, name, execID).Error
}

// AddExecutionStreamedRows increments the streamed row count of an execution.
func (o ops) AddExecutionStreamedRows(ctx context.Context, execID, delta int64) error {
	return o.db.WithContext(ctx).Exec(`
		update t_query_executions set streamed_row_count = streamed_row_count + ? where id = ?`,
		delta, execID).Error
}

// ---- Cursors ----

// FindCursorByTokenHash loads a cursor row by its token hash.
func (o ops) FindCursorByTokenHash(ctx context.Context, tokenHash string) (*QueryCursorModel, error) {
	var row QueryCursorModel
	if err := o.db.WithContext(ctx).Where("cursor_token_hash = ?", tokenHash).First(&row).Error; err != nil {
		return nil, mapNotFound(err)
	}
	return &row, nil
}

// CreateCursor inserts a cursor row and populates its id.
func (o ops) CreateCursor(ctx context.Context, row *QueryCursorModel) error {
	return o.db.WithContext(ctx).Create(row).Error
}

// RenewCursorExpiry extends the idle expiration of a cursor row.
func (o ops) RenewCursorExpiry(ctx context.Context, cursorID int64, expiresAt time.Time) error {
	return o.db.WithContext(ctx).Exec(
		`update t_query_cursors set expires_at = ? where id = ?`, expiresAt, cursorID).Error
}

// IncrementCursorPage advances the next page number of a cursor row.
func (o ops) IncrementCursorPage(ctx context.Context, cursorID int64) error {
	return o.db.WithContext(ctx).Exec(`
		update t_query_cursors set next_page_number = next_page_number + 1 where id = ?`, cursorID).Error
}

// MarkCursorConsumed marks an unconsumed cursor row consumed.
func (o ops) MarkCursorConsumed(ctx context.Context, cursorID int64, now time.Time) error {
	return o.db.WithContext(ctx).Exec(
		`update t_query_cursors set consumed_at = ? where id = ? and consumed_at is null`, now, cursorID).Error
}

// SweepExpiredCursorRows marks expired unconsumed cursor rows owned by the instance consumed.
func (o ops) SweepExpiredCursorRows(ctx context.Context, instanceID string, now time.Time) error {
	return o.db.WithContext(ctx).Exec(`
		update t_query_cursors set consumed_at = ?
		where consumed_at is null and owner_instance_id = ? and expires_at < ?`,
		now, instanceID, now).Error
}

// ---- Datasource and settings lookups ----

// FindDatabase loads a datasource row.
func (o ops) FindDatabase(ctx context.Context, databaseID int64) (*databasemodel.DatabaseModel, error) {
	var ds databasemodel.DatabaseModel
	if err := o.db.WithContext(ctx).Where("id = ?", databaseID).First(&ds).Error; err != nil {
		return nil, mapNotFound(err)
	}
	return &ds, nil
}

// DatabaseCapabilityInput reads the enabled flag and identity fingerprint of a datasource.
func (o ops) DatabaseCapabilityInput(ctx context.Context, databaseID int64) (bool, *string, error) {
	var ds struct {
		Enabled    bool    `gorm:"column:enabled"`
		IdentityFP *string `gorm:"column:identity_fingerprint"`
	}
	if err := o.db.WithContext(ctx).Raw(
		`select enabled, identity_fingerprint from t_databases where id = ?`, databaseID).
		Scan(&ds).Error; err != nil {
		return false, nil, err
	}
	return ds.Enabled, ds.IdentityFP, nil
}

// DatabaseCreatedBy reads the creator user id of a datasource (0 when unset).
func (o ops) DatabaseCreatedBy(ctx context.Context, databaseID int64) (int64, error) {
	var creator int64
	if err := o.db.WithContext(ctx).Raw(
		`select coalesce(created_by_user_id, 0) from t_databases where id = ?`, databaseID).
		Scan(&creator).Error; err != nil {
		return 0, err
	}
	return creator, nil
}

// FindEnabledCredential loads the enabled credential row for one datasource and purpose.
func (o ops) FindEnabledCredential(ctx context.Context, databaseID int64, purpose string) (*databasemodel.CredentialModel, error) {
	var cred databasemodel.CredentialModel
	err := o.db.WithContext(ctx).Where(
		"database_id = ? and purpose = ? and enabled = true", databaseID, purpose).First(&cred).Error
	if err != nil {
		return nil, mapNotFound(err)
	}
	return &cred, nil
}

// FindReadOnlyCredential loads an enabled read-only credential row for one datasource and purpose.
func (o ops) FindReadOnlyCredential(ctx context.Context, databaseID int64, purpose string) (*databasemodel.CredentialModel, error) {
	var cred databasemodel.CredentialModel
	err := o.db.WithContext(ctx).Where(
		"database_id = ? and purpose = ? and enabled", databaseID, purpose).First(&cred).Error
	if err != nil {
		return nil, mapNotFound(err)
	}
	return &cred, nil
}

// FindTLSMaterial loads the TLS material row for one datasource and purpose.
func (o ops) FindTLSMaterial(ctx context.Context, databaseID int64, purpose string) (*databasemodel.TLSMaterialModel, error) {
	var row databasemodel.TLSMaterialModel
	err := o.db.WithContext(ctx).Where(
		"database_id = ? and purpose = ?", databaseID, purpose).First(&row).Error
	if err != nil {
		return nil, mapNotFound(err)
	}
	return &row, nil
}

// SetDatabaseIdentityIfEmpty persists the canonical identity fingerprint when the
// datasource is enabled and still has no fingerprint.
func (o ops) SetDatabaseIdentityIfEmpty(ctx context.Context, databaseID int64, fingerprint string, now time.Time, metadata []byte) error {
	updates := map[string]any{
		"identity_fingerprint": fingerprint,
		"updated_at":           now,
	}
	if metadata != nil {
		updates["metadata"] = metadata
	}
	return o.db.WithContext(ctx).Model(&databasemodel.DatabaseModel{}).
		Where("id = ? and enabled = true and (identity_fingerprint is null or identity_fingerprint = '')", databaseID).
		Updates(updates).Error
}

// UserExists reports whether a user row exists in the active metadata store.
func (o ops) UserExists(ctx context.Context, userID int64) (bool, error) {
	var count int64
	err := o.db.WithContext(ctx).Table(settingsmodel.Table(o.db, "users")).
		Where("id = ?", userID).Count(&count).Error
	return count > 0, err
}

// ReadSettingNamespace loads the raw settings document for one namespace.
func (o ops) ReadSettingNamespace(ctx context.Context, namespace string) ([]byte, error) {
	return settingsmodel.ReadNamespace(ctx, o.db, namespace)
}
