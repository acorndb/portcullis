// databases.go implements the /api/v1/admin/databases management surface:
// database CRUD, connection test tasks and capability probes. Secrets are
// write-only. The handlers share the database service with the business
// database surface so lifecycle and probe semantics stay single-sourced.
package admin

import (
	"context"
	"errors"
	"net/http"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/acorndb/portcullis/backend/biz/common/httpapi"
	"github.com/acorndb/portcullis/backend/biz/common/response"
	databasesvc "github.com/acorndb/portcullis/backend/biz/service/database"
	bizerr "github.com/acorndb/portcullis/backend/internal/errors"
	session "github.com/acorndb/portcullis/backend/internal/session"
	"github.com/acorndb/portcullis/backend/internal/tasks"
	"github.com/acorndb/portcullis/backend/pkg/httpbind"
	"github.com/acorndb/portcullis/backend/pkg/httpctx"
)

// ---- databases -----------------------------------------------------------

// ListDatabases returns a cursor-paged database list.
func (h *Handler) ListAdminDatabases(ctx context.Context, c *app.RequestContext) {
	engine, ok := httpapi.FilterEnumQuery(c, "engine", "mysql", "postgresql", "tidb", "oceanbase", "polardb")
	if !ok {
		return
	}
	compatibilityMode, ok := httpapi.FilterEnumQuery(c, "compatibility_mode", "mysql", "postgresql")
	if !ok {
		return
	}
	credentialMode, ok := httpapi.FilterEnumQuery(c, "credential_mode", "read_write", "read_only")
	if !ok {
		return
	}
	referenced, ok := httpapi.FilterBoolQuery(c, "referenced")
	if !ok {
		return
	}
	items, next, err := h.databases.List(httpctx.From(c), httpapi.IntQuery(c, "limit", 50), c.Query("after"), c.Query("q"), databasesvc.ListFilters{
		Engine: engine, CompatibilityMode: compatibilityMode, CredentialMode: credentialMode, Referenced: referenced,
	})
	if err != nil {
		if !writeDatabaseError(c, err, 0) {
			response.WriteProblem(c, http.StatusInternalServerError, "internal error")
		}
		return
	}
	httpapi.WritePage(c, items, next)
}

// CreateDatabase creates a database with its credentials and TLS material.
func (h *Handler) CreateAdminDatabase(ctx context.Context, c *app.RequestContext) {
	var in databasesvc.WriteInput
	if err := httpbind.JSON(c, &in); err != nil {
		response.WriteBusinessError(c, response.BusinessErrorFromCatalog(bizerr.CodeValidationFailed))
		return
	}
	view, err := h.databases.Create(httpctx.From(c), databaseActorOf(c), &in, databaseMeta(c))
	if err != nil {
		if !writeDatabaseError(c, err, 0) {
			response.WriteProblem(c, http.StatusInternalServerError, "internal error")
		}
		return
	}
	response.WriteSuccess(c, view)
}

// GetDatabase returns one database without secret material.
func (h *Handler) GetAdminDatabase(ctx context.Context, c *app.RequestContext) {
	databaseID, ok := httpapi.IDParam(c, "database_id")
	if !ok {
		return
	}
	view, err := h.databases.Get(httpctx.From(c), databaseID)
	if err != nil {
		if !writeDatabaseError(c, err, 0) {
			response.WriteProblem(c, http.StatusInternalServerError, "internal error")
		}
		return
	}
	response.WriteSuccess(c, view)
}

// ReplaceDatabase replaces a database under optimistic locking.
func (h *Handler) ReplaceAdminDatabase(ctx context.Context, c *app.RequestContext) {
	version, ok := httpapi.ParseIfMatch(c)
	if !ok {
		return
	}
	var in databasesvc.WriteInput
	if err := httpbind.JSON(c, &in); err != nil {
		response.WriteBusinessError(c, response.BusinessErrorFromCatalog(bizerr.CodeValidationFailed))
		return
	}
	databaseID, ok := httpapi.IDParam(c, "database_id")
	if !ok {
		return
	}
	view, err := h.databases.Replace(httpctx.From(c), databaseActorOf(c), databaseID, version, &in, databaseMeta(c))
	if err != nil {
		if !writeDatabaseError(c, err, 0) {
			response.WriteProblem(c, http.StatusInternalServerError, "internal error")
		}
		return
	}
	response.WriteSuccess(c, view)
}

// DeleteDatabase deletes a database that no flow references.
func (h *Handler) DeleteAdminDatabase(ctx context.Context, c *app.RequestContext) {
	version, ok := httpapi.ParseIfMatch(c)
	if !ok {
		return
	}
	databaseID, ok := httpapi.IDParam(c, "database_id")
	if !ok {
		return
	}
	err := h.databases.Delete(httpctx.From(c), databaseActorOf(c), databaseID, version, databaseMeta(c))
	if err != nil {
		if !writeDatabaseError(c, err, bizerr.CodeDatabaseReferenced) {
			response.WriteProblem(c, http.StatusInternalServerError, "internal error")
		}
		return
	}
	response.WriteSuccess(c, nil)
}

// TestDatabaseConnection queues an asynchronous connection probe.
func (h *Handler) TestAdminDatabaseConnection(ctx context.Context, c *app.RequestContext) {
	var req struct {
		Purpose string `json:"purpose" binding:"required"`
	}
	if err := httpbind.JSON(c, &req); err != nil {
		response.WriteBusinessError(c, response.BusinessErrorFromCatalog(bizerr.CodeValidationFailed))
		return
	}
	databaseID, ok := httpapi.IDParam(c, "database_id")
	if !ok {
		return
	}
	_, task, err := h.databases.TestAndCapabilities(httpctx.From(c), databaseID, req.Purpose)
	if err != nil {
		if !writeDatabaseError(c, err, 0) {
			response.WriteProblem(c, http.StatusInternalServerError, "internal error")
		}
		return
	}
	response.WriteSuccess(c, tasks.View(task))
}

// GetDatabaseCapabilities returns the persisted capability matrix.
func (h *Handler) GetAdminDatabaseCapabilities(ctx context.Context, c *app.RequestContext) {
	// The capabilities endpoint selects probe credentials by the persisted
	// connection-test purpose so it matches the list "Test Connection" action.
	databaseID, ok := httpapi.IDParam(c, "database_id")
	if !ok {
		return
	}
	purpose, err := h.databases.StoredTestPurpose(httpctx.From(c), databaseID)
	if err != nil {
		if !writeDatabaseError(c, err, 0) {
			response.WriteProblem(c, http.StatusInternalServerError, "internal error")
		}
		return
	}
	caps, err := h.databases.Capabilities(httpctx.From(c), databaseID, purpose)
	if err != nil {
		if !writeDatabaseError(c, err, 0) {
			response.WriteProblem(c, http.StatusInternalServerError, "internal error")
		}
		return
	}
	response.WriteSuccess(c, caps)
}

// ---- database error mapping ---------------------------------------------

const maxDetailLength = 300

// writeDatabaseError maps database reference and connection-probe outcomes
// before falling back to coded business errors. refCode selects the
// referenced-resource code.
func writeDatabaseError(c *app.RequestContext, err error, refCode int) bool {
	if errors.Is(err, bizerr.ErrReferenced) {
		code := bizerr.CodeResourceReferenced
		switch refCode {
		case bizerr.CodeFlowReferenced:
			code = bizerr.CodeFlowReferenced
		case bizerr.CodeDatabaseReferenced:
			code = bizerr.CodeDatabaseReferenced
		}
		response.WriteCodedMessage(c, code, "Resource is referenced and can only be disabled", nil)
		return true
	}
	if errors.Is(err, databasesvc.ErrTestRateLimited) {
		response.WriteProblem(c, http.StatusTooManyRequests, "connection test rate limited")
		return true
	}
	var endpointForbidden databasesvc.ErrEndpointForbidden
	if errors.As(err, &endpointForbidden) {
		detail := truncateDetail(endpointForbidden.Error())
		response.WriteBusinessError(c, &response.BusinessError{
			Code:    bizerr.CodeValidationFailed,
			Name:    "VALIDATION_FAILED",
			Message: "Invalid request parameters",
			Meta: map[string]any{
				"detail": detail,
				"fields": map[string][]string{"host": {detail}},
			},
		})
		return true
	}
	var connFailed databasesvc.ErrConnectionFailed
	if errors.As(err, &connFailed) || errors.Is(err, databasesvc.ErrUnsupportedCapability) ||
		errors.Is(err, databasesvc.ErrCredentialMissing) {
		response.WriteBusinessError(c, &response.BusinessError{
			Code:    bizerr.CodeDatabaseUnavailable,
			Name:    "DATABASE_UNAVAILABLE",
			Message: "Database connection test failed",
			Meta:    map[string]any{"detail": truncateDetail(err.Error())},
		})
		return true
	}
	return response.WriteCodedError(c, err)
}

func truncateDetail(detail string) string {
	if len(detail) > maxDetailLength {
		return detail[:maxDetailLength]
	}
	return detail
}

func databaseActorOf(c *app.RequestContext) databasesvc.ActorRef {
	id := session.FromContext(httpctx.From(c))
	return databasesvc.ActorRef{UserID: id.UserID, Username: id.Username}
}

func databaseMeta(c *app.RequestContext) struct{ RequestID string } {
	return struct{ RequestID string }{RequestID: response.RequestID(c)}
}
