package home_test

import (
	"context"
	"testing"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"

	homerouter "github.com/acorndb/portcullis/backend/app/router/home"
	homehandler "github.com/acorndb/portcullis/backend/biz/handler/home"
)

// TestRegisterMountsV1HomeRoute guards the generated route table.
func TestRegisterMountsV1HomeRoute(t *testing.T) {
	engine := server.New(server.WithDisablePrintRoute(true))

	var guarded []string
	homerouter.Register(engine, homehandler.NewHandler(nil), func(op string) app.HandlerFunc {
		guarded = append(guarded, op)
		return func(ctx context.Context, c *app.RequestContext) {}
	})

	found := false
	for _, route := range engine.Routes() {
		if route.Method+" "+route.Path == "GET /api/v1/home" {
			found = true
		}
	}
	if !found {
		t.Fatalf("GET /api/v1/home not registered")
	}
	if len(guarded) != 1 || guarded[0] != "GetHome" {
		t.Fatalf("expected GetHome guard, got %v", guarded)
	}
}
