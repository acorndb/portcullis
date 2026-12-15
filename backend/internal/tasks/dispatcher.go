// dispatcher.go publishes due, undispatched async_tasks rows to their Redis stream.
// It is the transactional-outbox relay: the task row was committed with the business state,
// so a Redis outage only delays delivery until the next scan.
package tasks

import (
	"context"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// QueueKeys resolves stream, group and dead-letter keys for a queue name.
type QueueKeys interface {
	Stream(queue string) string
	Group(queue string) string
	DeadLetter(queue string) string
}

// Dispatcher publishes undispatched tasks for one queue.
type Dispatcher struct {
	DB     *gorm.DB
	Store  StreamStore
	Keys   QueueKeys
	Queue  string
	Limit  int
	Logger *zap.Logger
}

// DispatchOnce publishes at most Limit tasks and marks them dispatched.
// A publish failure stops the pass so the remaining rows retry on the next tick.
func (d *Dispatcher) DispatchOnce(ctx context.Context) (int, error) {
	rows, err := UndispatchedTasks(ctx, d.DB, d.Queue, d.Limit)
	if err != nil {
		return 0, err
	}
	stream := d.Keys.Stream(d.Queue)
	published := 0
	for _, row := range rows {
		msg := TaskMessage{Version: messageVersion, TaskID: row.ID, Kind: row.Kind, Queue: row.Queue}
		if _, err := d.Store.Add(ctx, stream, msg.Values()); err != nil {
			return published, err
		}
		if err := MarkDispatched(ctx, d.DB, row.ID); err != nil {
			// The message is already in the stream; a duplicate publish next tick is harmless because
			// the consumer claims by DB CAS.
			if d.Logger != nil {
				d.Logger.Warn("task dispatch marker failed", zap.String("task_id", row.ID), zap.Error(err))
			}
			continue
		}
		published++
	}
	return published, nil
}

// SweepOnce cancels tasks whose deadline passed.
func (d *Dispatcher) SweepOnce(ctx context.Context) (int64, error) {
	return SweepExpiredDeadlines(ctx, d.DB, d.Limit)
}
