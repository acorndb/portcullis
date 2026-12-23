// sessionstore.go database-backed server-side Session Store (ADR-0004).
// Cookies carry only high-entropy opaque tokens; only token hashes are stored in the database, and raw tokens never enter the DB or logs.
package identity

import (
	"context"
	"errors"
	"time"

	identitymodel "github.com/acorndb/portcullis/backend/internal/models/identity"
	session "github.com/acorndb/portcullis/backend/internal/session"
)

// ErrSessionInvalid indicates a session is missing, revoked, or expired; callers never distinguish the cause.
var ErrSessionInvalid = errors.New("identity: session invalid")

// SessionStore is the production Session store implementation.
type SessionStore struct {
	repo *identitymodel.Repo
	ttl  time.Duration
}

// NewSessionStore constructs a Session Store over repo; ttl must be positive.
func NewSessionStore(repo *identitymodel.Repo, ttl time.Duration) (*SessionStore, error) {
	if repo == nil || repo.IsNil() {
		return nil, errors.New("identity: nil db")
	}
	if ttl <= 0 {
		return nil, errors.New("identity: session ttl must be positive")
	}
	return &SessionStore{repo: repo, ttl: ttl}, nil
}

// Get implements session.Store: looks up an active session by raw token.
// Deleted users (cascade-revoked) or revoked/expired sessions uniformly return ErrNotFound.
func (s *SessionStore) Get(ctx context.Context, rawToken string) (*session.Session, error) {
	if rawToken == "" {
		return nil, session.ErrNotFound
	}
	row, err := s.repo.FindActiveSessionByTokenHash(ctx, TokenHash(rawToken))
	if err != nil {
		return nil, session.ErrNotFound
	}
	user, err := s.repo.FindSessionUser(ctx, row.UserID)
	if err != nil {
		return nil, session.ErrNotFound
	}
	role := user.Role
	if user.IsBuiltinAdmin {
		role = "admin"
	} else if role == "" {
		role = "user"
	}
	return &session.Session{
		ID:        row.ID,
		Identity:  &session.Identity{UserID: user.ID, Username: user.Username, IsBuiltinAdmin: user.IsBuiltinAdmin, Role: role},
		ExpiresAt: row.ExpiresAt,
	}, nil
}

// CSRFHashByToken returns the CSRF token hash for the session matching rawToken, used by CSRF middleware.
func (s *SessionStore) CSRFHashByToken(ctx context.Context, rawToken string) (string, error) {
	row, err := s.repo.FindActiveSessionByTokenHash(ctx, TokenHash(rawToken))
	if err != nil {
		return "", session.ErrNotFound
	}
	return row.CSRFHash, nil
}

// IssueSession issues a new session for a user, returning the session ID, raw session token, and raw CSRF token (raw tokens are returned only once here).
func (s *SessionStore) IssueSession(ctx context.Context, userID int64) (id int64, token, csrf string, expiresAt time.Time, err error) {
	token, err = RandomToken()
	if err != nil {
		return 0, "", "", time.Time{}, err
	}
	csrf, err = RandomToken()
	if err != nil {
		return 0, "", "", time.Time{}, err
	}
	now := time.Now().UTC()
	expiresAt = now.Add(s.ttl)
	row := AuthSessionModel{
		UserID:     userID,
		TokenHash:  TokenHash(token),
		CSRFHash:   TokenHash(csrf),
		CreatedAt:  now,
		LastSeenAt: now,
		ExpiresAt:  expiresAt,
	}
	if err := s.repo.CreateAuthSession(ctx, &row); err != nil {
		return 0, "", "", time.Time{}, err
	}
	return row.ID, token, csrf, expiresAt, nil
}

// RevokeByToken revokes the session matching rawToken (logout).
func (s *SessionStore) RevokeByToken(ctx context.Context, rawToken, reason string) error {
	now := time.Now().UTC()
	return s.repo.RevokeSessionsByTokenHash(ctx, TokenHash(rawToken), now, reason)
}

// RevokeByUser revokes all active sessions for a user (user deletion, admin password reset).
func (s *SessionStore) RevokeByUser(ctx context.Context, tx *identitymodel.Tx, userID int64, reason string) error {
	now := time.Now().UTC()
	return s.repo.RevokeSessionsByUser(ctx, tx, userID, reason, now)
}
