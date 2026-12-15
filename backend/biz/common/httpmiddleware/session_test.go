package httpmiddleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/acorndb/portcullis/backend/internal/session"
	"github.com/acorndb/portcullis/backend/pkg/hertzut"
	"github.com/acorndb/portcullis/backend/pkg/httpctx"
)

func newSessionRouter(store session.Store, opts SessionOptions) *hertzut.Engine {
	r := hertzut.New()
	r.Use(Session(store, opts))
	r.GET("/whoami", func(ctx context.Context, c *app.RequestContext) {
		id := session.FromContext(httpctx.From(c))
		if id == nil {
			c.JSON(http.StatusOK, map[string]any{"anonymous": true})
			return
		}
		c.JSON(http.StatusOK, map[string]any{"anonymous": false, "username": id.Username})
	})
	return r
}

func TestValidSessionInjectsIdentity(t *testing.T) {
	store := session.NewMemoryStore()
	store.Put(&session.Session{
		ID:        1,
		Identity:  &session.Identity{UserID: 1, Username: "admin"},
		ExpiresAt: time.Now().Add(time.Hour),
	})
	r := newSessionRouter(store, SessionOptions{CookieName: SessionCookieName, AnonymousAllowed: true})

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/whoami", nil)
	req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "1"})
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), `"username":"admin"`) {
		t.Fatalf("identity missing in response: %s", w.Body.String())
	}
}

func TestMissingCookieContinuesAnonymously(t *testing.T) {
	r := newSessionRouter(session.NewMemoryStore(), SessionOptions{CookieName: SessionCookieName, AnonymousAllowed: true})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/whoami", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"anonymous":true`) {
		t.Fatalf("anonymous request must pass when allowed: %d %s", w.Code, w.Body.String())
	}
}

func TestUnknownSessionIdIsAnonymous(t *testing.T) {
	r := newSessionRouter(session.NewMemoryStore(), SessionOptions{CookieName: SessionCookieName, AnonymousAllowed: true})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/whoami", nil)
	req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "forged"})
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"anonymous":true`) {
		t.Fatalf("forged session id must degrade to anonymous: %d %s", w.Code, w.Body.String())
	}
}

func TestExpiredSessionIsAnonymous(t *testing.T) {
	store := session.NewMemoryStore()
	store.Put(&session.Session{
		ID:        1,
		Identity:  &session.Identity{UserID: 1, Username: "admin"},
		ExpiresAt: time.Now().Add(-time.Minute),
	})
	r := newSessionRouter(store, SessionOptions{CookieName: SessionCookieName, AnonymousAllowed: true})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/whoami", nil)
	req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "sess-old"})
	r.ServeHTTP(w, req)
	if !strings.Contains(w.Body.String(), `"anonymous":true`) {
		t.Fatalf("expired session must be anonymous: %s", w.Body.String())
	}
}

func TestProtectedModeRejectsAnonymous(t *testing.T) {
	r := newSessionRouter(session.NewMemoryStore(), SessionOptions{CookieName: SessionCookieName, AnonymousAllowed: false})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/whoami", nil))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous under protected route must be 401, got %d", w.Code)
	}
}

func TestIssueSessionCookieAttributes(t *testing.T) {
	r := hertzut.New()
	r.GET("/login", func(ctx context.Context, c *app.RequestContext) {
		IssueSessionCookie(c, SessionCookieName, "tok", true, 0)
		c.SetStatusCode(http.StatusOK)
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/login", nil))

	cookies := w.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("expected one cookie, got %d", len(cookies))
	}
	cookie := cookies[0]
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("cookie attributes must be HttpOnly+Secure+Lax: %+v", cookie)
	}
	if cookie.Path != "/" {
		t.Fatalf("cookie path = %s", cookie.Path)
	}
}
