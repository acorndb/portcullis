package workorders

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	bizerr "github.com/acorndb/portcullis/backend/internal/errors"
	workorder "github.com/acorndb/portcullis/backend/internal/models/workorder"
)

func TestActionsFollowStateAndApproverRole(t *testing.T) {
	owner := Caller{UserID: 1}
	stranger := Caller{UserID: 1}
	admin := Caller{UserID: 2, IsAdmin: true}
	ownerStep := workorder.Step{State: workorder.StepPending, Actors: []workorder.Actor{{UserID: 1, Role: workorder.ActorRoleOwner}}}
	adminStep := workorder.Step{State: workorder.StepPending, Actors: []workorder.Actor{{UserID: 2, Role: workorder.ActorRoleAdmin}}}

	tests := []struct {
		name   string
		detail *Detail
		caller Caller
		want   []string
	}{
		{
			name:   "draft owner can edit submit delete",
			detail: &Detail{Order: &workorder.Order{State: workorder.StateDraft, SubmitterUserID: 3}},
			caller: Caller{UserID: 3},
			want:   []string{"edit", "submit", "delete"},
		},
		{
			name:   "draft stranger gets nothing",
			detail: &Detail{Order: &workorder.Order{State: workorder.StateDraft, SubmitterUserID: 3}},
			caller: stranger,
			want:   []string{},
		},
		{
			name:   "owner approver can decide",
			detail: &Detail{Order: &workorder.Order{State: workorder.StatePendingApproval, SubmitterUserID: 3}, Steps: []workorder.Step{ownerStep}},
			caller: owner,
			want:   []string{"approve", "reject"},
		},
		{
			name:   "submitter never approves own order",
			detail: &Detail{Order: &workorder.Order{State: workorder.StatePendingApproval, SubmitterUserID: 1}, Steps: []workorder.Step{ownerStep}},
			caller: owner,
			want:   []string{},
		},
		{
			name:   "admin acts on admin step",
			detail: &Detail{Order: &workorder.Order{State: workorder.StatePendingApproval, SubmitterUserID: 3}, Steps: []workorder.Step{adminStep}},
			caller: admin,
			want:   []string{"approve", "reject"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Actions(tt.detail, tt.caller)
			if strings.Join(got, ",") != strings.Join(tt.want, ",") {
				t.Fatalf("actions = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestValidateOrderType(t *testing.T) {
	if err := validateOrderType(workorder.OrderTypeSQLChange); err != nil {
		t.Fatalf("sql_change rejected: %v", err)
	}
	if err := validateOrderType(workorder.OrderTypeDataExport); err != nil {
		t.Fatalf("data_export rejected: %v", err)
	}
	if err := validateOrderType(workorder.OrderTypeDatabaseAccess); err == nil {
		t.Fatal("database_access must be rejected until implemented")
	}
	if err := validateOrderType("bogus"); err == nil {
		t.Fatal("unknown order type must be rejected")
	}
}

func TestNormalizeSchedule(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	if _, err := normalizeSchedule("2026-12-01T09:00:00Z", now); err == nil {
		t.Fatal("past schedule must be rejected")
	}
	got, err := normalizeSchedule("2026-12-01T11:00:00Z", now)
	if err != nil {
		t.Fatalf("future schedule rejected: %v", err)
	}
	if got != "2026-12-01T11:00:00Z" {
		t.Fatalf("normalized = %q", got)
	}
	if _, err := normalizeSchedule("tomorrow", now); err == nil {
		t.Fatal("non-RFC3339 schedule must be rejected")
	}
}

func TestCanDecideRequiresRoleOrActor(t *testing.T) {
	ownerStep := &workorder.Step{Actors: []workorder.Actor{{UserID: 4, Role: workorder.ActorRoleOwner}}}
	adminStep := &workorder.Step{Actors: []workorder.Actor{{UserID: 5, Role: workorder.ActorRoleAdmin}}}
	if !canDecide(ownerStep, Caller{UserID: 4}) {
		t.Fatal("owner actor must decide")
	}
	if canDecide(ownerStep, Caller{UserID: 6, IsAdmin: true}) {
		t.Fatal("admin must not bypass an owner step")
	}
	if !canDecide(adminStep, Caller{UserID: 6, IsAdmin: true}) {
		t.Fatal("admin must decide the admin step")
	}
}

func TestTranslatePrecheckError(t *testing.T) {
	if got := translatePrecheckError(workorder.ErrTooManyStatements); got == nil {
		t.Fatal("expected a coded error")
	} else if coded, ok := bizerr.Resolve(got); !ok || coded.BizCode() != bizerr.CodeSQLBatchTooLarge {
		t.Fatalf("expected SQL batch too large, got %v", got)
	}
}

// precheckRepoStub exposes only the reads PrecheckResults needs; the embedded
// interface satisfies the remaining methods and panics if a test calls them.
type precheckRepoStub struct {
	Repo
	order *workorder.Order
	steps []workorder.Step
	runs  []workorder.Precheck
}

func (s precheckRepoStub) GetOrder(context.Context, int64) (*workorder.Order, error) {
	return s.order, nil
}

func (s precheckRepoStub) Steps(context.Context, int64) ([]workorder.Step, error) {
	return s.steps, nil
}

func (s precheckRepoStub) GetPrechecks(_ context.Context, ids []int64) ([]workorder.Precheck, error) {
	out := make([]workorder.Precheck, 0, len(ids))
	for _, id := range ids {
		for i := range s.runs {
			if s.runs[i].ID == id {
				out = append(out, s.runs[i])
			}
		}
	}
	return out, nil
}

func TestPrecheckResultsFollowsStoredIDs(t *testing.T) {
	order := &workorder.Order{
		ID:              1,
		State:           workorder.StateDraft,
		SubmitterUserID: 3,
		Attributes: workorder.Attributes{
			PrecheckIDs: []int64{2, 1},
		},
	}
	repo := precheckRepoStub{
		order: order,
		runs: []workorder.Precheck{
			{ID: 1, SQLHash: "a", Statements: []workorder.StatementResult{{Ordinal: 1}}},
			{ID: 2, SQLHash: "b", Statements: []workorder.StatementResult{{Ordinal: 1}}},
		},
	}
	svc := New(repo, nil, nil, nil)

	runs, err := svc.PrecheckResults(context.Background(), Caller{UserID: 3}, 1)
	if err != nil {
		t.Fatalf("PrecheckResults() error = %v", err)
	}
	if len(runs) != 2 || runs[0].ID != 2 || runs[1].ID != 1 {
		t.Fatalf("runs = %+v, want the stored id order", runs)
	}

	if _, err := svc.PrecheckResults(context.Background(), Caller{UserID: 1}, 1); !errors.Is(err, workorder.ErrNotFound) {
		t.Fatalf("stranger error = %v, want ErrNotFound", err)
	}

	order.Attributes.PrecheckIDs = nil
	if _, err := svc.PrecheckResults(context.Background(), Caller{UserID: 3}, 1); !errors.Is(err, workorder.ErrNotFound) {
		t.Fatalf("no-run error = %v, want ErrNotFound", err)
	}
}

type summaryRepoStub struct {
	Repo
	approval  int32
	execution int32
}

func (s summaryRepoStub) SummaryCounts(context.Context, int64) (int32, int32, error) {
	return s.approval, s.execution, nil
}

func TestSummaryReturnsCallerCounts(t *testing.T) {
	svc := New(summaryRepoStub{approval: 3, execution: 1}, nil, nil, nil)
	counts, err := svc.Summary(context.Background(), Caller{UserID: 3})
	if err != nil {
		t.Fatalf("Summary() error = %v", err)
	}
	if counts.PendingApproval != 3 || counts.PendingExecution != 1 {
		t.Fatalf("counts = %+v", counts)
	}
}
