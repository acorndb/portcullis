// wiring.go is the explicit production composition root for ServeDeps.
// Domain derivation lives here only: NewServeRouter reuses it in permissive mode
// for test wiring instead of carrying a second copy of the dependency graph.
package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"go.uber.org/zap"

	settingsapi "github.com/acorndb/portcullis/backend/biz/handler/settings"
	announcementsvc "github.com/acorndb/portcullis/backend/biz/service/announcements"
	assistantbiz "github.com/acorndb/portcullis/backend/biz/service/assistant"
	catalogsvc "github.com/acorndb/portcullis/backend/biz/service/catalog"
	datasourcesvc "github.com/acorndb/portcullis/backend/biz/service/database"
	diagapp "github.com/acorndb/portcullis/backend/biz/service/diagnostics"
	identitysvc "github.com/acorndb/portcullis/backend/biz/service/identity"
	queryapp "github.com/acorndb/portcullis/backend/biz/service/query"
	"github.com/acorndb/portcullis/backend/biz/service/settings"
	workordersvc "github.com/acorndb/portcullis/backend/biz/service/workorders"
	announcementmodel "github.com/acorndb/portcullis/backend/internal/models/announcement"
	assistantmodel "github.com/acorndb/portcullis/backend/internal/models/assistant"
	catalogmodel "github.com/acorndb/portcullis/backend/internal/models/catalog"
	databasemodel "github.com/acorndb/portcullis/backend/internal/models/database"
	settingsmodel "github.com/acorndb/portcullis/backend/internal/models/settings"
	workordermodel "github.com/acorndb/portcullis/backend/internal/models/workorder"
	"github.com/acorndb/portcullis/backend/internal/realtime"
)

// BuildServeDeps explicitly constructs and verifies all serve-mode domain dependencies in
// dependency order, propagates the root lifecycle context.
func BuildServeDeps(ctx context.Context, deps ServeDeps) (ServeDeps, error) {
	if ctx == nil {
		return ServeDeps{}, errors.New("app: lifecycle context is required")
	}
	if deps.Platform == nil || deps.Platform.Crypter == nil {
		return ServeDeps{}, errors.New("app: platform dependencies (Crypter) are required")
	}
	deps.Platform.TrustedProxies = deps.TrustedProxies
	if err := deriveDomains(&deps, true); err != nil {
		return ServeDeps{}, err
	}

	deps.StrictWiring = true
	deps.LifecycleCtx = ctx
	return deps, nil
}

// deriveDomains builds every domain dependency that was not supplied by the caller.
// strict=true fails fast (production composition); strict=false logs and skips the
// failed domain so test wiring can still mount the remaining routes.
func deriveDomains(deps *ServeDeps, strict bool) error {
	if deps.RealtimeHub == nil {
		deps.RealtimeHub = realtime.NewHub()
	}
	// Announcements live in the MySQL metadata store; without a pool the domain
	// stays absent and the /api/v1 announcement routes are not mounted.
	if deps.Announcement == nil && deps.MetadataMySQL != nil {
		deps.Announcement = announcementsvc.New(announcementmodel.NewRepository(deps.MetadataMySQL))
	}
	// The database-detail catalog reads (members, table statistics) live in the
	// same store; the databases handler fails closed with 503 when it is absent.
	if deps.Catalog == nil && deps.MetadataMySQL != nil {
		var users catalogsvc.UserDirectory
		if deps.Platform != nil && deps.Platform.Identity != nil {
			users = identityUserDirectory{identity: deps.Platform.Identity}
		}
		deps.Catalog = catalogsvc.New(catalogmodel.NewRepository(deps.MetadataMySQL), users)
	}
	// The unified work-order surface needs the MySQL store plus its directory
	// dependencies; it stays unmounted when any of them is absent.
	deriveWorkOrder(deps)
	if deps.Settings == nil && deps.Platform != nil && deps.MetadataMySQL != nil {
		repo := settingsmodel.NewRepository(deps.MetadataMySQL)
		deps.Settings = &settingsapi.Deps{Settings: settings.New(repo, deps.Platform.Crypter)}
	}
	if deps.Platform != nil && deps.Settings != nil {
		deps.Platform.Settings = deps.Settings.Settings
	}
	if deps.Query == nil && deps.Platform != nil && deps.MetadataMySQL != nil {
		core := deps.Platform.Core()
		query, err := queryapp.NewServices(deps.MetadataMySQL, core.Crypter, deps.MetadataRecorder)
		if err != nil {
			if strict {
				return fmt.Errorf("app: build query services: %w", err)
			}
			logDeriveFailure(deps.Logger, "query", err)
		} else {
			deps.Query = query
		}
	}
	// The database-first query surface authorizes through the MySQL membership
	// catalog; without the pool every database-scoped session stays denied.
	if deps.Query != nil && deps.MetadataMySQL != nil {
		deps.Query.DatabaseMembers = catalogmodel.NewMemberChecker(deps.MetadataMySQL)
	}
	if deps.Query != nil && deps.Platform != nil && deps.Platform.Identity != nil {
		deps.Query.UserDirectory = identityUserDirectory{identity: deps.Platform.Identity}
	}
	if deps.Query != nil && deps.MetadataMySQL != nil {
		deps.Query.MetadataDB = deps.MetadataMySQL
	}
	if deps.Assistant == nil && deps.Platform != nil && deps.MetadataMySQL != nil {
		core := deps.Platform.Core()
		dbRepo := databasemodel.NewRepository(deps.MetadataMySQL)
		created := datasourcesvc.NewReader(dbRepo)
		var members assistantbiz.MemberLister
		if deps.Catalog != nil {
			members = deps.Catalog
		}
		var workOrders assistantbiz.WorkOrders
		if deps.WorkOrder != nil {
			workOrders = deps.WorkOrder
		}
		asst, err := assistantbiz.New(assistantbiz.Deps{
			Repo:             assistantmodel.NewRepository(deps.MetadataMySQL),
			Catalog:          &assistantmodel.CatalogReader{Databases: dbRepo, Crypter: core.Crypter},
			Crypter:          core.Crypter,
			FallbackProvider: assistantFallbackProvider(),
			WorkOrders:       workOrders,
			Members:          members,
			Created:          created,
		})
		if err != nil {
			if strict {
				return fmt.Errorf("app: build assistant services: %w", err)
			}
			logDeriveFailure(deps.Logger, "assistant", err)
		} else {
			deps.Assistant = asst
		}
	}
	if deps.Diagnostics == nil && deps.Platform != nil && deps.MetadataMySQL != nil {
		core := deps.Platform.Core()
		recorder := deps.MetadataRecorder
		diag, err := diagapp.NewServices(deps.MetadataMySQL, core.Crypter, recorder)
		if err != nil {
			if strict {
				return fmt.Errorf("app: build diagnostics services: %w", err)
			}
			logDeriveFailure(deps.Logger, "diagnostics", err)
		} else {
			deps.Diagnostics = diag
		}
	}
	if deps.Diagnostics != nil && deps.MetadataMySQL != nil {
		deps.Diagnostics.SetMetadataDB(deps.MetadataMySQL)
	}
	return nil
}

// assistantFallbackProvider reads the bootstrap provider from the environment
// until the provider administration surface lands. Database rows win.
func assistantFallbackProvider() *assistantmodel.ProviderEndpoint {
	baseURL := strings.TrimSpace(os.Getenv("PORTCULLIS_AI_BASE_URL"))
	modelName := strings.TrimSpace(os.Getenv("PORTCULLIS_AI_MODEL"))
	if baseURL == "" || modelName == "" {
		return nil
	}
	return &assistantmodel.ProviderEndpoint{
		ID:        0,
		Name:      "env",
		BaseURL:   baseURL,
		ModelName: modelName,
		APIKey:    strings.TrimSpace(os.Getenv("PORTCULLIS_AI_API_KEY")),
	}
}

// deriveWorkOrder builds the unified work-order service. The surface stays
// unmounted unless the MySQL store and the identity/datasource directories are
// all available.
func deriveWorkOrder(deps *ServeDeps) {
	if deps.WorkOrder != nil || deps.MetadataMySQL == nil || deps.Platform == nil ||
		deps.Platform.Identity == nil || deps.Platform.Databases == nil {
		return
	}
	deps.WorkOrder = workordersvc.New(
		workordermodel.NewRepository(deps.MetadataMySQL),
		identityUserDirectory{identity: deps.Platform.Identity},
		datasourceDirectory{datasource: deps.Platform.Databases},
		adminDirectory{identity: deps.Platform.Identity},
	)
}

// identityUserDirectory adapts the identity service to the catalog grant
// snapshot port.
type identityUserDirectory struct {
	identity *identitysvc.Service
}

func (d identityUserDirectory) UserExists(ctx context.Context, userID int64) (bool, error) {
	_, err := d.identity.UserByID(ctx, userID)
	if errors.Is(err, identitysvc.ErrUserNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (d identityUserDirectory) IsBuiltinAdmin(ctx context.Context, userID int64) (bool, error) {
	user, err := d.identity.UserByID(ctx, userID)
	if errors.Is(err, identitysvc.ErrUserNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return user.IsBuiltinAdmin, nil
}

func (d identityUserDirectory) LookupUser(ctx context.Context, userID int64) (string, string, error) {
	view, err := d.identity.GetUser(ctx, userID)
	if err != nil {
		return "", "", err
	}
	return view.Username, view.DisplayName, nil
}

// datasourceDirectory adapts the datasource service to the work-order database
// snapshot port.
type datasourceDirectory struct {
	datasource *datasourcesvc.Service
}

func (d datasourceDirectory) LookupDatabase(ctx context.Context, databaseID int64) (string, string, error) {
	view, err := d.datasource.Get(ctx, databaseID)
	if err != nil {
		return "", "", err
	}
	return view.Name, view.Engine, nil
}

// adminDirectory adapts the identity admin listing to the work-order L2
// approver port.
type adminDirectory struct {
	identity *identitysvc.Service
}

func (d adminDirectory) Admins(ctx context.Context) ([]workordermodel.Actor, error) {
	users, err := d.identity.AdminUsers(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]workordermodel.Actor, 0, len(users))
	for i := range users {
		out = append(out, workordermodel.Actor{
			UserID:      users[i].ID,
			Username:    users[i].Username,
			DisplayName: users[i].DisplayName,
			Role:        workordermodel.ActorRoleAdmin,
		})
	}
	return out, nil
}

func logDeriveFailure(logger *zap.Logger, domain string, err error) {
	if logger != nil {
		logger.Error(domain+" services unavailable", zap.Error(err))
	}
}
