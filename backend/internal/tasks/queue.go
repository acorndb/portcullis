// Package tasks implements the persistent t_async_tasks queue: Claim/Lease/Fence/
// Heartbeat/Complete/Fail/Cancel and recovery (ADR-0003 Lease and Fence protocol).
// Claiming uses FOR UPDATE SKIP LOCKED; each claim increments fence_token so that
// any state write from a stale worker is rejected by the fence check (zombie write protection).
package tasks

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	bizerr "github.com/acorndb/portcullis/backend/internal/errors"

	"gorm.io/gorm"
)

// DefaultPendingMaximum is the contracted maximum number of pending (queued/running) tasks in t_async_tasks
// (idl/contracts/capacity-slo-contract.json: durable_async_queue_pending_maximum).
const DefaultPendingMaximum int64 = 50000

var pendingMaximumOverride atomic.Int64

// PendingMaximum returns the active pending capacity cap (test override if positive, else DefaultPendingMaximum).
func PendingMaximum() int64 {
	if v := pendingMaximumOverride.Load(); v > 0 {
		return v
	}
	return DefaultPendingMaximum
}

// SetPendingMaximumForTest overrides PendingMaximum for testing and returns a restore callback.
func SetPendingMaximumForTest(limit int64) (restore func()) {
	prev := pendingMaximumOverride.Swap(limit)
	return func() {
		pendingMaximumOverride.Store(prev)
	}
}

// Task kinds (the Review-related subset of the controlled t_async_tasks.kind enum;
// other kinds are defined in their respective packages).
const (
	KindSQLGrouping = "sql_grouping"
	KindAIReview    = "ai_review"
)

// ClaimedTask is a snapshot of a successfully claimed task; Fence is the valid token for this execution.
type ClaimedTask struct {
	ID           string
	Kind         string
	AggregateID  string
	Input        []byte
	FenceToken   int64
	LeaseOwner   string
	LeaseExpires time.Time
	Attempts     int
	MaxAttempts  int
}

// ErrNoTask indicates no claimable task is currently available.
var ErrNoTask = errors.New("tasks: no claimable task")

// ErrFenceLost indicates a fence or lease mismatch; the caller must stop writing immediately.
var ErrFenceLost = errors.New("tasks: fence or lease lost")

// ErrQueueFull indicates the durable t_async_tasks pending count has reached the contracted maximum.
var ErrQueueFull = bizerr.New(bizerr.CodeSystemCapacityExhausted).WithMessage("System capacity exhausted; please retry later")

const checkPendingCapacitySQL = `
select count(*) from (
    select 1 from t_async_tasks where state in ('queued', 'running') limit ?
) as pending`

// CheckPendingCapacity checks whether pending (queued/running) tasks are below PendingMaximum().
func CheckPendingCapacity(ctx context.Context, db *gorm.DB) error {
	return CheckPendingCapacityWithLimit(ctx, db, PendingMaximum())
}

// CheckPendingCapacityWithLimit checks whether pending (queued/running) tasks are strictly below limit
// using a bounded index-only scan over idx_t_async_tasks_claim.
func CheckPendingCapacityWithLimit(ctx context.Context, db *gorm.DB, limit int64) error {
	if db == nil {
		return errors.New("tasks: nil db")
	}
	if limit <= 0 {
		return fmt.Errorf("tasks: pending limit must be positive")
	}
	var count int64
	if err := db.WithContext(ctx).Raw(checkPendingCapacitySQL, limit).Scan(&count).Error; err != nil {
		return err
	}
	if count >= limit {
		return ErrQueueFull
	}
	return nil
}

// Enqueue checks durable pending capacity and inserts task into t_async_tasks.
// The row is the transactional outbox: the dispatch scanner publishes queued rows whose
// dispatched_at is null, so the task is durable as soon as the caller's transaction commits.
func Enqueue(ctx context.Context, db *gorm.DB, task *AsyncTaskModel) error {
	if db == nil {
		return errors.New("tasks: nil db")
	}
	if task == nil {
		return errors.New("tasks: nil task")
	}
	applyTaskDefaults(task)
	if err := CheckPendingCapacity(ctx, db); err != nil {
		return err
	}
	// Leave next_attempt_at to the database clock when the caller did not set it: worker and
	// database clocks may legitimately differ, and dispatch/claim comparisons use now().
	if task.NextAttemptAt.IsZero() {
		return db.WithContext(ctx).Omit("next_attempt_at").Create(task).Error
	}
	return db.WithContext(ctx).Create(task).Error
}

// applyTaskDefaults fills dispatch fields for callers that only set the legacy columns.
func applyTaskDefaults(task *AsyncTaskModel) {
	if task.Queue == "" {
		task.Queue = DefaultQueue
	}
	if task.MaxAttempts <= 0 {
		task.MaxAttempts = DefaultMaxAttempts
	}
	if task.InputVersion == 0 {
		task.InputVersion = 1
	}
}

// DefaultQueue is the queue used when a caller does not partition the task.
const DefaultQueue = "general"

// DefaultMaxAttempts bounds automatic retries before a task enters dead_letter.
const DefaultMaxAttempts = 5

// selectClaimableSQL picks one claimable task and locks it for the duration of the claim transaction.
// MySQL has no UPDATE ... RETURNING, so Claim selects FOR UPDATE SKIP LOCKED, updates, then re-reads.
const selectClaimableSQL = `
select id from t_async_tasks
where kind in ?
  and ((state = 'queued' and next_attempt_at <= now(6)) or (state = 'running' and lease_expires_at < now(6)))
order by created_at, id
limit 1
for update skip locked`

const updateClaimSQL = `
update t_async_tasks set
    state = 'running',
    lease_owner = ?,
    lease_expires_at = date_add(now(6), interval ? second),
    fence_token = fence_token + 1,
    attempts = attempts + 1,
    updated_at = now(6)
where id = ?`

const selectClaimedSQL = `
select cast(id as char) as id, kind, coalesce(cast(aggregate_id as char), '') as aggregate_id,
       input, fence_token, lease_owner, lease_expires_at
from t_async_tasks where id = ?`

// Claim claims a single task; returns ErrNoTask if kinds is empty.
func Claim(ctx context.Context, db *gorm.DB, kinds []string, owner string, lease time.Duration) (*ClaimedTask, error) {
	if len(kinds) == 0 {
		return nil, ErrNoTask
	}
	if lease <= 0 {
		return nil, fmt.Errorf("tasks: lease must be positive")
	}
	var claimed *ClaimedTask
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var picked struct{ ID int64 }
		if err := tx.Raw(selectClaimableSQL, kinds).Scan(&picked).Error; err != nil {
			return err
		}
		if picked.ID == 0 {
			return ErrNoTask
		}
		if err := tx.Exec(updateClaimSQL, owner, int64(lease/time.Second), picked.ID).Error; err != nil {
			return err
		}
		var row struct {
			ID           string
			Kind         string
			AggregateID  string
			Input        []byte
			FenceToken   int64
			LeaseOwner   string
			LeaseExpires time.Time
		}
		if err := tx.Raw(selectClaimedSQL, picked.ID).Scan(&row).Error; err != nil {
			return err
		}
		if row.ID == "" {
			return ErrNoTask
		}
		claimed = &ClaimedTask{
			ID: row.ID, Kind: row.Kind, AggregateID: row.AggregateID,
			Input: row.Input, FenceToken: row.FenceToken,
			LeaseOwner: row.LeaseOwner, LeaseExpires: row.LeaseExpires,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return claimed, nil
}

// guardedUpdate updates the row only when fence and owner match; 0 rows affected returns ErrFenceLost.
func guardedUpdate(ctx context.Context, db *gorm.DB, taskID string, fence int64, owner string, sets map[string]any) error {
	res := db.WithContext(ctx).Model(AsyncTaskModel{}).
		Where("id = ? and fence_token = ? and lease_owner = ?", taskID, fence, owner).
		Updates(sets)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return ErrFenceLost
	}
	return nil
}

// Extend renews the lease without modifying progress. The expiry derives from the database
// clock so worker clock skew cannot shorten or extend a live lease.
func Extend(ctx context.Context, db *gorm.DB, taskID string, fence int64, owner string, extend time.Duration) error {
	return guardedUpdate(ctx, db, taskID, fence, owner, map[string]any{
		"lease_expires_at": gorm.Expr("date_add(now(6), interval ? second)", int64(extend/time.Second)),
		"updated_at":       gorm.Expr("now(6)"),
	})
}

// CheckFence performs a read-only check that fence and owner still match (zombie guard before terminal business writes).
func CheckFence(ctx context.Context, db *gorm.DB, taskID string, fence int64, owner string) error {
	var n int64
	if err := db.WithContext(ctx).Raw(
		`select count(*) from t_async_tasks where id = ? and fence_token = ? and lease_owner = ?`,
		taskID, fence, owner).Scan(&n).Error; err != nil {
		return err
	}
	if n != 1 {
		return ErrFenceLost
	}
	return nil
}

// Heartbeat renews the lease and advances progress.
func Heartbeat(ctx context.Context, db *gorm.DB, taskID string, fence int64, owner string, extend time.Duration, completed, total int64) error {
	if completed < 0 || total < 0 || completed > total {
		return fmt.Errorf("tasks: invalid progress %d/%d", completed, total)
	}
	return guardedUpdate(ctx, db, taskID, fence, owner, map[string]any{
		"lease_expires_at":   gorm.Expr("date_add(now(6), interval ? second)", int64(extend/time.Second)),
		"updated_at":         gorm.Expr("now(6)"),
		"progress_completed": completed,
		"progress_total":     total,
	})
}

// Complete marks the task as succeeded and clears its lease.
func Complete(ctx context.Context, db *gorm.DB, taskID string, fence int64, owner string, resultRef string) error {
	return guardedUpdate(ctx, db, taskID, fence, owner, map[string]any{
		"state":            "succeeded",
		"result_ref":       resultRef,
		"lease_owner":      nil,
		"lease_expires_at": nil,
		"updated_at":       time.Now().UTC(),
		"finished_at":      time.Now().UTC(),
	})
}

// FailWith marks the task as failed: cancelled/failed states must carry a business error code and failure name
// (per async_task_terminal_fields).
func FailWith(ctx context.Context, db *gorm.DB, taskID string, fence int64, owner string, state string, bizCode int32, failureName string) error {
	if state != "failed" && state != "cancelled" {
		return fmt.Errorf("tasks: invalid failure state %q", state)
	}
	return guardedUpdate(ctx, db, taskID, fence, owner, map[string]any{
		"state":             state,
		"business_err_code": bizCode,
		"failure_name":      failureName,
		"lease_owner":       nil,
		"lease_expires_at":  nil,
		"updated_at":        time.Now().UTC(),
		"finished_at":       time.Now().UTC(),
	})
}

// FailBusiness maps a domain error to a task failure (preserving domain errors and falling back to internal failure).
func FailBusiness(ctx context.Context, db *gorm.DB, taskID string, fence int64, owner string, err error) error {
	var de *bizerr.CodedError
	if errors.As(err, &de) {
		return FailWith(ctx, db, taskID, fence, owner, "failed", int32(de.Code), de.Name)
	}
	return FailWith(ctx, db, taskID, fence, owner, "failed", int32(bizerr.CodeAIProviderFailed), "INTERNAL")
}

// Cancel requests task cancellation: only queued/running tasks can be cancelled, transitioning directly to cancelled.
// Uses REVIEW_COVERAGE_INCOMPLETE (2007) as the cancellation code since cancellation leaves review coverage incomplete,
// while the failure name 'cancelled' faithfully records the reason.
func Cancel(ctx context.Context, db *gorm.DB, taskID string) error {
	res := db.WithContext(ctx).Model(AsyncTaskModel{}).
		Where("id = ? and state in ('queued','running')", taskID).
		Updates(map[string]any{
			"state":             "cancelled",
			"business_err_code": int32(bizerr.CodeReviewCoverageIncomplete),
			"failure_name":      "cancelled",
			"lease_owner":       nil,
			"lease_expires_at":  nil,
			"updated_at":        time.Now().UTC(),
			"finished_at":       time.Now().UTC(),
		})
	if res.Error != nil {
		return res.Error
	}
	// 0 rows affected means the task is already terminal or does not exist: treat cancel as an idempotent no-op
	// (avoiding a misleading 2007 error during race windows); >1 rows affected is prevented by the primary key constraint.
	return nil
}
