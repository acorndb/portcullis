// users.go user lifecycle management: list, create, update, and the delete_user transactional command
// (repository-commands: delete_user; D003 same-transaction logical reference validation).
package identity

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/acorndb/portcullis/backend/internal/authorization/auditlog"
	bizerr "github.com/acorndb/portcullis/backend/internal/errors"
	settingsmodel "github.com/acorndb/portcullis/backend/internal/models/settings"
	"github.com/acorndb/portcullis/backend/pkg/dbtx"
	"github.com/acorndb/portcullis/backend/pkg/ptr"
)

// UserView is the user representation in API responses; never includes password_hash.
type UserView struct {
	ID             int64     `json:"id"`
	Username       string    `json:"username"`
	DisplayName    string    `json:"display_name"`
	Email          *string   `json:"email"`
	IsBuiltinAdmin bool      `json:"is_builtin_admin"`
	Role           string    `json:"role"`
	AuthProvider   string    `json:"auth_provider,omitempty"`
	Version        int64     `json:"version"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// UserViewOf converts a UserModel into a UserView.
func UserViewOf(u *UserModel) UserView {
	role := u.Role
	if u.IsBuiltinAdmin {
		role = "admin"
	} else if role == "" {
		role = "user"
	}
	return UserView{
		ID: u.ID, Username: u.Username, DisplayName: u.DisplayName, Email: u.Email,
		IsBuiltinAdmin: u.IsBuiltinAdmin, Role: role, AuthProvider: "local", Version: u.Version,
		CreatedAt: u.CreatedAt, UpdatedAt: u.UpdatedAt,
	}
}

// GetUser returns one user by id (used by domains that snapshot the actor, such
// as database-member grants).
func (s *Service) GetUser(ctx context.Context, userID int64) (*UserView, error) {
	var row UserModel
	if err := s.db.WithContext(ctx).Table(settingsmodel.Table(s.db, "users")).Where("id = ?", userID).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, bizerr.ErrNotFound
		}
		return nil, err
	}
	view := UserViewOf(&row)
	return &view, nil
}

// ListUsers paginates users in creation order (limit + after cursor). An empty kind means no filter;
// builtin_admin/local_user narrows by account kind (RCP-20261105-ADMIN-LIST-FIELD-FILTERS,
// contract §18.73 admin list column filtering; narrows only and never widens authorization scope).
func (s *Service) ListUsers(ctx context.Context, limit int, after, search, kind string) ([]UserView, *string, error) {
	if limit < 1 || limit > 200 {
		return nil, nil, bizerr.ErrValidationFailed
	}
	switch kind {
	case "", "builtin_admin", "local_user":
	default:
		return nil, nil, bizerr.ErrValidationFailed
	}
	q := s.db.WithContext(ctx).Table(settingsmodel.Table(s.db, "users")).
		Order("created_at asc, id asc").Limit(limit + 1)
	if after != "" {
		// after is the ID cursor of the last item on the previous page.
		var cursor UserModel
		if err := s.db.WithContext(ctx).Table(settingsmodel.Table(s.db, "users")).Select("created_at", "id").
			Where("id = ?", after).First(&cursor).Error; err != nil {
			return nil, nil, bizerr.ErrNotFound
		}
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
		return nil, nil, err
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	views := make([]UserView, 0, len(rows))
	userIDs := make([]int64, 0, len(rows))
	for i := range rows {
		views = append(views, UserViewOf(&rows[i]))
		userIDs = append(userIDs, rows[i].ID)
	}
	if len(userIDs) > 0 {
		// Read in creation order and keep the first provider per user instead of
		// relying on DISTINCT ON.
		var extRows []ExternalIdentityModel
		if err := s.db.WithContext(ctx).Table(settingsmodel.Table(s.db, "external_identities")).
			Select("user_id", "provider_kind", "created_at").
			Where("user_id in ?", userIDs).
			Order("user_id asc, created_at asc").
			Find(&extRows).Error; err != nil {
			return nil, nil, err
		}
		providersByUser := make(map[int64]string, len(extRows))
		for _, er := range extRows {
			if er.ProviderKind != "" {
				if _, exists := providersByUser[er.UserID]; !exists {
					providersByUser[er.UserID] = er.ProviderKind
				}
			}
		}
		for i := range views {
			if pk, ok := providersByUser[views[i].ID]; ok {
				views[i].AuthProvider = pk
			}
		}
	}
	var next *string
	if hasMore && len(rows) > 0 {
		cursor := strconv.FormatInt(rows[len(rows)-1].ID, 10)
		next = &cursor
	}
	return views, next, nil
}

// CreateUser creates a user as an administrator: immediately active with zero business privileges. role accepts 'user' | 'admin' (default 'user').
func (s *Service) CreateUser(ctx context.Context, actor ActorRef, username, displayName, email, password string, meta RequestMeta, roles ...string) (*UserView, error) {
	if username == "" || displayName == "" || len(password) < 12 || !validOptionalEmail(email) {
		return nil, bizerr.ErrValidationFailed
	}
	role := "user"
	if len(roles) > 0 && roles[0] != "" {
		role = roles[0]
	}
	if role != "user" && role != "admin" {
		return nil, bizerr.ErrValidationFailed
	}
	user, err := s.createUserRowWithRole(ctx, username, displayName, email, password, role)
	if err != nil {
		return nil, err
	}
	view := UserViewOf(user)
	_ = s.audit.Audit(ctx, nil, auditlog.AuditInput{
		EventType: "user.created", ActorKind: "user", ActorID: &actor.UserID, ActorUsername: &actor.Username,
		ResourceType: "user", ResourceID: &user.ID, Action: "create_user", Outcome: "succeeded",
		RequestID: ptr.NonZero(meta.RequestID),
		Metadata:  map[string]any{"username": user.Username, "role": view.Role},
	})
	return &view, nil
}

// UpdateUser updates display_name/email/role (optimistic lock). Username and built-in admin status are immutable.
func (s *Service) UpdateUser(ctx context.Context, actor ActorRef, userID int64, expectVersion int64, displayName *string, email *string, meta RequestMeta, roles ...*string) (*UserView, error) {
	var rolePtr *string
	if len(roles) > 0 {
		rolePtr = roles[0]
	}
	if displayName == nil && email == nil && rolePtr == nil {
		return nil, bizerr.ErrValidationFailed
	}
	updates := map[string]any{"version": gorm.Expr("version + 1"), "updated_at": time.Now().UTC()}
	if displayName != nil {
		if *displayName == "" {
			return nil, bizerr.ErrValidationFailed
		}
		updates["display_name"] = *displayName
	}
	if email != nil {
		if !validOptionalEmail(*email) {
			return nil, bizerr.ErrValidationFailed
		}
		updates["email"] = nilIfEmpty(email)
	}
	if rolePtr != nil {
		if *rolePtr != "user" && *rolePtr != "admin" {
			return nil, bizerr.ErrValidationFailed
		}
		var target UserModel
		if err := s.db.WithContext(ctx).Table(settingsmodel.Table(s.db, "users")).Where("id = ?", userID).First(&target).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, bizerr.ErrNotFound
			}
			return nil, err
		}
		if target.IsBuiltinAdmin && *rolePtr != "admin" {
			return nil, bizerr.AdminImmutableError{}
		}
		updates["role"] = *rolePtr
	}
	res := s.db.WithContext(ctx).Table(settingsmodel.Table(s.db, "users")).
		Where("id = ? and version = ?", userID, expectVersion).
		Updates(updates)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		if s.userExists(ctx, userID) {
			return nil, bizerr.ErrVersionConflict
		}
		return nil, bizerr.ErrNotFound
	}
	var user UserModel
	if err := s.db.WithContext(ctx).Table(settingsmodel.Table(s.db, "users")).Where("id = ?", userID).First(&user).Error; err != nil {
		return nil, err
	}
	view := UserViewOf(&user)
	if provider, err := s.AuthProviderOf(ctx, user.ID); err == nil && provider != "" {
		view.AuthProvider = provider
	}
	_ = s.audit.Audit(ctx, nil, auditlog.AuditInput{
		EventType: "user.updated", ActorKind: "user", ActorID: &actor.UserID, ActorUsername: &actor.Username,
		ResourceType: "user", ResourceID: &userID, Action: "update_user", Outcome: "succeeded",
		RequestID: ptr.NonZero(meta.RequestID),
		Metadata:  map[string]any{"role": view.Role},
	})
	return &view, nil
}

// ResetUserPassword resets a local non-builtin user's password as an administrator,
// revokes all active sessions of the target user, and records an audit entry.
func (s *Service) ResetUserPassword(ctx context.Context, actor ActorRef, userID int64, newPassword string, meta RequestMeta) error {
	if userID <= 0 {
		return bizerr.ErrValidationFailed
	}
	if len(newPassword) < 12 || len(newPassword) > 1024 {
		return bizerr.ErrValidationFailed
	}
	var user UserModel
	if err := s.db.WithContext(ctx).Table(settingsmodel.Table(s.db, "users")).Where("id = ?", userID).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return bizerr.ErrNotFound
		}
		return err
	}
	if user.IsBuiltinAdmin {
		return bizerr.AdminImmutableError{}
	}
	var external int64
	if err := s.db.WithContext(ctx).Table(settingsmodel.Table(s.db, "external_identities")).
		Where("user_id = ?", userID).Count(&external).Error; err != nil {
		return err
	}
	if external > 0 {
		return bizerr.ErrPasswordManagedByIdentitySource
	}
	// Run Argon2id hashing outside any FOR UPDATE transaction (guardrail #8).
	hash, err := HashPasswordCtx(ctx, newPassword)
	if err != nil {
		return err
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var locked UserModel
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Table(settingsmodel.Table(tx, "users")).
			Where("id = ?", userID).First(&locked).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return bizerr.ErrNotFound
			}
			return err
		}
		if locked.IsBuiltinAdmin {
			return bizerr.AdminImmutableError{}
		}
		var lockedExternal int64
		if err := tx.Table(settingsmodel.Table(tx, "external_identities")).
			Where("user_id = ?", userID).Count(&lockedExternal).Error; err != nil {
			return err
		}
		if lockedExternal > 0 {
			return bizerr.ErrPasswordManagedByIdentitySource
		}
		if err := tx.Table(settingsmodel.Table(tx, "users")).Where("id = ?", userID).
			Updates(map[string]any{
				"password_hash": hash,
				"version":       gorm.Expr("version + 1"),
				"updated_at":    time.Now().UTC(),
			}).Error; err != nil {
			return err
		}
		if err := s.sessions.RevokeByUser(ctx, tx, locked.ID, "admin_password_reset"); err != nil {
			return err
		}
		return s.audit.Audit(ctx, nil, auditlog.AuditInput{
			EventType:     "user.password_reset_by_admin",
			ActorKind:     "user",
			ActorID:       ptr.NonZero(actor.UserID),
			ActorUsername: ptr.NonZero(actor.Username),
			ResourceType:  "user",
			ResourceID:    &locked.ID,
			Action:        "reset_user_password",
			Outcome:       "succeeded",
			RequestID:     ptr.NonZero(meta.RequestID),
			SourceIP:      ptr.NonZero(meta.SourceIP),
			UserAgent:     ptr.NonZero(meta.UserAgent),
		})
	})
}

// DeletionImpactBlocker represents a single blocker in the user deletion impact report.
type DeletionImpactBlocker struct {
	Code  string `json:"code"`
	Count int64  `json:"count"`
}

// DeletionImpact conforms to OpenAPI UserDeletionImpact.
type DeletionImpact struct {
	UserID              int64                   `json:"user_id"`
	CanDelete           bool                    `json:"can_delete"`
	Blockers            []DeletionImpactBlocker `json:"blockers"`
	FlowActorReferences int64                   `json:"flow_actor_references"`
	// PermissionGroupMemberships and ActiveQueryGrants belong to the retired
	// permission-group and query-grant stores and stay zero for contract stability.
	PermissionGroupMemberships   int64     `json:"permission_group_memberships"`
	ActiveQueryGrants            int64     `json:"active_query_grants"`
	ActiveQuerySessions          int64     `json:"active_query_sessions"`
	HistoricalSnapshotsPreserved bool      `json:"historical_snapshots_preserved"`
	CalculatedAt                 time.Time `json:"calculated_at"`
}

// nonTerminalOrderStates matches non-terminal states of the work-order state machine.
var nonTerminalOrderStates = []string{
	"pending_approval", "pending_execution", "executing", "blocked", "unknown",
}

// GetDeletionImpact computes the impact of deleting a user (read-only).
func (s *Service) GetDeletionImpact(ctx context.Context, actor ActorRef, userID int64) (*DeletionImpact, error) {
	var user UserModel
	if err := s.db.WithContext(ctx).Table(settingsmodel.Table(s.db, "users")).Where("id = ?", userID).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, bizerr.ErrNotFound
		}
		return nil, err
	}
	impact := &DeletionImpact{
		UserID:    userID,
		CanDelete: true,
		// Serialize as [] rather than null when there are no blockers (contract UserDeletionImpact.blockers is an array, F12 #018).
		Blockers:                     []DeletionImpactBlocker{},
		HistoricalSnapshotsPreserved: true,
		CalculatedAt:                 time.Now().UTC(),
	}
	db := s.db.WithContext(ctx)
	if user.IsBuiltinAdmin {
		impact.Blockers = append(impact.Blockers, DeletionImpactBlocker{Code: "builtin_admin_immutable", Count: 1})
	}
	var activeOrders int64
	if err := db.Table(settingsmodel.Table(s.db, "work_orders")).
		Where("submitter_user_id_snapshot = ? and state in ?", userID, nonTerminalOrderStates).
		Count(&activeOrders).Error; err != nil {
		return nil, err
	}
	if activeOrders > 0 {
		impact.Blockers = append(impact.Blockers, DeletionImpactBlocker{Code: "active_orders", Count: activeOrders})
	}
	if err := db.Table(settingsmodel.Table(s.db, "work_order_approval_actors")).
		Where("reviewer_user_id_snapshot = ?", userID).
		Count(&impact.FlowActorReferences).Error; err != nil {
		return nil, err
	}
	if err := db.Table(settingsmodel.Table(s.db, "query_sessions")).
		Where("user_id_snapshot = ? and state = 'active'", userID).
		Count(&impact.ActiveQuerySessions).Error; err != nil {
		return nil, err
	}
	impact.CanDelete = len(impact.Blockers) == 0
	return impact, nil
}

// DeleteUser executes the delete_user command (serializable):
// after verifying the user is not the built-in admin and has no non-terminal work orders, removes the
// user's private domain rows, closes active query sessions, deletes the user row, and writes
// domain_events/outbox and audit records in the same transaction.
func (s *Service) DeleteUser(ctx context.Context, actor ActorRef, userID int64, expectVersion int64, meta RequestMeta) error {
	var username string
	err := dbtx.Serializable(ctx, s.db, func(idTx *gorm.DB) error {
		var user UserModel
		if err := idTx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Table(settingsmodel.Table(idTx, "users")).
			Where("id = ?", userID).First(&user).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return bizerr.ErrNotFound
			}
			return err
		}
		if user.IsBuiltinAdmin {
			return bizerr.AdminImmutableError{}
		}
		if user.Version != expectVersion {
			return bizerr.ErrConcurrentModification
		}
		username = user.Username
		if err := s.cleanupUserDomains(ctx, idTx, userID); err != nil {
			return err
		}
		if err := idTx.Table(settingsmodel.Table(idTx, "external_identities")).Where("user_id = ?", userID).Delete(&ExternalIdentityModel{}).Error; err != nil {
			return err
		}
		if err := idTx.Exec("delete from "+settingsmodel.Table(idTx, "auth_sessions")+" where user_id = ?", userID).Error; err != nil {
			return err
		}
		res := idTx.Table(settingsmodel.Table(idTx, "users")).Where("id = ?", userID).Delete(&UserModel{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return bizerr.ErrNotFound
		}
		return nil
	})
	if err != nil {
		return err
	}
	actorSnap := auditlog.UserActor(actor.UserID, actor.Username)
	if err := s.audit.Emit(ctx, nil, "user.deleted", fmt.Sprintf("user:%d", userID), actorSnap, map[string]any{
		"user_id": userID, "username": username,
	}); err != nil {
		return err
	}
	if err := s.audit.Audit(ctx, nil, auditlog.AuditInput{
		EventType: "user.deleted", ActorKind: "user", ActorID: &actor.UserID, ActorUsername: &actor.Username,
		ResourceType: "user", ResourceID: &userID, Action: "delete_user", Outcome: "succeeded",
		RequestID: ptr.NonZero(meta.RequestID),
	}); err != nil {
		return err
	}
	s.notifyUserDeleted(userID)
	return nil
}

// cleanupUserDomains removes the user's private rows (drafts, assistant history,
// diagnostics reports, database memberships) and closes active query sessions,
// while preserving submitted orders and approval snapshots.
func (s *Service) cleanupUserDomains(ctx context.Context, tx *gorm.DB, userID int64) error {
	var activeOrders int64
	if err := tx.Table(settingsmodel.Table(tx, "work_orders")).
		Where("submitter_user_id_snapshot = ? and state in ?", userID, nonTerminalOrderStates).
		Count(&activeOrders).Error; err != nil {
		return err
	}
	if activeOrders > 0 {
		return bizerr.ActiveOrdersError{Count: activeOrders}
	}
	// Only unsubmitted drafts belong to the user; submitted orders and their
	// approval snapshots stay immutable for audit.
	if err := tx.Exec(`delete from `+settingsmodel.Table(tx, "work_orders")+
		` where submitter_user_id_snapshot = ? and state = 'draft'`, userID).Error; err != nil {
		return err
	}
	if err := tx.Exec(`delete from `+settingsmodel.Table(tx, "ai_assistant_messages")+` where user_id = ?`, userID).Error; err != nil {
		return err
	}
	if err := tx.Exec(`delete from `+settingsmodel.Table(tx, "ai_assistant_sessions")+` where user_id = ?`, userID).Error; err != nil {
		return err
	}
	if err := tx.Exec(`delete from `+settingsmodel.Table(tx, "sql_diagnostics_ai_reports")+` where user_id = ?`, userID).Error; err != nil {
		return err
	}
	if err := tx.Exec(`delete from `+settingsmodel.Table(tx, "database_members")+` where user_id = ?`, userID).Error; err != nil {
		return err
	}
	// Close active query sessions (reason fixed to user_deleted).
	if err := tx.Exec(`update `+settingsmodel.Table(tx, "query_sessions")+` set state = 'user_deleted',
		closed_at = now(6), close_reason = 'user_deleted', version = version + 1
		where user_id_snapshot = ? and state = 'active'`, userID).Error; err != nil {
		return err
	}
	return nil
}

func (s *Service) userExists(ctx context.Context, userID int64) bool {
	var count int64
	_ = s.db.WithContext(ctx).Table(settingsmodel.Table(s.db, "users")).Where("id = ?", userID).Count(&count).Error
	return count > 0
}

func nilIfEmpty(s *string) any {
	if s == nil || *s == "" {
		return nil
	}
	return *s
}

func validOptionalEmail(email string) bool {
	trimmed := strings.TrimSpace(email)
	if trimmed == "" {
		return true
	}
	if len(trimmed) > 320 || strings.ContainsAny(trimmed, " \t\r\n") {
		return false
	}
	at := strings.IndexByte(trimmed, '@')
	if at <= 0 || at != strings.LastIndexByte(trimmed, '@') {
		return false
	}
	domain := trimmed[at+1:]
	dot := strings.IndexByte(domain, '.')
	return dot > 0 && dot < len(domain)-1
}
