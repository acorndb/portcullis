package health

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/acorndb/portcullis/backend/biz/common/httpmiddleware"
	"github.com/acorndb/portcullis/backend/pkg/hertzut"
	"go.uber.org/zap"
)

func readinessRouter(checks ...Check) *hertzut.Engine {
	r := hertzut.New()
	r.Use(httpmiddleware.RequestID())
	readiness := NewReadiness(zap.NewNop(), checks...)
	r.GET("/api/v4/health/live", readiness.HandleLive)
	r.GET("/api/v4/health/ready", readiness.HandleReady)
	return r
}

func TestLivenessAlwaysOKWithoutDependencies(t *testing.T) {
	// Liveness reflects process survival only: must return 200 even when all dependency checks fail,
	// otherwise K8s would restart the process on dependency faults in violation of the readiness_failure contract.
	r := readinessRouter(Check{
		Name:  "metadata_mysql",
		Check: func(ctx context.Context) error { return errors.New("down") },
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v4/health/live", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("liveness = %d, want 200", w.Code)
	}
	var body map[string]string
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if body["status"] != "live" {
		t.Fatalf("body = %v", body)
	}
}

func TestReadinessOKWhenAllChecksPass(t *testing.T) {
	r := readinessRouter(
		Check{Name: "metadata_mysql", Check: func(ctx context.Context) error { return nil }},
		Check{Name: "key_provider", Check: func(ctx context.Context) error { return nil }},
	)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v4/health/ready", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("readiness = %d, want 200", w.Code)
	}
	var body map[string]string
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if body["status"] != "ready" {
		t.Fatalf("body = %v", body)
	}
}

// Acceptance Gate 4 (unit test part): Readiness must fail when PG or Key is missing.
func TestReadinessFailsWhenPostgreSQLMissing(t *testing.T) {
	r := readinessRouter(
		Check{Name: "metadata_mysql", Check: func(ctx context.Context) error { return errors.New("unreachable") }},
		Check{Name: "key_provider", Check: func(ctx context.Context) error { return nil }},
	)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v4/health/ready", nil))
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("missing PG must fail readiness, got %d", w.Code)
	}
}

func TestReadinessFailsWhenKeyProviderMissing(t *testing.T) {
	r := readinessRouter(
		Check{Name: "metadata_mysql", Check: func(ctx context.Context) error { return nil }},
		Check{Name: "key_provider", Check: func(ctx context.Context) error { return errors.New("unhealthy") }},
	)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v4/health/ready", nil))
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("missing key provider must fail readiness, got %d", w.Code)
	}
}

func TestReadinessDetailDisclosesNamesOnly(t *testing.T) {
	r := NewReadiness(zap.NewNop(),
		Check{Name: "metadata_mysql", Check: func(ctx context.Context) error {
			return errors.New("dial tcp 10.0.0.5:5432: secret-internal-detail")
		}},
		Check{Name: "key_provider", Check: func(ctx context.Context) error { return nil }},
	)
	engine := hertzut.New()
	engine.Use(httpmiddleware.RequestID())
	engine.GET("/ready", r.HandleReady)

	w := httptest.NewRecorder()
	engine.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/ready", nil))

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", w.Code)
	}
	if !strings.Contains(w.Body.String(), "metadata_mysql") {
		t.Fatalf("detail must list failing check names: %s", w.Body.String())
	}
	if strings.Contains(w.Body.String(), "secret-internal-detail") {
		t.Fatal("internal error details must not leak into readiness response")
	}
}
