package version

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/acorndb/portcullis/backend/biz/common/httpmiddleware"
	session "github.com/acorndb/portcullis/backend/internal/session"
	"github.com/acorndb/portcullis/backend/pkg/hertzut"
)

func TestVersionEndpoint(t *testing.T) {
	// SEC-0044: anonymous /version does not disclose version/commit/go_version fingerprints,
	// returning only service name and API version; authenticated sessions see the full summary.
	r := hertzut.New()
	r.Use(httpmiddleware.RequestID())
	store := session.NewMemoryStore()
	store.Put(&session.Session{ID: 1, Identity: &session.Identity{UserID: 1}})
	r.Use(httpmiddleware.Session(store, httpmiddleware.SessionOptions{
		CookieName: "portcullis_session", AnonymousAllowed: true,
	}))
	r.GET("/api/v4/version", Handle)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v4/version", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	var body struct {
		ErrCode int               `json:"err_code"`
		Data    map[string]string `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.ErrCode != 0 {
		t.Fatalf("err_code = %d", body.ErrCode)
	}
	if body.Data["service"] != "portcullis" {
		t.Errorf("service = %s", body.Data["service"])
	}
	if body.Data["api_version"] != "v4" {
		t.Errorf("api_version = %s", body.Data["api_version"])
	}
	for _, leak := range []string{"version", "commit", "go_version"} {
		if v, ok := body.Data[leak]; ok && v != "" {
			t.Errorf("anonymous /version must not disclose %s, got %q", leak, v)
		}
	}

	authed := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v4/version", nil)
	req.AddCookie(&http.Cookie{Name: "portcullis_session", Value: "1"})
	r.ServeHTTP(authed, req)
	if authed.Code != http.StatusOK {
		t.Fatalf("authenticated status = %d", authed.Code)
	}
	var full struct {
		Data map[string]string `json:"data"`
	}
	if err := json.Unmarshal(authed.Body.Bytes(), &full); err != nil {
		t.Fatal(err)
	}
	if full.Data["version"] == "" || full.Data["commit"] == "" || full.Data["go_version"] == "" {
		t.Errorf("authenticated /version must include build summary, got %v", full.Data)
	}
}
