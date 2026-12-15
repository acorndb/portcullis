// Package home implements the /api/v1 home aggregation endpoint.
package home

import (
	"context"
	"net/http"
	"time"

	"github.com/cloudwego/hertz/pkg/app"

	"github.com/acorndb/portcullis/backend/biz/common/response"
	model "github.com/acorndb/portcullis/backend/biz/model/home"
	homesvc "github.com/acorndb/portcullis/backend/biz/service/home"
	workordersvc "github.com/acorndb/portcullis/backend/biz/service/workorders"
	session "github.com/acorndb/portcullis/backend/internal/session"
	"github.com/acorndb/portcullis/backend/pkg/httpctx"
)

// Handler serves the /api/v1 home endpoint.
type Handler struct {
	home *homesvc.Service
}

// NewHandler binds the home service.
func NewHandler(home *homesvc.Service) *Handler {
	return &Handler{home: home}
}

// GetHome returns the caller's counters, pending-execution orders, grants and
// recent orders.
func (h *Handler) GetHome(ctx context.Context, c *app.RequestContext) {
	identity := session.FromContext(httpctx.From(c))
	if identity == nil {
		response.WriteProblem(c, http.StatusUnauthorized, "authentication required")
		return
	}
	view, err := h.home.Home(httpctx.From(c), workordersvc.Caller{
		UserID:  identity.UserID,
		IsAdmin: identity.HasAdminAccess(),
	})
	if err != nil {
		response.RespondErr(c, err)
		return
	}
	resp := &model.GetHomeResponse{
		PendingApprovalCount:   view.PendingApprovalCount,
		PendingExecutionCount:  view.PendingExecutionCount,
		PendingExecutionOrders: ordersOf(view.PendingExecutionOrders),
		MyGrants:               grantsOf(view.MyGrants),
		RecentOrders:           ordersOf(view.RecentOrders),
	}
	response.WriteSuccess(c, resp)
}

func ordersOf(items []homesvc.OrderView) []*model.HomeOrder {
	out := make([]*model.HomeOrder, 0, len(items))
	for i := range items {
		item := &items[i]
		row := &model.HomeOrder{
			ID:            item.ID,
			DisplayNumber: item.DisplayNumber,
			OrderType:     item.OrderType,
			SQLKind:       item.SQLKind,
			State:         item.State,
			CreatedAt:     item.CreatedAt.Format(time.RFC3339Nano),
			UpdatedAt:     item.UpdatedAt.Format(time.RFC3339Nano),
		}
		if item.PrimaryDatabase != nil {
			row.PrimaryDatabase = &model.HomeDatabase{
				ID:     item.PrimaryDatabase.ID,
				Name:   item.PrimaryDatabase.Name,
				Engine: item.PrimaryDatabase.Engine,
			}
		}
		out = append(out, row)
	}
	return out
}

func grantsOf(items []homesvc.GrantView) []*model.HomeGrant {
	out := make([]*model.HomeGrant, 0, len(items))
	for _, item := range items {
		out = append(out, &model.HomeGrant{
			DatabaseID: item.DatabaseID,
			Name:       item.Name,
			Engine:     item.Engine,
			Source:     item.Source,
			GrantedAt:  item.GrantedAt.Format(time.RFC3339Nano),
			CanQuery:   item.CanQuery,
		})
	}
	return out
}
