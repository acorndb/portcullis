// Package tasks implements the /api/v1 async task read. The handler delegates
// to the database task repository so task state stays single-sourced.
package tasks

import (
	"context"
	"errors"
	"net/http"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/acorndb/portcullis/backend/biz/common/httpapi"
	"github.com/acorndb/portcullis/backend/biz/common/response"
	databasesvc "github.com/acorndb/portcullis/backend/biz/service/database"
	bizerr "github.com/acorndb/portcullis/backend/internal/errors"
	taskmodel "github.com/acorndb/portcullis/backend/internal/tasks"
)

// Handler serves the /api/v1 task read endpoint.
type Handler struct {
	databases *databasesvc.Service
}

// NewHandler binds the database task repository.
func NewHandler(databases *databasesvc.Service) *Handler {
	return &Handler{databases: databases}
}

// GetTask returns one async task by id.
func (h *Handler) GetTask(ctx context.Context, c *app.RequestContext) {
	taskID, ok := httpapi.IDParam(c, "task_id")
	if !ok {
		return
	}
	task, err := h.databases.TaskByID(ctx, taskID)
	if err != nil {
		if errors.Is(err, databasesvc.ErrTaskNotFound) {
			response.WriteBusinessError(c, response.BusinessErrorFromCatalog(bizerr.CodeResourceNotFound))
			return
		}
		response.WriteProblem(c, http.StatusInternalServerError, "internal error")
		return
	}
	response.WriteSuccess(c, taskmodel.View(task))
}
