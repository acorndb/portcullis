package diagnostics_test

import (
	"context"
	"testing"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"

	diagnosticsrouter "github.com/acorndb/portcullis/backend/app/router/diagnostics"
	diagnosticshandler "github.com/acorndb/portcullis/backend/biz/handler/diagnostics"
)

// TestRegisterMountsDatabaseDiagnosticsRoutes guards the generated route table:
// every operation must stay under the database-scoped /api/v1 prefix and carry
// exactly one policy guard.
func TestRegisterMountsDatabaseDiagnosticsRoutes(t *testing.T) {
	engine := server.New(server.WithDisablePrintRoute(true))

	var guarded []string
	diagnosticsrouter.Register(engine, diagnosticshandler.NewHandler(nil, nil, nil), func(op string) app.HandlerFunc {
		guarded = append(guarded, op)
		return func(ctx context.Context, c *app.RequestContext) {}
	})

	got := make(map[string]bool)
	for _, route := range engine.Routes() {
		got[route.Method+" "+route.Path] = true
	}
	for _, want := range []string{
		"GET /api/v1/databases/:database_id/diagnostics/status",
		"GET /api/v1/databases/:database_id/diagnostics/overview",
		"GET /api/v1/databases/:database_id/diagnostics/statements/:statement_id",
		"POST /api/v1/databases/:database_id/diagnostics/statements/:statement_id/order-links",
		"GET /api/v1/databases/:database_id/diagnostics/config",
		"PUT /api/v1/databases/:database_id/diagnostics/config",
		"POST /api/v1/databases/:database_id/diagnostics/snapshots",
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
		"GetDatabaseDiagnosticStatus", "GetDatabaseDiagnosticsOverview",
		"GetDatabaseDiagnosticStatement", "ConfirmDatabaseDiagnosticOrderLink",
		"GetDatabaseDiagnosticConfig", "UpdateDatabaseDiagnosticConfig",
		"TriggerDatabaseDiagnosticSnapshot",
	} {
		if !guardedSet[want] {
			t.Fatalf("operation %q not guarded; got %v", want, guarded)
		}
	}
	if len(guarded) != 7 {
		t.Fatalf("guarded operations = %v, want 7", guarded)
	}
}
