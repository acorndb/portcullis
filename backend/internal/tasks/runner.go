// runner.go consumes Redis Streams deliveries and drives async_tasks to a terminal state.
// At-least-once delivery is bounded by the DB claim CAS: duplicate or reclaimed messages find the
// row terminal or leased elsewhere and are acknowledged without side effects.
package tasks

import (
	"context"
	"errors"
	"time"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// ConsumerSpec describes one queue this worker owns.
type ConsumerSpec struct {
	Queue       string
	Concurrency int
}

// Runner consumes task streams and executes registered handlers.
type Runner struct {
	DB          *gorm.DB
	Store       StreamStore
	Keys        QueueKeys
	ConsumerID  string
	Lease       time.Duration
	ReadBlock   time.Duration
	ClaimIdle   time.Duration
	RetryBase   time.Duration
	MaxAttempts int
	Logger      *zap.Logger
	handlers    map[string]Handler
}

// NewRunner constructs a Runner; register handlers before Run.
func NewRunner(db *gorm.DB, store StreamStore, keys QueueKeys, consumerID string) *Runner {
	return &Runner{
		DB: db, Store: store, Keys: keys, ConsumerID: consumerID,
		Lease: 60 * time.Second, ReadBlock: 2 * time.Second, ClaimIdle: 60 * time.Second,
		RetryBase: 2 * time.Second, MaxAttempts: DefaultMaxAttempts,
		handlers: map[string]Handler{},
	}
}

// Register registers the handler for a task kind. Duplicate registration is a startup error.
func (r *Runner) Register(kind string, h Handler) {
	if _, dup := r.handlers[kind]; dup {
		panic("tasks: duplicate handler for kind " + kind)
	}
	r.handlers[kind] = h
}

// Run consumes every configured queue until ctx is cancelled. In-flight handlers observe ctx
// cancellation; interrupted tasks are released for another consumer when the caller's grace period
// still allows the release write.
func (r *Runner) Run(ctx context.Context, specs []ConsumerSpec) {
	var done []chan struct{}
	for _, spec := range specs {
		concurrency := spec.Concurrency
		if concurrency <= 0 {
			concurrency = 1
		}
		if err := r.Store.EnsureGroup(ctx, r.Keys.Stream(spec.Queue), r.Keys.Group(spec.Queue)); err != nil {
			// Retry group creation in the background so a Redis outage at startup does not
			// permanently disable the queue; readers surface NOGROUP as read errors until it succeeds.
			r.logError("ensure consumer group", spec.Queue, err)
			go r.ensureGroupLoop(ctx, spec)
		}
		for i := 0; i < concurrency; i++ {
			ch := make(chan struct{})
			done = append(done, ch)
			go func(spec ConsumerSpec) {
				defer close(ch)
				r.readLoop(ctx, spec)
			}(spec)
		}
		ch := make(chan struct{})
		done = append(done, ch)
		go func(spec ConsumerSpec) {
			defer close(ch)
			r.claimLoop(ctx, spec)
		}(spec)
	}
	for _, ch := range done {
		<-ch
	}
}

// ensureGroupLoop retries consumer-group creation until it succeeds or the worker stops.
func (r *Runner) ensureGroupLoop(ctx context.Context, spec ConsumerSpec) {
	for {
		if ctx.Err() != nil {
			return
		}
		if err := r.Store.EnsureGroup(ctx, r.Keys.Stream(spec.Queue), r.Keys.Group(spec.Queue)); err == nil {
			return
		} else if ctx.Err() == nil {
			r.logError("ensure consumer group", spec.Queue, err)
		}
		sleep(ctx, time.Second)
	}
}

func (r *Runner) readLoop(ctx context.Context, spec ConsumerSpec) {
	stream := r.Keys.Stream(spec.Queue)
	group := r.Keys.Group(spec.Queue)
	for {
		if ctx.Err() != nil {
			return
		}
		msgs, err := r.Store.Read(ctx, stream, group, r.ConsumerID, 10, r.ReadBlock)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			r.logError("read stream", spec.Queue, err)
			sleep(ctx, time.Second)
			continue
		}
		for _, msg := range msgs {
			if ctx.Err() != nil {
				return
			}
			r.handle(ctx, spec, msg)
		}
	}
}

func (r *Runner) claimLoop(ctx context.Context, spec ConsumerSpec) {
	interval := r.ClaimIdle / 2
	if interval <= 0 {
		interval = 30 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			msgs, err := r.Store.ClaimStale(ctx, r.Keys.Stream(spec.Queue), r.Keys.Group(spec.Queue), r.ConsumerID, r.ClaimIdle, 10)
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				r.logError("claim stale messages", spec.Queue, err)
				continue
			}
			for _, msg := range msgs {
				if ctx.Err() != nil {
					return
				}
				r.handle(ctx, spec, msg)
			}
		}
	}
}

// handle processes one delivery; the message is acknowledged unless the failure is a transient DB
// error (left pending for XAUTOCLAIM) or a crash/panic (left for reclaim).
func (r *Runner) handle(ctx context.Context, spec ConsumerSpec, msg StreamMessage) {
	stream := r.Keys.Stream(spec.Queue)
	group := r.Keys.Group(spec.Queue)

	envelope, err := DecodeTaskMessage(msg)
	if err != nil {
		r.logError("decode message", spec.Queue, err)
		r.ack(ctx, stream, group, msg.ID)
		return
	}

	row, err := r.loadTaskRow(ctx, envelope.TaskID)
	if err != nil {
		if isTransientDBError(err) {
			return
		}
		r.logError("load task", envelope.TaskID, err)
		r.ack(ctx, stream, group, msg.ID)
		return
	}
	if row == nil || terminalState(row.State) {
		r.ack(ctx, stream, group, msg.ID)
		return
	}
	if row.DeadlineAt != nil && row.DeadlineAt.Before(time.Now().UTC()) {
		if err := CancelExpiredDeadline(ctx, r.DB, envelope.TaskID); err != nil {
			r.logError("cancel expired deadline", envelope.TaskID, err)
		}
		r.ack(ctx, stream, group, msg.ID)
		return
	}

	task, err := ClaimTask(ctx, r.DB, envelope.TaskID, r.ConsumerID, r.Lease)
	if errors.Is(err, ErrNoTask) {
		// Terminal, delayed, or leased by a live consumer: nothing to do.
		r.ack(ctx, stream, group, msg.ID)
		return
	}
	if err != nil {
		if isTransientDBError(err) {
			return
		}
		r.logError("claim task", envelope.TaskID, err)
		r.ack(ctx, stream, group, msg.ID)
		return
	}

	handler, ok := r.handlers[task.Kind]
	if !ok {
		r.failTerminal(ctx, stream, group, msg.ID, spec, task, errors.New("no handler for kind "+task.Kind))
		return
	}

	hbCtx, stopHB := context.WithCancel(context.WithoutCancel(ctx))
	defer stopHB()
	beat := func(completed, total int64) {
		_ = Heartbeat(hbCtx, r.DB, task.ID, task.FenceToken, task.LeaseOwner, r.Lease, completed, total)
	}
	go r.heartbeatLoop(hbCtx, task)

	fenceGuard := func() error {
		return CheckFence(ctx, r.DB, task.ID, task.FenceToken, task.LeaseOwner)
	}
	runErr := runGuarded(ctx, handler, r.DB, task, fenceGuard, beat)
	stopHB()

	switch {
	case runErr == nil:
		if err := Complete(ctx, r.DB, task.ID, task.FenceToken, task.LeaseOwner, task.Kind+"/"+task.AggregateID); err != nil {
			if isTransientDBError(err) {
				// Leave the message pending; reclaim replays the idempotent completion.
				return
			}
			r.logError("complete task", task.ID, err)
		}
		r.ack(ctx, stream, group, msg.ID)
	case errors.Is(runErr, ErrFenceLost):
		r.ack(ctx, stream, group, msg.ID)
	case errors.Is(runErr, context.Canceled):
		r.release(context.WithoutCancel(ctx), task)
		r.ack(ctx, stream, group, msg.ID)
	case errors.Is(runErr, ErrWorkerCrashed):
		// Leave the message pending; XAUTOCLAIM reclaims it after the lease expires.
	case isTransientDBError(runErr):
		// Leave the message pending for reclaim.
	default:
		r.retryOrDeadLetter(ctx, stream, group, msg.ID, spec, task, runErr)
	}
}

// retryOrDeadLetter schedules a backoff retry or moves the task to dead_letter when attempts are exhausted.
func (r *Runner) retryOrDeadLetter(ctx context.Context, stream, group, msgID string, spec ConsumerSpec,
	task *ClaimedTask, runErr error) {
	maxAttempts := r.MaxAttempts
	if task.MaxAttempts > 0 {
		maxAttempts = task.MaxAttempts
	}
	if task.Attempts >= maxAttempts {
		r.failTerminal(ctx, stream, group, msgID, spec, task, runErr)
		return
	}
	next := Backoff(r.RetryBase, task.Attempts)
	if err := Requeue(ctx, r.DB, task.ID, task.FenceToken, task.LeaseOwner, next); err != nil {
		if isTransientDBError(err) {
			return
		}
		r.logError("requeue task", task.ID, err)
	}
	r.ack(ctx, stream, group, msgID)
}

// failTerminal writes the terminal failure and publishes a dead-letter record.
func (r *Runner) failTerminal(ctx context.Context, stream, group, msgID string, spec ConsumerSpec, task *ClaimedTask, runErr error) {
	if err := DeadLetter(ctx, r.DB, task.ID, task.FenceToken, task.LeaseOwner, runErr); err != nil {
		if isTransientDBError(err) {
			return
		}
		r.logError("dead letter task", task.ID, err)
	}
	_, name := failureFacts(runErr)
	_, _ = r.Store.Add(ctx, r.Keys.DeadLetter(spec.Queue), map[string]any{
		"task_id": task.ID, "kind": task.Kind, "failure": name, "attempts": task.Attempts,
	})
	r.ack(ctx, stream, group, msgID)
}

func (r *Runner) release(ctx context.Context, task *ClaimedTask) {
	if err := Release(ctx, r.DB, task.ID, task.FenceToken, task.LeaseOwner); err != nil && !errors.Is(err, ErrFenceLost) {
		r.logError("release task", task.ID, err)
	}
}

func (r *Runner) heartbeatLoop(ctx context.Context, task *ClaimedTask) {
	interval := r.Lease / 3
	if interval <= 0 {
		interval = time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_ = Extend(ctx, r.DB, task.ID, task.FenceToken, task.LeaseOwner, r.Lease)
		}
	}
}

func (r *Runner) loadTaskRow(ctx context.Context, id string) (*AsyncTaskModel, error) {
	var row AsyncTaskModel
	err := r.DB.WithContext(ctx).Where("id = ?", id).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (r *Runner) ack(ctx context.Context, stream, group, id string) {
	if err := r.Store.Ack(ctx, stream, group, id); err != nil {
		r.logError("ack message", id, err)
	}
}

func (r *Runner) logError(operation, subject string, err error) {
	if r.Logger == nil {
		return
	}
	r.Logger.Warn("task runner", zap.String("operation", operation), zap.String("subject", subject), zap.Error(err))
}

func terminalState(state string) bool {
	switch state {
	case "succeeded", "failed", "cancelled", "dead_letter":
		return true
	}
	return false
}

// Backoff returns the retry delay for a 1-based attempt number.
func Backoff(base time.Duration, attempt int) time.Duration {
	if base <= 0 {
		base = time.Second
	}
	if attempt < 1 {
		attempt = 1
	}
	shift := attempt - 1
	if shift > 6 {
		shift = 6
	}
	d := base << shift
	if d > 10*time.Minute {
		d = 10 * time.Minute
	}
	return d
}

func sleep(ctx context.Context, d time.Duration) {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}
