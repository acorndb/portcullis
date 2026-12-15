// Package home implements the /api/v1 home aggregation: pending-work counters,
// the caller's pending-execution orders, recent orders and query grants. It
// composes the work-order and catalog reads instead of introducing a second
// source of truth.
package home

import (
	"context"
	"time"

	catalogsvc "github.com/acorndb/portcullis/backend/biz/service/catalog"
	databaseapp "github.com/acorndb/portcullis/backend/biz/service/database"
	workordersvc "github.com/acorndb/portcullis/backend/biz/service/workorders"
	workorder "github.com/acorndb/portcullis/backend/internal/models/workorder"
)

const listLimit = 5

// Service composes the home reads.
type Service struct {
	workOrders *workordersvc.Service
	catalog    *catalogsvc.Service
	databases  *databaseapp.Reader
}

// New builds the home service over the work-order, catalog and database
// services.
func New(workOrders *workordersvc.Service, catalog *catalogsvc.Service, databases *databaseapp.Reader) *Service {
	return &Service{workOrders: workOrders, catalog: catalog, databases: databases}
}

// DatabaseView is the database snapshot carried by an order.
type DatabaseView struct {
	ID     int64
	Name   string
	Engine string
}

// OrderView is one home order row.
type OrderView struct {
	ID              int64
	DisplayNumber   *string
	OrderType       string
	SQLKind         *string
	State           string
	PrimaryDatabase *DatabaseView
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// GrantView is one of the caller's query grants.
type GrantView struct {
	DatabaseID int64
	Name       string
	Engine     string
	Source     string
	GrantedAt  time.Time
	CanQuery   bool
}

// View is the aggregated home payload.
type View struct {
	PendingApprovalCount   int32
	PendingExecutionCount  int32
	PendingExecutionOrders []OrderView
	MyGrants               []GrantView
	RecentOrders           []OrderView
}

// Home returns the caller's home aggregation.
func (s *Service) Home(ctx context.Context, caller workordersvc.Caller) (*View, error) {
	counts, err := s.workOrders.Summary(ctx, caller)
	if err != nil {
		return nil, err
	}
	pending, _, err := s.workOrders.List(ctx, caller, workorder.ListFilter{
		Scope: "mine", State: "pending_execution", Limit: listLimit,
	})
	if err != nil {
		return nil, err
	}
	recent, _, err := s.workOrders.List(ctx, caller, workorder.ListFilter{
		Scope: "mine", Sort: "recent", Limit: listLimit,
	})
	if err != nil {
		return nil, err
	}
	grants, err := s.grants(ctx, caller.UserID)
	if err != nil {
		return nil, err
	}
	return &View{
		PendingApprovalCount:   counts.PendingApproval,
		PendingExecutionCount:  counts.PendingExecution,
		PendingExecutionOrders: orderViewsOf(pending),
		MyGrants:               grants,
		RecentOrders:           orderViewsOf(recent),
	}, nil
}

// grants lists the caller's query memberships and resolves the database
// name/engine from the catalog in one scoped read.
func (s *Service) grants(ctx context.Context, userID int64) ([]GrantView, error) {
	memberships, err := s.catalog.Memberships(ctx, userID, listLimit)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(memberships))
	for _, membership := range memberships {
		ids = append(ids, membership.DatabaseID)
	}
	byID := make(map[int64]databaseapp.View, len(ids))
	if len(ids) > 0 {
		rows, _, err := s.databases.ListScoped(ctx, ids, "", len(ids), "")
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			byID[row.ID] = row
		}
	}
	out := make([]GrantView, 0, len(memberships))
	for _, membership := range memberships {
		database := byID[membership.DatabaseID]
		out = append(out, GrantView{
			DatabaseID: membership.DatabaseID,
			Name:       database.Name,
			Engine:     database.Engine,
			Source:     membership.Source,
			GrantedAt:  membership.GrantedAt,
			CanQuery:   membership.CanQuery,
		})
	}
	return out, nil
}

func orderViewsOf(items []workordersvc.ListItem) []OrderView {
	out := make([]OrderView, 0, len(items))
	for i := range items {
		out = append(out, orderViewOf(&items[i].Order))
	}
	return out
}

func orderViewOf(o *workorder.Order) OrderView {
	view := OrderView{
		ID:            o.ID,
		DisplayNumber: o.DisplayNumber,
		OrderType:     o.OrderType,
		SQLKind:       o.SQLKind,
		State:         o.State,
		CreatedAt:     o.CreatedAt,
		UpdatedAt:     o.UpdatedAt,
	}
	if len(o.Attributes.Databases) > 0 {
		first := o.Attributes.Databases[0]
		view.PrimaryDatabase = &DatabaseView{ID: first.ID, Name: first.Name, Engine: first.Engine}
	}
	return view
}
