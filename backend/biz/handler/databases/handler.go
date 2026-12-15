// Package databases implements the database-first /api/v1 HTTP surface.
package databases

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/acorndb/portcullis/backend/biz/common/httpapi"
	"github.com/acorndb/portcullis/backend/biz/common/response"
	model "github.com/acorndb/portcullis/backend/biz/model/databases"
	catalogsvc "github.com/acorndb/portcullis/backend/biz/service/catalog"
	databaseapp "github.com/acorndb/portcullis/backend/biz/service/database"
	dbvisibility "github.com/acorndb/portcullis/backend/biz/service/dbvisibility"
	querysvc "github.com/acorndb/portcullis/backend/biz/service/query"
	bizerr "github.com/acorndb/portcullis/backend/internal/errors"
	session "github.com/acorndb/portcullis/backend/internal/session"
	"github.com/acorndb/portcullis/backend/pkg/httpbind"
	"github.com/acorndb/portcullis/backend/pkg/httpctx"
)

type Handler struct {
	databases databaseCatalog
	catalog   *catalogsvc.Service
	query     querySurface
}

// NewHandler binds the database service, the MySQL catalog read service and
// the SQL query facade used by the generated routes. catalog and query are nil
// when their stores are not configured; those endpoints then fail closed.
func NewHandler(databases *databaseapp.Reader, catalog *catalogsvc.Service, query *querysvc.Service) *Handler {
	h := &Handler{catalog: catalog}
	// Assign explicitly so a typed nil service keeps reading as nil through the
	// port interfaces the handlers check before serving.
	if databases != nil {
		h.databases = databases
	}
	if query != nil {
		h.query = query
	}
	return h
}

// ListDatabases returns a page of databases visible to the caller. The
// admin sees the whole catalog; a regular user sees the union of their query
// grants and the databases they created (the intrinsic query right).
func (h *Handler) ListDatabases(ctx context.Context, c *app.RequestContext) {
	after, ok := httpapi.RequireIDCursor(c)
	if !ok {
		return
	}
	actor := httpapi.Identity(c)
	limit := httpapi.IntQuery(c, "limit", 50)
	search := strings.TrimSpace(string(c.Query("q")))
	var (
		items []databaseapp.View
		next  *string
		err   error
	)
	if actor == nil || actor.HasAdminAccess() {
		items, next, err = h.databases.List(httpctx.From(c), limit, after, search)
	} else {
		ids, idErr := dbvisibility.VisibleIDs(httpctx.From(c), h.catalog, h.databases, actor.UserID)
		if idErr != nil {
			response.RespondErr(c, idErr)
			return
		}
		items, next, err = h.databases.ListScoped(httpctx.From(c), ids, search, limit, after)
	}
	if err != nil {
		response.RespondErr(c, err)
		return
	}
	resp := &model.ListDatabasesResponse{
		Items: make([]*model.DatabaseSummary, 0, len(items)),
		Page:  &model.PageInfo{NextCursor: next, HasMore: next != nil},
	}
	ids := make([]int64, 0, len(items))
	for i := range items {
		resp.Items = append(resp.Items, summaryOf(&items[i]))
		ids = append(ids, items[i].ID)
	}
	if h.catalog != nil && len(ids) > 0 {
		if err := h.enrich(httpctx.From(c), ids, resp.Items); err != nil {
			response.RespondErr(c, err)
			return
		}
	}
	response.WriteSuccess(c, resp)
}

// GetDatabase returns a single database by id. A regular user only sees the
// databases they can query; foreign ids answer 404 to avoid enumeration. The
// detail metadata (level, environment, charset, instance, ...) comes from the
// MySQL catalog and stays null until collection populates it.
func (h *Handler) GetDatabase(ctx context.Context, c *app.RequestContext) {
	id, ok := httpapi.IDParam(c, "database_id")
	if !ok {
		return
	}
	view, ok := h.requireVisible(c, id)
	if !ok {
		return
	}
	resp := &model.GetDatabaseResponse{Database: summaryOf(view)}
	if h.catalog != nil {
		profile, err := h.catalog.Profile(httpctx.From(c), id)
		if err != nil {
			response.RespondErr(c, err)
			return
		}
		resp.Profile = profileOf(profile)
		if err := h.enrich(httpctx.From(c), []int64{id}, []*model.DatabaseSummary{resp.Database}); err != nil {
			response.RespondErr(c, err)
			return
		}
	}
	response.WriteSuccess(c, resp)
}

// enrich fills the catalog-backed summary fields (owner, level, environment,
// engine version, caller query permission) in one pass per page.
func (h *Handler) enrich(ctx context.Context, ids []int64, summaries []*model.DatabaseSummary) error {
	profiles, err := h.catalog.Profiles(ctx, ids)
	if err != nil {
		return err
	}
	owners, err := h.catalog.Owners(ctx, ids)
	if err != nil {
		return err
	}
	var userID int64
	isAdmin := false
	if identity := session.FromContext(ctx); identity != nil {
		userID = identity.UserID
		isAdmin = identity.HasAdminAccess()
	}
	flags, err := h.catalog.CanQuery(ctx, ids, userID)
	if err != nil {
		return err
	}
	for _, summary := range summaries {
		if profile, ok := profiles[summary.ID]; ok {
			summary.BusinessLevel = profile.BusinessLevel
			summary.Environment = profile.Environment
			summary.EngineVersion = profile.EngineVersion
		}
		if owner, ok := owners[summary.ID]; ok {
			summary.Owner = ownerOf(&owner)
		}
		summary.CanQuery = isAdmin || flags[summary.ID]
	}
	return nil
}

// requireVisible loads the database and fails closed with 404 when a regular
// user has no query right on it, so foreign ids cannot be enumerated through
// the detail, table-statistics or member reads.
func (h *Handler) requireVisible(c *app.RequestContext, databaseID int64) (*databaseapp.View, bool) {
	view, err := h.databases.Get(httpctx.From(c), databaseID)
	if err != nil {
		response.RespondErr(c, err)
		return nil, false
	}
	actor := httpapi.Identity(c)
	if actor == nil || actor.HasAdminAccess() {
		return view, true
	}
	ids, err := dbvisibility.VisibleIDs(httpctx.From(c), h.catalog, h.databases, actor.UserID)
	if err != nil {
		response.RespondErr(c, err)
		return nil, false
	}
	if !slices.Contains(ids, databaseID) {
		response.RespondErr(c, bizerr.ErrNotFound)
		return nil, false
	}
	return view, true
}

// ListDatabaseTables returns one page of catalog tables with their latest
// collected statistics from the MySQL metadata store.
func (h *Handler) ListDatabaseTables(ctx context.Context, c *app.RequestContext) {
	id, ok := httpapi.IDParam(c, "database_id")
	if !ok {
		return
	}
	if _, ok := h.requireVisible(c, id); !ok {
		return
	}
	if !h.catalogReady(c) {
		return
	}
	after := strings.TrimSpace(string(c.Query("after")))
	if len(after) > 128 {
		response.WriteCodedMessage(c, bizerr.CodeValidationFailed, "Invalid pagination cursor", nil)
		return
	}
	items, next, err := h.catalog.ListTables(httpctx.From(c), id, httpapi.IntQuery(c, "limit", 50), after)
	if err != nil {
		response.RespondErr(c, err)
		return
	}
	resp := &model.ListDatabaseTablesResponse{
		Items: make([]*model.DatabaseTable, 0, len(items)),
		Page:  &model.PageInfo{HasMore: next != nil},
	}
	if next != nil {
		resp.Page.NextCursor = next
	}
	for i := range items {
		resp.Items = append(resp.Items, tableOf(&items[i]))
	}
	response.WriteSuccess(c, resp)
}

// ListDatabaseMembers returns the query members and the owner of a database.
func (h *Handler) ListDatabaseMembers(ctx context.Context, c *app.RequestContext) {
	id, ok := httpapi.IDParam(c, "database_id")
	if !ok {
		return
	}
	if _, ok := h.requireVisible(c, id); !ok {
		return
	}
	if !h.catalogReady(c) {
		return
	}
	members, owner, err := h.catalog.ListMembers(httpctx.From(c), id)
	if err != nil {
		response.RespondErr(c, err)
		return
	}
	resp := &model.ListDatabaseMembersResponse{
		Items: make([]*model.DatabaseMember, 0, len(members)),
		Owner: ownerOf(owner),
	}
	for i := range members {
		resp.Items = append(resp.Items, memberOf(&members[i]))
	}
	response.WriteSuccess(c, resp)
}

// catalogReady fails closed when the MySQL metadata store is not configured,
// so the endpoint never reports an empty catalog as an answer.
func (h *Handler) catalogReady(c *app.RequestContext) bool {
	if h.catalog == nil {
		response.WriteProblem(c, http.StatusServiceUnavailable, "catalog store not configured")
		c.Abort()
		return false
	}
	return true
}

// summaryOf projects a database view onto the generated wire type.
func summaryOf(v *databaseapp.View) *model.DatabaseSummary {
	if v == nil {
		return nil
	}
	return &model.DatabaseSummary{
		ID:                    v.ID,
		Name:                  v.Name,
		Engine:                v.Engine,
		CompatibilityMode:     v.CompatibilityMode,
		DeploymentKind:        v.DeploymentKind,
		Host:                  v.Host,
		Port:                  int32(v.Port),
		DatabaseName:          v.DatabaseName,
		Enabled:               v.Enabled,
		CredentialStatus:      v.CredentialStatus,
		TLSVerified:           v.TLSVerified,
		ReferencedByFlowCount: v.ReferencedByFlowCount,
		// Rows are already scoped to the caller's query rights; export stays a
		// separate ticket flow.
		CanQuery:  true,
		CanExport: false,
		Version:   v.Version,
		CreatedAt: v.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt: v.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

// tableOf projects one collected statistic row onto the wire type.
func tableOf(v *catalogsvc.TableView) *model.DatabaseTable {
	if v == nil {
		return nil
	}
	out := &model.DatabaseTable{Name: v.Name, RowCount: v.RowCount, SizeBytes: v.SizeBytes}
	if v.LastChangedAt != nil {
		formatted := v.LastChangedAt.UTC().Format(time.RFC3339)
		out.LastChangedAt = &formatted
	}
	return out
}

// memberOf projects one query grant onto the wire type.
func memberOf(v *catalogsvc.MemberView) *model.DatabaseMember {
	if v == nil {
		return nil
	}
	out := &model.DatabaseMember{
		UserID:      v.UserID,
		DisplayName: v.DisplayName,
		Username:    v.Username,
		Source:      v.Source,
		CanQuery:    v.CanQuery,
	}
	if v.GrantedAt != nil {
		formatted := v.GrantedAt.UTC().Format(time.RFC3339)
		out.GrantedAt = &formatted
	}
	return out
}

// ownerOf projects the database owner onto the wire type; nil stays null.
func ownerOf(v *catalogsvc.OwnerView) *model.DatabaseOwner {
	if v == nil {
		return nil
	}
	return &model.DatabaseOwner{
		UserID:      v.UserID,
		DisplayName: v.DisplayName,
		Username:    v.Username,
		CreatedAt:   v.CreatedAt.UTC().Format(time.RFC3339),
	}
}

// CreateDatabaseMember grants query access to a user. Grants are admin-issued
// until the owner-driven grant flow lands.
func (h *Handler) CreateDatabaseMember(ctx context.Context, c *app.RequestContext) {
	databaseID, ok := httpapi.IDParam(c, "database_id")
	if !ok {
		return
	}
	if _, err := h.databases.Get(httpctx.From(c), databaseID); err != nil {
		response.RespondErr(c, err)
		return
	}
	if !h.catalogReady(c) {
		return
	}
	var req model.CreateDatabaseMemberRequest
	if err := httpbind.JSON(c, &req); err != nil || req.UserID <= 0 {
		response.WriteCodedMessage(c, bizerr.CodeValidationFailed, "Invalid request parameters", nil)
		return
	}
	member, err := h.catalog.GrantMember(httpctx.From(c), databaseID, req.UserID)
	if err != nil {
		response.RespondErr(c, err)
		return
	}
	response.WriteSuccess(c, &model.CreateDatabaseMemberResponse{Member: memberOf(member)})
}

// DeleteDatabaseMember revokes one query grant; creator and owner access is
// intrinsic and rejected by the service.
func (h *Handler) DeleteDatabaseMember(ctx context.Context, c *app.RequestContext) {
	databaseID, ok := httpapi.IDParam(c, "database_id")
	if !ok {
		return
	}
	userID, ok := httpapi.IDParam(c, "user_id")
	if !ok {
		return
	}
	if _, err := h.databases.Get(httpctx.From(c), databaseID); err != nil {
		response.RespondErr(c, err)
		return
	}
	if !h.catalogReady(c) {
		return
	}
	if err := h.catalog.RevokeMember(httpctx.From(c), databaseID, userID); err != nil {
		response.RespondErr(c, err)
		return
	}
	response.WriteSuccess(c, &model.DeleteDatabaseMemberResponse{})
}

// profileOf projects the database-detail metadata onto the wire type; nil stays null.
func profileOf(v *catalogsvc.ProfileView) *model.DatabaseProfile {
	if v == nil {
		return nil
	}
	out := &model.DatabaseProfile{
		BusinessLevel: v.BusinessLevel,
		Environment:   v.Environment,
		CharsetName:   v.CharsetName,
		CollationName: v.CollationName,
		InstanceID:    v.InstanceID,
		Region:        v.Region,
		Idc:           v.IDC,
		Deployment:    v.Deployment,
		Zone:          v.Zone,
		BinlogStatus:  v.BinlogStatus,
		SyncMode:      v.SyncMode,
		Version:       v.Version,
	}
	if v.ExpiresAt != nil {
		formatted := v.ExpiresAt.UTC().Format(time.RFC3339)
		out.ExpiresAt = &formatted
	}
	return out
}
