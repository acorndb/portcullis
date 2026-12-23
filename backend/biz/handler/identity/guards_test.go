package identity

import (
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

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/acorndb/portcullis/backend/pkg/hertzut"
	gormmysql "gorm.io/driver/mysql"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	identitysvc "github.com/acorndb/portcullis/backend/biz/service/identity"
	identitymodel "github.com/acorndb/portcullis/backend/internal/models/identity"
	session "github.com/acorndb/portcullis/backend/internal/session"
)

var (
	guardStubOnce sync.Once
)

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
			rows: [][]driver.Value{{identitysvc.TokenHash("valid-csrf")}},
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

func newGuardTestSessionStore(t *testing.T) *identitysvc.SessionStore {
	t.Helper()
	guardStubOnce.Do(func() {
		sql.Register("identity_guard_stub", guardStubDriver{})
	})
	sqlDB, err := sql.Open("identity_guard_stub", "")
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
	store, err := identitysvc.NewSessionStore(identitymodel.NewRepository(gdb), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func TestRequireBusinessOperationDefaultDenyAndCSRF(t *testing.T) {
	sessions := newGuardTestSessionStore(t)

	mount := func(id *session.Identity, op string, store *identitysvc.SessionStore) *hertzut.Engine {
		r := hertzut.New()
		mem := session.NewMemoryStore()
		if id != nil {
			mem.Put(&session.Session{
				ID:        1,
				Identity:  id,
				ExpiresAt: time.Now().Add(time.Hour),
			})
		}
		r.Use(httpmiddleware.Session(mem, httpmiddleware.SessionOptions{
			CookieName:       httpmiddleware.SessionCookieName,
			AnonymousAllowed: true,
		}))
		r.GET("/test", RequireBusinessOperation(op, store), func(ctx context.Context, c *app.RequestContext) {
			c.SetStatusCode(http.StatusOK)
		})
		r.POST("/test", RequireBusinessOperation(op, store), func(ctx context.Context, c *app.RequestContext) {
			c.SetStatusCode(http.StatusOK)
		})
		return r
	}

	user := &session.Identity{UserID: 1, Username: "alice"}
	admin := &session.Identity{UserID: 2, Username: "admin", IsBuiltinAdmin: true}

	t.Run("unauthenticated returns 401", func(t *testing.T) {
		r := mount(nil, "listChangeDrafts", sessions)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/test", nil))
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", w.Code)
		}
	})

	t.Run("unregistered operation returns 403 even for authenticated user and admin", func(t *testing.T) {
		for _, actor := range []*session.Identity{user, admin} {
			r := mount(actor, "unregisteredBusinessOp", sessions)
			req := httptest.NewRequest(http.MethodGet, "/test", nil)
			req.AddCookie(&http.Cookie{Name: httpmiddleware.SessionCookieName, Value: "1"})
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != http.StatusForbidden {
				t.Fatalf("actor=%s status = %d, want 403", actor.Username, w.Code)
			}
		}
	})

	t.Run("registered GET allows authenticated user", func(t *testing.T) {
		r := mount(user, "listChangeDrafts", sessions)
		req := httptest.NewRequest(http.MethodGet, "/test", nil)
		req.AddCookie(&http.Cookie{Name: httpmiddleware.SessionCookieName, Value: "1"})
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
	})

	t.Run("mutating registered op enforces CSRF", func(t *testing.T) {
		r := mount(user, "createChangeDraft", sessions)

		// Missing CSRF header -> 403
		reqMissing := httptest.NewRequest(http.MethodPost, "/test", nil)
		reqMissing.AddCookie(&http.Cookie{Name: httpmiddleware.SessionCookieName, Value: "1"})
		wMissing := httptest.NewRecorder()
		r.ServeHTTP(wMissing, reqMissing)
		if wMissing.Code != http.StatusForbidden {
			t.Fatalf("missing csrf status = %d, want 403", wMissing.Code)
		}

		// Valid CSRF header -> 200
		reqValid := httptest.NewRequest(http.MethodPost, "/test", nil)
		reqValid.AddCookie(&http.Cookie{Name: httpmiddleware.SessionCookieName, Value: "1"})
		reqValid.Header.Set(CSRFHeader, "valid-csrf")
		wValid := httptest.NewRecorder()
		r.ServeHTTP(wValid, reqValid)
		if wValid.Code != http.StatusOK {
			t.Fatalf("valid csrf status = %d, want 200", wValid.Code)
		}

		// Nil SessionStore on mutating method -> fail closed 403
		rNilStore := mount(user, "createChangeDraft", nil)
		reqNil := httptest.NewRequest(http.MethodPost, "/test", nil)
		reqNil.AddCookie(&http.Cookie{Name: httpmiddleware.SessionCookieName, Value: "1"})
		wNilStore := httptest.NewRecorder()
		rNilStore.ServeHTTP(wNilStore, reqNil)
		if wNilStore.Code != http.StatusForbidden {
			t.Fatalf("nil session store status = %d, want 403", wNilStore.Code)
		}
	})
}
