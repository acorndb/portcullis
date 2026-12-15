package announcements_test

import (
	"context"
	"testing"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"

	announcementsrouter "github.com/acorndb/portcullis/backend/app/router/announcements"
	announcementshandler "github.com/acorndb/portcullis/backend/biz/handler/announcements"
)

// TestRegisterMountsV1AnnouncementRoutes guards the code-generated route table:
// the URLs the prototype calls must stay mounted under /api/v1 with one policy
// guard per operation.
func TestRegisterMountsV1AnnouncementRoutes(t *testing.T) {
	engine := server.New(server.WithDisablePrintRoute(true))

	var guarded []string
	announcementsrouter.Register(engine, announcementshandler.NewHandler(nil), func(op string) app.HandlerFunc {
		guarded = append(guarded, op)
		return func(ctx context.Context, c *app.RequestContext) {}
	})

	got := make(map[string]bool)
	for _, route := range engine.Routes() {
		got[route.Method+" "+route.Path] = true
	}
	for _, want := range []string{
		"GET /api/v1/announcements",
		"POST /api/v1/announcements",
		"GET /api/v1/announcements/current",
		"PUT /api/v1/announcements/publication",
	} {
		if !got[want] {
			t.Fatalf("route %q not registered; got %v", want, got)
		}
	}

	guardedSet := make(map[string]bool, len(guarded))
	for _, op := range guarded {
		guardedSet[op] = true
	}
	for _, want := range []string{"ListAnnouncements", "CreateAnnouncement", "GetCurrentAnnouncement", "PublishAnnouncement"} {
		if !guardedSet[want] {
			t.Fatalf("operation %q not guarded; got %v", want, guarded)
		}
	}
}
