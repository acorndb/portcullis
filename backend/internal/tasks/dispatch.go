// dispatch.go implements the DB side of the dispatch protocol shared by the in-process worker
// (serve --inline-workers) and the standalone task consumer:
// task-row claim by id, retry requeue, dead-letter, graceful release and dispatch bookkeeping.
package tasks

import (
	"context"
	"errors"
	"fmt"
	"time"

	bizerr "github.com/acorndb/portcullis/backend/internal/errors"

	"gorm.io/gorm"
)

// selectClaimTaskSQL locks the stream-delivered task when it is claimable. Queued rows are
// claimable only when due; running rows only when their lease expired. attempts increments on
// every claim. MySQL has no UPDATE ... RETURNING, so the row is re-read after the update.
const selectClaimTaskSQL = `
select id from t_async_tasks
where id = ?
  and ((state = 'queued' and next_attempt_at <= now(6)) or (state = 'running' and lease_expires_at < now(6)))
for update`

const updateClaimTaskSQL = `
update t_async_tasks set
    state = 'running',
    lease_owner = ?,
    lease_expires_at = date_add(now(6), interval ? second),
    fence_token = fence_token + 1,
    attempts = attempts + 1,
    updated_at = now(6)
where id = ?`

const selectClaimedTaskSQL = `
select cast(id as char) as id, kind, coalesce(cast(aggregate_id as char), '') as aggregate_id,
       input, fence_token, lease_owner, lease_expires_at, attempts, max_attempts
from t_async_tasks where id = ?`

// ClaimTask claims the task identified by id (stream delivery or reclaim).
// ErrNoTask means the row is not claimable: terminal, owned by a live lease, or delayed.
func ClaimTask(ctx context.Context, db *gorm.DB, id, owner string, lease time.Duration) (*ClaimedTask, error) {
	if id == "" {
		return nil, ErrNoTask
	}
	if lease <= 0 {
		return nil, fmt.Errorf("tasks: lease must be positive")
	}
	var claimed *ClaimedTask
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var picked struct{ ID int64 }
		if err := tx.Raw(selectClaimTaskSQL, id).Scan(&picked).Error; err != nil {
			return err
		}
		if picked.ID == 0 {
			return ErrNoTask
		}
		if err := tx.Exec(updateClaimTaskSQL, owner, int64(lease/time.Second), picked.ID).Error; err != nil {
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
			Attempts     int
			MaxAttempts  int
		}
		if err := tx.Raw(selectClaimedTaskSQL, picked.ID).Scan(&row).Error; err != nil {
			return err
		}
		if row.ID == "" {
			return ErrNoTask
		}
		claimed = &ClaimedTask{
			ID: row.ID, Kind: row.Kind, AggregateID: row.AggregateID,
			Input: row.Input, FenceToken: row.FenceToken,
			LeaseOwner: row.LeaseOwner, LeaseExpires: row.LeaseExpires,
			Attempts: row.Attempts, MaxAttempts: row.MaxAttempts,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return claimed, nil
}

// Release returns an interrupted task to the queue for another consumer and clears the dispatch
// marker so the dispatch scanner republishes it. The fence token is incremented to invalidate any
// in-flight write from the previous owner.
func Release(ctx context.Context, db *gorm.DB, taskID string, fence int64, owner string) error {
	res := db.WithContext(ctx).Model(AsyncTaskModel{}).
		Where("id = ? and fence_token = ? and lease_owner = ? and state = 'running'", taskID, fence, owner).
		Updates(map[string]any{
			"state":            "queued",
			"lease_owner":      nil,
			"lease_expires_at": nil,
			"next_attempt_at":  gorm.Expr("now(6)"),
			"dispatched_at":    nil,
			"fence_token":      fence + 1,
			"updated_at":       gorm.Expr("now(6)"),
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return ErrFenceLost
	}
	return nil
}

// Requeue schedules a retry after delay: the row returns to queued with a cleared dispatch marker
// and the scanner republishes it once due. The delay is applied by the database clock.
func Requeue(ctx context.Context, db *gorm.DB, taskID string, fence int64, owner string, delay time.Duration) error {
	if delay < 0 {
		delay = 0
	}
	res := db.WithContext(ctx).Model(AsyncTaskModel{}).
		Where("id = ? and fence_token = ? and lease_owner = ? and state = 'running'", taskID, fence, owner).
		Updates(map[string]any{
			"state":            "queued",
			"lease_owner":      nil,
			"lease_expires_at": nil,
			"next_attempt_at":  gorm.Expr("date_add(now(6), interval ? second)", int64(delay/time.Second)),
			"dispatched_at":    nil,
			"updated_at":       gorm.Expr("now(6)"),
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return ErrFenceLost
	}
	return nil
}

// DeadLetter marks a task permanently failed after retries are exhausted.
func DeadLetter(ctx context.Context, db *gorm.DB, taskID string, fence int64, owner string, err error) error {
	code, name := failureFacts(err)
	res := db.WithContext(ctx).Model(AsyncTaskModel{}).
		Where("id = ? and fence_token = ? and lease_owner = ? and state = 'running'", taskID, fence, owner).
		Updates(map[string]any{
			"state":             "dead_letter",
			"business_err_code": code,
			"failure_name":      name,
			"lease_owner":       nil,
			"lease_expires_at":  nil,
			"updated_at":        time.Now().UTC(),
			"finished_at":       time.Now().UTC(),
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return ErrFenceLost
	}
	return nil
}

// failureFacts maps a domain error to persisted dead-letter fields.
func failureFacts(err error) (int32, string) {
	var de *bizerr.CodedError
	if errors.As(err, &de) {
		return int32(de.Code), de.Name
	}
	return int32(bizerr.CodeAIProviderFailed), "INTERNAL"
}

// MarkDispatched records a successful stream publish for one task.
func MarkDispatched(ctx context.Context, db *gorm.DB, taskID string) error {
	return db.WithContext(ctx).Model(AsyncTaskModel{}).
		Where("id = ? and state = 'queued' and dispatched_at is null", taskID).
		Update("dispatched_at", time.Now().UTC()).Error
}

// DispatchCandidate is the minimal row needed to publish a task to its stream.
type DispatchCandidate struct {
	ID    string `gorm:"column:id"`
	Kind  string `gorm:"column:kind"`
	Queue string `gorm:"column:queue"`
}

// UndispatchedTasks returns queued, due tasks that have not been published for the current attempt.
func UndispatchedTasks(ctx context.Context, db *gorm.DB, queue string, limit int) ([]DispatchCandidate, error) {
	if limit <= 0 {
		limit = 100
	}
	var rows []DispatchCandidate
	err := db.WithContext(ctx).Raw(`
		select cast(id as char) as id, kind, queue
		from t_async_tasks
		where state = 'queued'
		  and dispatched_at is null
		  and next_attempt_at <= now(6)
		  and (? = '' or queue = ?)
		order by created_at, id
		limit ?`, queue, queue, limit).Scan(&rows).Error
	return rows, err
}

// CancelExpiredDeadline cancels the specific task whose deadline passed.
func CancelExpiredDeadline(ctx context.Context, db *gorm.DB, taskID string) error {
	code, name := failureFacts(bizerr.New(bizerr.CodeValidationFailed).WithMessage("task deadline exceeded"))
	return db.WithContext(ctx).Model(AsyncTaskModel{}).
		Where("id = ? and state in ('queued','running')", taskID).
		Updates(map[string]any{
			"state":             "cancelled",
			"business_err_code": code,
			"failure_name":      name,
			"lease_owner":       nil,
			"lease_expires_at":  nil,
			"updated_at":        time.Now().UTC(),
			"finished_at":       time.Now().UTC(),
		}).Error
}

// SweepExpiredDeadlines cancels queued/running tasks whose deadline passed.
func SweepExpiredDeadlines(ctx context.Context, db *gorm.DB, limit int) (int64, error) {
	if limit <= 0 {
		limit = 100
	}
	var ids []string
	if err := db.WithContext(ctx).Raw(`
		select cast(id as char) from t_async_tasks
		where state in ('queued', 'running')
		  and deadline_at is not null
		  and deadline_at < now(6)
		order by deadline_at
		limit ?`, limit).Scan(&ids).Error; err != nil {
		return 0, err
	}
	var total int64
	for _, id := range ids {
		if err := CancelExpiredDeadline(ctx, db, id); err != nil {
			return total, err
		}
		total++
	}
	return total, nil
}
