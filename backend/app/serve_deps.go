// serve_deps.go is the explicit dependency set for the serve-mode router.
package app

import (
	"context"
	"github.com/acorndb/portcullis/backend/biz/common/httpmiddleware"

	"go.uber.org/zap"
	"gorm.io/gorm"

	"github.com/acorndb/portcullis/backend/biz/handler/health"
	identityapi "github.com/acorndb/portcullis/backend/biz/handler/identity"
	settingsapi "github.com/acorndb/portcullis/backend/biz/handler/settings"
	announcementsvc "github.com/acorndb/portcullis/backend/biz/service/announcements"
	assistantbiz "github.com/acorndb/portcullis/backend/biz/service/assistant"
	catalogsvc "github.com/acorndb/portcullis/backend/biz/service/catalog"
	diagapp "github.com/acorndb/portcullis/backend/biz/service/diagnostics"
	queryapp "github.com/acorndb/portcullis/backend/biz/service/query"
	workordersvc "github.com/acorndb/portcullis/backend/biz/service/workorders"
	"github.com/acorndb/portcullis/backend/internal/authorization/auditlog"
	"github.com/acorndb/portcullis/backend/internal/realtime"
	session "github.com/acorndb/portcullis/backend/internal/session"
)

// ServeDeps is the explicit dependency set for the serve-mode router.
type ServeDeps struct {
	Logger        *zap.Logger
	Readiness     *health.Readiness
	SessionStore  session.Store
	SessionOption httpmiddleware.SessionOptions
	Platform      *identityapi.PlatformDeps
	Query         *queryapp.Services
	Settings      *settingsapi.Deps
	Assistant     *assistantbiz.Service
	Diagnostics   *diagapp.Services
	RealtimeHub   *realtime.Hub
	// MetadataMySQL is the MySQL metadata pool. Nil disables the domains that
	// read from it (announcements); the caller only leaves it nil when
	// metadata_mysql.dsn is unset.
	MetadataMySQL *gorm.DB
	// MetadataRecorder writes v1 audit/domain/outbox rows to MetadataMySQL.
	MetadataRecorder *auditlog.Recorder
	// Announcement is the /api/v1 announcement service, derived from MetadataMySQL.
	Announcement *announcementsvc.Service
	// Catalog is the MySQL catalog read service behind the database-detail
	// endpoints, derived from MetadataMySQL.
	Catalog *catalogsvc.Service
	// WorkOrder is the unified /api/v1 work-order service, derived from
	// MetadataMySQL plus the identity and datasource directories.
	WorkOrder *workordersvc.Service
	// ReleaseFeedURL upstream release snapshot feed URL (RCP-20261020); empty string disables
	// the background refresh loop (disabled by default in test wiring).
	ReleaseFeedURL   string
	ReleaseFeedProxy string
	// StartBackgroundLoops starts the in-process background loops (diagnostics collection).
	StartBackgroundLoops bool
	// StrictWiring disables lazy domain derivation inside NewServeRouter when deps are pre-assembled by BuildServeDeps.
	StrictWiring bool
	// LifecycleCtx carries shutdown cancellation into background loops (defaults to context.Background() when nil).
	LifecycleCtx context.Context
	// MaxRequestBodyBytes unified request body limit (SEC-0023); <=0 uses
	// httpmiddleware.DefaultMaxRequestBodyBytes (64MiB, 2x margin over the 32MiB business batch boundary).
	MaxRequestBodyBytes int64
	// TrustedProxies trusted proxy CIDRs (NEW-AUTH-01, declared via deployment config
	// trusted_proxies): the client IP resolver trusts X-Forwarded-For only when RemoteAddr falls
	// within these CIDRs (restoring real client IP for audit source_ip and rate-limit keys);
	// PlatformDeps trusts X-Forwarded-Proto from the same source. Empty/nil = trust no proxies
	// (direct connection: ClientIP=RemoteAddr, XFF/XFP ignored).
	TrustedProxies []string
	// DevViewAsEnabled activates the development-only X-Portcullis-Dev-View-As role downgrade
	// middleware (D18); must remain false in production so the header is unconditionally ignored.
	DevViewAsEnabled bool
}
