package identity

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// UserUpdate describes optional fields of an optimistic-lock user update.
type UserUpdate struct {
	DisplayName *string
	Email       *string
	Role        *string
	Now         time.Time
}

// FindUserByID loads a user row by ID.
func (r *Repo) FindUserByID(ctx context.Context, userID int64) (*UserModel, error) {
	var row UserModel
	if err := r.db.WithContext(ctx).Table(tableFor(r.db, "users")).Where("id = ?", userID).First(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

// FindUserByUsernameCI loads a user row by case-insensitive username.
func (r *Repo) FindUserByUsernameCI(ctx context.Context, username string) (*UserModel, error) {
	var row UserModel
	if err := r.db.WithContext(ctx).Table(tableFor(r.db, "users")).
		Where("lower(username) = lower(?)", username).First(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

// FindUserCursor loads the cursor row for a users page.
func (r *Repo) FindUserCursor(ctx context.Context, after string) (*UserModel, error) {
	var cursor UserModel
	if err := r.db.WithContext(ctx).Table(tableFor(r.db, "users")).Select("created_at", "id").
		Where("id = ?", after).First(&cursor).Error; err != nil {
		return nil, err
	}
	return &cursor, nil
}

// ListUsers returns one keyset page of users ordered by (created_at, id).
func (r *Repo) ListUsers(ctx context.Context, limit int, cursor *UserModel, search, kind string) ([]UserModel, error) {
	q := r.db.WithContext(ctx).Table(tableFor(r.db, "users")).
		Order("created_at asc, id asc").Limit(limit + 1)
	if cursor != nil {
		q = q.Where("(created_at, id) > (?, ?)", cursor.CreatedAt, cursor.ID)
	}
	switch kind {
	case "builtin_admin":
		q = q.Where("is_builtin_admin = ?", true)
	case "local_user":
		q = q.Where("is_builtin_admin = ?", false)
	}
	if search != "" {
		needle := "%" + strings.ToLower(search) + "%"
		q = q.Where("lower(username) like ? or lower(display_name) like ? or lower(email) like ?", needle, needle, needle)
	}
	var rows []UserModel
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// ListExternalIdentitiesByUserIDs loads external identity bindings for users in creation order.
func (r *Repo) ListExternalIdentitiesByUserIDs(ctx context.Context, userIDs []int64) ([]ExternalIdentityModel, error) {
	var extRows []ExternalIdentityModel
	err := r.db.WithContext(ctx).Table(tableFor(r.db, "external_identities")).
		Select("user_id", "provider_kind", "created_at").
		Where("user_id in ?", userIDs).
		Order("user_id asc, created_at asc").
		Find(&extRows).Error
	return extRows, err
}

// ListAdminUsers returns admin-eligible users ordered by creation time.
func (r *Repo) ListAdminUsers(ctx context.Context) ([]UserModel, error) {
	var rows []UserModel
	err := r.db.WithContext(ctx).
		Table(tableFor(r.db, "users")).
		Where("is_builtin_admin = ? or role = ?", true, "admin").
		Order("created_at asc").Find(&rows).Error
	return rows, err
}

// CreateUser inserts a user row.
func (r *Repo) CreateUser(ctx context.Context, row *UserModel) error {
	return r.db.WithContext(ctx).Table(tableFor(r.db, "users")).Create(row).Error
}

// UpdateUser updates a user with an optimistic version bump and returns rows affected.
func (r *Repo) UpdateUser(ctx context.Context, userID, expectVersion int64, u UserUpdate) (int64, error) {
	updates := map[string]any{"version": gorm.Expr("version + 1"), "updated_at": u.Now}
	if u.DisplayName != nil {
		updates["display_name"] = *u.DisplayName
	}
	if u.Email != nil {
		if *u.Email == "" {
			updates["email"] = nil
		} else {
			updates["email"] = *u.Email
		}
	}
	if u.Role != nil {
		updates["role"] = *u.Role
	}
	res := r.db.WithContext(ctx).Table(tableFor(r.db, "users")).
		Where("id = ? and version = ?", userID, expectVersion).
		Updates(updates)
	if res.Error != nil {
		return 0, res.Error
	}
	return res.RowsAffected, nil
}

// UserExists reports whether a user row with the given ID exists.
func (r *Repo) UserExists(ctx context.Context, userID int64) bool {
	var count int64
	_ = r.db.WithContext(ctx).Table(tableFor(r.db, "users")).Where("id = ?", userID).Count(&count).Error
	return count > 0
}

// CountExternalIdentitiesByUserID counts external identity bindings of a user.
func (r *Repo) CountExternalIdentitiesByUserID(ctx context.Context, userID int64) (int64, error) {
	return countExternalIdentitiesByUserID(r.db, ctx, userID)
}

// UpdateUserPasswordHash updates only the password hash of a user.
func (r *Repo) UpdateUserPasswordHash(ctx context.Context, userID int64, hash string) error {
	return r.db.WithContext(ctx).Table(tableFor(r.db, "users")).
		Where("id = ?", userID).
		Update("password_hash", hash).Error
}

// FindExternalIdentityByUserID loads the earliest external identity binding of a user.
func (r *Repo) FindExternalIdentityByUserID(ctx context.Context, userID int64) (*ExternalIdentityModel, error) {
	var binding ExternalIdentityModel
	err := r.db.WithContext(ctx).Table(tableFor(r.db, "external_identities")).
		Where("user_id = ?", userID).
		Order("created_at asc").First(&binding).Error
	if err != nil {
		return nil, err
	}
	return &binding, nil
}

// RegistrationEnabled reads the registration switch in the general namespace.
func (r *Repo) RegistrationEnabled(ctx context.Context) (bool, error) {
	var row struct {
		Settings []byte `gorm:"column:settings"`
	}
	err := r.db.WithContext(ctx).Table(tableFor(r.db, "system_settings")).
		Select("settings").Where("namespace = ?", "general").First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var parsed struct {
		RegistrationEnabled bool `json:"registration_enabled"`
	}
	if err := json.Unmarshal(row.Settings, &parsed); err != nil {
		return false, nil
	}
	return parsed.RegistrationEnabled, nil
}

// CountActiveOrdersBySubmitter counts non-terminal work orders submitted by a user.
func (r *Repo) CountActiveOrdersBySubmitter(ctx context.Context, userID int64, states []string) (int64, error) {
	return countActiveOrdersBySubmitter(r.db, ctx, userID, states)
}

// CountApprovalActorReferences counts approval actor references of a user.
func (r *Repo) CountApprovalActorReferences(ctx context.Context, userID int64) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Table(tableFor(r.db, "work_order_approval_actors")).
		Where("reviewer_user_id_snapshot = ?", userID).
		Count(&count).Error
	return count, err
}

// CountActiveQuerySessions counts active query sessions of a user.
func (r *Repo) CountActiveQuerySessions(ctx context.Context, userID int64) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Table(tableFor(r.db, "query_sessions")).
		Where("user_id_snapshot = ? and state = 'active'", userID).
		Count(&count).Error
	return count, err
}

func countExternalIdentitiesByUserID(db *gorm.DB, ctx context.Context, userID int64) (int64, error) {
	var count int64
	err := db.WithContext(ctx).Table(tableFor(db, "external_identities")).
		Where("user_id = ?", userID).Count(&count).Error
	return count, err
}

func countActiveOrdersBySubmitter(db *gorm.DB, ctx context.Context, userID int64, states []string) (int64, error) {
	var count int64
	err := db.WithContext(ctx).Table(tableFor(db, "work_orders")).
		Where("submitter_user_id_snapshot = ? and state in ?", userID, states).
		Count(&count).Error
	return count, err
}

// LockUserForUpdate loads a user row FOR UPDATE.
func (tx *Tx) LockUserForUpdate(ctx context.Context, userID int64) (*UserModel, error) {
	var row UserModel
	err := tx.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).
		Table(tableFor(tx.db, "users")).
		Where("id = ?", userID).First(&row).Error
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// LockBuiltinAdminForUpdate loads the built-in admin row FOR UPDATE.
func (tx *Tx) LockBuiltinAdminForUpdate(ctx context.Context) (*UserModel, error) {
	var row UserModel
	err := tx.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).
		Table(tableFor(tx.db, "users")).
		Where("is_builtin_admin = true and username = 'admin'").First(&row).Error
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// CountExternalIdentitiesByUserID counts bindings inside a transaction.
func (tx *Tx) CountExternalIdentitiesByUserID(ctx context.Context, userID int64) (int64, error) {
	return countExternalIdentitiesByUserID(tx.db, ctx, userID)
}

// UpdateUserPassword updates the password hash and timestamp inside a transaction.
func (tx *Tx) UpdateUserPassword(ctx context.Context, userID int64, hash string, now time.Time) error {
	return tx.db.WithContext(ctx).Table(tableFor(tx.db, "users")).Where("id = ?", userID).
		Updates(map[string]any{
			"password_hash": hash,
			"updated_at":    now,
		}).Error
}

// UpdateUserPasswordWithVersion updates the password hash with a version bump inside a transaction.
func (tx *Tx) UpdateUserPasswordWithVersion(ctx context.Context, userID int64, hash string, now time.Time) error {
	return tx.db.WithContext(ctx).Table(tableFor(tx.db, "users")).Where("id = ?", userID).
		Updates(map[string]any{
			"password_hash": hash,
			"version":       gorm.Expr("version + 1"),
			"updated_at":    now,
		}).Error
}

// FindExternalIdentity loads an external identity binding inside a transaction.
func (tx *Tx) FindExternalIdentity(ctx context.Context, providerKind, providerKey, subject string) (*ExternalIdentityModel, error) {
	var row ExternalIdentityModel
	err := tx.db.WithContext(ctx).Table(tableFor(tx.db, "external_identities")).
		Where("provider_kind = ? and provider_key = ? and external_subject = ?",
			providerKind, providerKey, subject).First(&row).Error
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// FindUserByID loads a user row inside a transaction.
func (tx *Tx) FindUserByID(ctx context.Context, userID int64) (*UserModel, error) {
	var row UserModel
	if err := tx.db.WithContext(ctx).Table(tableFor(tx.db, "users")).Where("id = ?", userID).First(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

// FindUserByUsernameCI loads a user row by case-insensitive username inside a transaction.
func (tx *Tx) FindUserByUsernameCI(ctx context.Context, username string) (*UserModel, error) {
	var row UserModel
	if err := tx.db.WithContext(ctx).Table(tableFor(tx.db, "users")).
		Where("lower(username) = lower(?)", username).First(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

// CreateUser inserts a user row inside a transaction.
func (tx *Tx) CreateUser(ctx context.Context, row *UserModel) error {
	return tx.db.WithContext(ctx).Table(tableFor(tx.db, "users")).Create(row).Error
}

// CreateExternalIdentity inserts a binding row inside a transaction.
func (tx *Tx) CreateExternalIdentity(ctx context.Context, row *ExternalIdentityModel) error {
	return tx.db.WithContext(ctx).Table(tableFor(tx.db, "external_identities")).Create(row).Error
}

// CountUsers counts all user rows inside a transaction.
func (tx *Tx) CountUsers(ctx context.Context) (int64, error) {
	var count int64
	err := tx.db.WithContext(ctx).Table(tableFor(tx.db, "users")).Count(&count).Error
	return count, err
}

// CountActiveOrdersBySubmitter counts non-terminal work orders inside a transaction.
func (tx *Tx) CountActiveOrdersBySubmitter(ctx context.Context, userID int64, states []string) (int64, error) {
	return countActiveOrdersBySubmitter(tx.db, ctx, userID, states)
}

// CleanupUserPrivateData removes a user's private domain rows and closes active query sessions.
func (tx *Tx) CleanupUserPrivateData(ctx context.Context, userID int64) error {
	// Only unsubmitted drafts belong to the user; submitted orders and their
	// approval snapshots stay immutable for audit.
	if err := tx.db.Exec(`delete from `+tableFor(tx.db, "work_orders")+
		` where submitter_user_id_snapshot = ? and state = 'draft'`, userID).Error; err != nil {
		return err
	}
	if err := tx.db.Exec(`delete from `+tableFor(tx.db, "ai_assistant_messages")+` where user_id = ?`, userID).Error; err != nil {
		return err
	}
	if err := tx.db.Exec(`delete from `+tableFor(tx.db, "ai_assistant_sessions")+` where user_id = ?`, userID).Error; err != nil {
		return err
	}
	if err := tx.db.Exec(`delete from `+tableFor(tx.db, "sql_diagnostics_ai_reports")+` where user_id = ?`, userID).Error; err != nil {
		return err
	}
	if err := tx.db.Exec(`delete from `+tableFor(tx.db, "database_members")+` where user_id = ?`, userID).Error; err != nil {
		return err
	}
	// Close active query sessions (reason fixed to user_deleted).
	if err := tx.db.Exec(`update `+tableFor(tx.db, "query_sessions")+` set state = 'user_deleted',
		closed_at = now(6), close_reason = 'user_deleted', version = version + 1
		where user_id_snapshot = ? and state = 'active'`, userID).Error; err != nil {
		return err
	}
	return nil
}

// DeleteExternalIdentitiesByUser deletes all external identity bindings of a user.
func (tx *Tx) DeleteExternalIdentitiesByUser(ctx context.Context, userID int64) error {
	return tx.db.WithContext(ctx).Table(tableFor(tx.db, "external_identities")).
		Where("user_id = ?", userID).Delete(&ExternalIdentityModel{}).Error
}

// DeleteUser deletes a user row inside a transaction and returns rows affected.
func (tx *Tx) DeleteUser(ctx context.Context, userID int64) (int64, error) {
	res := tx.db.WithContext(ctx).Table(tableFor(tx.db, "users")).Where("id = ?", userID).Delete(&UserModel{})
	if res.Error != nil {
		return 0, res.Error
	}
	return res.RowsAffected, nil
}

// LockAdminLoginSecurity loads the admin lockout row FOR UPDATE.
func (tx *Tx) LockAdminLoginSecurity(ctx context.Context, userID int64) (*AdminLoginSecurityModel, error) {
	var sec AdminLoginSecurityModel
	err := tx.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).
		Table(tableFor(tx.db, "admin_login_security")).
		Where("user_id = ?", userID).First(&sec).Error
	if err != nil {
		return nil, err
	}
	return &sec, nil
}

// CreateAdminLoginSecurity inserts an admin lockout row.
func (tx *Tx) CreateAdminLoginSecurity(ctx context.Context, sec *AdminLoginSecurityModel) error {
	return tx.db.WithContext(ctx).Table(tableFor(tx.db, "admin_login_security")).Create(sec).Error
}

// UpdateAdminLoginSecurityAttempts persists a failed attempt counter and lockout state.
func (tx *Tx) UpdateAdminLoginSecurityAttempts(ctx context.Context, userID int64, failedAttempts int16, lockedAt *time.Time, updatedAt time.Time) error {
	return tx.db.WithContext(ctx).Table(tableFor(tx.db, "admin_login_security")).
		Where("user_id = ?", userID).
		Updates(map[string]any{
			"failed_attempts": failedAttempts,
			"locked_at":       lockedAt,
			"updated_at":      updatedAt,
		}).Error
}

// ResetAdminLoginSecurity clears the failed attempt counter and lockout state.
func (tx *Tx) ResetAdminLoginSecurity(ctx context.Context, userID int64, now time.Time) error {
	return tx.db.WithContext(ctx).Table(tableFor(tx.db, "admin_login_security")).
		Where("user_id = ?", userID).
		Updates(map[string]any{"failed_attempts": 0, "locked_at": nil, "updated_at": now}).Error
}
