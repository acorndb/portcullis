package databases_test

import (
	"context"
	"testing"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"

	databasesrouter "github.com/acorndb/portcullis/backend/app/router/databases"
	databaseshandler "github.com/acorndb/portcullis/backend/biz/handler/databases"
)

// TestRegisterMountsV1DatabaseRoutes guards the code-generated route table: the URLs the
// prototype calls must stay mounted under /api/v1 with one policy guard per operation.
func TestRegisterMountsV1DatabaseRoutes(t *testing.T) {
	engine := server.New(server.WithDisablePrintRoute(true))

	var guarded []string
	databasesrouter.Register(engine, databaseshandler.NewHandler(nil, nil, nil), func(op string) app.HandlerFunc {
		guarded = append(guarded, op)
		return func(ctx context.Context, c *app.RequestContext) {}
	})

	got := make(map[string]bool)
	for _, route := range engine.Routes() {
		got[route.Method+" "+route.Path] = true
	}
	for _, want := range []string{
		"GET /api/v1/databases",
		"GET /api/v1/databases/:database_id",
		"GET /api/v1/databases/:database_id/members",
		"POST /api/v1/databases/:database_id/members",
		"DELETE /api/v1/databases/:database_id/members/:user_id",
		"GET /api/v1/databases/:database_id/tables",
		"GET /api/v1/databases/:database_id/metadata/schemas",
		"GET /api/v1/databases/:database_id/metadata/tables",
		"GET /api/v1/databases/:database_id/metadata/tables/:table_name",
		"POST /api/v1/databases/:database_id/query",
		"GET /api/v1/databases/:database_id/query/history",
		"GET /api/v1/databases/:database_id/query/executions/:execution_id/pages",
		"POST /api/v1/databases/:database_id/query/executions/:execution_id/cancellation",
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
		"ListDatabases", "GetDatabase", "ListDatabaseMembers", "CreateDatabaseMember",
		"DeleteDatabaseMember", "ListDatabaseTables",
		"ListQuerySchemas", "ListQueryTables", "GetQueryTable", "ExecuteQuery",
		"FetchQueryPage", "CancelQueryExecution", "ListQueryExecutions",
	} {
		if !guardedSet[want] {
			t.Fatalf("operation %q not guarded; got %v", want, guarded)
		}
	}
	if len(guarded) != 13 {
		t.Fatalf("guarded operations = %v, want 13", guarded)
	}
}
