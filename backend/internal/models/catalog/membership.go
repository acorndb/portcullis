package catalog

import (
	"context"
	"fmt"

	"gorm.io/gorm"
)

// MemberChecker authorizes the database-first query surface against
// t_database_members. It is the Service.DatabaseMembers port implementation.
type MemberChecker struct {
	db *gorm.DB
}

func NewMemberChecker(db *gorm.DB) *MemberChecker {
	return &MemberChecker{db: db}
}

// CanQueryDatabase reports whether userID holds an active query grant on the
// database. The datasource-creator default and the builtin-admin bypass are
// applied by the query service.
func (c *MemberChecker) CanQueryDatabase(ctx context.Context, databaseID, userID int64) (bool, error) {
	if c == nil || c.db == nil {
		return false, nil
	}
	var exists bool
	err := c.db.WithContext(ctx).Raw(
		`select exists(select 1 from t_database_members where database_id = ? and user_id = ? and can_query = 1)`,
		databaseID, userID).Scan(&exists).Error
	if err != nil {
		return false, fmt.Errorf("read database member: %w", err)
	}
	return exists, nil
}
