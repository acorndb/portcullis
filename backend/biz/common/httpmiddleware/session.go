package httpmiddleware

import (
	"context"
	"net/http"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/acorndb/portcullis/backend/internal/session"
	"github.com/acorndb/portcullis/backend/pkg/httpctx"
)

// SessionCookieName is the session cookie name pinned by the OpenAPI security scheme.
const SessionCookieName = "portcullis_session"

// SessionOptions configures session middleware behavior.
type SessionOptions struct {
	CookieName string
	Secure     bool
	// AnonymousAllowed lets requests with missing or unmatched cookies proceed as anonymous when true;
	// protected business routes enforce mandatory authentication at the guard layer.
	AnonymousAllowed bool
}

// Session reads the Session from the cookie and injects the Identity into the request context.
// Missing cookies or Store misses are treated uniformly as anonymous without exposing differences to the client.
func Session(store session.Store, opts SessionOptions) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		raw := string(c.Cookie(opts.CookieName))
		if raw == "" {
			continueAs(ctx, c, opts, nil)
			return
		}
		sess, err := store.Get(ctx, raw)
		if err != nil || sess == nil || sess.Identity == nil {
			continueAs(ctx, c, opts, nil)
			return
		}
		continueAs(ctx, c, opts, sess.Identity)
	}
}

func continueAs(ctx context.Context, c *app.RequestContext, opts SessionOptions, id *session.Identity) {
	if id == nil && !opts.AnonymousAllowed {
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}
	if id != nil {
		ctx = session.WithIdentity(ctx, id)
		httpctx.Attach(c, ctx)
	}
	c.Next(ctx)
}

// IssueSessionCookie writes the session cookie: HttpOnly + Secure + SameSite=Lax + Path=/.
// MaxAge of 0 issues a browser-session cookie.
func IssueSessionCookie(c *app.RequestContext, name, value string, secure bool, maxAgeSeconds int) {
	c.Response.Header.Add("Set-Cookie", (&http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   maxAgeSeconds,
	}).String())
}
