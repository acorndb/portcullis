package assistant

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/acorndb/portcullis/backend/biz/service/workorders"
	bizerr "github.com/acorndb/portcullis/backend/internal/errors"
	assistantmodel "github.com/acorndb/portcullis/backend/internal/models/assistant"
	"github.com/acorndb/portcullis/backend/internal/models/workorder"
)

// SubmittedOrderView is the committed work order returned to the frontend.
type SubmittedOrderView struct {
	ID            int64  `json:"id"`
	DisplayNumber string `json:"display_number"`
	State         string `json:"state"`
}

// PrecheckDraft starts the v1 deterministic precheck for a work-order-backed draft.
func (s *Service) PrecheckDraft(ctx context.Context, actor assistantmodel.Actor, in PrecheckDraftInput) (*assistantmodel.PrecheckDraftResult, error) {
	sess, err := s.loadOwnedSession(ctx, actor.UserID, in.SessionID)
	if err != nil {
		return nil, err
	}
	draft, err := s.findDraft(ctx, sess, actor, in.DraftID)
	if err != nil {
		return nil, err
	}
	if draft.RiskCategory == "read_only" {
		return nil, bizerr.Validation("只读 SELECT 草稿不需要预检，请到查询台执行")
	}
	if in.Revision != draft.Revision || !strings.EqualFold(strings.TrimSpace(in.SQLHMAC), draft.SQLHMAC) {
		return nil, bizerr.AssistantDraftRevisionStale("draft_revision_or_hmac_mismatch")
	}
	if s.workOrders == nil {
		return nil, bizerr.InvalidState("工单服务未配置，暂时无法预检")
	}
	run, _, err := s.workOrders.Precheck(ctx, callerOf(actor), draft.ID, draft.SQLText)
	if err != nil {
		return nil, err
	}
	updated := *draft
	updated.EphemeralRunID = &run.ID
	updated.UpdatedAt = s.now().UTC().Format(time.RFC3339)
	updated.SubmissionState = "precheck_ready"
	if run.Summary.BlockingCount > 0 {
		updated.SubmissionState = "precheck_blocked"
	}
	return &assistantmodel.PrecheckDraftResult{
		Draft:          updated,
		EphemeralRunID: run.ID,
		ResultRef:      fmt.Sprintf("/work-orders/%d/prechecks/%d", draft.ID, run.ID),
	}, nil
}

// SubmitDraftOrder submits the work-order-backed draft through the v1 pipeline.
func (s *Service) SubmitDraftOrder(ctx context.Context, actor assistantmodel.Actor, in SubmitDraftOrderInput) (*SubmittedOrderView, error) {
	sess, err := s.loadOwnedSession(ctx, actor.UserID, in.SessionID)
	if err != nil {
		return nil, err
	}
	draft, err := s.findDraft(ctx, sess, actor, in.DraftID)
	if err != nil {
		return nil, err
	}
	if draft.RiskCategory == "read_only" {
		return nil, bizerr.Validation("只读 SELECT 草稿不能提交为变更工单")
	}
	if in.Revision != draft.Revision || !strings.EqualFold(strings.TrimSpace(in.SQLHMAC), draft.SQLHMAC) {
		return nil, bizerr.AssistantDraftRevisionStale("draft_revision_or_hmac_mismatch")
	}
	if s.workOrders == nil {
		return nil, bizerr.InvalidState("工单服务未配置，暂时无法提交")
	}
	detail, err := s.workOrders.Get(ctx, callerOf(actor), draft.ID)
	if err != nil {
		return nil, err
	}
	if !precheckBound(detail.Order.Attributes.PrecheckIDs, in.RunID) {
		return nil, bizerr.AssistantDraftRevisionStale("precheck_run_not_bound_to_draft")
	}
	if err := s.applySubmissionMetadata(ctx, actor, detail.Order, in); err != nil {
		return nil, err
	}
	submitted, err := s.workOrders.Submit(ctx, callerOf(actor), draft.ID)
	if err != nil {
		return nil, err
	}
	display := ""
	if submitted.Order.DisplayNumber != nil {
		display = *submitted.Order.DisplayNumber
	}
	return &SubmittedOrderView{ID: submitted.Order.ID, DisplayNumber: display, State: submitted.Order.State}, nil
}

func (s *Service) findDraft(ctx context.Context, sess *assistantmodel.SessionModel, actor assistantmodel.Actor, draftID int64) (*assistantmodel.SQLDraftView, error) {
	rows, err := s.repo.ListMessages(ctx, sess.ID, actor.UserID)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		draft, derr := s.openDraft(&rows[i])
		if derr != nil || draft == nil {
			continue
		}
		if draft.ID == draftID {
			return draft, nil
		}
	}
	return nil, bizerr.NotFound()
}

func precheckBound(ids []int64, runID int64) bool {
	if len(ids) == 0 {
		return false
	}
	return ids[len(ids)-1] == runID
}

// applySubmissionMetadata carries the confirmation dialog fields (title,
// description, schedule) into the work-order draft before submission.
func (s *Service) applySubmissionMetadata(ctx context.Context, actor assistantmodel.Actor, order *workorder.Order, in SubmitDraftOrderInput) error {
	reason := strings.TrimSpace(in.Title)
	if in.Description != nil && strings.TrimSpace(*in.Description) != "" {
		if reason != "" {
			reason += "\n\n"
		}
		reason += strings.TrimSpace(*in.Description)
	}
	scheduled := ""
	if in.RequestedScheduledFor != nil {
		scheduled = in.RequestedScheduledFor.UTC().Format(time.RFC3339)
	}
	if reason == order.Reason && scheduled == order.Attributes.ScheduledAt {
		return nil
	}
	var databaseID int64
	if len(order.Attributes.Databases) > 0 {
		databaseID = order.Attributes.Databases[0].ID
	}
	_, err := s.workOrders.UpdateDraft(ctx, callerOf(actor), order.ID, workorders.CreateInput{
		OrderType:   order.OrderType,
		DatabaseID:  databaseID,
		Reason:      reason,
		SQLText:     order.Attributes.SQLText,
		ScheduledAt: scheduled,
	}, order.Version)
	return err
}
