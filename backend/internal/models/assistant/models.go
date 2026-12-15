// models.go defines the MySQL GORM models for the v1 AI Assistant domain.
// Tables live in the MySQL metadata schema (db/mysql/schema.sql); JSON tags and
// GORM association fields are forbidden on persistence models.
package assistant

import "time"

// SessionModel maps to t_ai_assistant_sessions.
type SessionModel struct {
	ID               int64     `gorm:"column:id;primaryKey"`
	UserID           int64     `gorm:"column:user_id"`
	TitleCiphertext  []byte    `gorm:"column:title_ciphertext"`
	TitleNonce       []byte    `gorm:"column:title_nonce"`
	TitleKeyID       string    `gorm:"column:title_key_id"`
	TitleAlgorithm   string    `gorm:"column:title_algorithm"`
	State            string    `gorm:"column:state"`
	ActiveDatabaseID *int64    `gorm:"column:active_database_id"`
	ActiveSchemaName *string   `gorm:"column:active_schema_name"`
	SelectedDraftID  *int64    `gorm:"column:selected_draft_id"`
	ExpiresAt        time.Time `gorm:"column:expires_at"`
	Version          int64     `gorm:"column:version"`
	CreatedAt        time.Time `gorm:"column:created_at"`
	UpdatedAt        time.Time `gorm:"column:updated_at"`
}

func (SessionModel) TableName() string { return "t_ai_assistant_sessions" }

// MessageModel maps to t_ai_assistant_messages. Content and the optional SQL
// draft snapshot are sealed with the platform payload key.
type MessageModel struct {
	ID                int64     `gorm:"column:id;primaryKey"`
	SessionID         int64     `gorm:"column:session_id"`
	UserID            int64     `gorm:"column:user_id"`
	Sequence          int64     `gorm:"column:sequence"`
	Role              string    `gorm:"column:role"`
	Capability        string    `gorm:"column:capability"`
	State             string    `gorm:"column:state"`
	ContentCiphertext []byte    `gorm:"column:content_ciphertext"`
	ContentNonce      []byte    `gorm:"column:content_nonce"`
	ContentKeyID      string    `gorm:"column:content_key_id"`
	ContentAlgorithm  string    `gorm:"column:content_algorithm"`
	DraftCiphertext   []byte    `gorm:"column:draft_ciphertext"`
	DraftNonce        []byte    `gorm:"column:draft_nonce"`
	DraftKeyID        *string   `gorm:"column:draft_key_id"`
	DraftAlgorithm    *string   `gorm:"column:draft_algorithm"`
	FailureCode       *int      `gorm:"column:failure_code"`
	CreatedAt         time.Time `gorm:"column:created_at"`
}

func (MessageModel) TableName() string { return "t_ai_assistant_messages" }

// ProviderModel maps to t_ai_providers.
type ProviderModel struct {
	ID               int64     `gorm:"column:id;primaryKey"`
	Name             string    `gorm:"column:name"`
	BaseURL          string    `gorm:"column:base_url"`
	ModelName        string    `gorm:"column:model_name"`
	APIKeyCiphertext []byte    `gorm:"column:api_key_ciphertext"`
	APIKeyNonce      []byte    `gorm:"column:api_key_nonce"`
	APIKeyKeyID      *string   `gorm:"column:api_key_key_id"`
	APIKeyAlgorithm  *string   `gorm:"column:api_key_algorithm"`
	Enabled          bool      `gorm:"column:enabled"`
	Priority         int       `gorm:"column:priority"`
	CreatedAt        time.Time `gorm:"column:created_at"`
	UpdatedAt        time.Time `gorm:"column:updated_at"`
}

func (ProviderModel) TableName() string { return "t_ai_providers" }
