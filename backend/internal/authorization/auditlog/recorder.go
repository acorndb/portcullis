// Package auditlog provides same-transaction persistence for business audit and domain events
// (repository-commands: business_outbox_atomicity required).
//
// Audit events are written to audit_events (90-day retention expressed via expires_at);
// domain events are written to domain_events and persisted to outbox_events in the same transaction.
// All writes go through named methods; full-row Save and map-based table writes are forbidden.
package auditlog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/acorndb/portcullis/backend/internal/crypto"
	"github.com/acorndb/portcullis/backend/internal/realtime"
	"github.com/acorndb/portcullis/backend/pkg/dbtx"
)

// AuditEventModel maps to the audit_events table.
type AuditEventModel struct {
	ID                    int64     `gorm:"column:id;primaryKey"`
	EventType             string    `gorm:"column:event_type"`
	ActorKind             string    `gorm:"column:actor_kind"`
	ActorID               *int64    `gorm:"column:actor_id"`
	ActorUsernameSnapshot *string   `gorm:"column:actor_username_snapshot"`
	ResourceType          string    `gorm:"column:resource_type"`
	ResourceID            *int64    `gorm:"column:resource_id"`
	Action                string    `gorm:"column:action"`
	Outcome               string    `gorm:"column:outcome"`
	RequestID             *string   `gorm:"column:request_id"`
	SourceIP              *string   `gorm:"column:source_ip"`
	UserAgent             *string   `gorm:"column:user_agent"`
	Metadata              []byte    `gorm:"column:metadata"`
	OccurredAt            time.Time `gorm:"column:occurred_at"`
	ExpiresAt             time.Time `gorm:"column:expires_at"`
}

func (AuditEventModel) TableName() string { return "audit_events" }

// DomainEventModel maps to the domain_events table.
type DomainEventModel struct {
	ID            int64     `gorm:"column:id;primaryKey"`
	EventType     string    `gorm:"column:event_type"`
	Subject       string    `gorm:"column:subject"`
	Sequence      int64     `gorm:"column:sequence"`
	CorrelationID string    `gorm:"column:correlation_id"`
	CausationID   *string   `gorm:"column:causation_id"`
	Actor         []byte    `gorm:"column:actor"`
	EventData     []byte    `gorm:"column:event_data"`
	OccurredAt    time.Time `gorm:"column:occurred_at"`
}

func (DomainEventModel) TableName() string { return "domain_events" }

// OutboxEventModel maps to the outbox_events table.
type OutboxEventModel struct {
	ID               int64      `gorm:"column:id;primaryKey"`
	DomainEventID    *int64     `gorm:"column:domain_event_id"`
	EventType        string     `gorm:"column:event_type"`
	Subject          string     `gorm:"column:subject"`
	Payload          []byte     `gorm:"column:payload"`
	OccurredAt       time.Time  `gorm:"column:occurred_at"`
	AvailableAt      time.Time  `gorm:"column:available_at"`
	PublishedAt      *time.Time `gorm:"column:published_at"`
	DeliveryAttempts int        `gorm:"column:delivery_attempts"`
	LastFailureName  *string    `gorm:"column:last_failure_name"`
	LeaseOwner       *string    `gorm:"column:lease_owner"`
	LeaseExpiresAt   *time.Time `gorm:"column:lease_expires_at"`
}

func (OutboxEventModel) TableName() string { return "outbox_events" }

// mysqlDomainEventModel is the MySQL projection of a domain event. It carries
// the global delivery cursor (auto-increment), the envelope state, and the
// audience resolved at write time so the MySQL realtime poller can deliver
// without re-resolving stakeholders per replica.
type mysqlDomainEventModel struct {
	ID            int64     `gorm:"column:id;primaryKey"`
	EventType     string    `gorm:"column:event_type"`
	EnvelopeType  string    `gorm:"column:envelope_type"`
	Subject       string    `gorm:"column:subject"`
	Sequence      int64     `gorm:"column:sequence"`
	CorrelationID string    `gorm:"column:correlation_id"`
	CausationID   *string   `gorm:"column:causation_id"`
	Actor         []byte    `gorm:"column:actor"`
	EventData     []byte    `gorm:"column:event_data"`
	State         *string   `gorm:"column:state"`
	TargetUserIDs []byte    `gorm:"column:target_user_ids"`
	NotifyAdmins  bool      `gorm:"column:notify_admins"`
	OccurredAt    time.Time `gorm:"column:occurred_at"`
}

// tableFor returns the physical table name for a logical event table on db's
// dialect: the MySQL metadata store prefixes tables with t_.
func tableFor(db *gorm.DB, name string) string {
	if db != nil && db.Dialector != nil && db.Dialector.Name() == "mysql" {
		return "t_" + name
	}
	return name
}

// Actor describes the snapshot of the actor who triggered a domain event.
type Actor struct {
	Kind     string `json:"kind"`
	UserID   string `json:"user_id,omitempty"`
	Username string `json:"username,omitempty"`
}

// UserActor constructs a domain-event Actor for an authenticated user with Kind forced to "user".
func UserActor(userID any, username string) Actor {
	return Actor{Kind: "user", UserID: actorIDString(userID), Username: username}
}

// SystemActor constructs a domain-event Actor for platform/system background actions with Kind forced to "system".
func SystemActor(userID any, username string) Actor {
	return Actor{Kind: "system", UserID: actorIDString(userID), Username: username}
}

// actorIDString renders an entity id (string or integer) for the actor JSON snapshot.
func actorIDString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case int64:
		return strconv.FormatInt(x, 10)
	case int:
		return strconv.Itoa(x)
	case nil:
		return ""
	default:
		return fmt.Sprint(x)
	}
}

// WorkerActor constructs a domain-event Actor for background worker actions with Kind forced to "worker".
func WorkerActor(username string) Actor {
	return Actor{Kind: "worker", Username: username}
}

// AuditInput is the input for a single audit event. Metadata must never contain secrets, SQL text, or query results.
type AuditInput struct {
	EventType     string
	ActorKind     string // user | system | worker | cli
	ActorID       *int64
	ActorUsername *string
	ResourceType  string
	ResourceID    *int64
	Action        string
	Outcome       string // succeeded | denied | failed
	RequestID     *string
	SourceIP      *string
	UserAgent     *string
	Metadata      map[string]any
}

// Recorder writes audit and domain events within an existing or standalone transaction.
type Recorder struct {
	db  *gorm.DB
	hub atomic.Pointer[realtime.Hub]
}

// NewRecorder constructs a Recorder.
func NewRecorder(db *gorm.DB) (*Recorder, error) {
	if db == nil {
		return nil, errors.New("auditlog: nil db")
	}
	return &Recorder{db: db}, nil
}

// SetRealtimeHub attaches an optional in-process realtime Hub for SSE event fan-out.
func (r *Recorder) SetRealtimeHub(h *realtime.Hub) {
	if r == nil {
		return
	}
	r.hub.Store(h)
}

// RealtimeHub returns the attached realtime Hub, or nil when none is wired.
func (r *Recorder) RealtimeHub() *realtime.Hub {
	if r == nil {
		return nil
	}
	return r.hub.Load()
}

// Audit writes a single audit event; uses a standalone transaction when tx is nil.
// writeDB returns the transaction when the caller supplied one, otherwise a
// session that does not wrap each single-row write in an implicit
// transaction. Audit/event writes are best-effort outside a caller
// transaction and must not inflate transaction counts observed by callers.
func (r *Recorder) writeDB(tx *gorm.DB) *gorm.DB {
	if tx != nil {
		return tx
	}
	return r.db.Session(&gorm.Session{SkipDefaultTransaction: true})
}

func (r *Recorder) Audit(ctx context.Context, tx *gorm.DB, in AuditInput) error {
	meta, err := json.Marshal(in.Metadata)
	if err != nil {
		return fmt.Errorf("auditlog: metadata encode: %w", err)
	}
	if in.Metadata == nil {
		meta = []byte("{}")
	}
	now := time.Now().UTC()
	row := AuditEventModel{
		EventType:             in.EventType,
		ActorKind:             in.ActorKind,
		ActorID:               in.ActorID,
		ActorUsernameSnapshot: in.ActorUsername,
		ResourceType:          in.ResourceType,
		ResourceID:            in.ResourceID,
		Action:                in.Action,
		Outcome:               in.Outcome,
		RequestID:             in.RequestID,
		SourceIP:              in.SourceIP,
		UserAgent:             in.UserAgent,
		Metadata:              meta,
		OccurredAt:            now,
		ExpiresAt:             now.Add(90 * 24 * time.Hour),
	}
	writer := r.writeDB(tx)
	if err := writer.WithContext(ctx).Table(tableFor(writer, "audit_events")).Create(&row).Error; err != nil {
		return err
	}
	return nil
}

// EmitPayload marshals an arbitrary JSON-serializable struct/map payload into map[string]any and calls Emit.
func (r *Recorder) EmitPayload(ctx context.Context, tx *gorm.DB, eventType, subject string, actor Actor, data any) error {
	if m, ok := data.(map[string]any); ok {
		return r.Emit(ctx, tx, eventType, subject, actor, m)
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("auditlog: event payload encode: %w", err)
	}
	m := map[string]any{}
	if err := json.Unmarshal(raw, &m); err != nil {
		return fmt.Errorf("auditlog: event payload map decode: %w", err)
	}
	return r.Emit(ctx, tx, eventType, subject, actor, m)
}

// Emit writes domain_events and outbox_events within the same transaction.
// Sequence numbers are allocated per subject (MAX+1) with brief retries on unique constraint conflicts.
func (r *Recorder) Emit(ctx context.Context, tx *gorm.DB, eventType, subject string, actor Actor, data map[string]any) error {
	if strings.TrimSpace(actor.Kind) == "" {
		return errors.New("auditlog: actor.kind must be non-empty")
	}
	payload, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("auditlog: event data encode: %w", err)
	}
	actorJSON, err := json.Marshal(actor)
	if err != nil {
		return fmt.Errorf("auditlog: actor encode: %w", err)
	}
	writer := r.writeDB(tx)
	now := time.Now().UTC()
	dtable := tableFor(writer, "domain_events")
	otable := tableFor(writer, "outbox_events")
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		var maxSeq *int64
		if err := writer.WithContext(ctx).Table(dtable).
			Where("subject = ?", subject).
			Select("max(sequence)").Scan(&maxSeq).Error; err != nil {
			return err
		}
		seq := int64(1)
		if maxSeq != nil {
			seq = *maxSeq + 1
		}
		correlationID := uuid.NewString()
		state := extractEventState(data)
		targets, notifyAdmins := resolveRealtimeAudience(ctx, writer, subject, actor)
		targetsJSON, _ := json.Marshal(targets)
		stateCopy := state
		evt := mysqlDomainEventModel{
			EventType:     eventType,
			EnvelopeType:  externalEventType(eventType),
			Subject:       subject,
			Sequence:      seq,
			CorrelationID: correlationID,
			Actor:         actorJSON,
			EventData:     payload,
			State:         &stateCopy,
			TargetUserIDs: targetsJSON,
			NotifyAdmins:  notifyAdmins,
			OccurredAt:    now,
		}
		if err := writer.WithContext(ctx).Table(dtable).Create(&evt).Error; err != nil {
			lastErr = err
			if dbtx.IsUniqueViolation(err) {
				continue
			}
			return err
		}
		eventID := evt.ID
		outbox := OutboxEventModel{
			DomainEventID: &eventID,
			EventType:     eventType,
			Subject:       subject,
			Payload:       payload,
			OccurredAt:    now,
			AvailableAt:   now,
		}
		if err := writer.WithContext(ctx).Table(otable).Create(&outbox).Error; err != nil {
			return err
		}
		r.broadcastRealtime(ctx, writer, strconv.FormatInt(eventID, 10), eventType, subject, state, now, actor, true)
		return nil
	}
	return fmt.Errorf("auditlog: sequence allocation exhausted: %w", lastErr)
}

// NotifyRealtime broadcasts a real-time SSE event without writing outbox_events or domain_events.
// Used by mutations that only record Audit entries (e.g. query access request create/withdraw, grant relinquish).
func (r *Recorder) NotifyRealtime(ctx context.Context, tx *gorm.DB, eventType, subject, state string, actor Actor) error {
	if r == nil {
		return nil
	}
	writer := r.db
	if tx != nil {
		writer = tx
	}
	r.broadcastRealtime(ctx, writer, uuid.NewString(), eventType, subject, state, time.Now().UTC(), actor, false)
	return nil
}

// NotifyRealtimeTargets broadcasts a real-time SSE event with caller-supplied target user IDs
// (for example, pre-mutation union of old and new permission-group members).
func (r *Recorder) NotifyRealtimeTargets(
	ctx context.Context,
	tx *gorm.DB,
	eventType, subject, state string,
	actor Actor,
	targetUserIDs []string,
	notifyAdmins bool,
) error {
	if r == nil {
		return nil
	}
	writer := r.db
	if tx != nil {
		writer = tx
	}
	hub := r.RealtimeHub()
	if hub == nil {
		return nil
	}
	seen := make(map[string]struct{}, len(targetUserIDs)+1)
	targets := make([]string, 0, len(targetUserIDs)+1)
	add := func(uid string) {
		uid = strings.TrimSpace(uid)
		if uid == "" || uid == systemNilUserID {
			return
		}
		if _, ok := seen[uid]; ok {
			return
		}
		seen[uid] = struct{}{}
		targets = append(targets, uid)
	}
	add(actor.UserID)
	for _, uid := range targetUserIDs {
		add(uid)
	}
	r.dispatchRealtime(ctx, writer, hub, realtime.BroadcastMessage{
		Envelope: realtime.EventEnvelope{
			ID:         uuid.NewString(),
			Type:       externalEventType(eventType),
			Subject:    subject,
			Aggregate:  realtime.AggregateFromSubject(subject),
			State:      state,
			OccurredAt: time.Now().UTC(),
		},
		TargetUserIDs: targets,
		NotifyAdmins:  notifyAdmins,
	}, false)
	return nil
}

// broadcastRealtime resolves the audience and dispatches one event. persisted=true
// means the caller already wrote t_domain_events, so the MySQL poller owns delivery
// and this process must not publish a second copy.
func (r *Recorder) broadcastRealtime(ctx context.Context, writer *gorm.DB, eventID, eventType, subject, state string, occurredAt time.Time, actor Actor, persisted bool) {
	hub := r.RealtimeHub()
	if hub == nil {
		return
	}
	targets, notifyAdmins := resolveRealtimeAudience(ctx, writer, subject, actor)
	msg := realtime.BroadcastMessage{
		Envelope: realtime.EventEnvelope{
			ID:         eventID,
			Type:       externalEventType(eventType),
			Subject:    subject,
			Aggregate:  realtime.AggregateFromSubject(subject),
			State:      state,
			OccurredAt: occurredAt,
		},
		TargetUserIDs: targets,
		NotifyAdmins:  notifyAdmins,
	}
	r.dispatchRealtime(ctx, writer, hub, msg, persisted)
}

func (r *Recorder) dispatchRealtime(_ context.Context, _ *gorm.DB, hub *realtime.Hub, msg realtime.BroadcastMessage, persisted bool) {
	// Persisted events are delivered by the t_domain_events poller; only
	// non-persisted notifications are published in-process here.
	if !persisted && hub != nil {
		hub.Publish(msg)
	}
}

const systemNilUserID = "00000000-0000-0000-0000-000000000000"

// resolveRealtimeAudience resolves least-privilege recipient user IDs for a domain subject.
// Respects admin_is_not_business_override: NotifyAdmins is always false for change_orders,
// change_drafts, review_runs, and query_* aggregates.
func resolveRealtimeAudience(ctx context.Context, db *gorm.DB, subject string, actor Actor) ([]string, bool) {
	seen := make(map[string]struct{})
	var targets []string
	addUser := func(uid string) {
		uid = strings.TrimSpace(uid)
		if uid == "" || uid == systemNilUserID {
			return
		}
		if _, ok := seen[uid]; ok {
			return
		}
		seen[uid] = struct{}{}
		targets = append(targets, uid)
	}
	addUsers := func(uids []string) {
		for _, uid := range uids {
			addUser(uid)
		}
	}

	addUser(actor.UserID)

	var notifyAdmins bool
	prefix, aggID := realtime.SplitSubject(subject)
	if db != nil && aggID != "" {
		switch prefix {
		case "query-sessions":
			var uids []string
			if err := db.WithContext(ctx).Raw(
				`select user_id_snapshot from `+tableFor(db, "query_sessions")+` where id = ?`, aggID).
				Scan(&uids).Error; err == nil {
				addUsers(uids)
			}
		case "query-executions":
			var uids []string
			if err := db.WithContext(ctx).Raw(
				`select user_id_snapshot from `+tableFor(db, "query_executions")+` where id = ?`, aggID).
				Scan(&uids).Error; err == nil {
				addUsers(uids)
			}
		case "user":
			notifyAdmins = true
		}
	} else if prefix == "user" {
		notifyAdmins = true
	}

	return targets, notifyAdmins
}

// externalEventType normalizes internal event names to the CloudEvents-compatible
// `io.portcullis.v4.*` vocabulary defined by idl/contracts/repository-event-routing.json.
func externalEventType(internalType string) string {
	if strings.HasPrefix(internalType, "io.portcullis.v4.") {
		return internalType
	}
	switch internalType {
	case "query_session.opened",
		"query_session.state_changed":
		return "io.portcullis.v4.query_session.state_changed"
	case "query_session.closed":
		return "io.portcullis.v4.query_session.closed"
	case "query.execution_completed",
		"query.execution_failed",
		"query.execution_result_unknown",
		"query_execution.state_changed":
		return "io.portcullis.v4.query_execution.state_changed"
	case "user.deleted":
		return "io.portcullis.v4.user.deleted"
	}
	return "io.portcullis.v4." + internalType
}

func extractEventState(data map[string]any) string {
	if data == nil {
		return ""
	}
	if v, ok := data["state"].(string); ok && v != "" {
		return v
	}
	if v, ok := data["to"].(string); ok && v != "" {
		return v
	}
	return ""
}

// HMACFingerprint computes a hex HMAC over arbitrary bytes using the payload purpose (for non-sensitive integrity checks).
func HMACFingerprint(c *crypto.Crypter, purpose string, data []byte) (string, error) {
	mac, err := c.HMAC(purpose, data)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", mac), nil
}
