// guards.go operation-level authorization guards and CSRF validation.
//
// Default deny: every route binds an operationId, and requests failing policy evaluation
// are rejected before reaching the business layer (401 unauthenticated / 403 management forbidden);
// business actor relationship failures are returned by the business layer as HTTP 200 + err_code without leaking resource existence.
package identity

import (
	"context"
	"github.com/acorndb/portcullis/backend/biz/common/httpmiddleware"
	"net/http"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/acorndb/portcullis/backend/biz/common/response"
	identitysvc "github.com/acorndb/portcullis/backend/biz/service/identity"
	"github.com/acorndb/portcullis/backend/internal/authorization"
	session "github.com/acorndb/portcullis/backend/internal/session"
	"github.com/acorndb/portcullis/backend/pkg/httpctx"
)

// CSRFHeader is the CSRF token header required on state-changing requests.
const CSRFHeader = "X-CSRF-Token"

// RequireOperation returns a guard middleware bound to the given operation.
// Also enforces double-submit CSRF validation on state-changing methods (ADR-0004).
func RequireOperation(op string, sessions *identitysvc.SessionStore) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		id := session.FromContext(httpctx.From(c))
		if !authorization.Decide(op, id) {
			class := authorization.Classify(id)
			if class == authorization.ActorAnonymous {
				response.WriteProblem(c, http.StatusUnauthorized, "authentication required")
			} else {
				response.WriteProblem(c, http.StatusForbidden, "permission denied")
			}
			c.Abort()
			return
		}
		if authorization.IsMutating(string(c.Method())) && sessions != nil &&
			!authorization.IsAnonymousOperation(op) {
			if !verifyMutationCSRF(c, sessions) {
				return
			}
		}
		c.Next(ctx)
	}
}

// RequireBusinessOperation enforces default-deny business operation registration, session authentication,
// and double-submit CSRF validation before delegating actor-relationship checks to the application layer.
func RequireBusinessOperation(op string, sessions *identitysvc.SessionStore) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		id := session.FromContext(httpctx.From(c))
		if id == nil {
			response.WriteProblem(c, http.StatusUnauthorized, "authentication required")
			c.Abort()
			return
		}
		if !authorization.IsBusinessRelationshipOperation(op) {
			response.WriteProblem(c, http.StatusForbidden, "permission denied")
			c.Abort()
			return
		}
		if authorization.IsMutating(string(c.Method())) {
			if !verifyMutationCSRF(c, sessions) {
				return
			}
		}
		c.Next(ctx)
	}
}

func verifyMutationCSRF(c *app.RequestContext, sessions *identitysvc.SessionStore) bool {
	if sessions == nil {
		response.WriteProblem(c, http.StatusForbidden, "csrf validation unavailable")
		c.Abort()
		return false
	}
	raw := string(c.Cookie(httpmiddleware.SessionCookieName))
	if raw == "" {
		response.WriteProblem(c, http.StatusUnauthorized, "authentication required")
		c.Abort()
		return false
	}
	token := string(c.GetHeader(CSRFHeader))
	if token == "" {
		response.WriteProblem(c, http.StatusForbidden, "csrf token missing")
		c.Abort()
		return false
	}
	want, err := sessions.CSRFHashByToken(httpctx.From(c), raw)
	if err != nil || identitysvc.TokenHash(token) != want {
		response.WriteProblem(c, http.StatusForbidden, "csrf token invalid")
		c.Abort()
		return false
	}
	return true
}

// CSRFCookieName CSRF token issued as a readable cookie (double-submit pattern).
const CSRFCookieName = "portcullis_csrf"

// OIDCStateCookieName browser-binding cookie for OIDC state (SEC-0004): start issues a short-lived
// HttpOnly+SameSite=Lax cookie, and callback verifies and clears it, blocking session swapping where
// an attacker hands a callback URL to a victim. Path is scoped to the OIDC entry prefix.
const OIDCStateCookieName = "portcullis_oidc_state"

// AddCookie appends a Set-Cookie header preserving the exact attributes of http.Cookie
// (Hertz's SetCookie helper only supports MaxAge and would drop Expires).
func AddCookie(c *app.RequestContext, cookie *http.Cookie) {
	c.Response.Header.Add("Set-Cookie", cookie.String())
}

// IssueSessionCookies writes session and CSRF cookies.
func IssueSessionCookies(c *app.RequestContext, issued *identitysvc.IssuedSession, secure bool) {
	AddCookie(c, &http.Cookie{
		Name: httpmiddleware.SessionCookieName, Value: issued.Token, Path: "/",
		HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode,
		Expires: issued.ExpiresAt,
	})
	AddCookie(c, &http.Cookie{
		Name: CSRFCookieName, Value: issued.CSRFToken, Path: "/",
		HttpOnly: false, Secure: secure, SameSite: http.SameSiteLaxMode,
		Expires: issued.ExpiresAt,
	})
}

// ClearSessionCookies clears cookies upon logout.
func ClearSessionCookies(c *app.RequestContext, secure bool) {
	AddCookie(c, &http.Cookie{
		Name: httpmiddleware.SessionCookieName, Value: "", Path: "/",
		HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode,
		MaxAge: -1,
	})
	AddCookie(c, &http.Cookie{
		Name: CSRFCookieName, Value: "", Path: "/",
		HttpOnly: false, Secure: secure, SameSite: http.SameSiteLaxMode,
		MaxAge: -1,
	})
}

// RequestMeta extracts audit metadata from the request.
func RequestMeta(c *app.RequestContext) identitysvc.RequestMeta {
	return identitysvc.RequestMeta{
		RequestID: response.RequestID(c),
		SourceIP:  c.ClientIP(),
		UserAgent: string(c.UserAgent()),
	}
}

// ActorOf extracts the currently authenticated management actor.
func ActorOf(c *app.RequestContext) identitysvc.ActorRef {
	id := session.FromContext(httpctx.From(c))
	if id == nil {
		return identitysvc.ActorRef{UserID: 0, Username: "anonymous"}
	}
	return identitysvc.ActorRef{UserID: id.UserID, Username: id.Username}
}
