// Package settings is the settings model layer: table projections and the
// repository that owns every SQL statement against the settings tables.
package settings

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/acorndb/portcullis/backend/internal/authorization/auditlog"
)

// ErrConflict reports an optimistic-lock CAS failure.
var ErrConflict = errors.New("settings: version conflict")

// ErrCursorNotFound reports an unknown revision cursor.
var ErrCursorNotFound = errors.New("settings: revision cursor not found")

// Table returns the physical table name for a logical settings table on db's
// dialect: the MySQL metadata store prefixes tables with t_. The dialect check
// keeps fake/in-memory test stores without the prefix working.
func Table(db *gorm.DB, name string) string {
	if isMySQL(db) {
		return "t_" + name
	}
	return name
}

func isMySQL(db *gorm.DB) bool {
	return db != nil && db.Dialector != nil && db.Dialector.Name() == "mysql"
}

// Row is a projection of a system_settings table row.
type Row struct {
	Namespace     string    `gorm:"column:namespace"`
	SchemaVersion int       `gorm:"column:schema_version"`
	Settings      []byte    `gorm:"column:settings"`
	Version       int64     `gorm:"column:version"`
	UpdatedBy     int64     `gorm:"column:updated_by_user_id"`
	UpdatedAt     time.Time `gorm:"column:updated_at"`
}

// RevisionRow is the row projection for revision history queries.
type RevisionRow struct {
	ID            string          `gorm:"column:id"`
	ActorID       string          `gorm:"column:actor_id"`
	At            time.Time       `gorm:"column:occurred_at"`
	Version       int64           `gorm:"column:version"`
	ChangedPaths  json.RawMessage `gorm:"column:changed_paths"`
	ImpactSummary json.RawMessage `gorm:"column:impact_summary"`
}

// Repository owns settings persistence. Methods never open their own
// transaction: callers pass a *gorm.DB that may be an active transaction.
type Repository struct {
	db *gorm.DB
}

// NewRepository constructs a Repository.
func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) table(name string) string {
	return Table(r.db, name)
}

// Load reads one namespace row by its storage key.
func (r *Repository) Load(ctx context.Context, storageKey string) (Row, error) {
	var row Row
	err := r.db.WithContext(ctx).Table(r.table("system_settings")).
		Select("namespace, schema_version, settings, version, updated_by_user_id, updated_at").
		Where("namespace = ?", storageKey).Limit(1).Find(&row).Error
	return row, err
}

// LoadSchemaVersion reads the schema_version of one namespace (0 when the row does not exist).
func (r *Repository) LoadSchemaVersion(ctx context.Context, storageKey string) (int, error) {
	var row struct {
		SchemaVersion int `gorm:"column:schema_version"`
	}
	err := r.db.WithContext(ctx).Table(r.table("system_settings")).
		Select("schema_version").
		Where("namespace = ?", storageKey).Limit(1).Find(&row).Error
	return row.SchemaVersion, err
}

// LoadBrandingRaw reads the raw settings payload of one namespace.
func (r *Repository) LoadBrandingRaw(ctx context.Context, storageKey string) ([]byte, error) {
	var row struct {
		Settings json.RawMessage `gorm:"column:settings"`
	}
	err := r.db.WithContext(ctx).Table(r.table("system_settings")).
		Select("settings").
		Where("namespace = ?", storageKey).Limit(1).Find(&row).Error
	return row.Settings, err
}

// ReplaceTx applies a CAS update (or initial insert) plus the audit trail and
// the outbox invalidation event in a single transaction. storageKey addresses the
// system_settings row; namespace is the contract name used by the outbox subject.
func (r *Repository) ReplaceTx(ctx context.Context, storageKey, namespace string, payload []byte, actorID int64, actorUsername string, expectVersion int64, now time.Time, auditMetadata, outboxPayload string) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		settingsTable := r.table("system_settings")
		res := tx.Table(settingsTable).
			Where("namespace = ? and version = ?", storageKey, expectVersion).
			Updates(map[string]any{
				"settings":           payload,
				"version":            gorm.Expr("version + 1"),
				"updated_by_user_id": actorID,
				"updated_at":         now,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			// Uninitialized namespace: insert via CAS. Inserted version is ExpectVersion+1,
			// ensuring any successful write advances past the version held by the client.
			ins := tx.Table(settingsTable).Clauses(clause.OnConflict{DoNothing: true}).
				Create(&settingsRow{
					Namespace:     storageKey,
					SchemaVersion: 1,
					Settings:      payload,
					Version:       expectVersion + 1,
					UpdatedBy:     actorID,
					CreatedAt:     now,
					UpdatedAt:     now,
				})
			if ins.Error != nil {
				return ins.Error
			}
			if ins.RowsAffected != 1 {
				return ErrConflict
			}
		}
		// Audit trail (source for revision history; contains no secret values as settings hold no secrets).
		actorIDCopy, actorUsernameCopy := actorID, actorUsername
		audit := auditlog.AuditEventModel{
			EventType:             "settings.replaced",
			ActorKind:             "user",
			ActorID:               &actorIDCopy,
			ActorUsernameSnapshot: &actorUsernameCopy,
			ResourceType:          "system_settings",
			Action:                "replace",
			Outcome:               "succeeded",
			Metadata:              []byte(auditMetadata),
			OccurredAt:            now,
			ExpiresAt:             now.Add(90 * 24 * time.Hour),
		}
		if err := tx.Table(r.table("audit_events")).Create(&audit).Error; err != nil {
			return err
		}
		return tx.Table(r.table("outbox_events")).Create(&auditlog.OutboxEventModel{
			EventType:   "settings.replaced",
			Subject:     "settings/" + namespace,
			Payload:     []byte(outboxPayload),
			OccurredAt:  now,
			AvailableAt: now,
		}).Error
	})
}

// settingsRow is the insert projection for a settings namespace.
type settingsRow struct {
	Namespace     string    `gorm:"column:namespace;primaryKey"`
	SchemaVersion int       `gorm:"column:schema_version"`
	Settings      []byte    `gorm:"column:settings"`
	Version       int64     `gorm:"column:version"`
	UpdatedBy     int64     `gorm:"column:updated_by_user_id"`
	CreatedAt     time.Time `gorm:"column:created_at"`
	UpdatedAt     time.Time `gorm:"column:updated_at"`
}

func (settingsRow) TableName() string { return "system_settings" }

// CountActiveQueryGrants reports the direct query grants a settings change
// would affect. The grant store is retired, so the impact stays at zero.
func (r *Repository) CountActiveQueryGrants(context.Context) (int64, error) {
	return 0, nil
}

// CountScheduledExecutions reports the scheduled executions a settings change
// would affect. Scheduled execution is retired, so the impact stays at zero.
func (r *Repository) CountScheduledExecutions(context.Context) (int64, error) {
	return 0, nil
}

// ListRevisions returns one page of revision rows (newest first) plus the next cursor.
// The after cursor is the audit event ID at the end of the previous page.
func (r *Repository) ListRevisions(ctx context.Context, namespace string, limit int, after string) ([]RevisionRow, *string, error) {
	db := r.db.WithContext(ctx)
	table := r.table("audit_events")
	nsExpr := `json_unquote(json_extract(metadata, '$.namespace'))`
	versionExpr := `cast(json_unquote(json_extract(metadata, '$.version')) as signed)`
	changedExpr := `json_extract(metadata, '$.changed_paths')`
	impactExpr := `json_extract(metadata, '$.impact_summary')`
	q := db.Table(table).
		Select("id, actor_id, occurred_at, "+versionExpr+" as version, "+
			changedExpr+" as changed_paths, "+impactExpr+" as impact_summary").
		Where("event_type = ?", "settings.replaced").
		Where(nsExpr+" = ?", namespace)
	if after != "" {
		var cursor struct {
			OccurredAt time.Time `gorm:"column:occurred_at"`
		}
		cursorErr := db.Table(table).Select("occurred_at").
			Where("id = ? and event_type = ?", after, "settings.replaced").
			Where(nsExpr+" = ?", namespace).
			Limit(1).Find(&cursor).Error
		if cursorErr != nil {
			return nil, nil, cursorErr
		}
		if cursor.OccurredAt.IsZero() {
			return nil, nil, ErrCursorNotFound
		}
		q = q.Where("(occurred_at, id) < (?, ?)", cursor.OccurredAt, after)
	}
	var rows []RevisionRow
	if err := q.Order("occurred_at desc, id desc").Limit(limit + 1).Find(&rows).Error; err != nil {
		return nil, nil, err
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	var next *string
	if hasMore && len(rows) > 0 {
		next = &rows[len(rows)-1].ID
	}
	return rows, next, nil
}

// TimezoneName resolves the active IANA timezone identifier for general.system_timezone.
func (r *Repository) TimezoneName(ctx context.Context) string {
	return Name(ctx, r.db)
}

// TimezoneLocation resolves the active *time.Location for general.system_timezone.
func (r *Repository) TimezoneLocation(ctx context.Context) *time.Location {
	return Location(ctx, r.db)
}
