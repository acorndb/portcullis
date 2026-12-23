// session.go resolves query-session capability state for the query execution path.
package query

import (
	"context"
	"errors"
	"time"

	bizerr "github.com/acorndb/portcullis/backend/internal/errors"

	"github.com/acorndb/portcullis/backend/internal/models/query"
)

// flowCapability is one datasource capability granted by the query flow.
type flowCapability struct {
	DatabaseID int64  `gorm:"column:datasource_id"`
	Name       string `gorm:"column:name"`
	IdentityFP string `gorm:"column:identity_fingerprint"`
	Enabled    bool   `gorm:"column:enabled"`
	CanQuery   bool   `gorm:"column:can_query"`
	CanExport  bool   `gorm:"column:can_export"`
}

// SessionCapabilityView conforms to the OpenAPI QuerySessionCapability schema.
type SessionCapabilityView struct {
	DatabaseID   int64  `json:"datasource_id"`
	DatabaseName string `json:"datasource_name"`
	State        string `json:"state"`
	CanQuery     bool   `json:"can_query"`
	CanExport    bool   `json:"can_export"`
}

// SessionExecutionHistoryView conforms to the OpenAPI QueryExecutionHistoryItem schema.
type SessionExecutionHistoryView struct {
	ID         int64  `json:"id"`
	DatabaseID int64  `json:"datasource_id"`
	SQL        string `json:"sql"`
	State      string `json:"state"`
	ElapsedMS  *int   `json:"elapsed_ms"`
	CreatedAt  string `json:"created_at"`
}

// SessionView conforms to the OpenAPI QuerySession schema.
type SessionView struct {
	ID           int64                         `json:"id"`
	UserID       int64                         `json:"user_id"`
	State        string                        `json:"state"`
	GrantID      *string                       `json:"grant_id"`
	Capabilities []SessionCapabilityView       `json:"capabilities"`
	Executions   []SessionExecutionHistoryView `json:"executions,omitempty"`
	CreatedAt    string                        `json:"created_at"`
}

// resolveCapabilityState maps the datasource's current state onto a frozen capability row
// (disabled -> datasource_unavailable; identity drift -> terminal identity_changed).
func (s *Services) resolveCapabilityState(ctx context.Context, c flowCapability) (string, error) {
	enabled, identityFP, err := s.metadataDB().DatabaseCapabilityInput(ctx, c.DatabaseID)
	if err != nil {
		return "", err
	}
	if identityFP == nil || *identityFP == "" || *identityFP != c.IdentityFP {
		return string(query.CapIdentity), nil
	}
	if !enabled {
		return string(query.CapUnavailable), nil
	}
	return string(query.CapActive), nil
}

type sessionCapabilitySource interface {
	SessionCapabilities(ctx context.Context, sessionID int64) ([]query.QuerySessionCapabilityModel, error)
}

func (s *Services) sessionViewLocked(ctx context.Context, source sessionCapabilitySource, row *query.QuerySessionModel) *SessionView {
	caps, _ := source.SessionCapabilities(ctx, row.ID)
	view := &SessionView{
		ID: row.ID, UserID: row.UserIDSnapshot, State: row.State,
		GrantID:      row.GrantID,
		CreatedAt:    row.CreatedAt.UTC().Format(time.RFC3339Nano),
		Capabilities: []SessionCapabilityView{},
	}
	for _, c := range caps {
		view.Capabilities = append(view.Capabilities, SessionCapabilityView{
			DatabaseID: c.DatabaseID, DatabaseName: c.DatabaseNameSnapshot,
			State: c.State, CanQuery: c.CanQuery, CanExport: c.CanExport,
		})
	}
	return view
}

// ensureSessionUsable verifies that a Session is usable (including lazy terminal advancement for Grant expiration/revocation,
// user deletion, and approval-toggle changes invalidating approval-free Sessions).
func (s *Services) ensureSessionUsable(ctx context.Context, sessionID int64) (*query.QuerySessionModel, error) {
	row, err := s.DB.FindSession(ctx, sessionID)
	if err != nil {
		if errors.Is(err, query.ErrNotFound) {
			return nil, bizerr.NotFound()
		}
		return nil, err
	}
	if query.TerminalSession(query.SessionState(row.State)) {
		switch query.SessionState(row.State) {
		case query.SessionRevoked:
			return nil, bizerr.QueryGrantRevoked()
		case query.SessionExpired:
			return nil, bizerr.QueryGrantExpired()
		}
		return nil, bizerr.QuerySessionClosed()
	}
	// User has been deleted (delete_user does not write to query tables; resolved lazily here).
	userExists, err := s.userExists(ctx, row.UserIDSnapshot)
	if err != nil {
		return nil, err
	}
	if !userExists {
		return nil, bizerr.QuerySessionClosed()
	}
	if row.DatabaseID != nil && *row.DatabaseID != 0 {
		allowed, err := s.databaseQueryAllowed(ctx, row.UserIDSnapshot, *row.DatabaseID)
		if err != nil {
			return nil, err
		}
		if !allowed {
			return nil, bizerr.QuerySessionClosed()
		}
		return row, nil
	}
	// Flow-scoped sessions predate the database-first console and are no longer
	// created; fail closed instead of re-verifying retired permission-group grants.
	return nil, bizerr.QuerySessionClosed()
}

// userExists checks the active identity store; nil falls back to the MySQL users table.
func (s *Services) userExists(ctx context.Context, userID int64) (bool, error) {
	if s.UserDirectory != nil {
		return s.UserDirectory.UserExists(ctx, userID)
	}
	return s.metadataDB().UserExists(ctx, userID)
}
