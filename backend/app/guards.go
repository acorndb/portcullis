// guards.go constructs the guard flavors used by domain route registration.
// v1Guard enforces the default-deny operation policy for management surfaces;
// businessGuard enforces the actor-relationship policy for business operations.
// They must not be merged.
package app

import (
	"context"
	"net/http"
	"unicode"

	"github.com/acorndb/portcullis/backend/biz/common/httpmiddleware"
	"github.com/acorndb/portcullis/backend/biz/common/response"
	identityapi "github.com/acorndb/portcullis/backend/biz/handler/identity"
	"github.com/acorndb/portcullis/backend/biz/service/identity"
	"github.com/cloudwego/hertz/pkg/app"
)

func businessSessions(deps ServeDeps) *identity.SessionStore {
	if deps.Platform != nil {
		return deps.Platform.Sessions
	}
	return nil
}

// businessGuard returns a guard enforcing default-deny business operation registration,
// session authentication, and double-submit CSRF (RequireBusinessOperation).
func businessGuard(deps ServeDeps) func(op string) app.HandlerFunc {
	return func(op string) app.HandlerFunc {
		return identityapi.RequireBusinessOperation(op, businessSessions(deps))
	}
}

// v1Guard maps generated handler names (PascalCase, e.g. ListDatabases) to the camelCase
// operation ids declared in the authorization policy.
func v1Guard(deps ServeDeps) func(string) app.HandlerFunc {
	sessions := businessSessions(deps)
	return func(op string) app.HandlerFunc {
		return identityapi.RequireOperation(lowerFirstRune(op), sessions)
	}
}

// v1BusinessGuard lowercases generated handler names (PascalCase) before
// delegating to the business-relationship policy guard, matching the camelCase
// operation ids used by v4's RequireBusinessOperation.
func v1BusinessGuard(deps ServeDeps) func(string) app.HandlerFunc {
	business := businessGuard(deps)
	return func(op string) app.HandlerFunc {
		return business(lowerFirstRune(op))
	}
}

// v1AuthGuard adds the browser same-origin check to the site-initiated auth
// entry points, matching the v4 mount. The OIDC callback is deliberately
// excluded: it is a cross-site top-level navigation initiated by the IdP.
func v1AuthGuard(deps ServeDeps) func(string) app.HandlerFunc {
	require := v1Guard(deps)
	return func(op string) app.HandlerFunc {
		switch op {
		case "Login", "Register", "LoginWithLdap", "StartOidcLogin":
			next := require(op)
			return func(ctx context.Context, c *app.RequestContext) {
				if !httpmiddleware.SameOriginRequest(c) {
					response.WriteProblem(c, http.StatusForbidden, "cross-site request rejected")
					c.Abort()
					return
				}
				next(ctx, c)
			}
		default:
			return require(op)
		}
	}
}

// lowerFirstRune lowercases the first rune of s.
func lowerFirstRune(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	r[0] = unicode.ToLower(r[0])
	return string(r)
}
