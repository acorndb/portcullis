// services.go wires the Query domain application services and shared helpers.
// Commands follow repository-commands declarations: serializable isolation, bounded retries on 40001/40P01,
// optimistic locking CAS with RowsAffected checks, and atomic event + Outbox writes in a single transaction.
package query

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/acorndb/portcullis/backend/internal/authorization/auditlog"
	"github.com/acorndb/portcullis/backend/internal/crypto"
	settingsmodel "github.com/acorndb/portcullis/backend/internal/models/settings"
	"github.com/acorndb/portcullis/backend/pkg/dbtx"
)

// Actor represents the command initiator (session identity snapshot).
var systemAuditActor = auditlog.Actor{Kind: "system", Username: "system"}

type Actor struct {
	UserID         int64
	Username       string
	DisplayName    string
	IsBuiltinAdmin bool
}

// Services aggregates dependencies for the Query domain.
type Services struct {
	// DB is the MySQL metadata store that owns the database-scoped query state
	// (t_query_sessions, t_query_session_capabilities, t_query_executions,
	// t_query_cursors).
	DB      *gorm.DB
	Crypter *crypto.Crypter
	// Recorder writes audit/domain/outbox events. Callers pass a nil transaction
	// for MySQL state writes so the event write runs outside the state transaction.
	Recorder *auditlog.Recorder
	// PoolFactory allows tests to inject target pools or faults; nil uses default query credential resolution.
	PoolFactory QueryPoolFactory
	// DatabaseMembers authorizes database-scoped sessions (the v1 database-first
	// console) against the MySQL membership catalog. Nil denies every
	// database-scoped session, so wiring must set it before serving.
	DatabaseMembers DatabaseMemberChecker
	// UserDirectory resolves user existence in the active identity store; nil
	// falls back to the MySQL users table.
	UserDirectory UserDirectory
	// MetadataDB is the MySQL database identity store (t_databases and the
	// t_database_* credential/TLS tables). Nil falls back to DB for v4-only
	// test wiring.
	MetadataDB *gorm.DB
	// instance identifies this process instance (for cursor Owner affinity).
	instance string
	// cursorIdle is the cursor idle timeout (defaults to 10 minutes; injectable for tests).
	cursorIdle time.Duration
	// cursorEvictMinIdle is the minimum idle duration before an open cursor is eligible for LRU eviction
	// when the query pool budget is exhausted (defaults to 30 seconds; injectable for tests).
	cursorEvictMinIdle    time.Duration
	cursorEvictMinIdleSet bool
	// nowFunc is an injectable clock for tests.
	nowFunc func() time.Time
	// In-process live cursor registry (Pod-affine; lost cursors expire without replay).
	regMu    sync.Mutex
	registry map[string]*liveCursor
	// In-process short-TTL metadata cache + singleflight (lazy-initialized via metadataCache()).
	metaCacheMu  sync.Mutex
	metaCache    *metadataCache
	metaCacheTTL time.Duration
}

const defaultCursorEvictMinIdle = 30 * time.Second

// UserDirectory reports whether a user still exists in the active identity
// store (delete_user does not write to query tables; the check is lazy).
type UserDirectory interface {
	UserExists(ctx context.Context, userID int64) (bool, error)
	IsBuiltinAdmin(ctx context.Context, userID int64) (bool, error)
}

// metadataDB returns the MySQL identity store.
func (s *Services) metadataDB() *gorm.DB {
	if s.MetadataDB != nil {
		return s.MetadataDB
	}
	return s.DB
}

// NewServices constructs the Query domain application services.
func NewServices(db *gorm.DB, crypter *crypto.Crypter, recorder *auditlog.Recorder) (*Services, error) {
	if db == nil || crypter == nil || recorder == nil {
		return nil, errors.New("query: nil service dependency")
	}
	host, _ := os.Hostname()
	return &Services{
		DB: db, Crypter: crypter, Recorder: recorder,
		instance:              fmt.Sprintf("%s/%d", host, os.Getpid()),
		cursorIdle:            10 * time.Minute,
		cursorEvictMinIdle:    defaultCursorEvictMinIdle,
		cursorEvictMinIdleSet: true,
		metaCacheTTL:          defaultMetadataCacheTTL,
		nowFunc:               func() time.Time { return time.Now().UTC() },
	}, nil
}

// SetCursorIdleForTest injects the cursor idle timeout for testing; called only in test builds.
func (s *Services) SetCursorIdleForTest(d time.Duration) { s.cursorIdle = d }

// SetCursorEvictMinIdleForTest injects the minimum idle duration before LRU cursor eviction for testing.
func (s *Services) SetCursorEvictMinIdleForTest(d time.Duration) {
	s.cursorEvictMinIdle = d
	s.cursorEvictMinIdleSet = true
}

func (s *Services) effectiveCursorEvictMinIdle() time.Duration {
	if !s.cursorEvictMinIdleSet && s.cursorEvictMinIdle == 0 {
		return defaultCursorEvictMinIdle
	}
	return s.cursorEvictMinIdle
}

// SetMetadataCacheTTLForTest overrides the metadata cache TTL for testing; 0 disables caching.
func (s *Services) SetMetadataCacheTTLForTest(d time.Duration) {
	s.metaCacheMu.Lock()
	s.metaCacheTTL = d
	if s.metaCache != nil {
		s.metaCache.clear()
	}
	s.metaCacheMu.Unlock()
}

// SetClockForTest injects the clock function for testing; called only in test builds.
func (s *Services) SetClockForTest(fn func() time.Time) { s.nowFunc = fn }

func newID() string { return uuid.NewString() }

func (s *Services) now() time.Time {
	if s.nowFunc == nil {
		return time.Now().UTC()
	}
	return s.nowFunc().UTC()
}

func (s *Services) serializable(ctx context.Context, fn func(tx *gorm.DB) error) error {
	return dbtx.Serializable(ctx, s.DB, fn)
}

// ---- Domain events (frozen surface in repository-event-routing) ----

const (
	EventSessionOpened = "query_session.opened"
	EventExecCompleted = "query.execution_completed"
	EventExecFailed    = "query.execution_failed"
)

// emitQueryEvent writes a query domain event (with subject = aggregate/{uuid}).
func (s *Services) emitQueryEvent(ctx context.Context, tx *gorm.DB, internalType, subject string,
	actor Actor, data any) error {
	return s.Recorder.EmitPayload(ctx, tx, internalType, subject, auditlog.UserActor(actor.UserID, actor.Username), data)
}

// ---- Cryptographic helpers (HMAC contract surface) ----

// AffinityHMAC computes the cursor affinity cookie HMAC signature (using the cursor_affinity purpose;
// frozen value in cryptographic-key-contract hmac.purposes).
func (s *Services) AffinityHMAC(data []byte) ([]byte, error) {
	return s.Crypter.HMAC("cursor_affinity", data)
}

// hmacSQL computes the plaintext SQL HMAC (using the sql_fingerprint purpose, matching execution and review).
func (s *Services) hmacSQL(plain []byte) (string, error) {
	mac, err := s.Crypter.HMAC("sql_fingerprint", plain)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(mac), nil
}

// ---- Query settings (frozen surface in settings-namespaces query namespace) ----

type querySettings struct {
	ApprovalEnabled                bool
	DefaultTimeoutMS               int
	MaximumApprovedDurationMinutes int
	MaxResultRows                  int
}

// loadQuerySettings loads query namespace settings (returning defaults when missing or failing safe to defaults on corruption).
func (s *Services) loadQuerySettings(ctx context.Context, db *gorm.DB) querySettings {
	q := querySettings{
		ApprovalEnabled:                true,
		DefaultTimeoutMS:               30000,
		MaximumApprovedDurationMinutes: 43200,
		MaxResultRows:                  1000,
	}
	if s.MetadataDB != nil {
		db = s.MetadataDB
	}
	raw, err := settingsmodel.ReadNamespace(ctx, db, "query")
	if err != nil || len(raw) == 0 {
		return q
	}
	var parsed struct {
		ApprovalEnabled                *bool `json:"approval_enabled"`
		DefaultTimeoutMS               *int  `json:"default_timeout_ms"`
		MaximumApprovedDurationMinutes *int  `json:"maximum_approved_access_duration_minutes"`
		MaxResultRows                  *int  `json:"max_result_rows"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return q
	}
	if parsed.ApprovalEnabled != nil {
		q.ApprovalEnabled = *parsed.ApprovalEnabled
	}
	if parsed.DefaultTimeoutMS != nil && *parsed.DefaultTimeoutMS >= 1 && *parsed.DefaultTimeoutMS <= 300000 {
		q.DefaultTimeoutMS = *parsed.DefaultTimeoutMS
	}
	if parsed.MaximumApprovedDurationMinutes != nil && *parsed.MaximumApprovedDurationMinutes >= 1 {
		q.MaximumApprovedDurationMinutes = *parsed.MaximumApprovedDurationMinutes
	}
	if parsed.MaxResultRows != nil && *parsed.MaxResultRows >= 1 && *parsed.MaxResultRows <= 100000 {
		q.MaxResultRows = *parsed.MaxResultRows
	}
	return q
}

// auditInput constructs a standard audit event input.
func auditInput(a Actor, eventType, resourceType string, resourceID int64, action, outcome string) auditlog.AuditInput {
	rid := resourceID
	uname := a.Username
	return auditlog.AuditInput{
		EventType:     eventType,
		ActorKind:     "user",
		ActorID:       &a.UserID,
		ActorUsername: &uname,
		ResourceType:  resourceType,
		ResourceID:    &rid,
		Action:        action,
		Outcome:       outcome,
	}
}
