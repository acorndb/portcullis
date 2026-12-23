package identity

import (
	"context"
	"time"
)

// FindActiveSessionByTokenHash loads an unrevoked, unexpired session by token hash.
func (r *Repo) FindActiveSessionByTokenHash(ctx context.Context, tokenHash string) (*AuthSessionModel, error) {
	var row AuthSessionModel
	err := r.db.WithContext(ctx).Table(tableFor(r.db, "auth_sessions")).
		Where("token_hash = ? and revoked_at is null and expires_at > now()", tokenHash).
		First(&row).Error
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// FindSessionUser loads the identity fields of the user bound to a session.
func (r *Repo) FindSessionUser(ctx context.Context, userID int64) (*UserModel, error) {
	var user UserModel
	err := r.db.WithContext(ctx).Table(tableFor(r.db, "users")).Select("id", "username", "is_builtin_admin", "role").
		Where("id = ?", userID).First(&user).Error
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// CreateAuthSession inserts a session row.
func (r *Repo) CreateAuthSession(ctx context.Context, row *AuthSessionModel) error {
	return r.db.WithContext(ctx).Table(tableFor(r.db, "auth_sessions")).Create(row).Error
}

// RevokeSessionsByTokenHash revokes the active session matching tokenHash.
func (r *Repo) RevokeSessionsByTokenHash(ctx context.Context, tokenHash string, now time.Time, reason string) error {
	return r.db.WithContext(ctx).
		Table(tableFor(r.db, "auth_sessions")).
		Where("token_hash = ? and revoked_at is null", tokenHash).
		Updates(map[string]any{"revoked_at": now, "revoke_reason": reason}).Error
}

// RevokeSessionsByUser revokes all active sessions of a user, using tx when provided.
func (r *Repo) RevokeSessionsByUser(ctx context.Context, tx *Tx, userID int64, reason string, now time.Time) error {
	db := r.db
	if tx != nil {
		db = tx.db
	}
	return db.WithContext(ctx).
		Table(tableFor(db, "auth_sessions")).
		Where("user_id = ? and revoked_at is null", userID).
		Updates(map[string]any{"revoked_at": now, "revoke_reason": reason}).Error
}

// DeleteAuthSessionsByUser deletes all sessions of a user.
func (tx *Tx) DeleteAuthSessionsByUser(ctx context.Context, userID int64) error {
	return tx.db.WithContext(ctx).Exec("delete from "+tableFor(tx.db, "auth_sessions")+" where user_id = ?", userID).Error
}
