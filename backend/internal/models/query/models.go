// models.go defines the MySQL-backed Query domain GORM models
// (t_query_sessions, t_query_session_capabilities, t_query_executions, t_query_cursors).
package query

import "time"

// QuerySessionModel maps to t_query_sessions. The database-first console scopes
// every session to one database; flow-scoped sessions are historical only.
type QuerySessionModel struct {
	ID               int64      `gorm:"column:id;primaryKey"`
	UserIDSnapshot   int64      `gorm:"column:user_id_snapshot"`
	UsernameSnapshot string     `gorm:"column:username_snapshot"`
	FlowIDSnapshot   *string    `gorm:"column:flow_id_snapshot"`
	DatabaseID       *int64     `gorm:"column:database_id"`
	FlowNameSnapshot string     `gorm:"column:flow_name_snapshot"`
	GrantID          *string    `gorm:"column:grant_id"`
	ApprovalRequired bool       `gorm:"column:approval_required_snapshot"`
	State            string     `gorm:"column:state"`
	Version          int64      `gorm:"column:version"`
	CreatedAt        time.Time  `gorm:"column:created_at"`
	LastSeenAt       time.Time  `gorm:"column:last_seen_at"`
	ClosedAt         *time.Time `gorm:"column:closed_at"`
	CloseReason      *string    `gorm:"column:close_reason"`
}

func (QuerySessionModel) TableName() string { return "t_query_sessions" }

// QuerySessionCapabilityModel maps to query_session_capabilities.
type QuerySessionCapabilityModel struct {
	SessionID            int64  `gorm:"column:session_id"`
	DatabaseID           int64  `gorm:"column:datasource_id"`
	DatabaseNameSnapshot string `gorm:"column:datasource_name_snapshot"`
	DatabaseIdentityFP   string `gorm:"column:datasource_identity_fingerprint"`
	State                string `gorm:"column:state"`
	CanQuery             bool   `gorm:"column:can_query"`
	CanExport            bool   `gorm:"column:can_export"`
}

func (QuerySessionCapabilityModel) TableName() string { return "t_query_session_capabilities" }

// QueryExecutionModel maps to query_executions.
type QueryExecutionModel struct {
	ID                     int64      `gorm:"column:id;primaryKey"`
	SessionID              int64      `gorm:"column:session_id"`
	UserIDSnapshot         int64      `gorm:"column:user_id_snapshot"`
	DatabaseID             int64      `gorm:"column:datasource_id"`
	QueryPayloadCiphertext []byte     `gorm:"column:query_payload_ciphertext"`
	QueryPayloadNonce      []byte     `gorm:"column:query_payload_nonce"`
	QueryPayloadKeyID      string     `gorm:"column:query_payload_key_id"`
	QueryPayloadAlgorithm  string     `gorm:"column:query_payload_algorithm"`
	SQLHMAC                string     `gorm:"column:sql_hmac"`
	FingerprintHMAC        string     `gorm:"column:fingerprint_hmac"`
	State                  string     `gorm:"column:state"`
	TimeoutMS              int        `gorm:"column:timeout_ms"`
	ElapsedMS              *int       `gorm:"column:elapsed_ms"`
	StreamedRowCount       int64      `gorm:"column:streamed_row_count"`
	BusinessErrCode        *int       `gorm:"column:business_err_code"`
	FailureName            *string    `gorm:"column:failure_name"`
	CreatedAt              time.Time  `gorm:"column:created_at"`
	FinishedAt             *time.Time `gorm:"column:finished_at"`
}

func (QueryExecutionModel) TableName() string { return "t_query_executions" }

// QueryCursorModel maps to query_cursors.
type QueryCursorModel struct {
	ID                    int64      `gorm:"column:id;primaryKey"`
	ExecutionID           int64      `gorm:"column:execution_id"`
	CursorTokenHash       string     `gorm:"column:cursor_token_hash"`
	OwnerInstanceID       string     `gorm:"column:owner_instance_id"`
	FenceToken            int64      `gorm:"column:fence_token"`
	Purpose               string     `gorm:"column:purpose"`
	CursorStateCiphertext []byte     `gorm:"column:cursor_state_ciphertext"`
	CursorStateNonce      []byte     `gorm:"column:cursor_state_nonce"`
	CursorStateKeyID      string     `gorm:"column:cursor_state_key_id"`
	CursorStateAlgorithm  string     `gorm:"column:cursor_state_algorithm"`
	NextPageNumber        int64      `gorm:"column:next_page_number"`
	CreatedAt             time.Time  `gorm:"column:created_at"`
	ExpiresAt             time.Time  `gorm:"column:expires_at"`
	AbsoluteExpiresAt     time.Time  `gorm:"column:absolute_expires_at"`
	ConsumedAt            *time.Time `gorm:"column:consumed_at"`
}

func (QueryCursorModel) TableName() string { return "t_query_cursors" }
