package httpmiddleware

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/acorndb/portcullis/backend/pkg/hertzut"
	"go.uber.org/zap"

	"github.com/acorndb/portcullis/backend/biz/common/response"
	"github.com/acorndb/portcullis/backend/internal/config"
	"github.com/acorndb/portcullis/backend/internal/logging"
)

func testLogger() (*zap.Logger, *bytes.Buffer) {
	var buf bytes.Buffer
	cfg := config.Defaults()
	return logging.NewWithSink(cfg.Logging, cfg.Observability, &buf), &buf
}

func TestRecoveryReturnsProblemWithoutInternals(t *testing.T) {
	logger, logs := testLogger()
	r := hertzut.New()
	r.Use(RequestID(), Recovery(logger))
	r.GET("/panic", func(ctx context.Context, c *app.RequestContext) { panic("sensitive detail") })

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/panic", nil))

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", w.Code)
	}
	if strings.Contains(w.Body.String(), "sensitive detail") {
		t.Fatal("panic value must not leak into the response")
	}
	if !strings.Contains(logs.String(), "unexpected_internal_error") {
		t.Fatal("panic must be logged as unexpected_internal_error")
	}
	if !strings.Contains(logs.String(), "stack") {
		t.Fatal("stack trace belongs in the log for unexpected internal errors")
	}
}

func TestAccessLogUsesRouteTemplate(t *testing.T) {
	logger, logs := testLogger()
	r := hertzut.New()
	r.Use(RequestID(), AccessLog(logger))
	r.GET("/api/v4/items/:id", func(ctx context.Context, c *app.RequestContext) { c.SetStatusCode(http.StatusOK) })

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v4/items/0198d9cc-e65d-7b9d-a8aa-3c81945f99ac", nil)
	r.ServeHTTP(w, req)

	line := logs.String()
	if !strings.Contains(line, "\"operation\":\"/api/v4/items/:id\"") {
		t.Fatalf("operation must use route template to bound cardinality: %s", line)
	}
	if !strings.Contains(line, "\"duration_ms\"") {
		t.Fatalf("duration_ms missing: %s", line)
	}
	var event map[string]any
	if err := json.Unmarshal([]byte(strings.SplitN(line, "\n", 2)[0]), &event); err != nil {
		t.Fatalf("access log must be single JSON event: %v", err)
	}
	if event["outcome"] != "success" {
		t.Errorf("outcome = %v", event["outcome"])
	}
}

func TestAccessLogUnmatchedRoute(t *testing.T) {
	logger, logs := testLogger()
	r := hertzut.New()
	r.Use(RequestID(), AccessLog(logger))
	r.NoRoute(NotFound)
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/nope", nil))
	if !strings.Contains(logs.String(), "\"operation\":\"unmatched\"") {
		t.Fatalf("unmatched operation label missing: %s", logs.String())
	}
}

func TestNotFoundProblem(t *testing.T) {
	r := hertzut.New()
	r.Use(RequestID())
	r.NoRoute(NotFound)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/unknown", nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d", w.Code)
	}
	if !strings.Contains(w.Header().Get("Content-Type"), "application/problem+json") {
		t.Fatalf("content type = %s", w.Header().Get("Content-Type"))
	}
}

func TestMethodNotAllowedProblem(t *testing.T) {
	r := hertzut.New()
	r.Use(RequestID())
	r.NoMethod(MethodNotAllowed)
	r.POST("/only-post", func(ctx context.Context, c *app.RequestContext) {})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/only-post", nil))
	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d", w.Code)
	}
}

func TestBusinessErrorNotRewrittenByTransport(t *testing.T) {
	// H001 regression: business errors remain HTTP 200 after passing through Recovery / access log transport middleware.
	logger, _ := testLogger()
	r := hertzut.New()
	r.Use(RequestID(), Recovery(logger), AccessLog(logger))
	r.POST("/orders", func(ctx context.Context, c *app.RequestContext) {
		response.WriteBusinessError(c, &response.BusinessError{Code: 1010, Name: "INVALID_STATE_TRANSITION", Message: "Invalid state transition"})
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/orders", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("transport must not rewrite business conclusion: %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), `"err_code":1010`) {
		t.Fatalf("body = %s", w.Body.String())
	}
}
