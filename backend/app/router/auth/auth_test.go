package auth_test

import (
	"context"
	"testing"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"

	authrouter "github.com/acorndb/portcullis/backend/app/router/auth"
	authhandler "github.com/acorndb/portcullis/backend/biz/handler/auth"
)

// TestRegisterMountsV1AuthRoutes guards the generated route table: every auth
// entry point must stay mounted under /api/v1 with one policy guard each.
func TestRegisterMountsV1AuthRoutes(t *testing.T) {
	engine := server.New(server.WithDisablePrintRoute(true))

	var guarded []string
	authrouter.Register(engine, authhandler.NewHandler(nil), func(op string) app.HandlerFunc {
		guarded = append(guarded, op)
		return func(ctx context.Context, c *app.RequestContext) {}
	})

	got := make(map[string]bool)
	for _, route := range engine.Routes() {
		got[route.Method+" "+route.Path] = true
	}
	for _, want := range []string{
		"POST /api/v1/auth/login",
		"POST /api/v1/auth/register",
		"GET /api/v1/auth/providers",
		"POST /api/v1/auth/ldap/login",
		"GET /api/v1/auth/oidc/:provider_key/start",
		"GET /api/v1/auth/oidc/:provider_key/callback",
		"POST /api/v1/auth/logout",
	} {
		if !got[want] {
			t.Fatalf("route %q not registered; got %v", want, got)
		}
	}

	guardedSet := make(map[string]bool, len(guarded))
	for _, op := range guarded {
		guardedSet[op] = true
	}
	for _, want := range []string{
		"Login", "Register", "ListAuthenticationProviders", "LoginWithLdap",
		"StartOidcLogin", "FinishOidcLogin", "Logout",
	} {
		if !guardedSet[want] {
			t.Fatalf("operation %q not guarded; got %v", want, guarded)
		}
	}
}
