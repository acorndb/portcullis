// repo.go persists AI assistant sessions, messages, and provider configuration
// in the MySQL metadata store. It is the only file in this package that talks
// to gorm so biz/services stay free of persistence details.
package assistant

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	bizerr "github.com/acorndb/portcullis/backend/internal/errors"
	"github.com/acorndb/portcullis/backend/pkg/pagecursor"
)

// Repo is the MySQL persistence gateway for the assistant domain.
type Repo struct {
	DB *gorm.DB
}

// NewRepository constructs the assistant repository.
func NewRepository(db *gorm.DB) *Repo {
	return &Repo{DB: db}
}

// CreateSession inserts a session row.
func (r *Repo) CreateSession(ctx context.Context, s *SessionModel) error {
	return r.DB.WithContext(ctx).Create(s).Error
}

// GetSession returns one session row by id.
func (r *Repo) GetSession(ctx context.Context, id int64) (*SessionModel, error) {
	var row SessionModel
	if err := r.DB.WithContext(ctx).Where("id = ?", id).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, bizerr.NotFound()
		}
		return nil, err
	}
	return &row, nil
}

// ListSessions returns one keyset page ordered by (updated_at, id) descending.
func (r *Repo) ListSessions(ctx context.Context, userID int64, limit int, after string) ([]SessionModel, *string, error) {
	now := time.Now().UTC()
	q := r.DB.WithContext(ctx).
		Where("user_id = ? and state = ? and expires_at > ?", userID, string(SessionStateActive), now).
		Order("updated_at desc, id desc").
		Limit(limit + 1)
	if after != "" {
		ts, id, err := pagecursor.DecodeInt(after)
		if err != nil {
			return nil, nil, bizerr.Validation("Invalid pagination cursor")
		}
		q = q.Where("(updated_at, id) < (?, ?)", ts, id)
	}
	var rows []SessionModel
	if err := q.Find(&rows).Error; err != nil {
		return nil, nil, err
	}
	var next *string
	if len(rows) > limit {
		rows = rows[:limit]
		cursor := pagecursor.EncodeInt(rows[len(rows)-1].UpdatedAt, rows[len(rows)-1].ID)
		next = &cursor
	}
	return rows, next, nil
}

// UpdateSession replaces the mutable session columns under an optimistic version check.
func (r *Repo) UpdateSession(ctx context.Context, s *SessionModel, expectVersion int64) error {
	res := r.DB.WithContext(ctx).Model(&SessionModel{}).
		Where("id = ? and version = ?", s.ID, expectVersion).
		Updates(map[string]any{
			"title_ciphertext":   s.TitleCiphertext,
			"title_nonce":        s.TitleNonce,
			"title_key_id":       s.TitleKeyID,
			"title_algorithm":    s.TitleAlgorithm,
			"active_database_id": s.ActiveDatabaseID,
			"active_schema_name": s.ActiveSchemaName,
			"selected_draft_id":  s.SelectedDraftID,
			"updated_at":         s.UpdatedAt,
			"version":            expectVersion + 1,
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return bizerr.Concurrent()
	}
	s.Version = expectVersion + 1
	return nil
}

// DeleteSession soft-deletes a session owned by userID under the expected version.
func (r *Repo) DeleteSession(ctx context.Context, id, userID int64, expectVersion int64) error {
	res := r.DB.WithContext(ctx).Model(&SessionModel{}).
		Where("id = ? and user_id = ? and version = ? and state = ?", id, userID, expectVersion, string(SessionStateActive)).
		Updates(map[string]any{
			"state":      string(SessionStateDeleted),
			"updated_at": time.Now().UTC(),
			"version":    expectVersion + 1,
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return bizerr.Concurrent()
	}
	return nil
}

// CountMessages returns the number of persisted messages in a session.
func (r *Repo) CountMessages(ctx context.Context, sessionID int64) (int64, error) {
	var count int64
	err := r.DB.WithContext(ctx).Model(&MessageModel{}).
		Where("session_id = ?", sessionID).Count(&count).Error
	return count, err
}

// MaxSequence returns the highest persisted message sequence for a session.
func (r *Repo) MaxSequence(ctx context.Context, sessionID int64) (int64, error) {
	var seq int64
	err := r.DB.WithContext(ctx).Model(&MessageModel{}).
		Where("session_id = ?", sessionID).
		Select("coalesce(max(sequence), 0)").Scan(&seq).Error
	return seq, err
}

// CountActiveSessions counts non-expired active sessions for one user.
func (r *Repo) CountActiveSessions(ctx context.Context, userID int64, now time.Time) (int64, error) {
	var count int64
	err := r.DB.WithContext(ctx).Model(&SessionModel{}).
		Where("user_id = ? and state = ? and expires_at > ?", userID, string(SessionStateActive), now).
		Count(&count).Error
	return count, err
}

// GetMessage returns one message owned by the session's user.
func (r *Repo) GetMessage(ctx context.Context, sessionID, messageID, userID int64) (*MessageModel, error) {
	var row MessageModel
	if err := r.DB.WithContext(ctx).
		Where("id = ? and session_id = ? and user_id = ?", messageID, sessionID, userID).
		First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, bizerr.NotFound()
		}
		return nil, err
	}
	return &row, nil
}

// CreateMessages inserts the user/assistant turn atomically.
func (r *Repo) CreateMessages(ctx context.Context, rows []*MessageModel) error {
	if len(rows) == 0 {
		return nil
	}
	return r.DB.WithContext(ctx).Create(rows).Error
}

// CreateMessage inserts one message row.
func (r *Repo) CreateMessage(ctx context.Context, m *MessageModel) error {
	return r.DB.WithContext(ctx).Create(m).Error
}

// ListMessages returns the session history in sequence order.
func (r *Repo) ListMessages(ctx context.Context, sessionID, userID int64) ([]MessageModel, error) {
	var rows []MessageModel
	err := r.DB.WithContext(ctx).
		Where("session_id = ? and user_id = ?", sessionID, userID).
		Order("sequence asc").Find(&rows).Error
	return rows, err
}

// EnabledProviders returns the enabled provider chain ordered by priority.
func (r *Repo) EnabledProviders(ctx context.Context) ([]ProviderModel, error) {
	var rows []ProviderModel
	err := r.DB.WithContext(ctx).Where("enabled = ?", true).
		Order("priority asc, created_at asc").Find(&rows).Error
	return rows, err
}
