package workorder

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/acorndb/portcullis/backend/pkg/dbtx"
	"github.com/acorndb/portcullis/backend/pkg/pagecursor"
	"github.com/acorndb/portcullis/backend/pkg/ptr"
)

// Repository owns every statement behind the work-order domain (MySQL metadata
// store). Business rules stay in the service; the repository only executes the
// commanded reads and writes inside the caller's transaction boundaries.
type Repository struct {
	db *gorm.DB
}

// NewRepository binds the work-order repository to the metadata MySQL handle.
func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

type orderRecord struct {
	ID                   int64      `gorm:"column:id;primaryKey"`
	DisplayNumber        *string    `gorm:"column:display_number"`
	OrderType            string     `gorm:"column:order_type"`
	State                string     `gorm:"column:state"`
	Reason               *string    `gorm:"column:reason"`
	SubmitterUserID      int64      `gorm:"column:submitter_user_id_snapshot"`
	SubmitterUsername    *string    `gorm:"column:submitter_username_snapshot"`
	SubmitterDisplayName *string    `gorm:"column:submitter_display_name_snapshot"`
	FlowID               *string    `gorm:"column:flow_id_snapshot"`
	SourceOrderID        *int64     `gorm:"column:source_work_order_id"`
	Attributes           string     `gorm:"column:attributes"`
	PrimaryDatabaseID    *int64     `gorm:"column:primary_database_id;->"`
	SQLKind              *string    `gorm:"column:sql_kind;->"`
	Version              int64      `gorm:"column:version"`
	CreateTime           time.Time  `gorm:"column:create_time"`
	UpdateTime           time.Time  `gorm:"column:update_time"`
	EndTime              *time.Time `gorm:"column:end_time"`
}

func (orderRecord) TableName() string { return "t_work_orders" }

type stepRecord struct {
	ID                   int64      `gorm:"column:id;primaryKey"`
	WorkOrderID          int64      `gorm:"column:work_order_id"`
	Scope                string     `gorm:"column:scope"`
	StagePosition        *int       `gorm:"column:stage_position"`
	Position             int        `gorm:"column:position"`
	State                string     `gorm:"column:state"`
	DecidedAt            *time.Time `gorm:"column:decided_at"`
	DecidedByUserID      *int64     `gorm:"column:decided_by_user_id_snapshot"`
	DecidedByUsername    *string    `gorm:"column:decided_by_username_snapshot"`
	DecidedByDisplayName *string    `gorm:"column:decided_by_display_name_snapshot"`
	Decision             *string    `gorm:"column:decision"`
	Comment              *string    `gorm:"column:comment"`
	ActiveKey            *string    `gorm:"column:active_key;->"`
}

func (stepRecord) TableName() string { return "t_work_order_approval_steps" }

type actorRecord struct {
	ID                     int64   `gorm:"column:id;primaryKey"`
	StepID                 int64   `gorm:"column:step_id"`
	ReviewerUserID         int64   `gorm:"column:reviewer_user_id_snapshot"`
	Username               *string `gorm:"column:username_snapshot"`
	DisplayName            *string `gorm:"column:display_name_snapshot"`
	Role                   *string `gorm:"column:actor_role"`
	IsBuiltinAdminSnapshot bool    `gorm:"column:is_builtin_admin_snapshot"`
}

func (actorRecord) TableName() string { return "t_work_order_approval_actors" }

type precheckRecord struct {
	ID             int64     `gorm:"column:id;primaryKey"`
	WorkOrderID    int64     `gorm:"column:work_order_id"`
	SQLHash        string    `gorm:"column:sql_hash"`
	StatementCount int       `gorm:"column:statement_count"`
	FindingCount   int       `gorm:"column:finding_count"`
	BlockingCount  int       `gorm:"column:blocking_count"`
	WarningCount   int       `gorm:"column:warning_count"`
	Hints          string    `gorm:"column:hints"`
	Results        string    `gorm:"column:results"`
	Frozen         bool      `gorm:"column:frozen"`
	CreatedAt      time.Time `gorm:"column:created_at"`
}

func (precheckRecord) TableName() string { return "t_sql_ticket_precheck" }

// CreateOrder inserts one order row and reads back the assigned id.
func (r *Repository) CreateOrder(ctx context.Context, o *Order) error {
	rec := recordOf(o)
	if err := r.db.WithContext(ctx).Create(&rec).Error; err != nil {
		return fmt.Errorf("create work order: %w", err)
	}
	o.ID = rec.ID
	return nil
}

// GetOrder loads one order by id.
func (r *Repository) GetOrder(ctx context.Context, id int64) (*Order, error) {
	var rec orderRecord
	if err := r.db.WithContext(ctx).Where("id = ?", id).First(&rec).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("read work order: %w", err)
	}
	return orderOf(&rec)
}

// ListOrders pages the caller's own orders or the orders waiting for their
// approval, ordered newest first.
func (r *Repository) ListOrders(ctx context.Context, f ListFilter) ([]Order, *string, error) {
	query := r.db.WithContext(ctx).Model(&orderRecord{})
	switch f.Scope {
	case "approvals":
		query = query.Where(`exists (
			select 1 from t_work_order_approval_steps s
			join t_work_order_approval_actors a on a.step_id = s.id
			where s.work_order_id = t_work_orders.id
			  and s.state = 'pending'
			  and a.reviewer_user_id_snapshot = ?)`, f.UserID)
	default:
		query = query.Where(`submitter_user_id_snapshot = ?`, f.UserID)
	}
	if f.OrderType != "" {
		query = query.Where("order_type = ?", f.OrderType)
	}
	if f.State != "" {
		query = query.Where("state = ?", f.State)
	}
	if f.SQLKind != "" {
		query = query.Where("sql_kind = ?", f.SQLKind)
	}
	if f.DatabaseID != 0 {
		query = query.Where("primary_database_id = ?", f.DatabaseID)
	}
	if f.Keyword != "" {
		query = query.Where("display_number like ?", "%"+f.Keyword+"%")
	}
	sortColumn := "create_time"
	if f.Sort == "recent" {
		sortColumn = "update_time"
	}
	if f.After != "" {
		at, id, err := pagecursor.DecodeInt(f.After)
		if err != nil {
			return nil, nil, ErrNotFound
		}
		query = query.Where("("+sortColumn+", id) < (?, ?)", at.UTC(), id)
	}
	var rows []orderRecord
	if err := query.Order(sortColumn + " desc, id desc").Limit(f.Limit + 1).Find(&rows).Error; err != nil {
		return nil, nil, fmt.Errorf("list work orders: %w", err)
	}
	var next *string
	if len(rows) > f.Limit {
		rows = rows[:f.Limit]
		last := rows[len(rows)-1]
		cursorAt := last.CreateTime
		if sortColumn == "update_time" {
			cursorAt = last.UpdateTime
		}
		cursor := pagecursor.EncodeInt(cursorAt, last.ID)
		next = &cursor
	}
	out := make([]Order, 0, len(rows))
	for i := range rows {
		order, err := orderOf(&rows[i])
		if err != nil {
			return nil, nil, err
		}
		out = append(out, *order)
	}
	return out, next, nil
}

// SaveDraftWithPrecheck replaces the editable content of a draft and, when
// provided, inserts the precheck run in the same transaction. The row must
// still be a draft owned by the caller.
func (r *Repository) SaveDraftWithPrecheck(ctx context.Context, o *Order, expectVersion int64, p *Precheck) error {
	attrs, err := json.Marshal(o.Attributes)
	if err != nil {
		return fmt.Errorf("encode work order attributes: %w", err)
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if p != nil {
			if err := insertPrecheckTx(tx, p); err != nil {
				return err
			}
		}
		res := tx.Model(&orderRecord{}).
			Where("id = ? and state = ? and submitter_user_id_snapshot = ? and version = ?",
				o.ID, StateDraft, o.SubmitterUserID, expectVersion).
			Updates(map[string]any{
				"order_type":  o.OrderType,
				"reason":      ptr.NonZero(o.Reason),
				"attributes":  string(attrs),
				"update_time": o.UpdatedAt,
				"version":     gorm.Expr("version + 1"),
			})
		if res.Error != nil {
			return fmt.Errorf("save work order draft: %w", res.Error)
		}
		if res.RowsAffected == 0 {
			return ErrConflict
		}
		o.Version = expectVersion + 1
		return nil
	})
}

// DeleteDraft removes a draft owned by the caller.
func (r *Repository) DeleteDraft(ctx context.Context, id, submitterUserID int64) error {
	res := r.db.WithContext(ctx).
		Where("id = ? and state = ? and submitter_user_id_snapshot = ?", id, StateDraft, submitterUserID).
		Delete(&orderRecord{})
	if res.Error != nil {
		return fmt.Errorf("delete work order draft: %w", res.Error)
	}
	if res.RowsAffected == 0 {
		return ErrConflict
	}
	return nil
}

// SubmitDraft transitions a draft to pending_approval, inserts the frozen
// precheck run and the approval chain in one transaction. A display-number
// collision returns ErrDuplicateNumber so the service can retry with a fresh
// number.
func (r *Repository) SubmitDraft(ctx context.Context, o *Order, steps []Step, p *Precheck) error {
	attrs, err := json.Marshal(o.Attributes)
	if err != nil {
		return fmt.Errorf("encode work order attributes: %w", err)
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if p != nil {
			if err := insertPrecheckTx(tx, p); err != nil {
				return err
			}
		}
		res := tx.Model(&orderRecord{}).
			Where("id = ? and state = ? and version = ?", o.ID, StateDraft, o.Version).
			Updates(map[string]any{
				"display_number": o.DisplayNumber,
				"state":          o.State,
				"reason":         ptr.NonZero(o.Reason),
				"attributes":     string(attrs),
				"update_time":    o.UpdatedAt,
				"version":        gorm.Expr("version + 1"),
			})
		if res.Error != nil {
			if dbtx.IsUniqueViolation(res.Error) {
				return ErrDuplicateNumber
			}
			return fmt.Errorf("submit work order: %w", res.Error)
		}
		if res.RowsAffected == 0 {
			return ErrConflict
		}
		for i := range steps {
			if err := insertStepTx(tx, o.ID, &steps[i]); err != nil {
				return err
			}
		}
		o.Version++
		return nil
	})
}

func insertStepTx(tx *gorm.DB, orderID int64, step *Step) error {
	rec := stepRecord{
		ID:            step.ID,
		WorkOrderID:   orderID,
		Scope:         step.Scope,
		StagePosition: step.StagePosition,
		Position:      step.Position,
		State:         step.State,
	}
	if err := tx.Create(&rec).Error; err != nil {
		return fmt.Errorf("insert approval step: %w", err)
	}
	step.ID = rec.ID
	for i := range step.Actors {
		a := &step.Actors[i]
		actor := actorRecord{
			StepID:         step.ID,
			ReviewerUserID: a.UserID,
			Username:       ptr.NonZero(a.Username),
			DisplayName:    ptr.NonZero(a.DisplayName),
			Role:           ptr.NonZero(a.Role),
		}
		if err := tx.Create(&actor).Error; err != nil {
			return fmt.Errorf("insert approval actor: %w", err)
		}
	}
	return nil
}

// Steps loads the approval chain of one order with its frozen actors.
func (r *Repository) Steps(ctx context.Context, orderID int64) ([]Step, error) {
	var rows []stepRecord
	if err := r.db.WithContext(ctx).Where("work_order_id = ?", orderID).
		Order("position asc, stage_position asc").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("read approval steps: %w", err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	ids := make([]int64, 0, len(rows))
	for i := range rows {
		ids = append(ids, rows[i].ID)
	}
	actors, err := r.actorsByStep(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]Step, 0, len(rows))
	for i := range rows {
		step := stepOf(&rows[i])
		step.Actors = actors[rows[i].ID]
		out = append(out, *step)
	}
	return out, nil
}

// StepsForOrders loads the approval chains of a page of orders in one query.
func (r *Repository) StepsForOrders(ctx context.Context, orderIDs []int64) (map[int64][]Step, error) {
	out := make(map[int64][]Step, len(orderIDs))
	if len(orderIDs) == 0 {
		return out, nil
	}
	var rows []stepRecord
	if err := r.db.WithContext(ctx).Where("work_order_id in ?", orderIDs).
		Order("work_order_id asc, position asc, stage_position asc").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("read approval steps: %w", err)
	}
	if len(rows) == 0 {
		return out, nil
	}
	ids := make([]int64, 0, len(rows))
	for i := range rows {
		ids = append(ids, rows[i].ID)
	}
	actors, err := r.actorsByStep(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		step := stepOf(&rows[i])
		step.Actors = actors[rows[i].ID]
		out[rows[i].WorkOrderID] = append(out[rows[i].WorkOrderID], *step)
	}
	return out, nil
}

func (r *Repository) actorsByStep(ctx context.Context, stepIDs []int64) (map[int64][]Actor, error) {
	var rows []actorRecord
	if err := r.db.WithContext(ctx).Where("step_id in ?", stepIDs).Order("id asc").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("read approval actors: %w", err)
	}
	out := make(map[int64][]Actor, len(stepIDs))
	for i := range rows {
		out[rows[i].StepID] = append(out[rows[i].StepID], actorOf(&rows[i]))
	}
	return out, nil
}

// ApplyApproval records one decision and moves the order state in the same
// transaction. nextState is empty when the order stays pending_approval.
func (r *Repository) ApplyApproval(ctx context.Context, orderID, stepID int64, decision, comment string,
	by Actor, now time.Time, nextState string, endTime *time.Time) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&stepRecord{}).
			Where("id = ? and work_order_id = ? and state = ?", stepID, orderID, StepPending).
			Updates(map[string]any{
				"state":                            decision,
				"decision":                         decision,
				"comment":                          ptr.NonZero(comment),
				"decided_at":                       now,
				"decided_by_user_id_snapshot":      by.UserID,
				"decided_by_username_snapshot":     by.Username,
				"decided_by_display_name_snapshot": by.DisplayName,
			})
		if res.Error != nil {
			return fmt.Errorf("record approval decision: %w", res.Error)
		}
		if res.RowsAffected == 0 {
			return ErrConflict
		}
		updates := map[string]any{"update_time": now, "version": gorm.Expr("version + 1")}
		if nextState != "" {
			updates["state"] = nextState
		}
		if endTime != nil {
			updates["end_time"] = endTime
		}
		if err := tx.Model(&orderRecord{}).Where("id = ?", orderID).Updates(updates).Error; err != nil {
			return fmt.Errorf("advance work order state: %w", err)
		}
		return nil
	})
}

// InsertPrecheck stores one precheck run.
func (r *Repository) InsertPrecheck(ctx context.Context, p *Precheck) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return insertPrecheckTx(tx, p)
	})
}

func insertPrecheckTx(tx *gorm.DB, p *Precheck) error {
	hints, err := json.Marshal(p.Summary.Hints)
	if err != nil {
		return fmt.Errorf("encode precheck hints: %w", err)
	}
	results, err := json.Marshal(p.Statements)
	if err != nil {
		return fmt.Errorf("encode precheck results: %w", err)
	}
	rec := precheckRecord{
		ID:             p.ID,
		WorkOrderID:    p.OrderID,
		SQLHash:        p.SQLHash,
		StatementCount: p.Summary.StatementCount,
		FindingCount:   p.Summary.FindingCount,
		BlockingCount:  p.Summary.BlockingCount,
		WarningCount:   p.Summary.WarningCount,
		Hints:          string(hints),
		Results:        string(results),
		Frozen:         p.Frozen,
		CreatedAt:      p.CreatedAt,
	}
	if err := tx.Create(&rec).Error; err != nil {
		return fmt.Errorf("insert precheck: %w", err)
	}
	p.ID = rec.ID
	return nil
}

// GetPrechecks loads the runs referenced by an order's precheck_ids, preserving
// the stored order. Rows that no longer exist are skipped rather than failing
// the whole read.
func (r *Repository) GetPrechecks(ctx context.Context, ids []int64) ([]Precheck, error) {
	out := make([]Precheck, 0, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []precheckRecord
	if err := r.db.WithContext(ctx).Where("id in ?", ids).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("read prechecks: %w", err)
	}
	byID := make(map[int64]*precheckRecord, len(rows))
	for i := range rows {
		byID[rows[i].ID] = &rows[i]
	}
	for _, id := range ids {
		rec, ok := byID[id]
		if !ok {
			continue
		}
		run, err := precheckOf(rec)
		if err != nil {
			return nil, err
		}
		out = append(out, *run)
	}
	return out, nil
}

// GetPrecheckSummary loads one precheck run without its per-statement results;
// the detail page only needs the aggregate.
func (r *Repository) GetPrecheckSummary(ctx context.Context, id int64) (*Precheck, error) {
	var rec precheckRecord
	err := r.db.WithContext(ctx).
		Select("id, work_order_id, sql_hash, statement_count, finding_count, blocking_count, warning_count, hints, frozen, created_at").
		Where("id = ?", id).First(&rec).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("read precheck summary: %w", err)
	}
	return precheckOf(&rec)
}

// SummaryCounts returns the caller's pending approval and pending execution
// counts for the home page.
func (r *Repository) SummaryCounts(ctx context.Context, userID int64) (int32, int32, error) {
	var approval int64
	err := r.db.WithContext(ctx).Table("t_work_order_approval_steps AS s").
		Joins("JOIN t_work_order_approval_actors AS a ON a.step_id = s.id").
		Where("s.state = ? AND a.reviewer_user_id_snapshot = ?", StepPending, userID).
		Select("count(distinct s.work_order_id)").
		Scan(&approval).Error
	if err != nil {
		return 0, 0, fmt.Errorf("count pending approvals: %w", err)
	}
	var execution int64
	err = r.db.WithContext(ctx).Model(&orderRecord{}).
		Where("submitter_user_id_snapshot = ? AND state = ?", userID, StatePendingExecution).
		Count(&execution).Error
	if err != nil {
		return 0, 0, fmt.Errorf("count pending execution: %w", err)
	}
	return int32(approval), int32(execution), nil
}

// DatabaseOwners returns the owner (falling back to creator) rows of one
// database; they are the L1 approval candidates.
func (r *Repository) DatabaseOwners(ctx context.Context, databaseID int64) ([]Actor, error) {
	var rows []struct {
		UserID      int64   `gorm:"column:user_id"`
		Username    *string `gorm:"column:username_snapshot"`
		DisplayName *string `gorm:"column:display_name_snapshot"`
		Source      string  `gorm:"column:source"`
	}
	err := r.db.WithContext(ctx).Table("t_database_members").
		Select("user_id, username_snapshot, display_name_snapshot, source").
		Where("database_id = ? and source in ?", databaseID, []string{"owner", "creator"}).
		Order("case source when 'owner' then 0 else 1 end, created_at asc").
		Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("read database owners: %w", err)
	}
	out := make([]Actor, 0, len(rows))
	for i := range rows {
		out = append(out, Actor{
			UserID:      rows[i].UserID,
			Username:    ptr.Deref(rows[i].Username),
			DisplayName: ptr.Deref(rows[i].DisplayName),
			Role:        ActorRoleOwner,
		})
	}
	return out, nil
}

func recordOf(o *Order) orderRecord {
	attrs, _ := json.Marshal(o.Attributes)
	return orderRecord{
		ID:                   o.ID,
		DisplayNumber:        o.DisplayNumber,
		OrderType:            o.OrderType,
		State:                o.State,
		Reason:               ptr.NonZero(o.Reason),
		SubmitterUserID:      o.SubmitterUserID,
		SubmitterUsername:    ptr.NonZero(o.SubmitterUsername),
		SubmitterDisplayName: ptr.NonZero(o.SubmitterDisplayName),
		FlowID:               o.FlowID,
		SourceOrderID:        o.SourceOrderID,
		Attributes:           string(attrs),
		Version:              o.Version,
		CreateTime:           o.CreatedAt,
		UpdateTime:           o.UpdatedAt,
		EndTime:              o.EndTime,
	}
}

func orderOf(rec *orderRecord) (*Order, error) {
	var attrs Attributes
	if rec.Attributes != "" {
		if err := json.Unmarshal([]byte(rec.Attributes), &attrs); err != nil {
			return nil, fmt.Errorf("decode work order attributes: %w", err)
		}
	}
	return &Order{
		ID:                   rec.ID,
		DisplayNumber:        rec.DisplayNumber,
		OrderType:            rec.OrderType,
		State:                rec.State,
		Reason:               ptr.Deref(rec.Reason),
		SubmitterUserID:      rec.SubmitterUserID,
		SubmitterUsername:    ptr.Deref(rec.SubmitterUsername),
		SubmitterDisplayName: ptr.Deref(rec.SubmitterDisplayName),
		FlowID:               rec.FlowID,
		SourceOrderID:        rec.SourceOrderID,
		Attributes:           attrs,
		PrimaryDatabaseID:    rec.PrimaryDatabaseID,
		SQLKind:              rec.SQLKind,
		Version:              rec.Version,
		CreatedAt:            rec.CreateTime,
		UpdatedAt:            rec.UpdateTime,
		EndTime:              rec.EndTime,
	}, nil
}

func stepOf(rec *stepRecord) *Step {
	return &Step{
		ID:                   rec.ID,
		Scope:                rec.Scope,
		StagePosition:        rec.StagePosition,
		Position:             rec.Position,
		State:                rec.State,
		DecidedAt:            rec.DecidedAt,
		DecidedByUserID:      rec.DecidedByUserID,
		DecidedByUsername:    rec.DecidedByUsername,
		DecidedByDisplayName: rec.DecidedByDisplayName,
		Decision:             rec.Decision,
		Comment:              rec.Comment,
	}
}

func actorOf(rec *actorRecord) Actor {
	return Actor{
		UserID:      rec.ReviewerUserID,
		Username:    ptr.Deref(rec.Username),
		DisplayName: ptr.Deref(rec.DisplayName),
		Role:        ptr.Deref(rec.Role),
	}
}

func precheckOf(rec *precheckRecord) (*Precheck, error) {
	var hints []string
	if rec.Hints != "" {
		if err := json.Unmarshal([]byte(rec.Hints), &hints); err != nil {
			return nil, fmt.Errorf("decode precheck hints: %w", err)
		}
	}
	var results []StatementResult
	if rec.Results != "" {
		if err := json.Unmarshal([]byte(rec.Results), &results); err != nil {
			return nil, fmt.Errorf("decode precheck results: %w", err)
		}
	}
	return &Precheck{
		ID:      rec.ID,
		OrderID: rec.WorkOrderID,
		SQLHash: rec.SQLHash,
		Summary: Summary{
			StatementCount: rec.StatementCount,
			FindingCount:   rec.FindingCount,
			BlockingCount:  rec.BlockingCount,
			WarningCount:   rec.WarningCount,
			Hints:          hints,
		},
		Statements: results,
		Frozen:     rec.Frozen,
		CreatedAt:  rec.CreatedAt,
	}, nil
}
