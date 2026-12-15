// Package workorders implements the /api/v1 work-order HTTP surface.
package workorders

import (
	"context"
	"errors"
	"strings"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/acorndb/portcullis/backend/biz/common/httpapi"
	"github.com/acorndb/portcullis/backend/biz/common/response"
	model "github.com/acorndb/portcullis/backend/biz/model/workorders"
	workordersvc "github.com/acorndb/portcullis/backend/biz/service/workorders"
	bizerr "github.com/acorndb/portcullis/backend/internal/errors"
	workorder "github.com/acorndb/portcullis/backend/internal/models/workorder"
	session "github.com/acorndb/portcullis/backend/internal/session"
	"github.com/acorndb/portcullis/backend/pkg/httpbind"
	"github.com/acorndb/portcullis/backend/pkg/httpctx"
	"github.com/acorndb/portcullis/backend/pkg/ptr"
	"github.com/acorndb/portcullis/backend/pkg/timefmt"
)

// Handler serves the /api/v1 work-order endpoints.
type Handler struct {
	workOrders *workordersvc.Service
}

// NewHandler binds the work-order service used by the generated routes.
func NewHandler(workOrders *workordersvc.Service) *Handler {
	return &Handler{workOrders: workOrders}
}

// ListWorkOrders returns one page of the caller's orders or approval queue.
func (h *Handler) ListWorkOrders(ctx context.Context, c *app.RequestContext) {
	after, ok := httpapi.RequireCursor(c)
	if !ok {
		return
	}
	databaseID, ok := httpapi.IDQuery(c, "database_id")
	if !ok {
		return
	}
	items, next, err := h.workOrders.List(httpctx.From(c), callerOf(c), workorder.ListFilter{
		Scope:      strings.TrimSpace(string(c.Query("scope"))),
		OrderType:  strings.TrimSpace(string(c.Query("order_type"))),
		State:      strings.TrimSpace(string(c.Query("state"))),
		SQLKind:    strings.TrimSpace(string(c.Query("sql_kind"))),
		DatabaseID: databaseID,
		Keyword:    strings.TrimSpace(string(c.Query("q"))),
		Limit:      httpapi.IntQuery(c, "limit", 50),
		After:      after,
	})
	if err != nil {
		respondErr(c, err)
		return
	}
	resp := &model.ListWorkOrdersResponse{
		Items: make([]*model.WorkOrderSummary, 0, len(items)),
		Page:  &model.PageInfo{NextCursor: next, HasMore: next != nil},
	}
	for i := range items {
		resp.Items = append(resp.Items, summaryOf(&items[i]))
	}
	response.WriteSuccess(c, resp)
}

// GetWorkOrder returns one order with its approval chain and precheck summary.
func (h *Handler) GetWorkOrder(ctx context.Context, c *app.RequestContext) {
	id, ok := httpapi.IDParam(c, "work_order_id")
	if !ok {
		return
	}
	detail, err := h.workOrders.Get(httpctx.From(c), callerOf(c), id)
	if err != nil {
		respondErr(c, err)
		return
	}
	response.WriteSuccess(c, &model.GetWorkOrderResponse{Order: detailOf(detail, callerOf(c))})
}

// GetWorkOrderSummary returns the caller's pending approval and pending
// execution counters for the home page.
func (h *Handler) GetWorkOrderSummary(ctx context.Context, c *app.RequestContext) {
	counts, err := h.workOrders.Summary(httpctx.From(c), callerOf(c))
	if err != nil {
		respondErr(c, err)
		return
	}
	response.WriteSuccess(c, &model.GetWorkOrderSummaryResponse{
		PendingApprovalCount:  counts.PendingApproval,
		PendingExecutionCount: counts.PendingExecution,
	})
}

// CreateWorkOrder creates a draft.
func (h *Handler) CreateWorkOrder(ctx context.Context, c *app.RequestContext) {
	var req model.CreateWorkOrderRequest
	if err := httpbind.JSON(c, &req); err != nil {
		response.WriteCodedError(c, bizerr.Validation("Invalid request parameters"))
		return
	}
	order, err := h.workOrders.CreateDraft(httpctx.From(c), callerOf(c), createInput(&req))
	if err != nil {
		respondErr(c, err)
		return
	}
	detail := &workordersvc.Detail{Order: order}
	response.WriteSuccess(c, &model.CreateWorkOrderResponse{Order: detailOf(detail, callerOf(c))})
}

// UpdateWorkOrder replaces a draft under the If-Match version.
func (h *Handler) UpdateWorkOrder(ctx context.Context, c *app.RequestContext) {
	id, ok := httpapi.IDParam(c, "work_order_id")
	if !ok {
		return
	}
	expectVersion, ok := httpapi.ParseIfMatch(c)
	if !ok {
		return
	}
	var req model.UpdateWorkOrderRequest
	if err := httpbind.JSON(c, &req); err != nil {
		response.WriteCodedError(c, bizerr.Validation("Invalid request parameters"))
		return
	}
	order, err := h.workOrders.UpdateDraft(httpctx.From(c), callerOf(c), id, workordersvc.CreateInput{
		OrderType:   req.OrderType,
		DatabaseID:  req.DatabaseID,
		Reason:      ptr.Deref(req.Reason),
		SQLText:     ptr.Deref(req.SQLText),
		ScheduledAt: ptr.Deref(req.ScheduledAt),
	}, expectVersion)
	if err != nil {
		respondErr(c, err)
		return
	}
	detail := &workordersvc.Detail{Order: order}
	response.WriteSuccess(c, &model.UpdateWorkOrderResponse{Order: detailOf(detail, callerOf(c))})
}

// SubmitWorkOrder validates, prechecks, assigns the number and creates the
// approval chain for a draft.
func (h *Handler) SubmitWorkOrder(ctx context.Context, c *app.RequestContext) {
	id, ok := httpapi.IDParam(c, "work_order_id")
	if !ok {
		return
	}
	detail, err := h.workOrders.Submit(httpctx.From(c), callerOf(c), id)
	if err != nil {
		respondErr(c, err)
		return
	}
	response.WriteSuccess(c, &model.SubmitWorkOrderResponse{Order: detailOf(detail, callerOf(c))})
}

// DeleteWorkOrder removes a draft owned by the caller.
func (h *Handler) DeleteWorkOrder(ctx context.Context, c *app.RequestContext) {
	id, ok := httpapi.IDParam(c, "work_order_id")
	if !ok {
		return
	}
	if err := h.workOrders.DeleteDraft(httpctx.From(c), callerOf(c), id); err != nil {
		respondErr(c, err)
		return
	}
	response.WriteSuccess(c, &model.DeleteWorkOrderResponse{})
}

// PrecheckWorkOrder runs and persists one precheck for a draft.
func (h *Handler) PrecheckWorkOrder(ctx context.Context, c *app.RequestContext) {
	var req model.PrecheckWorkOrderRequest
	if err := httpbind.JSON(c, &req); err != nil {
		response.WriteCodedError(c, bizerr.Validation("Invalid request parameters"))
		return
	}
	run, truncated, err := h.workOrders.Precheck(httpctx.From(c), callerOf(c), req.WorkOrderID, req.SQLText)
	if err != nil {
		respondErr(c, err)
		return
	}
	response.WriteSuccess(c, &model.PrecheckWorkOrderResponse{
		Statements: statementsOf(run.Statements),
		Summary:    reviewOf(&run.Summary),
		Truncated:  truncated,
		PrecheckID: run.ID,
	})
}

// DecideWorkOrder records one approval decision.
func (h *Handler) DecideWorkOrder(ctx context.Context, c *app.RequestContext) {
	id, ok := httpapi.IDParam(c, "work_order_id")
	if !ok {
		return
	}
	var req model.DecideWorkOrderRequest
	if err := httpbind.JSON(c, &req); err != nil {
		response.WriteCodedError(c, bizerr.Validation("Invalid request parameters"))
		return
	}
	detail, err := h.workOrders.Decide(httpctx.From(c), callerOf(c), id, req.Decision, ptr.Deref(req.Comment))
	if err != nil {
		respondErr(c, err)
		return
	}
	response.WriteSuccess(c, &model.DecideWorkOrderResponse{Order: detailOf(detail, callerOf(c))})
}

// GetWorkOrderPrecheckResults returns every persisted precheck run of the
// order, oldest first; the last run is the current one.
func (h *Handler) GetWorkOrderPrecheckResults(ctx context.Context, c *app.RequestContext) {
	id, ok := httpapi.IDParam(c, "work_order_id")
	if !ok {
		return
	}
	runs, err := h.workOrders.PrecheckResults(httpctx.From(c), callerOf(c), id)
	if err != nil {
		respondErr(c, err)
		return
	}
	resp := &model.GetWorkOrderPrecheckResultsResponse{
		Results: make([]*model.WorkOrderPrecheckResult, 0, len(runs)),
	}
	for i := range runs {
		run := &runs[i]
		resp.Results = append(resp.Results, &model.WorkOrderPrecheckResult{
			PrecheckID: run.ID,
			SQLHash:    run.SQLHash,
			Frozen:     run.Frozen,
			Summary:    reviewOf(&run.Summary),
			Statements: statementsOf(run.Statements),
			CreatedAt:  timefmt.RFC3339(run.CreatedAt),
		})
	}
	response.WriteSuccess(c, resp)
}

func callerOf(c *app.RequestContext) workordersvc.Caller {
	id := session.FromContext(httpctx.From(c))
	if id == nil {
		return workordersvc.Caller{}
	}
	return workordersvc.Caller{UserID: id.UserID, IsAdmin: id.HasAdminAccess()}
}

func createInput(req *model.CreateWorkOrderRequest) workordersvc.CreateInput {
	return workordersvc.CreateInput{
		OrderType:   req.OrderType,
		DatabaseID:  req.DatabaseID,
		Reason:      ptr.Deref(req.Reason),
		SQLText:     ptr.Deref(req.SQLText),
		ScheduledAt: ptr.Deref(req.ScheduledAt),
	}
}

// respondErr maps domain errors onto the shared catalog; coded errors pass
// through unchanged.
func respondErr(c *app.RequestContext, err error) {
	switch {
	case errors.Is(err, workorder.ErrNotFound):
		response.WriteCodedError(c, bizerr.NotFound())
	case errors.Is(err, workorder.ErrConflict), errors.Is(err, workorder.ErrDuplicateNumber):
		response.WriteCodedError(c, bizerr.VersionConflict())
	default:
		response.RespondErr(c, err)
	}
}

func summaryOf(item *workordersvc.ListItem) *model.WorkOrderSummary {
	o := &item.Order
	out := &model.WorkOrderSummary{
		ID:                   o.ID,
		DisplayNumber:        o.DisplayNumber,
		OrderType:            o.OrderType,
		SQLKind:              o.SQLKind,
		State:                o.State,
		PrimaryDatabase:      primaryDatabaseOf(o),
		SubmitterUsername:    o.SubmitterUsername,
		SubmitterDisplayName: o.SubmitterDisplayName,
		CreatedAt:            timefmt.RFC3339(o.CreatedAt),
		EndTime:              timefmt.RFC3339Ptr(o.EndTime),
		UpdatedAt:            timefmt.RFC3339(o.UpdatedAt),
	}
	if item.CurrentStep != nil {
		out.CurrentStep = stepOf(*item.CurrentStep)
	}
	return out
}

func detailOf(d *workordersvc.Detail, caller workordersvc.Caller) *model.WorkOrderDetail {
	o := d.Order
	out := &model.WorkOrderDetail{
		ID:                   o.ID,
		DisplayNumber:        o.DisplayNumber,
		OrderType:            o.OrderType,
		SQLKind:              o.SQLKind,
		State:                o.State,
		Reason:               o.Reason,
		Databases:            databasesOf(o.Attributes.Databases),
		SubmitterUserID:      o.SubmitterUserID,
		SubmitterUsername:    o.SubmitterUsername,
		SubmitterDisplayName: o.SubmitterDisplayName,
		ScheduledAt:          ptr.NonZero(o.Attributes.ScheduledAt),
		SQLText:              ptr.NonZero(o.Attributes.SQLText),
		SourceOrderID:        o.SourceOrderID,
		ApprovalSteps:        stepsOf(d.Steps),
		Actions:              workordersvc.Actions(d, caller),
		Version:              o.Version,
		CreatedAt:            timefmt.RFC3339(o.CreatedAt),
		EndTime:              timefmt.RFC3339Ptr(o.EndTime),
		UpdatedAt:            timefmt.RFC3339(o.UpdatedAt),
	}
	if o.OrderType == workorder.OrderTypeSQLChange {
		hasDDL := o.Attributes.HasDDL
		out.HasDdl = &hasDDL
	}
	if d.Review != nil {
		out.Review = reviewOf(&d.Review.Summary)
	}
	if o.Attributes.Export != nil {
		out.Export = exportOf(o.Attributes.Export)
	}
	return out
}

func stepsOf(steps []workorder.Step) []*model.ApprovalStep {
	out := make([]*model.ApprovalStep, 0, len(steps))
	for i := range steps {
		out = append(out, stepOf(steps[i]))
	}
	return out
}

func stepOf(step workorder.Step) *model.ApprovalStep {
	out := &model.ApprovalStep{
		Scope:                step.Scope,
		Position:             int32(step.Position),
		State:                step.State,
		Actors:               actorsOf(step.Actors),
		DecidedAt:            timefmt.RFC3339Ptr(step.DecidedAt),
		DecidedByDisplayName: step.DecidedByDisplayName,
		Decision:             step.Decision,
		Comment:              step.Comment,
	}
	if step.StagePosition != nil {
		position := int32(*step.StagePosition)
		out.StagePosition = &position
	}
	return out
}

func actorsOf(actors []workorder.Actor) []*model.ApprovalActor {
	out := make([]*model.ApprovalActor, 0, len(actors))
	for i := range actors {
		a := actors[i]
		actor := &model.ApprovalActor{
			UserID:      a.UserID,
			Username:    a.Username,
			DisplayName: a.DisplayName,
		}
		if a.Role != "" {
			role := a.Role
			actor.Role = &role
		}
		out = append(out, actor)
	}
	return out
}

func databasesOf(databases []workorder.Database) []*model.WorkOrderDatabase {
	out := make([]*model.WorkOrderDatabase, 0, len(databases))
	for i := range databases {
		out = append(out, &model.WorkOrderDatabase{
			ID:     databases[i].ID,
			Name:   databases[i].Name,
			Engine: databases[i].Engine,
		})
	}
	return out
}

func primaryDatabaseOf(o *workorder.Order) *model.WorkOrderDatabase {
	if len(o.Attributes.Databases) == 0 {
		return nil
	}
	db := o.Attributes.Databases[0]
	return &model.WorkOrderDatabase{ID: db.ID, Name: db.Name, Engine: db.Engine}
}

func reviewOf(summary *workorder.Summary) *model.ReviewSummary {
	if summary == nil {
		return nil
	}
	hints := summary.Hints
	if hints == nil {
		hints = []string{}
	}
	return &model.ReviewSummary{
		StatementCount: int32(summary.StatementCount),
		FindingCount:   int32(summary.FindingCount),
		BlockingCount:  int32(summary.BlockingCount),
		WarningCount:   int32(summary.WarningCount),
		Hints:          hints,
	}
}

func statementsOf(results []workorder.StatementResult) []*model.PrecheckStatement {
	out := make([]*model.PrecheckStatement, 0, len(results))
	for i := range results {
		r := results[i]
		findings := make([]*model.WorkOrderReviewFinding, 0, len(r.Findings))
		for j := range r.Findings {
			f := r.Findings[j]
			finding := &model.WorkOrderReviewFinding{
				ID:               f.ID,
				StagePosition:    1,
				StatementOrdinal: int32(r.Ordinal),
				StatementKind:    r.Kind,
				Severity:         f.Severity,
				Category:         f.Category,
				RuleCode:         f.RuleCode,
				Title:            f.Title,
				Message:          f.Message,
			}
			if f.Suggestion != "" {
				suggestion := f.Suggestion
				finding.Suggestion = &suggestion
			}
			findings = append(findings, finding)
		}
		out = append(out, &model.PrecheckStatement{
			StatementOrdinal: int32(r.Ordinal),
			StatementKind:    r.Kind,
			Blocked:          r.Blocked,
			Findings:         findings,
		})
	}
	return out
}

func exportOf(artifact *workorder.ExportArtifact) *model.ExportArtifact {
	out := &model.ExportArtifact{
		FileName:  artifact.FileName,
		RowCount:  artifact.RowCount,
		SizeBytes: artifact.SizeBytes,
		CreatedAt: timefmt.RFC3339(artifact.CreatedAt),
	}
	out.ExpiresAt = timefmt.RFC3339Ptr(artifact.ExpiresAt)
	return out
}
