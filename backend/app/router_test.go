package app

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/acorndb/portcullis/backend/biz/common/httpmiddleware"
	"github.com/acorndb/portcullis/backend/biz/handler/health"
	"github.com/acorndb/portcullis/backend/internal/realtime"
	session "github.com/acorndb/portcullis/backend/internal/session"
	hertzserver "github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/netpoll"
	"go.uber.org/zap"
)

func TestServeRouterWiresPlatformEndpoints(t *testing.T) {
	deps := ServeDeps{
		Logger: zap.NewNop(),
		Readiness: health.NewReadiness(zap.NewNop(),
			health.Check{Name: "metadata_mysql", Check: func(ctx context.Context) error { return nil }},
		),
		SessionStore:  session.NewMemoryStore(),
		SessionOption: httpmiddleware.SessionOptions{CookieName: "portcullis_session", AnonymousAllowed: true},
	}
	r := newServeTestEngine(deps)

	for path, wantStatus := range map[string]int{
		"/api/v4/health/live":  200,
		"/api/v4/health/ready": 200,
		"/api/v4/version":      200,
		"/api/v4/no-such":      404,
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != wantStatus {
			t.Fatalf("%s = %d, want %d", path, w.Code, wantStatus)
		}
	}

	// Request ID header propagation
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v4/version", nil))
	if w.Header().Get(httpmiddleware.HeaderRequestID) == "" {
		t.Fatal("serve router must propagate X-Request-ID")
	}
}

type sseFrame struct {
	Comment string
	ID      string
	Event   string
	Data    string
}

type eventsTestServer struct {
	URL string
	hz  *hertzserver.Hertz
}

func newEventsTestServer(t *testing.T, hub *realtime.Hub) (*eventsTestServer, *session.MemoryStore) {
	t.Helper()
	store := session.NewMemoryStore()
	deps := ServeDeps{
		Logger:        zap.NewNop(),
		Readiness:     health.NewReadiness(zap.NewNop()),
		SessionStore:  store,
		SessionOption: httpmiddleware.SessionOptions{CookieName: httpmiddleware.SessionCookieName, AnonymousAllowed: true},
		RealtimeHub:   hub,
	}
	ln, err := netpoll.CreateListener("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listener: %v", err)
	}
	hz := NewServeRouter(deps,
		hertzserver.WithListener(ln),
		hertzserver.WithWriteTimeout(0),
		hertzserver.WithExitWaitTime(2*time.Second),
	)
	go func() { _ = hz.Run() }()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = hz.Shutdown(ctx)
	})
	return &eventsTestServer{URL: "http://" + ln.Addr().String(), hz: hz}, store
}

func putTestSession(store *session.MemoryStore, token, userID, username, role string, isBuiltinAdmin bool) {
	id, _ := strconv.ParseInt(token, 10, 64)
	uid, _ := strconv.ParseInt(userID, 10, 64)
	store.Put(&session.Session{
		ID: id,
		Identity: &session.Identity{
			UserID:         uid,
			Username:       username,
			Role:           role,
			IsBuiltinAdmin: isBuiltinAdmin,
		},
		ExpiresAt: time.Now().Add(time.Hour),
	})
}

func openSSEStream(t *testing.T, ctx context.Context, baseURL, token string) (*http.Response, <-chan sseFrame) {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/api/v1/events/stream", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Accept", "text/event-stream")
	req.AddCookie(&http.Cookie{Name: httpmiddleware.SessionCookieName, Value: token})

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("SSE connect failed: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		t.Fatalf("SSE status = %d, want 200", resp.StatusCode)
	}

	frames := make(chan sseFrame, 128)
	go func() {
		defer close(frames)
		scanner := bufio.NewScanner(resp.Body)
		var cur sseFrame
		for scanner.Scan() {
			line := scanner.Text()
			if line == "" {
				if cur != (sseFrame{}) {
					frames <- cur
					cur = sseFrame{}
				}
				continue
			}
			switch {
			case strings.HasPrefix(line, ":"):
				cur.Comment = strings.TrimSpace(strings.TrimPrefix(line, ":"))
			case strings.HasPrefix(line, "id:"):
				cur.ID = strings.TrimSpace(strings.TrimPrefix(line, "id:"))
			case strings.HasPrefix(line, "event:"):
				cur.Event = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
			case strings.HasPrefix(line, "data:"):
				cur.Data = strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			}
		}
	}()
	return resp, frames
}

func readFrame(t *testing.T, frames <-chan sseFrame, label string) sseFrame {
	t.Helper()
	select {
	case f, ok := <-frames:
		if !ok {
			t.Fatalf("%s: SSE stream closed unexpectedly", label)
		}
		return f
	case <-time.After(2 * time.Second):
		t.Fatalf("%s: timed out waiting for SSE frame", label)
		return sseFrame{}
	}
}

func readInitialSSEFrames(t *testing.T, frames <-chan sseFrame, label string) {
	t.Helper()
	f1 := readFrame(t, frames, label+" comment")
	if f1.Comment != "connected" {
		t.Fatalf("%s: expected ': connected' comment, got %+v", label, f1)
	}
	f2 := readFrame(t, frames, label+" ready")
	if f2.Event != "ready" {
		t.Fatalf("%s: expected event=ready, got %+v", label, f2)
	}
	var handshake map[string]string
	if err := json.Unmarshal([]byte(f2.Data), &handshake); err != nil {
		t.Fatalf("%s: invalid ready JSON: %v", label, err)
	}
	if handshake["status"] != "ready" || handshake["transport"] != "sse" {
		t.Fatalf("%s: unexpected ready payload: %v", label, handshake)
	}
}

func TestEventsStreamUnauthenticatedAndJSONHandshake(t *testing.T) {
	hub := realtime.NewHub()
	srv, store := newEventsTestServer(t, hub)

	// 1. Unauthenticated caller must receive 401 Problem Details.
	unauthReq, err := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/events/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	unauthReq.Header.Set("Accept", "text/event-stream")
	unauthResp, err := http.DefaultClient.Do(unauthReq)
	if err != nil {
		t.Fatal(err)
	}
	unauthResp.Body.Close()
	if unauthResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d, want 401", unauthResp.StatusCode)
	}
	if ct := unauthResp.Header.Get("Content-Type"); !strings.Contains(ct, "application/problem+json") {
		t.Fatalf("unauthenticated Content-Type = %q, want application/problem+json", ct)
	}

	// 2. Authenticated non-SSE caller receives EventStreamHandshake JSON envelope.
	putTestSession(store, "1", "1", "alice", "user", false)
	jsonReq, err := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/events/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	jsonReq.Header.Set("Accept", "application/json")
	jsonReq.AddCookie(&http.Cookie{Name: httpmiddleware.SessionCookieName, Value: "1"})
	jsonResp, err := http.DefaultClient.Do(jsonReq)
	if err != nil {
		t.Fatal(err)
	}
	defer jsonResp.Body.Close()
	if jsonResp.StatusCode != http.StatusOK {
		t.Fatalf("JSON handshake status = %d, want 200", jsonResp.StatusCode)
	}
	var env map[string]any
	if err := json.NewDecoder(jsonResp.Body).Decode(&env); err != nil {
		t.Fatalf("decode JSON handshake: %v", err)
	}
	if code, ok := env["err_code"].(float64); !ok || code != 0 {
		t.Fatalf("JSON handshake err_code = %v, want 0", env["err_code"])
	}
	data, _ := env["data"].(map[string]any)
	if data["status"] != "ready" || data["transport"] != "sse" {
		t.Fatalf("JSON handshake data = %v, want ready/sse", data)
	}
}

func TestEventsStreamSSEHeadersAudienceIsolationAndDedup(t *testing.T) {
	hub := realtime.NewHub()
	srv, store := newEventsTestServer(t, hub)

	putTestSession(store, "2", "2", "alice", "user", false)
	putTestSession(store, "3", "3", "bob", "user", false)
	putTestSession(store, "4", "4", "admin", "admin", true)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	aliceResp, aliceFrames := openSSEStream(t, ctx, srv.URL, "2")
	defer aliceResp.Body.Close()
	if ct := aliceResp.Header.Get("Content-Type"); !strings.Contains(ct, "text/event-stream") {
		t.Fatalf("Content-Type = %q, want text/event-stream", ct)
	}
	if cc := aliceResp.Header.Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", cc)
	}
	if xab := aliceResp.Header.Get("X-Accel-Buffering"); xab != "no" {
		t.Fatalf("X-Accel-Buffering = %q, want no", xab)
	}

	bobResp, bobFrames := openSSEStream(t, ctx, srv.URL, "3")
	defer bobResp.Body.Close()
	adminResp, adminFrames := openSSEStream(t, ctx, srv.URL, "4")
	defer adminResp.Body.Close()

	readInitialSSEFrames(t, aliceFrames, "alice")
	readInitialSSEFrames(t, bobFrames, "bob")
	readInitialSSEFrames(t, adminFrames, "admin")

	// Publish business event targeted strictly to alice (plus a duplicate ID).
	msg := realtime.BroadcastMessage{
		Envelope: realtime.EventEnvelope{
			ID:         "evt-sse-1",
			Type:       "query_grant.revoked",
			Subject:    "query-grants/grant-123",
			Aggregate:  "grant-123",
			State:      "revoked",
			OccurredAt: time.Now().UTC(),
		},
		TargetUserIDs: []string{"2"},
		NotifyAdmins:  false,
	}
	hub.Publish(msg)
	hub.Publish(msg) // Duplicate must be suppressed by Hub.

	f := readFrame(t, aliceFrames, "alice business event")
	if f.ID != "evt-sse-1" || f.Event != "query_grant.revoked" {
		t.Fatalf("unexpected alice SSE frame: %+v", f)
	}
	if strings.Contains(f.Data, "target_user_ids") || strings.Contains(f.Data, "notify_admins") {
		t.Fatalf("internal routing metadata leaked on SSE wire: %s", f.Data)
	}
	var decoded map[string]any
	if err := json.Unmarshal([]byte(f.Data), &decoded); err != nil {
		t.Fatalf("invalid SSE JSON data: %v", err)
	}
	if decoded["aggregate_id"] != "grant-123" || decoded["state"] != "revoked" {
		t.Fatalf("unexpected envelope payload: %v", decoded)
	}

	// Verify dedup: alice must not receive a second copy.
	select {
	case extra := <-aliceFrames:
		t.Fatalf("alice received unexpected duplicate frame: %+v", extra)
	case <-time.After(60 * time.Millisecond):
	}
	// Verify audience isolation: bob and admin must receive zero frames.
	select {
	case extra := <-bobFrames:
		t.Fatalf("bob received unauthorized frame: %+v", extra)
	case <-time.After(60 * time.Millisecond):
	}
	select {
	case extra := <-adminFrames:
		t.Fatalf("admin received unauthorized business frame: %+v", extra)
	case <-time.After(60 * time.Millisecond):
	}

	// Admin-scoped event must reach admin, not alice or bob.
	hub.Publish(realtime.BroadcastMessage{
		Envelope: realtime.EventEnvelope{
			ID:         "evt-sse-admin",
			Type:       "flow.updated",
			Subject:    "flow:flow-9",
			Aggregate:  "flow-9",
			OccurredAt: time.Now().UTC(),
		},
		NotifyAdmins: true,
	})
	af := readFrame(t, adminFrames, "admin governance event")
	if af.ID != "evt-sse-admin" || af.Event != "flow.updated" {
		t.Fatalf("unexpected admin frame: %+v", af)
	}
	select {
	case extra := <-aliceFrames:
		t.Fatalf("alice received admin-only frame: %+v", extra)
	case <-time.After(60 * time.Millisecond):
	}
}

// TestEventsStreamSlowConsumerResync verifies the bounded-subscriber overflow contract that
// drives the wire-level "event: resync" frame. Hertz has no injectable blocking ResponseWriter,
// so this exercises the hub delivery queue directly: once the 64-slot channel is full, Publish
// evicts an entry and enqueues a Resync marker that the SSE handler renders verbatim.
func TestEventsStreamSlowConsumerResync(t *testing.T) {
	hub := realtime.NewHub()
	ch, unsubscribe := hub.Subscribe("user-slow", "user", false)
	defer unsubscribe()

	publish := func(id string) {
		hub.Publish(realtime.BroadcastMessage{
			Envelope: realtime.EventEnvelope{
				ID:         id,
				Type:       "change_order.approval_decided",
				Subject:    "change-orders/order-1",
				Aggregate:  "order-1",
				State:      "stage_approval_active",
				OccurredAt: time.Now().UTC(),
			},
			TargetUserIDs: []string{"user-slow"},
		})
	}

	publish("burst-sse-head")
	select {
	case d := <-ch:
		if d.Resync {
			t.Fatalf("first delivery must be the event, got resync")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for first delivery")
	}

	// Fill past the bounded channel while nothing is draining it.
	for i := 0; i < realtime.SubscriberBufferSize+10; i++ {
		publish(fmt.Sprintf("burst-sse-%d", i))
	}

	deadline := time.After(2 * time.Second)
	for {
		select {
		case d := <-ch:
			if d.Resync {
				return
			}
		case <-deadline:
			t.Fatal("expected resync delivery after subscriber buffer overflow")
		}
	}
}
