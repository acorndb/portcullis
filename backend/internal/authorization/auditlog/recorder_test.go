package auditlog

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	gormmysql "gorm.io/driver/mysql"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/acorndb/portcullis/backend/internal/realtime"
)

func TestRecorderEmitAndNotifyRealtime(t *testing.T) {
	drv := newStubAuditDriver()
	drv.queryRows["from t_query_sessions"] = []string{"u-42"}

	sqlDB := sql.OpenDB(drv)
	defer sqlDB.Close()
	gdb, err := gorm.Open(gormmysql.New(gormmysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}), &gorm.Config{
		DisableAutomaticPing: true,
		Logger:               gormlogger.Discard,
	})
	if err != nil {
		t.Fatalf("gorm open: %v", err)
	}

	rec, err := NewRecorder(gdb)
	if err != nil {
		t.Fatalf("NewRecorder: %v", err)
	}
	hub := realtime.NewHub()
	rec.SetRealtimeHub(hub)
	if rec.RealtimeHub() != hub {
		t.Fatal("RealtimeHub getter mismatch")
	}

	ownerCh, unsubOwner := hub.Subscribe("u-42", "user", false)
	defer unsubOwner()
	actorCh, unsubActor := hub.Subscribe("u-7", "user", false)
	defer unsubActor()
	adminCh, unsubAdmin := hub.Subscribe("admin-1", "admin", true)
	defer unsubAdmin()
	outsiderCh, unsubOutsider := hub.Subscribe("u-9", "user", false)
	defer unsubOutsider()

	// 1. Persisted Emit writes the event rows but never publishes in-process: the
	// MySQL poller delivers committed t_domain_events to every replica.
	if err := rec.Emit(context.Background(), nil, "user.deleted", "user:10",
		Actor{Kind: "user", UserID: "u-7", Username: "alice"},
		map[string]any{"user_id": 10}); err != nil {
		t.Fatalf("Emit failed: %v", err)
	}
	if drv.insertCount() < 2 {
		t.Fatalf("Emit must persist domain/outbox rows, inserts=%d", drv.insertCount())
	}
	for name, ch := range map[string]<-chan realtime.Delivery{
		"actor": actorCh,
		"admin": adminCh,
	} {
		select {
		case d := <-ch:
			t.Fatalf("persisted Emit must not publish in-process (%s): %+v", name, d)
		case <-time.After(20 * time.Millisecond):
		}
	}

	// 2. NotifyRealtime targets the session owner and the actor without touching
	// domain_events/outbox_events.
	beforeInserts := drv.insertCount()
	if err := rec.NotifyRealtime(context.Background(), nil, "query_session.opened", "query-sessions/42", "active",
		Actor{Kind: "user", UserID: "u-7", Username: "alice"}); err != nil {
		t.Fatalf("NotifyRealtime failed: %v", err)
	}
	if drv.insertCount() != beforeInserts {
		t.Fatal("NotifyRealtime must not insert into domain_events or outbox_events")
	}
	for name, ch := range map[string]<-chan realtime.Delivery{
		"owner": ownerCh,
		"actor": actorCh,
	} {
		select {
		case d := <-ch:
			if d.Envelope.Type != "io.portcullis.v4.query_session.state_changed" ||
				d.Envelope.Subject != "query-sessions/42" ||
				d.Envelope.Aggregate != "42" ||
				d.Envelope.State != "active" {
				t.Fatalf("%s unexpected envelope: %+v", name, d.Envelope)
			}
		case <-time.After(time.Second):
			t.Fatalf("%s did not receive NotifyRealtime event", name)
		}
	}
	for name, ch := range map[string]<-chan realtime.Delivery{
		"outsider": outsiderCh,
		"admin":    adminCh,
	} {
		select {
		case d := <-ch:
			t.Fatalf("%s must not receive query_session event: %+v", name, d)
		case <-time.After(20 * time.Millisecond):
		}
	}
}

func TestResolveHelpers(t *testing.T) {
	if got := realtime.AggregateFromSubject("query-sessions/abc-123"); got != "abc-123" {
		t.Fatalf("AggregateFromSubject = %q", got)
	}
	if got := realtime.AggregateFromSubject("flow:flow-1"); got != "flow-1" {
		t.Fatalf("AggregateFromSubject colon = %q", got)
	}
	if got := extractEventState(map[string]any{"state": "active", "to": "ignored"}); got != "active" {
		t.Fatalf("extractEventState state = %q", got)
	}
	if got := extractEventState(map[string]any{"to": "completed"}); got != "completed" {
		t.Fatalf("extractEventState to = %q", got)
	}
	if got := extractEventState(nil); got != "" {
		t.Fatalf("extractEventState nil = %q", got)
	}
}

func TestActorConstructorsAndEmitPayloadFailClosed(t *testing.T) {
	u := UserActor("u-1", "alice")
	if u.Kind != "user" || u.UserID != "u-1" || u.Username != "alice" {
		t.Fatalf("UserActor mismatch: %+v", u)
	}
	sys := SystemActor("00000000-0000-0000-0000-000000000000", "system")
	if sys.Kind != "system" || sys.Username != "system" {
		t.Fatalf("SystemActor mismatch: %+v", sys)
	}
	w := WorkerActor("outbox")
	if w.Kind != "worker" || w.Username != "outbox" {
		t.Fatalf("WorkerActor mismatch: %+v", w)
	}

	drv := newStubAuditDriver()
	sqlDB := sql.OpenDB(drv)
	defer func() { _ = sqlDB.Close() }()
	gdb, err := gorm.Open(gormmysql.New(gormmysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}), &gorm.Config{})
	if err != nil {
		t.Fatalf("gorm.Open: %v", err)
	}
	rec, err := NewRecorder(gdb)
	if err != nil {
		t.Fatalf("NewRecorder: %v", err)
	}

	// Empty actor.Kind must fail closed before touching the database.
	if err := rec.Emit(context.Background(), nil, "execution.started", "change-orders/1", Actor{UserID: "3"}, map[string]any{"to": "running"}); err == nil {
		t.Fatal("expected Emit to reject empty actor.Kind")
	}
	if err := rec.EmitPayload(context.Background(), nil, "execution.started", "change-orders/1", Actor{Kind: "   ", UserID: "3"}, struct{ To string }{"running"}); err == nil {
		t.Fatal("expected EmitPayload to reject whitespace actor.Kind")
	}
	if drv.insertCount() != 0 {
		t.Fatalf("expected 0 DB inserts on rejected empty actor.Kind, got %d", drv.insertCount())
	}

	// EmitPayload serializes arbitrary structs and emits both domain_events and outbox_events.
	type samplePayload struct {
		OrderID string `json:"order_id"`
		To      string `json:"to"`
	}
	if err := rec.EmitPayload(context.Background(), nil, "execution.started", "change-orders/1", UserActor("u-1", "alice"), samplePayload{OrderID: "1", To: "running"}); err != nil {
		t.Fatalf("EmitPayload failed: %v", err)
	}
	if drv.insertCount() != 2 {
		t.Fatalf("expected 2 inserts (domain_events + outbox_events), got %d", drv.insertCount())
	}
}

type stubAuditDriver struct {
	mu        sync.Mutex
	queryRows map[string][]string
	inserts   int
}

func newStubAuditDriver() *stubAuditDriver {
	return &stubAuditDriver{queryRows: make(map[string][]string)}
}

func (d *stubAuditDriver) Connect(context.Context) (driver.Conn, error) {
	return &stubAuditConn{parent: d}, nil
}
func (d *stubAuditDriver) Driver() driver.Driver            { return d }
func (d *stubAuditDriver) Open(string) (driver.Conn, error) { return &stubAuditConn{parent: d}, nil }

func (d *stubAuditDriver) insertCount() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.inserts
}

type stubAuditConn struct {
	parent *stubAuditDriver
}

func (c *stubAuditConn) Prepare(string) (driver.Stmt, error) { return nil, io.EOF }
func (c *stubAuditConn) Close() error                        { return nil }
func (c *stubAuditConn) Begin() (driver.Tx, error)           { return stubTx{}, nil }

func (c *stubAuditConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	c.parent.mu.Lock()
	defer c.parent.mu.Unlock()
	low := strings.ToLower(query)
	if strings.HasPrefix(strings.TrimSpace(low), "insert into") {
		c.parent.inserts++
	}
	return stubResult{lastID: int64(c.parent.inserts)}, nil
}

// stubResult reports an insert id: the recorder reads LastInsertId for every
// created domain event, which driver.RowsAffected does not support.
type stubResult struct{ lastID int64 }

func (r stubResult) LastInsertId() (int64, error) { return r.lastID, nil }
func (r stubResult) RowsAffected() (int64, error) { return 1, nil }

func (c *stubAuditConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	low := strings.ToLower(query)
	if strings.HasPrefix(strings.TrimSpace(low), "insert into") {
		c.parent.mu.Lock()
		c.parent.inserts++
		c.parent.mu.Unlock()
	}
	// Strip identifier quoting so patterns match both the legacy double-quoted
	// and the current backticked SQL.
	low = strings.NewReplacer("`", "", "\"", "").Replace(low)
	if strings.Contains(low, "max(sequence)") {
		return &stubSingleValRows{cols: []string{"max"}, vals: [][]driver.Value{{nil}}}, nil
	}
	c.parent.mu.Lock()
	defer c.parent.mu.Unlock()
	for pattern, vals := range c.parent.queryRows {
		if strings.Contains(low, pattern) {
			rows := make([][]driver.Value, len(vals))
			for i, v := range vals {
				rows[i] = []driver.Value{v}
			}
			return &stubSingleValRows{cols: []string{"id"}, vals: rows}, nil
		}
	}
	return &stubSingleValRows{cols: []string{"id"}}, nil
}

type stubTx struct{}

func (stubTx) Commit() error   { return nil }
func (stubTx) Rollback() error { return nil }

type stubSingleValRows struct {
	cols []string
	vals [][]driver.Value
	idx  int
}

func (r *stubSingleValRows) Columns() []string { return r.cols }
func (r *stubSingleValRows) Close() error      { return nil }
func (r *stubSingleValRows) Next(dest []driver.Value) error {
	if r.idx >= len(r.vals) {
		return io.EOF
	}
	copy(dest, r.vals[r.idx])
	r.idx++
	return nil
}
