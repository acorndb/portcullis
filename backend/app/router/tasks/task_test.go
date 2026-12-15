package tasks_test

import (
	"context"
	"testing"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"

	tasksrouter "github.com/acorndb/portcullis/backend/app/router/tasks"
	taskshandler "github.com/acorndb/portcullis/backend/biz/handler/tasks"
)

// TestRegisterMountsV1TaskRoute guards the code-generated route table for the
// async task read.
func TestRegisterMountsV1TaskRoute(t *testing.T) {
	engine := server.New(server.WithDisablePrintRoute(true))

	var guarded []string
	tasksrouter.Register(engine, taskshandler.NewHandler(nil), func(op string) app.HandlerFunc {
		guarded = append(guarded, op)
		return func(ctx context.Context, c *app.RequestContext) {}
	})

	found := false
	for _, route := range engine.Routes() {
		if route.Method+" "+route.Path == "GET /api/v1/tasks/:task_id" {
			found = true
		}
	}
	if !found {
		t.Fatalf("route %q not registered", "GET /api/v1/tasks/:task_id")
	}
	if len(guarded) != 1 || guarded[0] != "GetTask" {
		t.Fatalf("guarded operations = %v, want [GetTask]", guarded)
	}
}
