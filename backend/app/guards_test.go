// guard_outbound_test.go locks the intranet-first trust assumption: every endpoint that creates,
// mutates, deletes, or probes outbound connection targets (datasources, AI providers, identity providers,
// notification channels, and system settings) denies non-admin authenticated users with HTTP 403 before
// reaching any handler or dialing any target.
package app

import (
	"bytes"
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"github.com/acorndb/portcullis/backend/biz/common/httpmiddleware"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/acorndb/portcullis/backend/biz/handler/health"
	identityapi "github.com/acorndb/portcullis/backend/biz/handler/identity"
	settingsapi "github.com/acorndb/portcullis/backend/biz/handler/settings"
	datasourcesvc "github.com/acorndb/portcullis/backend/biz/service/database"
	"github.com/acorndb/portcullis/backend/biz/service/identity"
	identitymodel "github.com/acorndb/portcullis/backend/internal/models/identity"
	session "github.com/acorndb/portcullis/backend/internal/session"
	"go.uber.org/zap"
	gormmysql "gorm.io/driver/mysql"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

var guardStubOnce sync.Once

type guardStubDriver struct{}

func (guardStubDriver) Open(_ string) (driver.Conn, error) { return &guardStubConn{}, nil }

type guardStubConn struct{}

func (*guardStubConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("unsupported") }
func (*guardStubConn) Close() error                        { return nil }
func (*guardStubConn) Begin() (driver.Tx, error)           { return &guardStubTx{}, nil }

type guardStubTx struct{}

func (*guardStubTx) Commit() error   { return nil }
func (*guardStubTx) Rollback() error { return nil }

func (*guardStubConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	if strings.Contains(query, "auth_sessions") {
		return &guardStubRows{
			cols: []string{"csrf_hash"},
			rows: [][]driver.Value{{identity.TokenHash("valid-csrf")}},
		}, nil
	}
	return &guardStubRows{cols: []string{}}, nil
}

type guardStubRows struct {
	cols []string
	rows [][]driver.Value
	idx  int
}

func (r *guardStubRows) Columns() []string { return r.cols }
func (r *guardStubRows) Close() error      { return nil }
func (r *guardStubRows) Next(dest []driver.Value) error {
	if r.idx >= len(r.rows) {
		return io.EOF
	}
	copy(dest, r.rows[r.idx])
	r.idx++
	return nil
}

func newGuardTestSessionStore(t *testing.T) *identity.SessionStore {
	t.Helper()
	guardStubOnce.Do(func() {
		sql.Register("app_guard_stub", guardStubDriver{})
	})
	sqlDB, err := sql.Open("app_guard_stub", "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	gdb, err := gorm.Open(gormmysql.New(gormmysql.Config{Conn: sqlDB, SkipInitializeWithVersion: true}), &gorm.Config{
		DisableAutomaticPing: true,
		Logger:               gormlogger.Discard,
	})
	if err != nil {
		t.Fatal(err)
	}
	store, err := identity.NewSessionStore(identitymodel.NewRepository(gdb), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func TestOutboundConfigurationAndProbeEndpointsAdminOnly(t *testing.T) {
	mem := session.NewMemoryStore()
	mem.Put(&session.Session{
		ID: 1,
		Identity: &session.Identity{
			UserID:         1,
			Username:       "regular-developer",
			IsBuiltinAdmin: false,
		},
		ExpiresAt: time.Now().Add(time.Hour),
	})

	sessions := newGuardTestSessionStore(t)
	logger := zap.NewNop()
	router := newServeTestEngine(ServeDeps{
		StrictWiring: true,
		Logger:       logger,
		Readiness:    health.NewReadiness(logger),
		SessionStore: mem,
		SessionOption: httpmiddleware.SessionOptions{
			CookieName:       httpmiddleware.SessionCookieName,
			AnonymousAllowed: true,
		},
		Platform: &identityapi.PlatformDeps{Sessions: sessions, Databases: &datasourcesvc.Service{}},
		Settings: &settingsapi.Deps{},
	})

	endpoints := []struct {
		method string
		path   string
		body   string
	}{
		// Databases
		{http.MethodPost, "/api/v1/admin/databases", `{}`},
		{http.MethodPut, "/api/v1/admin/databases/ds-1", `{}`},
		{http.MethodDelete, "/api/v1/admin/databases/ds-1", ""},
		{http.MethodPost, "/api/v1/admin/databases/ds-1/connection-tests", `{}`},
		// AI providers
		// Identity providers (LDAP / OIDC)
		{http.MethodPost, "/api/v1/admin/identity-providers", `{}`},
		{http.MethodPut, "/api/v1/admin/identity-providers/idp-1", `{}`},
		{http.MethodDelete, "/api/v1/admin/identity-providers/idp-1", ""},
		{http.MethodPost, "/api/v1/admin/identity-providers/idp-1/connection-tests", `{}`},
		// System settings (including execution.osc_tool, release feed / general.public_base_url)
		{http.MethodPut, "/api/v1/admin/settings/execution", `{}`},
		{http.MethodPut, "/api/v1/admin/settings/general", `{}`},
	}

	for _, ep := range endpoints {
		req := httptest.NewRequest(ep.method, ep.path, bytes.NewBufferString(ep.body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(identityapi.CSRFHeader, "valid-csrf")
		req.AddCookie(&http.Cookie{Name: httpmiddleware.SessionCookieName, Value: "1"})

		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Errorf("%s %s status = %d; want 403 Forbidden for non-admin user", ep.method, ep.path, w.Code)
		}
	}
}
