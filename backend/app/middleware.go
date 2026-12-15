// middleware.go installs the fixed middleware chain and route fallbacks on the serve engine.
package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/adaptor"

	"github.com/acorndb/portcullis/backend/biz/common/httpmiddleware"
	"github.com/acorndb/portcullis/backend/internal/assets"
)

// installMiddleware installs the fixed global middleware chain.
// Order is fixed: RequestID -> SecurityHeaders -> APINoStore -> BodyLimit ->
// Recovery -> AccessLog -> Session -> DevViewAs -> business routes.
func installMiddleware(engine *server.Hertz, deps ServeDeps) {
	engine.Use(httpmiddleware.RequestID())
	// Security headers precede Recovery: panic fallback responses also carry security headers (SEC-0012/0033).
	engine.Use(httpmiddleware.SecurityHeaders())
	engine.Use(httpmiddleware.APINoStore())
	engine.Use(httpmiddleware.BodyLimit(deps.MaxRequestBodyBytes))
	engine.Use(httpmiddleware.Recovery(deps.Logger))
	engine.Use(httpmiddleware.AccessLog(deps.Logger))
	if deps.SessionStore != nil {
		engine.Use(httpmiddleware.Session(deps.SessionStore, deps.SessionOption))
	}
	engine.Use(httpmiddleware.DevViewAs(deps.DevViewAsEnabled))
}

// installRouteFallbacks registers the SPA fallback and the 404/405 Problem Details handlers.
// When `-tags assets` release builds embed locked frontend static assets, unmatched routes serve
// the SPA while API prefixes (including bare "/api") retain Problem 404 contract semantics.
// Disabled in default builds. Embedded asset self-consistency (index.html present + dist digest
// injected) fails fast at wiring time.
func installRouteFallbacks(engine *server.Hertz) {
	if spa := assets.ReleaseProvider(); spa.Enabled() {
		if err := spa.Validate(); err != nil {
			panic(fmt.Sprintf("invalid embedded frontend assets: %v", err))
		}
		spaHandler := adaptor.HertzHandler(assets.Handler(spa, nil))
		engine.NoRoute(func(ctx context.Context, c *app.RequestContext) {
			if p := string(c.Path()); p == "/api" || strings.HasPrefix(p, "/api/") {
				httpmiddleware.NotFound(ctx, c)
				return
			}
			spaHandler(ctx, c)
		})
	} else {
		engine.NoRoute(httpmiddleware.NotFound)
	}
	engine.NoMethod(httpmiddleware.MethodNotAllowed)
}
