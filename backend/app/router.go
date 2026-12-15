// router.go assembles the Hertz engine and mounts every serve-mode domain route.
package app

import (
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/config"

	adminrouter "github.com/acorndb/portcullis/backend/app/router/admin"
	announcementsrouter "github.com/acorndb/portcullis/backend/app/router/announcements"
	assistantrouter "github.com/acorndb/portcullis/backend/app/router/assistant"
	auditrouter "github.com/acorndb/portcullis/backend/app/router/audit"
	authrouter "github.com/acorndb/portcullis/backend/app/router/auth"
	databasesrouter "github.com/acorndb/portcullis/backend/app/router/databases"
	diagnosticsrouter "github.com/acorndb/portcullis/backend/app/router/diagnostics"
	homerouter "github.com/acorndb/portcullis/backend/app/router/home"
	tasksrouter "github.com/acorndb/portcullis/backend/app/router/tasks"
	usersrouter "github.com/acorndb/portcullis/backend/app/router/users"
	workordersrouter "github.com/acorndb/portcullis/backend/app/router/workorders"
	"github.com/acorndb/portcullis/backend/biz/common/httpmiddleware"
	adminhandler "github.com/acorndb/portcullis/backend/biz/handler/admin"
	announcementshandler "github.com/acorndb/portcullis/backend/biz/handler/announcements"
	assistanthandler "github.com/acorndb/portcullis/backend/biz/handler/assistant"
	audithandler "github.com/acorndb/portcullis/backend/biz/handler/audit"
	authhandler "github.com/acorndb/portcullis/backend/biz/handler/auth"
	databaseshandler "github.com/acorndb/portcullis/backend/biz/handler/databases"
	diagnosticshandler "github.com/acorndb/portcullis/backend/biz/handler/diagnostics"
	eventsapi "github.com/acorndb/portcullis/backend/biz/handler/events"
	homehandler "github.com/acorndb/portcullis/backend/biz/handler/home"
	identityapi "github.com/acorndb/portcullis/backend/biz/handler/identity"
	taskshandler "github.com/acorndb/portcullis/backend/biz/handler/tasks"
	"github.com/acorndb/portcullis/backend/biz/handler/version"
	workordershandler "github.com/acorndb/portcullis/backend/biz/handler/workorders"
	auditsvc "github.com/acorndb/portcullis/backend/biz/service/audit"
	bizdatabase "github.com/acorndb/portcullis/backend/biz/service/database"
	dbvisibility "github.com/acorndb/portcullis/backend/biz/service/dbvisibility"
	homesvc "github.com/acorndb/portcullis/backend/biz/service/home"
	"github.com/acorndb/portcullis/backend/biz/service/identity"
	querybiz "github.com/acorndb/portcullis/backend/biz/service/query"
	auditmodel "github.com/acorndb/portcullis/backend/internal/models/audit"
	databasemodel "github.com/acorndb/portcullis/backend/internal/models/database"
	"github.com/acorndb/portcullis/backend/internal/realtime"
	"github.com/acorndb/portcullis/backend/pkg/clientip"
)

// NewServeRouter builds the production serve router.
// Middleware order is fixed: RequestID -> SecurityHeaders -> APINoStore ->
// BodyLimit -> Recovery -> AccessLog -> Session -> DevViewAs -> business routes.
// Route printing is disabled: debug output is not part of the structured logging contract.
// Callers may inject lifecycle options (listener, timeouts) via opts.
func NewServeRouter(deps ServeDeps, opts ...config.Option) *server.Hertz {
	limit := deps.MaxRequestBodyBytes
	if limit <= 0 {
		limit = httpmiddleware.DefaultMaxRequestBodyBytes
	}
	opts = append(opts,
		server.WithDisablePrintRoute(true),
		server.WithHandleMethodNotAllowed(true),
		// Hertz checks trailing-slash redirects before the method-not-allowed scan,
		// which turns a wrong-method request on a param prefix (e.g. GET
		// /admin/users/:id where only PATCH/DELETE exist) into 301/307 instead of
		// the contract's 405 Problem Details. Disabling the redirect keeps 405;
		// clients use exact OpenAPI paths, so no trailing-slash compatibility is lost.
		server.WithRedirectTrailingSlash(false),
		server.WithMaxRequestBodySize(int(limit)),
	)
	engine := server.New(opts...)
	// SEC-0005/NEW-AUTH-01: trusted proxies are explicitly declared by deployment config (ServeDeps.
	// TrustedProxies; empty/nil = trust no proxies). Forged XFF from untrusted sources no longer
	// affects login rate-limit keys or audit source_ip; when deployed behind a trusted proxy, audit
	// and rate limiting resolve the real client IP (per PRD 09 client address contract).
	trustedCIDRs, err := clientip.ParseStrict(deps.TrustedProxies)
	if err != nil {
		panic("invalid trusted proxies: " + err.Error())
	}
	engine.SetClientIPFunc(clientip.ClientIP(trustedCIDRs))
	// NEW-AUTH-01: OIDC redirect_uri scheme resolution shares the same trusted proxy
	// declaration as the client IP resolver (injected into PlatformDeps.TrustedProxies by router wiring).
	if deps.Platform != nil {
		deps.Platform.TrustedProxies = deps.TrustedProxies
	}

	installMiddleware(engine, deps)
	installRouteFallbacks(engine)

	engine.GET("/api/v4/health/live", deps.Readiness.HandleLive)
	engine.GET("/api/v4/health/ready", deps.Readiness.HandleReady)
	engine.GET("/api/v4/version", version.Handle)

	if deps.RealtimeHub == nil {
		deps.RealtimeHub = realtime.NewHub()
	}
	var streamSessions *identity.SessionStore
	if deps.Platform != nil {
		streamSessions = deps.Platform.Sessions
	}
	engine.Group("/api/v1").GET("/events/stream",
		identityapi.RequireOperation("streamDomainEvents", streamSessions),
		eventsapi.HandleStreamDomainEvents(deps.RealtimeHub),
	)

	// Test wiring may omit derived domains; derive them with the same graph used by
	// BuildServeDeps. Permissive mode logs and skips a failed domain instead of failing.
	if !deps.StrictWiring {
		_ = deriveDomains(&deps, false)
	}
	// Identity and datasource administration now live on /api/v1 only.
	// /api/v1 is the database-first surface generated from idl/thrift/*.thrift;
	// the query endpoints share the same database routes and session scope. The
	// v1 database reads use the MySQL metadata store.
	var v1Databases *bizdatabase.Reader
	if deps.MetadataMySQL != nil {
		v1Databases = bizdatabase.NewReader(databasemodel.NewRepository(deps.MetadataMySQL))
	}
	if v1Databases != nil {
		var query *querybiz.Service
		if deps.Query != nil {
			query = querybiz.New(deps.Query)
		}
		databasesrouter.Register(engine,
			databaseshandler.NewHandler(v1Databases, deps.Catalog, query), v1Guard(deps))
		// Database-scoped SQL diagnostics reuse the existing diagnostics service;
		// reads are gated by database membership, configuration stays admin-only.
		if deps.Diagnostics != nil {
			var createdBy dbvisibility.CreatedByLister
			if v1Databases != nil {
				createdBy = v1Databases
			}
			diagnosticsrouter.Register(engine,
				diagnosticshandler.NewHandler(
					deps.Diagnostics,
					createdBy,
					deps.Catalog,
				),
				v1Guard(deps))
		}
	}
	// Auth entry points and current-user self-service live on /api/v1; the
	// handlers delegate to the existing identity/workflow services.
	if deps.Platform != nil {
		authrouter.Register(engine, authhandler.NewHandler(deps.Platform), v1AuthGuard(deps))
		// Current-user self-service: GET /users/me and the password change.
		usersrouter.Register(engine, deps.Platform, v1Guard(deps))
		// Admin management (users, identity providers, datasources, settings,
		// notifications) is one merged route group generated from admin.thrift.
		if deps.Platform.Databases != nil && deps.Settings != nil {
			adminrouter.Register(engine,
				adminhandler.NewHandler(deps.Platform, deps.Platform.Databases, deps.Settings),
				v1Guard(deps))
			// Async task reads poll the same repository as the v4 task route.
			tasksrouter.Register(engine,
				taskshandler.NewHandler(deps.Platform.Databases), v1BusinessGuard(deps))
		}
	}
	// Announcements read the MySQL metadata store; without a configured pool the
	// surface is not mounted rather than mounted against a missing store.
	if deps.Announcement != nil {
		announcementsrouter.Register(engine, announcementshandler.NewHandler(deps.Announcement), v1Guard(deps))
	}
	// The unified work-order surface reads the MySQL metadata store; it is not
	// mounted when the store or its directory dependencies are absent.
	if deps.WorkOrder != nil {
		workordersrouter.Register(engine, workordershandler.NewHandler(deps.WorkOrder), v1Guard(deps))
	}
	// Home composes the work-order and catalog reads; it needs all three
	// sources to render its counters and lists.
	if deps.WorkOrder != nil && deps.Catalog != nil && v1Databases != nil {
		homerouter.Register(engine,
			homehandler.NewHandler(homesvc.New(deps.WorkOrder, deps.Catalog, v1Databases)),
			v1Guard(deps))
	}

	// Audit read on the v1 surface (MySQL metadata store). The policy operation
	// (listAuditEvents) stays builtin-admin only.
	if deps.MetadataMySQL != nil {
		auditrouter.Register(engine, audithandler.NewHandler(
			auditsvc.New(auditmodel.NewRepository(deps.MetadataMySQL))), v1Guard(deps))
	}

	if deps.Assistant != nil {
		assistantrouter.Register(engine, assistanthandler.NewHandler(deps.Assistant), v1BusinessGuard(deps))
	}
	attachRealtimeHub(deps)
	if deps.StartBackgroundLoops {
		startBackgroundLoops(&deps)
	}
	return engine
}
