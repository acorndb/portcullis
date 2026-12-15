// Package workorder owns the unified work-order domain: the order row, its
// approval chain, and the SQL-change precheck runs.
//
// A submitted order is immutable; only state=draft rows are editable. Precheck
// results live in t_sql_ticket_precheck and the order keeps their ordered ids
// in attributes.precheck_ids, so a 100k-statement script never bloats an order
// read.
package workorder

import (
	"errors"
	"time"
)

// Order types and states persisted in t_work_orders.
const (
	OrderTypeSQLChange      = "sql_change"
	OrderTypeDataExport     = "data_export"
	OrderTypeDatabaseAccess = "database_access"

	StateDraft            = "draft"
	StatePendingApproval  = "pending_approval"
	StatePendingExecution = "pending_execution"
	StateExecuting        = "executing"
	StateCompleted        = "completed"
	StateRejected         = "rejected"
)

// Approval scopes and states persisted in t_work_order_approval_*.
const (
	ScopeOrder = "order"
	ScopeStage = "stage"

	StepPending  = "pending"
	StepApproved = "approved"
	StepRejected = "rejected"

	ActorRoleOwner = "database_owner"
	ActorRoleAdmin = "admin"
)

// SQL kinds persisted in attributes.sql_kind and the generated column.
const (
	SQLKindDDL = "ddl"
	SQLKindDML = "dml"
)

// Domain errors mapped onto the shared error catalog by the handler.
var (
	ErrNotFound          = errors.New("work order not found")
	ErrConflict          = errors.New("work order version conflict")
	ErrInvalidState      = errors.New("work order state does not allow this action")
	ErrForbidden         = errors.New("work order action is not allowed for this actor")
	ErrTooManyStatements = errors.New("sql script exceeds the statement limit")
	ErrDuplicateNumber   = errors.New("display number already in use")
)

// Database is the submit-time snapshot of the target database.
type Database struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Engine string `json:"engine"`
}

// ExportArtifact is the generated export file of a data_export order.
type ExportArtifact struct {
	FileName  string     `json:"file_name"`
	RowCount  int64      `json:"row_count"`
	SizeBytes int64      `json:"size_bytes"`
	CreatedAt time.Time  `json:"created_at"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

// Attributes is the type-specific payload stored in t_work_orders.attributes.
type Attributes struct {
	Databases   []Database      `json:"databases"`
	SQLKind     string          `json:"sql_kind,omitempty"`
	SQLText     string          `json:"sql_text,omitempty"`
	ScheduledAt string          `json:"scheduled_at,omitempty"`
	PrecheckIDs []int64         `json:"precheck_ids,omitempty"`
	Export      *ExportArtifact `json:"export,omitempty"`
	HasDDL      bool            `json:"has_ddl,omitempty"`
}

// Order is one unified work order.
type Order struct {
	ID                   int64
	DisplayNumber        *string
	OrderType            string
	State                string
	Reason               string
	SubmitterUserID      int64
	SubmitterUsername    string
	SubmitterDisplayName string
	FlowID               *string
	SourceOrderID        *int64
	Attributes           Attributes
	PrimaryDatabaseID    *int64
	SQLKind              *string
	Version              int64
	CreatedAt            time.Time
	UpdatedAt            time.Time
	EndTime              *time.Time
}

// Actor is one candidate approver frozen on a step.
type Actor struct {
	UserID      int64
	Username    string
	DisplayName string
	Role        string
}

// Step is one approval level.
type Step struct {
	ID                   int64
	Scope                string
	StagePosition        *int
	Position             int
	State                string
	Actors               []Actor
	DecidedAt            *time.Time
	DecidedByUserID      *int64
	DecidedByUsername    *string
	DecidedByDisplayName *string
	Decision             *string
	Comment              *string
}

// Finding is one rule hit on one statement.
type Finding struct {
	ID         string `json:"id"`
	Severity   string `json:"severity"`
	Category   string `json:"category"`
	RuleCode   string `json:"rule_code"`
	Title      string `json:"title"`
	Message    string `json:"message"`
	Suggestion string `json:"suggestion,omitempty"`
}

// StatementResult is the review result of one SQL statement.
type StatementResult struct {
	Ordinal  int       `json:"statement_ordinal"`
	Kind     string    `json:"statement_kind"`
	Blocked  bool      `json:"blocked"`
	Findings []Finding `json:"findings"`
}

// Summary is the aggregate of one precheck run.
type Summary struct {
	StatementCount int      `json:"statement_count"`
	FindingCount   int      `json:"finding_count"`
	BlockingCount  int      `json:"blocking_count"`
	WarningCount   int      `json:"warning_count"`
	Hints          []string `json:"hints"`
}

// Precheck is one persisted precheck run of a SQL-change order.
type Precheck struct {
	ID         int64
	OrderID    int64
	SQLHash    string
	Summary    Summary
	Statements []StatementResult
	Frozen     bool
	CreatedAt  time.Time
}

// ListFilter is the list query; Scope is mine or approvals.
type ListFilter struct {
	Scope      string
	UserID     int64
	OrderType  string
	State      string
	SQLKind    string
	DatabaseID int64
	Keyword    string
	// Sort selects the chronological column: empty orders by create_time
	// (the list page), "recent" orders by update_time (home activity).
	Sort  string
	Limit int
	After string
}

// Precheck summary/add helpers.

// AddFinding appends a finding to the statement result.
func (s *StatementResult) AddFinding(f Finding) {
	s.Findings = append(s.Findings, f)
	if f.Severity == "critical" || f.Severity == "high" {
		s.Blocked = true
	}
}

// Summarize folds per-statement results into the run summary.
func Summarize(results []StatementResult) Summary {
	out := Summary{StatementCount: len(results), Hints: []string{}}
	seen := map[string]bool{}
	for i := range results {
		for j := range results[i].Findings {
			f := &results[i].Findings[j]
			out.FindingCount++
			if results[i].Blocked && (f.Severity == "critical" || f.Severity == "high") {
				out.BlockingCount++
			}
			if f.Severity == "warning" || f.Severity == "medium" || f.Severity == "low" {
				out.WarningCount++
				if !seen[f.Title] && len(out.Hints) < 20 {
					seen[f.Title] = true
					out.Hints = append(out.Hints, f.Title)
				}
			}
		}
	}
	return out
}
