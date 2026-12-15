// Package catalog holds the MySQL metadata models and read repository for the
// database-first catalog: per-database profile, query members and collected
// table statistics (db/mysql/schema.sql, tables t_database,
// t_database_members, t_database_table_stats).
//
// Nothing here writes, and no table carries a cross-database foreign key.
package catalog

import "time"

// ProfileModel maps to t_database: the prototype's database-detail metadata.
// Every nullable column stays null until collection/CMDB integration lands.
type ProfileModel struct {
	DatabaseID    int64      `gorm:"column:database_id;primaryKey"`
	BusinessLevel *string    `gorm:"column:business_level"`
	Environment   *string    `gorm:"column:environment"`
	EngineVersion *string    `gorm:"column:engine_version"`
	Charset       *string    `gorm:"column:charset_name"`
	Collation     *string    `gorm:"column:collation_name"`
	InstanceID    *string    `gorm:"column:instance_id"`
	Region        *string    `gorm:"column:region"`
	IDC           *string    `gorm:"column:idc"`
	Deployment    *string    `gorm:"column:deployment"`
	Zone          *string    `gorm:"column:zone"`
	BinlogStatus  *string    `gorm:"column:binlog_status"`
	SyncMode      *string    `gorm:"column:sync_mode"`
	ExpiresAt     *time.Time `gorm:"column:expires_at"`
	Attributes    []byte     `gorm:"column:attributes"`
	Version       int64      `gorm:"column:version"`
	CreatedAt     time.Time  `gorm:"column:created_at"`
	UpdatedAt     time.Time  `gorm:"column:updated_at"`
}

func (ProfileModel) TableName() string { return "t_database" }

// MemberModel maps to t_database_members: one query grant per user. The
// creator row is inserted when the database is registered.
type MemberModel struct {
	ID                  int64   `gorm:"column:id;primaryKey"`
	DatabaseID          int64   `gorm:"column:database_id"`
	UserID              int64   `gorm:"column:user_id"`
	UsernameSnapshot    *string `gorm:"column:username_snapshot"`
	DisplayNameSnapshot *string `gorm:"column:display_name_snapshot"`
	// creator | owner | admin
	Source          string    `gorm:"column:source"`
	GrantedByUserID *int64    `gorm:"column:granted_by_user_id"`
	CanQuery        bool      `gorm:"column:can_query"`
	CreatedAt       time.Time `gorm:"column:created_at"`
}

func (MemberModel) TableName() string { return "t_database_members" }

// TableStatModel maps to t_database_table_stats: the latest collected
// per-table statistics. Rows are absent until the collector runs.
type TableStatModel struct {
	DatabaseID    int64      `gorm:"column:database_id;primaryKey"`
	Name          string     `gorm:"column:table_name;primaryKey"`
	RowCount      *int64     `gorm:"column:row_count"`
	SizeBytes     *int64     `gorm:"column:size_bytes"`
	LastChangedAt *time.Time `gorm:"column:last_changed_at"`
	CollectedAt   time.Time  `gorm:"column:collected_at"`
}

func (TableStatModel) TableName() string { return "t_database_table_stats" }
