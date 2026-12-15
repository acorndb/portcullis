// database_session.go implements the database-first query scope used by the
// /api/v1 console: one server-managed session per (user, database) instead of a
// query_access flow. The session id never reaches the client; metadata reads,
// execution and paging reuse the flow-scoped engine through this session, so
// masking, cursor budgets, timeouts and audit keep their existing semantics.
package query

import (
	"context"
	"errors"
	"strconv"
	"time"

	"gorm.io/gorm"

	"github.com/acorndb/portcullis/backend/biz/service/database"
	"github.com/acorndb/portcullis/backend/internal/crypto"
	bizerr "github.com/acorndb/portcullis/backend/internal/errors"
	"github.com/acorndb/portcullis/backend/internal/models/query"
	"github.com/acorndb/portcullis/backend/pkg/pagination"
)

// DatabaseMemberChecker reports whether a user holds an active query grant on
// a database in the MySQL membership catalog. internal/models/catalog
// implements it; nil denies every database-scoped session.
type DatabaseMemberChecker interface {
	CanQueryDatabase(ctx context.Context, databaseID, userID int64) (bool, error)
}

// DatabaseSessionInput identifies the database a session is scoped to.
type DatabaseSessionInput struct {
	Actor      Actor
	DatabaseID int64
	CanExport  bool
}

// isValidIdentityFingerprint reports whether fp matches the char(64) fingerprint CHECK (^[0-9a-f]{64}$).
func isValidIdentityFingerprint(fp string) bool {
	if len(fp) != 64 {
		return false
	}
	for i := 0; i < 64; i++ {
		ch := fp[i]
		if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f')) {
			return false
		}
	}
	return true
}

// EnsureDatabaseSession returns the active database-scoped session for the
// actor, creating it on first use. Authorization is re-checked on every call and
// on every later read through ensureSessionUsable.
func (s *Services) EnsureDatabaseSession(ctx context.Context, in DatabaseSessionInput) (*SessionView, error) {
	if in.DatabaseID <= 0 || in.Actor.UserID == 0 {
		return nil, bizerr.NotFound()
	}
	allowed, err := s.databaseQueryAllowed(ctx, in.Actor.UserID, in.DatabaseID)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, bizerr.QueryDatabaseNotGranted()
	}
	if existing, ok := s.activeDatabaseSession(ctx, in.Actor.UserID, in.DatabaseID); ok {
		if _, uerr := s.ensureSessionUsable(ctx, existing.ID); uerr == nil {
			_ = s.DB.WithContext(ctx).Exec(
				`update t_query_sessions set last_seen_at = ? where id = ?`, s.now(), existing.ID)
			return s.sessionViewLocked(ctx, s.DB, existing), nil
		}
	}
	return s.createDatabaseSession(ctx, in)
}

func (s *Services) createDatabaseSession(ctx context.Context, in DatabaseSessionInput) (*SessionView, error) {
	ds, err := s.loadDatabaseForSession(ctx, in.DatabaseID)
	if err != nil {
		return nil, err
	}
	now := s.now()
	row := &query.QuerySessionModel{
		UserIDSnapshot:   in.Actor.UserID,
		UsernameSnapshot: in.Actor.Username,
		DatabaseID:       &in.DatabaseID,
		FlowNameSnapshot: "",
		ApprovalRequired: false,
		State:            string(query.SessionActive),
		Version:          1,
		CreatedAt:        now,
		LastSeenAt:       now,
	}
	capRow := &query.QuerySessionCapabilityModel{
		SessionID:            0,
		DatabaseID:           ds.ID,
		DatabaseNameSnapshot: ds.Name,
		DatabaseIdentityFP:   *ds.IdentityFingerprint,
		State:                string(query.CapActive),
		CanQuery:             true,
		CanExport:            in.CanExport,
	}
	var view *SessionView
	txErr := s.serializable(ctx, func(tx *gorm.DB) error {
		// A concurrent request may have created the session first; reuse it.
		var concurrent query.QuerySessionModel
		err := tx.WithContext(ctx).
			Where("user_id_snapshot = ? and database_id = ? and state = ?",
				in.Actor.UserID, in.DatabaseID, string(query.SessionActive)).
			Order("created_at desc").First(&concurrent).Error
		if err == nil {
			view = s.sessionViewLocked(ctx, tx, &concurrent)
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if err := tx.WithContext(ctx).Create(row).Error; err != nil {
			return err
		}
		capRow.SessionID = row.ID
		if err := tx.WithContext(ctx).Create(capRow).Error; err != nil {
			return err
		}
		if err := s.emitQueryEvent(ctx, tx, EventSessionOpened, "query-sessions/"+strconv.FormatInt(row.ID, 10), in.Actor,
			map[string]any{"session_id": row.ID, "database_id": in.DatabaseID, "scope": "database"}); err != nil {
			return err
		}
		if err := s.Recorder.Audit(ctx, tx, auditInput(in.Actor, "query_session.opened",
			"query_sessions", row.ID, "open", "succeeded")); err != nil {
			return err
		}
		view = s.sessionViewLocked(ctx, tx, row)
		return nil
	})
	if txErr != nil {
		return nil, txErr
	}
	return view, nil
}

// loadDatabaseForSession loads an enabled datasource and makes sure its
// identity fingerprint is present, so the frozen capability can be created and
// later compared for drift.
func (s *Services) loadDatabaseForSession(ctx context.Context, databaseID int64) (*database.DatabaseModel, error) {
	ds, err := s.loadDatabaseRow(ctx, databaseID)
	if err != nil {
		return nil, err
	}
	if !ds.Enabled {
		return nil, datasourceUnavailable()
	}
	if ds.IdentityFingerprint == nil || !isValidIdentityFingerprint(*ds.IdentityFingerprint) {
		s.bootstrapSingleDatabaseIdentity(ctx, ds)
		if ds, err = s.loadDatabaseRow(ctx, databaseID); err != nil {
			return nil, err
		}
	}
	if ds.IdentityFingerprint == nil || !isValidIdentityFingerprint(*ds.IdentityFingerprint) {
		return nil, datasourceUnavailable()
	}
	return ds, nil
}

func (s *Services) activeDatabaseSession(ctx context.Context, userID, databaseID int64) (*query.QuerySessionModel, bool) {
	var row query.QuerySessionModel
	err := s.DB.WithContext(ctx).
		Where("user_id_snapshot = ? and database_id = ? and state = ?",
			userID, databaseID, string(query.SessionActive)).
		Order("last_seen_at desc").First(&row).Error
	if err != nil {
		return nil, false
	}
	return &row, true
}

// databaseQueryAllowed is the database-first authorization decision: an active
// membership grant, the datasource creator (the default query right) or a
// builtin administrator.
func (s *Services) databaseQueryAllowed(ctx context.Context, userID, databaseID int64) (bool, error) {
	if s.DatabaseMembers != nil {
		ok, err := s.DatabaseMembers.CanQueryDatabase(ctx, databaseID, userID)
		if err != nil {
			return false, err
		}
		if ok {
			return true, nil
		}
	}
	var creator int64
	if err := s.metadataDB().WithContext(ctx).Raw(
		`select coalesce(created_by_user_id, 0) from t_databases where id = ?`, databaseID).
		Scan(&creator).Error; err != nil {
		return false, err
	}
	if creator != 0 && creator == userID {
		return true, nil
	}
	if s.UserDirectory != nil {
		return s.UserDirectory.IsBuiltinAdmin(ctx, userID)
	}
	return false, nil
}

// ExecutionSummaryView is one database-scoped execution history row.
type ExecutionSummaryView struct {
	ID         int64
	DatabaseID int64
	SQL        string
	State      string
	ElapsedMS  *int64
	CreatedAt  time.Time
}

// ListDatabaseExecutions returns one keyset page of the actor's executions on
// database-scoped sessions, newest first.
func (s *Services) ListDatabaseExecutions(ctx context.Context, actor Actor, databaseID int64,
	limit int, after string) ([]ExecutionSummaryView, *string, error) {
	limit = pagination.ClampLimit(limit, 50, 200)
	q := s.DB.WithContext(ctx).Table("t_query_executions e").
		Select("e.*").
		Joins("join t_query_sessions s on s.id = e.session_id").
		Where("e.user_id_snapshot = ? and s.database_id is not null", actor.UserID)
	if databaseID != 0 {
		q = q.Where("s.database_id = ?", databaseID)
	}
	if after != "" {
		q = q.Where(`(e.created_at, e.id) < (
			select created_at, id from t_query_executions where id = ? and user_id_snapshot = ?)`,
			after, actor.UserID)
	}
	var rows []query.QueryExecutionModel
	if err := q.Order("e.created_at desc, e.id desc").Limit(limit + 1).Find(&rows).Error; err != nil {
		return nil, nil, err
	}
	var next *string
	if len(rows) > limit {
		rows = rows[:limit]
		cursor := strconv.FormatInt(rows[len(rows)-1].ID, 10)
		next = &cursor
	}
	out := make([]ExecutionSummaryView, 0, len(rows))
	for i := range rows {
		sql, err := s.openExecutionSQL(&rows[i])
		if err != nil {
			continue
		}
		var elapsed *int64
		if rows[i].ElapsedMS != nil {
			v := int64(*rows[i].ElapsedMS)
			elapsed = &v
		}
		out = append(out, ExecutionSummaryView{
			ID: rows[i].ID, DatabaseID: rows[i].DatabaseID, SQL: sql,
			State: rows[i].State, ElapsedMS: elapsed, CreatedAt: rows[i].CreatedAt,
		})
	}
	return out, next, nil
}

func (s *Services) openExecutionSQL(row *query.QueryExecutionModel) (string, error) {
	plain, err := s.Crypter.OpenColumn(crypto.PurposePayload, crypto.ColumnRef{
		Table:      "query_executions",
		PrimaryKey: row.ID,
		Column:     "query_payload",
	}, crypto.Envelope{
		Ciphertext: row.QueryPayloadCiphertext,
		Nonce:      row.QueryPayloadNonce,
		KeyID:      row.QueryPayloadKeyID,
		Algorithm:  row.QueryPayloadAlgorithm,
	})
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

// CancelExecution cancels a running execution owned by the actor: open result
// cursors are closed immediately and a still-running row is finalized as
// cancelled. Cancelling a finished execution is a no-op returning its state.
func (s *Services) CancelExecution(ctx context.Context, actor Actor, databaseID, executionID int64) (string, error) {
	var row query.QueryExecutionModel
	if err := s.DB.WithContext(ctx).Where("id = ?", executionID).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", bizerr.NotFound()
		}
		return "", err
	}
	if row.UserIDSnapshot != actor.UserID && !actor.IsBuiltinAdmin {
		return "", bizerr.NotFound()
	}
	if databaseID != 0 && row.DatabaseID != databaseID {
		return "", bizerr.NotFound()
	}
	if row.State != "running" {
		return row.State, nil
	}
	s.terminateExecutionCursor(ctx, executionID)
	now := s.now()
	res := s.DB.WithContext(ctx).Exec(`
		update t_query_executions set state = 'cancelled',
		    business_err_code = 4006, failure_name = 'QUERY_EXECUTION_CANCELLED',
		    finished_at = ?,
		    elapsed_ms = greatest(0, timestampdiff(microsecond, created_at, ?) div 1000)
		where id = ? and state = 'running'`, now, now, executionID)
	if res.Error != nil {
		return "", res.Error
	}
	if res.RowsAffected == 1 {
		_ = s.Recorder.NotifyRealtime(ctx, nil, EventExecFailed,
			"query-executions/"+strconv.FormatInt(executionID, 10), "cancelled", systemAuditActor)
		_ = s.Recorder.Audit(ctx, nil, auditInput(actor, "query.execution_cancelled",
			"query_executions", executionID, "cancel", "succeeded"))
	}
	return "cancelled", nil
}

// terminateExecutionCursor closes the live cursor of one execution when this
// instance owns it; cursors on other instances expire naturally.
func (s *Services) terminateExecutionCursor(ctx context.Context, executionID int64) {
	s.regMu.Lock()
	var victim *liveCursor
	for _, e := range s.registry {
		if e.executionID == executionID {
			victim = e
			break
		}
	}
	s.regMu.Unlock()
	if victim == nil {
		return
	}
	s.terminateEntry(victim)
	s.expireCursorRow(ctx, victim.rowID)
}
