package realtime

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// StartMySQLPoller tails t_domain_events by its auto-increment id (the delivery
// cursor) and publishes persisted domain events to the in-process hub. Every
// replica polls independently; the hub deduplicates by envelope id. Events
// written before startup are not replayed (clients resynchronize over HTTP).
func StartMySQLPoller(ctx context.Context, db *gorm.DB, hub *Hub, logger *zap.Logger, interval time.Duration) {
	if db == nil || hub == nil {
		return
	}
	if interval <= 0 {
		interval = time.Second
	}
	var cursor int64
	if err := db.WithContext(ctx).
		Raw("select coalesce(max(id), 0) from t_domain_events").Scan(&cursor).Error; err != nil {
		if logger != nil {
			logger.Warn("realtime: mysql poller cursor init failed", zap.Error(err))
		}
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			cursor = pollMySQLOnce(ctx, db, hub, cursor, logger)
		}
	}
}

type mysqlDomainEventRow struct {
	ID            int64     `gorm:"column:id"`
	EnvelopeType  string    `gorm:"column:envelope_type"`
	Subject       string    `gorm:"column:subject"`
	State         *string   `gorm:"column:state"`
	TargetUserIDs []byte    `gorm:"column:target_user_ids"`
	NotifyAdmins  bool      `gorm:"column:notify_admins"`
	OccurredAt    time.Time `gorm:"column:occurred_at"`
}

func pollMySQLOnce(ctx context.Context, db *gorm.DB, hub *Hub, cursor int64, logger *zap.Logger) int64 {
	const batchSize = 200
	for {
		var rows []mysqlDomainEventRow
		if err := db.WithContext(ctx).Table("t_domain_events").
			Select("id, envelope_type, subject, state, target_user_ids, notify_admins, occurred_at").
			Where("id > ?", cursor).
			Order("id").Limit(batchSize).Find(&rows).Error; err != nil {
			if logger != nil {
				logger.Warn("realtime: mysql poll failed", zap.Error(err))
			}
			return cursor
		}
		for _, row := range rows {
			var targets []string
			if len(row.TargetUserIDs) > 0 {
				_ = json.Unmarshal(row.TargetUserIDs, &targets)
			}
			state := ""
			if row.State != nil {
				state = *row.State
			}
			hub.Publish(BroadcastMessage{
				Envelope: EventEnvelope{
					ID:         strconv.FormatInt(row.ID, 10),
					Type:       row.EnvelopeType,
					Subject:    row.Subject,
					Aggregate:  AggregateFromSubject(row.Subject),
					State:      state,
					OccurredAt: row.OccurredAt,
				},
				TargetUserIDs: targets,
				NotifyAdmins:  row.NotifyAdmins,
			})
			cursor = row.ID
		}
		if len(rows) < batchSize {
			return cursor
		}
	}
}
