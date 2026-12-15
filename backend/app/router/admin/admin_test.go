package admin_test

import (
	"context"
	"testing"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"

	adminrouter "github.com/acorndb/portcullis/backend/app/router/admin"
	adminhandler "github.com/acorndb/portcullis/backend/biz/handler/admin"
	identityapi "github.com/acorndb/portcullis/backend/biz/handler/identity"
	settingsapi "github.com/acorndb/portcullis/backend/biz/handler/settings"
)

// TestRegisterMountsV1AdminRoutes guards the code-generated merged admin route
// table: users, identity providers and databases stay under /api/v1/admin
// with one policy guard per operation.
func TestRegisterMountsV1AdminRoutes(t *testing.T) {
	engine := server.New(server.WithDisablePrintRoute(true))

	var guarded []string
	adminrouter.Register(engine,
		adminhandler.NewHandler(&identityapi.PlatformDeps{}, nil, &settingsapi.Deps{}),
		func(op string) app.HandlerFunc {
			guarded = append(guarded, op)
			return func(ctx context.Context, c *app.RequestContext) {}
		})

	got := make(map[string]bool)
	for _, route := range engine.Routes() {
		got[route.Method+" "+route.Path] = true
	}
	for _, want := range []string{
		"GET /api/v1/admin/users",
		"POST /api/v1/admin/users",
		"PATCH /api/v1/admin/users/:user_id",
		"POST /api/v1/admin/users/:user_id/password",
		"DELETE /api/v1/admin/users/:user_id",
		"GET /api/v1/admin/users/:user_id/deletion-impact",
		"GET /api/v1/admin/identity-providers",
		"POST /api/v1/admin/identity-providers",
		"GET /api/v1/admin/identity-providers/:identity_provider_id",
		"PUT /api/v1/admin/identity-providers/:identity_provider_id",
		"DELETE /api/v1/admin/identity-providers/:identity_provider_id",
		"POST /api/v1/admin/identity-providers/:identity_provider_id/connection-tests",
		"GET /api/v1/admin/databases",
		"POST /api/v1/admin/databases",
		"GET /api/v1/admin/databases/:database_id",
		"PUT /api/v1/admin/databases/:database_id",
		"DELETE /api/v1/admin/databases/:database_id",
		"POST /api/v1/admin/databases/:database_id/connection-tests",
		"GET /api/v1/admin/databases/:database_id/capabilities",
		"GET /api/v1/admin/settings/:namespace",
		"PUT /api/v1/admin/settings/:namespace",
		"POST /api/v1/admin/settings/:namespace/impact-assessments",
		"GET /api/v1/admin/settings/:namespace/schema",
		"GET /api/v1/admin/settings/:namespace/revisions",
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
		"ListUsers", "CreateUser", "UpdateUser", "ResetUserPassword", "DeleteUser", "GetUserDeletionImpact",
		"ListIdentityProviders", "CreateIdentityProvider", "GetIdentityProvider", "ReplaceIdentityProvider",
		"DeleteIdentityProvider", "TestIdentityProviderConnection",
		"ListAdminDatabases", "CreateAdminDatabase", "GetAdminDatabase", "ReplaceAdminDatabase",
		"DeleteAdminDatabase", "TestAdminDatabaseConnection", "GetAdminDatabaseCapabilities",
		"GetSettingsNamespace", "ReplaceSettingsNamespace", "AssessSettingsImpact",
		"GetSettingsSchema", "ListSettingsRevisions",
	} {
		if !guardedSet[want] {
			t.Fatalf("operation %q not guarded; got %v", want, guarded)
		}
	}
	if len(guarded) != 24 {
		t.Fatalf("guarded operations = %v, want 24", guarded)
	}
}
