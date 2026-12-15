// Package workorders implements the /api/v1 work-order application service:
// draft lifecycle, submission (number assignment, frozen precheck, approval
// chain creation), approval decisions and the precheck surface.
package workorders

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"time"

	bizerr "github.com/acorndb/portcullis/backend/internal/errors"
	workorder "github.com/acorndb/portcullis/backend/internal/models/workorder"
)

const (
	maxReasonLength           = 4096
	maxSQLLength              = 512 * 1024
	interactiveStatementLimit = 200
	maxSubmitRetries          = 5
	defaultPageSize           = 50
	maxPageSize               = 100
)

// Repo is the work-order persistence port.
type Repo interface {
	CreateOrder(ctx context.Context, o *workorder.Order) error
	GetOrder(ctx context.Context, id int64) (*workorder.Order, error)
	ListOrders(ctx context.Context, f workorder.ListFilter) ([]workorder.Order, *string, error)
	SummaryCounts(ctx context.Context, userID int64) (int32, int32, error)
	SaveDraftWithPrecheck(ctx context.Context, o *workorder.Order, expectVersion int64, p *workorder.Precheck) error
	DeleteDraft(ctx context.Context, id, submitterUserID int64) error
	SubmitDraft(ctx context.Context, o *workorder.Order, steps []workorder.Step, p *workorder.Precheck) error
	Steps(ctx context.Context, orderID int64) ([]workorder.Step, error)
	StepsForOrders(ctx context.Context, orderIDs []int64) (map[int64][]workorder.Step, error)
	ApplyApproval(ctx context.Context, orderID, stepID int64, decision, comment string,
		by workorder.Actor, now time.Time, nextState string, endTime *time.Time) error
	GetPrechecks(ctx context.Context, ids []int64) ([]workorder.Precheck, error)
	GetPrecheckSummary(ctx context.Context, id int64) (*workorder.Precheck, error)
	DatabaseOwners(ctx context.Context, databaseID int64) ([]workorder.Actor, error)
}

// UserDirectory resolves the submitter display-name snapshot.
type UserDirectory interface {
	LookupUser(ctx context.Context, userID int64) (username, displayName string, err error)
}

// DatabaseDirectory resolves the database name/engine snapshot of an order.
type DatabaseDirectory interface {
	LookupDatabase(ctx context.Context, databaseID int64) (name, engine string, err error)
}

// AdminDirectory resolves the L2 approval candidates.
type AdminDirectory interface {
	Admins(ctx context.Context) ([]workorder.Actor, error)
}

// Caller is the authenticated actor of one request.
type Caller struct {
	UserID  int64
	IsAdmin bool
}

// Service implements the work-order use cases.
type Service struct {
	repo      Repo
	users     UserDirectory
	databases DatabaseDirectory
	admins    AdminDirectory
	now       func() time.Time
}

// New builds the work-order service over its persistence and directory ports.
func New(repo Repo, users UserDirectory, databases DatabaseDirectory, admins AdminDirectory) *Service {
	return &Service{repo: repo, users: users, databases: databases, admins: admins, now: time.Now}
}

// CreateInput carries one draft save.
type CreateInput struct {
	OrderType   string
	DatabaseID  int64
	Reason      string
	SQLText     string
	ScheduledAt string
}

// Detail is the single detail projection returned to the handler.
type Detail struct {
	Order  *workorder.Order
	Steps  []workorder.Step
	Review *workorder.Precheck
}

// ListItem is one list row plus its pending step.
type ListItem struct {
	Order       workorder.Order
	CurrentStep *workorder.Step
}

// CreateDraft inserts a draft; only order_type and database are mandatory so a
// half-filled form can be saved.
func (s *Service) CreateDraft(ctx context.Context, caller Caller, in CreateInput) (*workorder.Order, error) {
	if err := validateOrderType(in.OrderType); err != nil {
		return nil, err
	}
	db, err := s.databaseSnapshot(ctx, in.DatabaseID)
	if err != nil {
		return nil, err
	}
	now := s.now().UTC()
	attrs, err := draftAttributes(in, db, nil, now)
	if err != nil {
		return nil, err
	}
	order := &workorder.Order{
		OrderType:            in.OrderType,
		State:                workorder.StateDraft,
		Reason:               strings.TrimSpace(in.Reason),
		SubmitterUserID:      caller.UserID,
		SubmitterUsername:    s.username(ctx, caller.UserID),
		SubmitterDisplayName: s.displayName(ctx, caller.UserID),
		Attributes:           *attrs,
		Version:              1,
		CreatedAt:            now,
		UpdatedAt:            now,
	}
	if err := s.repo.CreateOrder(ctx, order); err != nil {
		return nil, err
	}
	return order, nil
}

// UpdateDraft replaces a draft under the If-Match version.
func (s *Service) UpdateDraft(ctx context.Context, caller Caller, orderID int64, in CreateInput, expectVersion int64) (*workorder.Order, error) {
	order, err := s.ownedDraft(ctx, caller, orderID)
	if err != nil {
		return nil, err
	}
	if err := validateOrderType(in.OrderType); err != nil {
		return nil, err
	}
	db, err := s.databaseSnapshot(ctx, in.DatabaseID)
	if err != nil {
		return nil, err
	}
	// A database change invalidates every precheck run taken against the old one.
	var keepIDs []int64
	if len(order.Attributes.Databases) > 0 && order.Attributes.Databases[0].ID == db.ID {
		keepIDs = order.Attributes.PrecheckIDs
	}
	attrs, err := draftAttributes(in, db, keepIDs, s.now().UTC())
	if err != nil {
		return nil, err
	}
	order.OrderType = in.OrderType
	order.Reason = strings.TrimSpace(in.Reason)
	order.Attributes = *attrs
	order.UpdatedAt = s.now().UTC()
	if err := s.repo.SaveDraftWithPrecheck(ctx, order, expectVersion, nil); err != nil {
		return nil, err
	}
	return order, nil
}

// DeleteDraft removes a draft owned by the caller.
func (s *Service) DeleteDraft(ctx context.Context, caller Caller, orderID int64) error {
	if _, err := s.ownedDraft(ctx, caller, orderID); err != nil {
		return err
	}
	return s.repo.DeleteDraft(ctx, orderID, caller.UserID)
}

// Precheck runs the review rules against the submitted SQL, persists the run
// and stores the SQL on the draft. interactive reports whether the response
// was truncated to the interactive statement cap.
func (s *Service) Precheck(ctx context.Context, caller Caller, orderID int64, sqlText string) (*workorder.Precheck, bool, error) {
	order, err := s.ownedDraft(ctx, caller, orderID)
	if err != nil {
		return nil, false, err
	}
	sqlText = strings.TrimSpace(sqlText)
	if sqlText == "" {
		return nil, false, bizerr.Validation("SQL script is required")
	}
	if len(sqlText) > maxSQLLength {
		return nil, false, bizerr.Validation("SQL script exceeds the size limit")
	}
	engine, err := engineOf(order)
	if err != nil {
		return nil, false, err
	}
	results, summary, hash, err := workorder.RunPrecheck(sqlText, engine)
	if err != nil {
		return nil, false, translatePrecheckError(err)
	}
	if len(results) == 0 {
		return nil, false, bizerr.Validation("SQL script contains no statements")
	}
	now := s.now().UTC()
	run := &workorder.Precheck{
		OrderID:    order.ID,
		SQLHash:    hash,
		Summary:    summary,
		Statements: results,
		CreatedAt:  now,
	}
	applyPrecheck(order, run)
	order.UpdatedAt = now
	if err := s.repo.SaveDraftWithPrecheck(ctx, order, order.Version, run); err != nil {
		return nil, false, err
	}
	truncated := len(run.Statements) > interactiveStatementLimit
	if truncated {
		run.Statements = run.Statements[:interactiveStatementLimit]
	}
	return run, truncated, nil
}

// Submit freezes the latest precheck, assigns the display number, creates the
// approval chain and moves the draft to pending_approval.
func (s *Service) Submit(ctx context.Context, caller Caller, orderID int64) (*Detail, error) {
	order, err := s.ownedDraft(ctx, caller, orderID)
	if err != nil {
		return nil, err
	}
	if err := validateSubmission(order); err != nil {
		return nil, err
	}
	engine, err := engineOf(order)
	if err != nil {
		return nil, err
	}
	results, summary, hash, err := workorder.RunPrecheck(order.Attributes.SQLText, engine)
	if err != nil {
		return nil, translatePrecheckError(err)
	}
	if len(results) == 0 {
		return nil, bizerr.Validation("SQL script contains no statements")
	}
	if summary.BlockingCount > 0 {
		return nil, bizerr.New(bizerr.CodeReviewBlockedByRisk)
	}
	now := s.now().UTC()
	run := &workorder.Precheck{
		OrderID:    order.ID,
		SQLHash:    hash,
		Summary:    summary,
		Statements: results,
		Frozen:     true,
		CreatedAt:  now,
	}
	applyPrecheck(order, run)
	if order.OrderType == workorder.OrderTypeSQLChange {
		order.Attributes.SQLKind = workorder.StatementKindAggregate(results)
		order.Attributes.HasDDL = workorder.ContainsDDL(results)
	}

	steps, err := s.approvalChain(ctx, order)
	if err != nil {
		return nil, err
	}
	order.State = workorder.StatePendingApproval
	order.UpdatedAt = now
	if err := s.submitWithNumber(ctx, order, steps, run); err != nil {
		return nil, err
	}
	return &Detail{Order: order, Steps: steps, Review: run}, nil
}

// Decide records one approval decision on the current pending step.
func (s *Service) Decide(ctx context.Context, caller Caller, orderID int64, decision, comment string) (*Detail, error) {
	if decision != workorder.StepApproved && decision != workorder.StepRejected {
		return nil, bizerr.Validation("decision must be approved or rejected")
	}
	if len(comment) > maxReasonLength {
		return nil, bizerr.Validation("comment exceeds the length limit")
	}
	order, err := s.repo.GetOrder(ctx, orderID)
	if err != nil {
		return nil, err
	}
	if order.State != workorder.StatePendingApproval {
		return nil, bizerr.InvalidState("the order is not waiting for approval")
	}
	if order.SubmitterUserID == caller.UserID {
		return nil, bizerr.New(bizerr.CodeNotFrozenActor)
	}
	steps, err := s.repo.Steps(ctx, orderID)
	if err != nil {
		return nil, err
	}
	pending := firstPending(steps)
	if pending == nil {
		return nil, bizerr.InvalidState("the order has no pending approval step")
	}
	if !canDecide(pending, caller) {
		return nil, bizerr.New(bizerr.CodeNotFrozenActor)
	}
	now := s.now().UTC()
	var nextState string
	var endTime *time.Time
	if decision == workorder.StepRejected {
		nextState = workorder.StateRejected
		endTime = &now
	} else if !hasPendingAfter(steps, pending.Position) {
		nextState = workorder.StatePendingExecution
	}
	by := workorder.Actor{
		UserID:      caller.UserID,
		Username:    s.username(ctx, caller.UserID),
		DisplayName: s.displayName(ctx, caller.UserID),
	}
	if err := s.repo.ApplyApproval(ctx, orderID, pending.ID, decision, strings.TrimSpace(comment), by, now, nextState, endTime); err != nil {
		return nil, err
	}
	return s.Get(ctx, caller, orderID)
}

// Get returns one visible order with its approval chain and precheck summary.
func (s *Service) Get(ctx context.Context, caller Caller, orderID int64) (*Detail, error) {
	order, err := s.repo.GetOrder(ctx, orderID)
	if err != nil {
		return nil, err
	}
	steps, err := s.repo.Steps(ctx, orderID)
	if err != nil {
		return nil, err
	}
	if !visible(order, steps, caller) {
		return nil, workorder.ErrNotFound
	}
	detail := &Detail{Order: order, Steps: steps}
	if latest := latestPrecheckID(order); latest != 0 {
		review, err := s.repo.GetPrecheckSummary(ctx, latest)
		if err != nil {
			return nil, err
		}
		detail.Review = review
	}
	return detail, nil
}

// SummaryCounts is the caller's pending-work counters for the home page.
type SummaryCounts struct {
	PendingApproval  int32
	PendingExecution int32
}

// Summary returns the caller's pending approval and pending execution counts.
func (s *Service) Summary(ctx context.Context, caller Caller) (*SummaryCounts, error) {
	approval, execution, err := s.repo.SummaryCounts(ctx, caller.UserID)
	if err != nil {
		return nil, err
	}
	return &SummaryCounts{PendingApproval: approval, PendingExecution: execution}, nil
}

// List pages the caller's own orders or the ones waiting for their approval.
func (s *Service) List(ctx context.Context, caller Caller, f workorder.ListFilter) ([]ListItem, *string, error) {
	f.UserID = caller.UserID
	if f.Scope == "" {
		f.Scope = "mine"
	}
	if f.Scope != "mine" && f.Scope != "approvals" {
		return nil, nil, bizerr.Validation("scope must be mine or approvals")
	}
	if f.Limit <= 0 {
		f.Limit = defaultPageSize
	}
	if f.Limit > maxPageSize {
		f.Limit = maxPageSize
	}
	orders, next, err := s.repo.ListOrders(ctx, f)
	if err != nil {
		return nil, nil, err
	}
	ids := make([]int64, 0, len(orders))
	for i := range orders {
		ids = append(ids, orders[i].ID)
	}
	stepsByOrder, err := s.repo.StepsForOrders(ctx, ids)
	if err != nil {
		return nil, nil, err
	}
	out := make([]ListItem, 0, len(orders))
	for i := range orders {
		out = append(out, ListItem{Order: orders[i], CurrentStep: firstPending(stepsByOrder[orders[i].ID])})
	}
	return out, next, nil
}

// PrecheckResults returns the persisted precheck runs referenced by the order,
// oldest first; the last entry is the current one. The order owns the id list,
// so the caller does not pass ids or paging parameters.
func (s *Service) PrecheckResults(ctx context.Context, caller Caller, orderID int64) ([]workorder.Precheck, error) {
	order, err := s.repo.GetOrder(ctx, orderID)
	if err != nil {
		return nil, err
	}
	steps, err := s.repo.Steps(ctx, orderID)
	if err != nil {
		return nil, err
	}
	if !visible(order, steps, caller) {
		return nil, workorder.ErrNotFound
	}
	runs, err := s.repo.GetPrechecks(ctx, order.Attributes.PrecheckIDs)
	if err != nil {
		return nil, err
	}
	if len(runs) == 0 {
		return nil, workorder.ErrNotFound
	}
	return runs, nil
}

// Actions returns the operations the caller may perform on the detail. The
// server owns this so the client never re-implements approver rules.
func Actions(d *Detail, caller Caller) []string {
	out := make([]string, 0, 3)
	if d.Order.State == workorder.StateDraft && d.Order.SubmitterUserID == caller.UserID {
		out = append(out, "edit", "submit", "delete")
	}
	if d.Order.State == workorder.StatePendingApproval && d.Order.SubmitterUserID != caller.UserID {
		if pending := firstPending(d.Steps); pending != nil && canDecide(pending, caller) {
			out = append(out, "approve", "reject")
		}
	}
	return out
}

func (s *Service) submitWithNumber(ctx context.Context, order *workorder.Order, steps []workorder.Step, run *workorder.Precheck) error {
	var lastErr error
	for attempt := 0; attempt < maxSubmitRetries; attempt++ {
		number := newDisplayNumber(s.now().UTC())
		order.DisplayNumber = &number
		err := s.repo.SubmitDraft(ctx, order, steps, run)
		if err == nil {
			return nil
		}
		if !errors.Is(err, workorder.ErrDuplicateNumber) {
			return err
		}
		lastErr = err
	}
	return fmt.Errorf("allocate display number: %w", lastErr)
}

func (s *Service) approvalChain(ctx context.Context, order *workorder.Order) ([]workorder.Step, error) {
	var databaseID int64
	if len(order.Attributes.Databases) > 0 {
		databaseID = order.Attributes.Databases[0].ID
	}
	owners, err := s.repo.DatabaseOwners(ctx, databaseID)
	if err != nil {
		return nil, err
	}
	admins, err := s.admins.Admins(ctx)
	if err != nil {
		return nil, err
	}
	owners = excludeActor(owners, order.SubmitterUserID)
	admins = excludeActor(admins, order.SubmitterUserID)
	steps := make([]workorder.Step, 0, 2)
	position := 1
	if len(owners) > 0 {
		steps = append(steps, workorder.Step{
			Scope:    workorder.ScopeOrder,
			Position: position,
			State:    workorder.StepPending,
			Actors:   owners,
		})
		position++
	}
	if len(admins) > 0 {
		steps = append(steps, workorder.Step{
			Scope:    workorder.ScopeOrder,
			Position: position,
			State:    workorder.StepPending,
			Actors:   admins,
		})
	}
	if len(steps) == 0 {
		return nil, bizerr.InvalidState("no approver is configured for this database")
	}
	return steps, nil
}

func (s *Service) ownedDraft(ctx context.Context, caller Caller, orderID int64) (*workorder.Order, error) {
	order, err := s.repo.GetOrder(ctx, orderID)
	if err != nil {
		return nil, err
	}
	if order.SubmitterUserID != caller.UserID {
		return nil, workorder.ErrNotFound
	}
	if order.State != workorder.StateDraft {
		return nil, bizerr.InvalidState("only drafts can be edited")
	}
	return order, nil
}

func (s *Service) databaseSnapshot(ctx context.Context, databaseID int64) (workorder.Database, error) {
	if databaseID <= 0 {
		return workorder.Database{}, bizerr.Validation("database_id is required")
	}
	name, engine, err := s.databases.LookupDatabase(ctx, databaseID)
	if err != nil {
		return workorder.Database{}, err
	}
	return workorder.Database{ID: databaseID, Name: name, Engine: strings.ToLower(engine)}, nil
}

func (s *Service) username(ctx context.Context, userID int64) string {
	username, _, err := s.users.LookupUser(ctx, userID)
	if err != nil {
		return ""
	}
	return username
}

func (s *Service) displayName(ctx context.Context, userID int64) string {
	_, displayName, err := s.users.LookupUser(ctx, userID)
	if err != nil {
		return ""
	}
	return displayName
}

func draftAttributes(in CreateInput, db workorder.Database, precheckIDs []int64, now time.Time) (*workorder.Attributes, error) {
	scheduled, err := normalizeSchedule(in.ScheduledAt, now)
	if err != nil {
		return nil, err
	}
	sqlText := strings.TrimSpace(in.SQLText)
	if len(sqlText) > maxSQLLength {
		return nil, bizerr.Validation("SQL script exceeds the size limit")
	}
	if len(in.Reason) > maxReasonLength {
		return nil, bizerr.Validation("reason exceeds the length limit")
	}
	return &workorder.Attributes{
		Databases:   []workorder.Database{db},
		SQLText:     sqlText,
		ScheduledAt: scheduled,
		PrecheckIDs: precheckIDs,
	}, nil
}

func applyPrecheck(order *workorder.Order, run *workorder.Precheck) {
	order.Attributes.PrecheckIDs = append(order.Attributes.PrecheckIDs, run.ID)
}

func validateOrderType(t string) error {
	switch t {
	case workorder.OrderTypeSQLChange, workorder.OrderTypeDataExport:
		return nil
	case workorder.OrderTypeDatabaseAccess:
		return bizerr.Validation("database_access orders are not supported yet")
	default:
		return bizerr.Validation("order_type must be sql_change or data_export")
	}
}

func validateSubmission(order *workorder.Order) error {
	if strings.TrimSpace(order.Reason) == "" {
		return bizerr.Validation("reason is required before submission")
	}
	if strings.TrimSpace(order.Attributes.SQLText) == "" {
		return bizerr.Validation("SQL script is required before submission")
	}
	if len(order.Attributes.Databases) == 0 {
		return bizerr.Validation("a database is required before submission")
	}
	return nil
}

func engineOf(order *workorder.Order) (string, error) {
	if len(order.Attributes.Databases) == 0 || order.Attributes.Databases[0].Engine == "" {
		return "", bizerr.InvalidState("the order has no database snapshot")
	}
	return order.Attributes.Databases[0].Engine, nil
}

func normalizeSchedule(raw string, now time.Time) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	at, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return "", bizerr.Validation("scheduled_at must be an RFC3339 timestamp")
	}
	if !at.After(now) {
		return "", bizerr.Validation("scheduled_at must be in the future")
	}
	return at.UTC().Format(time.RFC3339), nil
}

func translatePrecheckError(err error) error {
	if errors.Is(err, workorder.ErrTooManyStatements) {
		return bizerr.New(bizerr.CodeSQLBatchTooLarge)
	}
	return bizerr.Validation("SQL could not be parsed")
}

func firstPending(steps []workorder.Step) *workorder.Step {
	for i := range steps {
		if steps[i].State == workorder.StepPending {
			return &steps[i]
		}
	}
	return nil
}

func hasPendingAfter(steps []workorder.Step, position int) bool {
	for i := range steps {
		if steps[i].Position > position && steps[i].State == workorder.StepPending {
			return true
		}
	}
	return false
}

func canDecide(step *workorder.Step, caller Caller) bool {
	if caller.IsAdmin {
		for i := range step.Actors {
			if step.Actors[i].Role == workorder.ActorRoleAdmin {
				return true
			}
		}
	}
	for i := range step.Actors {
		if step.Actors[i].UserID == caller.UserID {
			return true
		}
	}
	return false
}

func visible(order *workorder.Order, steps []workorder.Step, caller Caller) bool {
	if caller.IsAdmin || order.SubmitterUserID == caller.UserID {
		return true
	}
	for i := range steps {
		for j := range steps[i].Actors {
			if steps[i].Actors[j].UserID == caller.UserID {
				return true
			}
		}
	}
	return false
}

func latestPrecheckID(order *workorder.Order) int64 {
	ids := order.Attributes.PrecheckIDs
	if len(ids) == 0 {
		return 0
	}
	return ids[len(ids)-1]
}

func excludeActor(actors []workorder.Actor, userID int64) []workorder.Actor {
	out := make([]workorder.Actor, 0, len(actors))
	seen := map[int64]bool{}
	for i := range actors {
		if actors[i].UserID == 0 || actors[i].UserID == userID || seen[actors[i].UserID] {
			continue
		}
		seen[actors[i].UserID] = true
		out = append(out, actors[i])
	}
	return out
}

func newDisplayNumber(now time.Time) string {
	var buf [4]byte
	_, _ = rand.Read(buf[:])
	suffix := binary.BigEndian.Uint32(buf[:]) % 1000000
	return now.Format("20060102") + fmt.Sprintf("%06d", suffix)
}
