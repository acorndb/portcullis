// Package diagnostics implements the database-scoped SQL performance
// diagnostics surface on /api/v1.
//
// Reads are available to any caller who can query the database; configuration
// and manual snapshots stay behind the admin-only policy operations. All
// collection work is delegated to the existing diagnostics service, so the
// v4 admin surface and this surface share one implementation.
package diagnostics

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/acorndb/portcullis/backend/biz/common/httpapi"
	"github.com/acorndb/portcullis/backend/biz/common/response"
	model "github.com/acorndb/portcullis/backend/biz/model/diagnostics"
	dbvisibility "github.com/acorndb/portcullis/backend/biz/service/dbvisibility"
	bizdiag "github.com/acorndb/portcullis/backend/biz/service/diagnostics"
	bizerr "github.com/acorndb/portcullis/backend/internal/errors"
	diagdomain "github.com/acorndb/portcullis/backend/internal/models/diagnostics"
	"github.com/acorndb/portcullis/backend/pkg/httpbind"
	"github.com/acorndb/portcullis/backend/pkg/httpctx"
	"github.com/acorndb/portcullis/backend/pkg/timefmt"
)

type Handler struct {
	diagnostics *bizdiag.Services
	databases   dbvisibility.CreatedByLister
	catalog     dbvisibility.MemberLister
}

func NewHandler(diagnostics *bizdiag.Services, databases dbvisibility.CreatedByLister, catalog dbvisibility.MemberLister) *Handler {
	return &Handler{diagnostics: diagnostics, databases: databases, catalog: catalog}
}

func actorOf(c *app.RequestContext) diagdomain.Actor {
	id := httpapi.Identity(c)
	if id == nil {
		return diagdomain.Actor{}
	}
	return diagdomain.Actor{
		UserID:         id.UserID,
		Username:       id.Username,
		IsBuiltinAdmin: id.IsBuiltinAdmin,
		Role:           id.Role,
	}
}

// requireQueryable enforces the database scope for the user-facing reads and
// reports foreign ids as 404, matching the database detail surface.
func (h *Handler) requireQueryable(c *app.RequestContext, databaseID int64) bool {
	id := httpapi.Identity(c)
	if id == nil {
		response.WriteProblem(c, http.StatusUnauthorized, "authentication required")
		return false
	}
	if id.HasAdminAccess() {
		return true
	}
	ok, err := dbvisibility.CanQuery(httpctx.From(c), h.catalog, h.databases, id.UserID, databaseID)
	if err != nil {
		response.RespondErr(c, err)
		return false
	}
	if !ok {
		response.RespondErr(c, bizerr.ErrNotFound)
		return false
	}
	return true
}

func parseTimestamp(raw string) (time.Time, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, true
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, false
	}
	return t.UTC(), true
}

func parseTimeQuery(c *app.RequestContext, name string) (time.Time, bool) {
	t, ok := parseTimestamp(string(c.Query(name)))
	if !ok {
		httpapi.Validation(c, "Invalid timestamp format")
	}
	return t, ok
}

// GetDatabaseDiagnosticStatus returns the collection health of one database.
func (h *Handler) GetDatabaseDiagnosticStatus(ctx context.Context, c *app.RequestContext) {
	databaseID, ok := httpapi.IDParam(c, "database_id")
	if !ok {
		return
	}
	if !h.requireQueryable(c, databaseID) {
		return
	}
	cfg, err := h.diagnostics.GetConfig(httpctx.From(c), databaseID)
	if err != nil {
		response.RespondErr(c, err)
		return
	}
	response.WriteSuccess(c, &model.GetDatabaseDiagnosticStatusResponse{Status: statusOf(cfg)})
}

// GetDatabaseDiagnosticsOverview returns the six chart groups and the
// sortable statement table for one time window.
func (h *Handler) GetDatabaseDiagnosticsOverview(ctx context.Context, c *app.RequestContext) {
	databaseID, ok := httpapi.IDParam(c, "database_id")
	if !ok {
		return
	}
	if !h.requireQueryable(c, databaseID) {
		return
	}
	from, ok := parseTimeQuery(c, "from")
	if !ok {
		return
	}
	to, ok := parseTimeQuery(c, "to")
	if !ok {
		return
	}
	compareFrom, ok := parseTimeQuery(c, "compare_from")
	if !ok {
		return
	}
	compareTo, ok := parseTimeQuery(c, "compare_to")
	if !ok {
		return
	}
	var compareFromPtr, compareToPtr *time.Time
	if !compareFrom.IsZero() && !compareTo.IsZero() {
		compareFromPtr = &compareFrom
		compareToPtr = &compareTo
	}
	view, err := h.diagnostics.GetOverview(httpctx.From(c), databaseID, bizdiag.OverviewQuery{
		From:        from,
		To:          to,
		CompareFrom: compareFromPtr,
		CompareTo:   compareToPtr,
		SortBy:      strings.TrimSpace(string(c.Query("sort_by"))),
		Limit:       httpapi.IntQuery(c, "limit", 50),
	})
	if err != nil {
		response.RespondErr(c, err)
		return
	}
	response.WriteSuccess(c, &model.GetDatabaseDiagnosticsOverviewResponse{Overview: overviewOf(view)})
}

// GetDatabaseDiagnosticStatement returns the statement drill-down, including
// the parameterized template and the linked-order before/after comparison.
func (h *Handler) GetDatabaseDiagnosticStatement(ctx context.Context, c *app.RequestContext) {
	databaseID, ok := httpapi.IDParam(c, "database_id")
	if !ok {
		return
	}
	statementID, ok := httpapi.IDParam(c, "statement_id")
	if !ok {
		return
	}
	if !h.requireQueryable(c, databaseID) {
		return
	}
	from, ok := parseTimeQuery(c, "from")
	if !ok {
		return
	}
	to, ok := parseTimeQuery(c, "to")
	if !ok {
		return
	}
	view, err := h.diagnostics.GetStatementDetail(httpctx.From(c), databaseID, statementID, from, to)
	if err != nil {
		response.RespondErr(c, err)
		return
	}
	response.WriteSuccess(c, &model.GetDatabaseDiagnosticStatementResponse{Statement: detailOf(view)})
}

// ConfirmDatabaseDiagnosticOrderLink records a manual statement/order link.
func (h *Handler) ConfirmDatabaseDiagnosticOrderLink(ctx context.Context, c *app.RequestContext) {
	databaseID, ok := httpapi.IDParam(c, "database_id")
	if !ok {
		return
	}
	statementID, ok := httpapi.IDParam(c, "statement_id")
	if !ok {
		return
	}
	if !h.requireQueryable(c, databaseID) {
		return
	}
	var req model.ConfirmDatabaseDiagnosticOrderLinkRequest
	if err := httpbind.JSON(c, &req); err != nil || req.ChangeOrderID <= 0 {
		httpapi.Validation(c, "Invalid request parameters")
		return
	}
	if req.TargetStatementID != nil && *req.TargetStatementID <= 0 {
		httpapi.Validation(c, "Invalid target_statement_id")
		return
	}
	view, err := h.diagnostics.ConfirmOrderLink(
		httpctx.From(c),
		actorOf(c),
		databaseID,
		statementID,
		req.ChangeOrderID,
		req.RelationKind,
		req.TargetStatementID,
	)
	if err != nil {
		response.RespondErr(c, err)
		return
	}
	response.WriteSuccess(c, &model.ConfirmDatabaseDiagnosticOrderLinkResponse{Link: orderLinkOf(view)})
}

// GetDatabaseDiagnosticConfig returns the collection configuration.
func (h *Handler) GetDatabaseDiagnosticConfig(ctx context.Context, c *app.RequestContext) {
	databaseID, ok := httpapi.IDParam(c, "database_id")
	if !ok {
		return
	}
	cfg, err := h.diagnostics.GetConfig(httpctx.From(c), databaseID)
	if err != nil {
		response.RespondErr(c, err)
		return
	}
	response.WriteSuccess(c, &model.GetDatabaseDiagnosticConfigResponse{Config: configOf(cfg)})
}

// UpdateDatabaseDiagnosticConfig replaces the collection configuration.
func (h *Handler) UpdateDatabaseDiagnosticConfig(ctx context.Context, c *app.RequestContext) {
	databaseID, ok := httpapi.IDParam(c, "database_id")
	if !ok {
		return
	}
	version, ok := httpapi.ParseIfMatch(c)
	if !ok {
		return
	}
	var req model.UpdateDatabaseDiagnosticConfigRequest
	if err := httpbind.JSON(c, &req); err != nil {
		httpapi.Validation(c, "Invalid request parameters")
		return
	}
	resume := false
	if req.ResumeFromPause != nil {
		resume = *req.ResumeFromPause
	}
	view, err := h.diagnostics.UpdateConfig(httpctx.From(c), actorOf(c), databaseID, version, diagdomain.UpdateDiagnosticsConfigInput{
		Enabled:         req.Enabled,
		IntervalSeconds: int(req.IntervalSeconds),
		TopN:            int(req.TopN),
		ResumeFromPause: resume,
	})
	if err != nil {
		response.RespondErr(c, err)
		return
	}
	response.WriteSuccess(c, &model.UpdateDatabaseDiagnosticConfigResponse{Config: configOf(view)})
}

// TriggerDatabaseDiagnosticSnapshot runs one manual collection.
func (h *Handler) TriggerDatabaseDiagnosticSnapshot(ctx context.Context, c *app.RequestContext) {
	databaseID, ok := httpapi.IDParam(c, "database_id")
	if !ok {
		return
	}
	view, err := h.diagnostics.TriggerManualSnapshot(httpctx.From(c), actorOf(c), databaseID)
	if err != nil {
		response.RespondErr(c, err)
		return
	}
	response.WriteSuccess(c, &model.TriggerDatabaseDiagnosticSnapshotResponse{Snapshot: snapshotOf(view)})
}

// ---- Projection helpers --------------------------------------------------

func statusOf(v *diagdomain.DatabaseDiagnosticsConfigView) *model.DatabaseDiagnosticStatus {
	return &model.DatabaseDiagnosticStatus{
		DatabaseID:               v.DatabaseID,
		Enabled:                  v.Enabled,
		State:                    v.State,
		ProbeState:               v.LastProbeState,
		LastCollectedAt:          timefmt.RFC3339Ptr(v.LastCollectedAt),
		LastProbeAt:              timefmt.RFC3339Ptr(v.LastProbeAt),
		IntervalSeconds:          int32(v.IntervalSeconds),
		EffectiveIntervalSeconds: int32(v.EffectiveIntervalSeconds),
	}
}

func configOf(v *diagdomain.DatabaseDiagnosticsConfigView) *model.DatabaseDiagnosticConfig {
	return &model.DatabaseDiagnosticConfig{
		DatabaseID:               v.DatabaseID,
		Enabled:                  v.Enabled,
		IntervalSeconds:          int32(v.IntervalSeconds),
		EffectiveIntervalSeconds: int32(v.EffectiveIntervalSeconds),
		TopN:                     int32(v.TopN),
		State:                    v.State,
		LastProbeState:           v.LastProbeState,
		LastProbeAt:              timefmt.RFC3339Ptr(v.LastProbeAt),
		LastCollectedAt:          timefmt.RFC3339Ptr(v.LastCollectedAt),
		ConsecutiveFailures:      int32(v.ConsecutiveFailures),
		PausedReason:             v.PausedReason,
		Version:                  v.Version,
		UpdatedAt:                timefmt.RFC3339(v.UpdatedAt),
	}
}

func snapshotOf(v *diagdomain.DiagnosticsSnapshotSummaryView) *model.DiagnosticSnapshotSummary {
	return &model.DiagnosticSnapshotSummary{
		SnapshotID:     v.SnapshotID,
		DatabaseID:     v.DatabaseID,
		TriggerKind:    v.TriggerKind,
		ProbeState:     v.ProbeState,
		StatementCount: int32(v.StatementCount),
		DurationMs:     int32(v.DurationMS),
		ResetDetected:  v.ResetDetected,
		GapDetected:    v.GapDetected,
		SampledAt:      timefmt.RFC3339(v.SampledAt),
	}
}

func orderLinkOf(v *diagdomain.DiagnosticOrderLinkView) *model.DiagnosticOrderLink {
	return &model.DiagnosticOrderLink{
		ID:                v.ID,
		DatabaseID:        v.DatabaseID,
		StatementID:       v.StatementID,
		TargetStatementID: v.TargetStatementID,
		ChangeOrderID:     v.ChangeOrderID,
		OrderDisplayNo:    v.OrderDisplayNo,
		RelationKind:      v.RelationKind,
		OrderExecutedAt:   timefmt.RFC3339Ptr(v.OrderExecutedAt),
		ConfirmedByUserID: v.ConfirmedByUserID,
		CreatedAt:         timefmt.RFC3339(v.CreatedAt),
	}
}

func statementRowOf(v *diagdomain.DiagnosticsStatementRowView) *model.StatementRow {
	return &model.StatementRow{
		StatementID:                  v.StatementID,
		EngineFingerprint:            v.EngineFingerprint,
		PortcullisFingerprint:        v.PortcullisFingerprint,
		DatabaseOrSchema:             v.DatabaseOrSchema,
		TemplateStatus:               v.TemplateStatus,
		TemplatePreview:              v.TemplatePreview,
		Calls:                        v.Calls,
		TotalExecTimeMs:              v.TotalExecTimeMS,
		AvgExecTimeMs:                v.AvgExecTimeMS,
		RowsExaminedOrSharedBlksRead: v.RowsExaminedOrSharedBlksRead,
		RowsSentOrRowsReturned:       v.RowsSentOrRowsReturned,
		LockTimeMsOrTempBlksWritten:  v.LockTimeMSOrTempBlksWritten,
		ShareOfTotalTime:             v.ShareOfTotalTime,
		CoverageMode:                 v.CoverageMode,
		FirstSeenAt:                  timefmt.RFC3339(v.FirstSeenAt),
		LastSeenAt:                   timefmt.RFC3339(v.LastSeenAt),
	}
}

func overviewOf(v *diagdomain.DiagnosticsOverviewView) *model.DiagnosticsOverview {
	out := &model.DiagnosticsOverview{
		DatabaseID:        v.DatabaseID,
		Engine:            v.Engine,
		CompatibilityMode: v.CompatibilityMode,
		ProbeState:        v.ProbeState,
		State:             v.State,
		CoverageMode:      v.CoverageMode,
		From:              timefmt.RFC3339(v.From),
		To:                timefmt.RFC3339(v.To),
		CompareFrom:       timefmt.RFC3339Ptr(v.CompareFrom),
		CompareTo:         timefmt.RFC3339Ptr(v.CompareTo),
		LastCollectedAt:   timefmt.RFC3339Ptr(v.LastCollectedAt),
		SnapshotCount:     int32(v.SnapshotCount),
		LoadTrend:         make([]*model.LoadBucketPoint, 0, len(v.LoadTrend)),
		TopStatements:     make([]*model.TopStatementItem, 0, len(v.TopStatements)),
		ScatterPoints:     make([]*model.ScatterPoint, 0, len(v.ScatterPoints)),
		Heatmap:           make([]*model.HeatmapSeries, 0, len(v.Heatmap)),
		Regressions:       make([]*model.RegressionItem, 0, len(v.Regressions)),
		NewHighLoad:       make([]*model.NewHighLoadItem, 0, len(v.NewHighLoad)),
		Statements:        make([]*model.StatementRow, 0, len(v.Statements)),
	}
	for _, p := range v.LoadTrend {
		out.LoadTrend = append(out.LoadTrend, &model.LoadBucketPoint{
			BucketStart:     timefmt.RFC3339(p.BucketStart),
			BucketEnd:       timefmt.RFC3339(p.BucketEnd),
			TotalExecTimeMs: p.TotalExecTimeMS,
			Calls:           p.Calls,
			AvgExecTimeMs:   p.AvgExecTimeMS,
			ResetDetected:   p.ResetDetected,
		})
	}
	for _, p := range v.TopStatements {
		out.TopStatements = append(out.TopStatements, &model.TopStatementItem{
			StatementID:       p.StatementID,
			EngineFingerprint: p.EngineFingerprint,
			DatabaseOrSchema:  p.DatabaseOrSchema,
			TemplatePreview:   p.TemplatePreview,
			Calls:             p.Calls,
			TotalExecTimeMs:   p.TotalExecTimeMS,
			AvgExecTimeMs:     p.AvgExecTimeMS,
			ShareOfTotalTime:  p.ShareOfTotalTime,
		})
	}
	for _, p := range v.ScatterPoints {
		out.ScatterPoints = append(out.ScatterPoints, &model.ScatterPoint{
			StatementID:                  p.StatementID,
			EngineFingerprint:            p.EngineFingerprint,
			DatabaseOrSchema:             p.DatabaseOrSchema,
			Calls:                        p.Calls,
			AvgExecTimeMs:                p.AvgExecTimeMS,
			TotalExecTimeMs:              p.TotalExecTimeMS,
			RowsExaminedOrSharedBlksRead: p.RowsExaminedOrSharedBlksRead,
		})
	}
	for _, series := range v.Heatmap {
		hs := &model.HeatmapSeries{
			StatementID:       series.StatementID,
			EngineFingerprint: series.EngineFingerprint,
			DatabaseOrSchema:  series.DatabaseOrSchema,
			Buckets:           make([]*model.HeatmapBucketCell, 0, len(series.Buckets)),
		}
		for _, cell := range series.Buckets {
			hs.Buckets = append(hs.Buckets, &model.HeatmapBucketCell{
				BucketStart:         timefmt.RFC3339(cell.BucketStart),
				TotalExecTimeMs:     cell.TotalExecTimeMS,
				Calls:               cell.Calls,
				UnobservedBelowTopN: cell.UnobservedBelowTopN,
			})
		}
		out.Heatmap = append(out.Heatmap, hs)
	}
	for _, r := range v.Regressions {
		out.Regressions = append(out.Regressions, &model.RegressionItem{
			StatementID:         r.StatementID,
			EngineFingerprint:   r.EngineFingerprint,
			DatabaseOrSchema:    r.DatabaseOrSchema,
			BaselineCalls:       r.BaselineCalls,
			BaselineAvgMs:       r.BaselineAvgMS,
			CurrentCalls:        r.CurrentCalls,
			CurrentAvgMs:        r.CurrentAvgMS,
			DeltaAvgMs:          r.DeltaAvgMS,
			RegressionRatio:     r.RegressionRatio,
			InsufficientSamples: r.InsufficientSamples,
		})
	}
	for _, r := range v.NewHighLoad {
		out.NewHighLoad = append(out.NewHighLoad, &model.NewHighLoadItem{
			StatementID:       r.StatementID,
			EngineFingerprint: r.EngineFingerprint,
			DatabaseOrSchema:  r.DatabaseOrSchema,
			CurrentCalls:      r.CurrentCalls,
			CurrentTotalMs:    r.CurrentTotalMS,
			CurrentAvgMs:      r.CurrentAvgMS,
			UnobservedNote:    r.UnobservedNote,
		})
	}
	for _, s := range v.Statements {
		out.Statements = append(out.Statements, statementRowOf(&s))
	}
	return out
}

func detailOf(v *diagdomain.DiagnosticStatementDetailView) *model.DiagnosticStatementDetail {
	out := &model.DiagnosticStatementDetail{
		StatementID:           v.StatementID,
		DatabaseID:            v.DatabaseID,
		Engine:                v.Engine,
		CompatibilityMode:     v.CompatibilityMode,
		EngineFingerprint:     v.EngineFingerprint,
		PortcullisFingerprint: v.PortcullisFingerprint,
		DatabaseOrSchema:      v.DatabaseOrSchema,
		TemplateStatus:        v.TemplateStatus,
		TemplateSQL:           v.TemplateSQL,
		TemplateNote:          v.TemplateNote,
		CoverageMode:          v.CoverageMode,
		From:                  timefmt.RFC3339(v.From),
		To:                    timefmt.RFC3339(v.To),
		Summary:               statementRowOf(&v.Summary),
		CostUnitNotes:         v.CostUnitNotes,
		TrendSeries:           make([]*model.StatementTrendPoint, 0, len(v.TrendSeries)),
		CostSeries:            make([]*model.StatementCostPoint, 0, len(v.CostSeries)),
		OrderComparison:       orderComparisonOf(&v.OrderComparison),
	}
	for _, p := range v.TrendSeries {
		out.TrendSeries = append(out.TrendSeries, &model.StatementTrendPoint{
			BucketStart:         timefmt.RFC3339(p.BucketStart),
			BucketEnd:           timefmt.RFC3339(p.BucketEnd),
			Calls:               p.Calls,
			AvgExecTimeMs:       p.AvgExecTimeMS,
			TotalExecTimeMs:     p.TotalExecTimeMS,
			ResetDetected:       p.ResetDetected,
			UnobservedBelowTopN: p.UnobservedBelowTopN,
		})
	}
	for _, p := range v.CostSeries {
		out.CostSeries = append(out.CostSeries, &model.StatementCostPoint{
			BucketStart:                  timefmt.RFC3339(p.BucketStart),
			BucketEnd:                    timefmt.RFC3339(p.BucketEnd),
			RowsExaminedOrSharedBlksRead: p.RowsExaminedOrSharedBlksRead,
			RowsSentOrRowsReturned:       p.RowsSentOrRowsReturned,
			LockTimeMsOrTempBlksWritten:  p.LockTimeMSOrTempBlksWritten,
			SharedBlksHit:                p.SharedBlksHit,
		})
	}
	return out
}

func orderComparisonOf(v *diagdomain.DiagnosticsOrderComparisonView) *model.OrderComparison {
	out := &model.OrderComparison{
		LinkedChangeOrderID:     v.LinkedChangeOrderID,
		LinkedOrderDisplayNo:    v.LinkedOrderDisplayNo,
		RelationKind:            v.RelationKind,
		ReferenceExecutedAt:     timefmt.RFC3339Ptr(v.ReferenceExecutedAt),
		InsufficientSamples:     v.InsufficientSamples,
		BeforeWindow:            windowMetricsOf(v.BeforeWindow),
		AfterWindow:             windowMetricsOf(v.AfterWindow),
		CandidateOrdersInWindow: make([]*model.CandidateOrderItem, 0, len(v.CandidateOrdersInWindow)),
	}
	for _, o := range v.CandidateOrdersInWindow {
		out.CandidateOrdersInWindow = append(out.CandidateOrdersInWindow, &model.CandidateOrderItem{
			ChangeOrderID:   o.ChangeOrderID,
			DisplayNo:       o.DisplayNo,
			Title:           o.Title,
			State:           o.State,
			ExecutedAt:      timefmt.RFC3339(o.ExecutedAt),
			RelationHint:    o.RelationHint,
			ConfirmedLinkID: o.ConfirmedLinkID,
		})
	}
	return out
}

func windowMetricsOf(v *diagdomain.DiagnosticsWindowMetricsView) *model.WindowMetrics {
	if v == nil {
		return nil
	}
	return &model.WindowMetrics{
		From:            timefmt.RFC3339(v.From),
		To:              timefmt.RFC3339(v.To),
		BucketCount:     int32(v.BucketCount),
		Calls:           v.Calls,
		TotalExecTimeMs: v.TotalExecTimeMS,
		AvgExecTimeMs:   v.AvgExecTimeMS,
	}
}
