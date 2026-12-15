// Package session defines the authenticated session model, persistence contract,
// and context helpers shared by the application and authorization layers.
// HTTP cookie handling lives in biz/common/httpmiddleware.
package session

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"time"
)

// ErrNotFound indicates the Session does not exist or has expired. Callers must not distinguish 'logged out' from 'forged'.
var ErrNotFound = errors.New("session not found")

// Identity represents the authenticated identity attached to a request.
// IsBuiltinAdmin comes from users.is_builtin_admin and Role comes from users.role ('user' | 'admin');
// HasAdminAccess() grants access only to the management surface and implies no business approval, execution, or query privileges (authorization-policy).
type Identity struct {
	UserID         int64
	Username       string
	IsBuiltinAdmin bool
	Role           string
}

// HasAdminAccess reports whether the identity is eligible for management-surface operations (built-in admin or role='admin').
func (id *Identity) HasAdminAccess() bool {
	if id == nil {
		return false
	}
	return id.IsBuiltinAdmin || id.Role == "admin"
}

// Session represents a single server-side Session record.
type Session struct {
	ID        int64
	Identity  *Identity
	ExpiresAt time.Time
}

// Store abstracts Session persistence. The production implementation (MySQL) lives in
// biz/service/identity and supports per-user revocation.
type Store interface {
	Get(ctx context.Context, id string) (*Session, error)
}

type identityKey struct{}

// WithIdentity returns a child context carrying id for downstream handlers and guards.
func WithIdentity(ctx context.Context, id *Identity) context.Context {
	return context.WithValue(ctx, identityKey{}, id)
}

// FromContext returns the current Identity from ctx, or nil for anonymous requests.
func FromContext(ctx context.Context) *Identity {
	id, _ := ctx.Value(identityKey{}).(*Identity)
	return id
}

// MemoryStore is an in-memory Store for development and testing; not used in production.
type MemoryStore struct {
	mu       sync.RWMutex
	sessions map[string]*Session
}

// NewMemoryStore returns an empty in-memory Store.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{sessions: map[string]*Session{}}
}

// Get implements Store.
func (m *MemoryStore) Get(ctx context.Context, id string) (*Session, error) {
	m.mu.RLock()
	sess, ok := m.sessions[id]
	m.mu.RUnlock()
	if !ok {
		return nil, ErrNotFound
	}
	if !sess.ExpiresAt.IsZero() && sess.ExpiresAt.Before(time.Now()) {
		return nil, ErrNotFound
	}
	return sess, nil
}

// Put writes a session for tests and mock mode only.
func (m *MemoryStore) Put(sess *Session) {
	m.mu.Lock()
	m.sessions[strconv.FormatInt(sess.ID, 10)] = sess
	m.mu.Unlock()
}
