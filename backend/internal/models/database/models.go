// Package database holds the MySQL persistence models for the database-first
// domain: connection identity, per-purpose credential envelopes and TLS
// material. Tables are t_-prefixed and use the v1 "database" vocabulary; the
// CMDB profile columns stay in t_database.
package database

import "time"

// DatabaseModel maps to t_databases.
type DatabaseModel struct {
	ID                  int64     `gorm:"column:id;primaryKey"`
	Name                string    `gorm:"column:name"`
	Engine              string    `gorm:"column:engine"`
	CompatibilityMode   string    `gorm:"column:compatibility_mode"`
	DeploymentKind      string    `gorm:"column:deployment_kind"`
	Host                string    `gorm:"column:host"`
	Port                int       `gorm:"column:port"`
	DatabaseName        *string   `gorm:"column:database_name"`
	VersionConstraint   *string   `gorm:"column:version_constraint"`
	Enabled             bool      `gorm:"column:enabled"`
	TestPurpose         string    `gorm:"column:test_purpose"`
	IdentityFingerprint *string   `gorm:"column:identity_fingerprint"`
	Metadata            []byte    `gorm:"column:metadata"`
	Version             int64     `gorm:"column:version"`
	CreatedByUserID     int64     `gorm:"column:created_by_user_id"`
	CreatedAt           time.Time `gorm:"column:created_at"`
	UpdatedAt           time.Time `gorm:"column:updated_at"`
}

func (DatabaseModel) TableName() string { return "t_databases" }

// CredentialModel maps to t_database_credentials. The generated active_purpose
// column is intentionally absent: MySQL maintains it from enabled + purpose.
type CredentialModel struct {
	ID                   int64     `gorm:"column:id;primaryKey"`
	DatabaseID           int64     `gorm:"column:database_id"`
	Purpose              string    `gorm:"column:purpose"`
	CredentialCiphertext []byte    `gorm:"column:credential_ciphertext"`
	CredentialNonce      []byte    `gorm:"column:credential_nonce"`
	CredentialKeyID      string    `gorm:"column:credential_key_id"`
	CredentialAlgorithm  string    `gorm:"column:credential_algorithm"`
	Enabled              bool      `gorm:"column:enabled"`
	CreatedAt            time.Time `gorm:"column:created_at"`
	UpdatedAt            time.Time `gorm:"column:updated_at"`
}

func (CredentialModel) TableName() string { return "t_database_credentials" }

// TLSMaterialModel maps to t_database_tls_materials.
type TLSMaterialModel struct {
	ID                 int64     `gorm:"column:id;primaryKey"`
	DatabaseID         int64     `gorm:"column:database_id"`
	Purpose            string    `gorm:"column:purpose"`
	VerifyServer       bool      `gorm:"column:verify_server"`
	ServerName         *string   `gorm:"column:server_name"`
	MaterialCiphertext []byte    `gorm:"column:material_ciphertext"`
	MaterialNonce      []byte    `gorm:"column:material_nonce"`
	MaterialKeyID      *string   `gorm:"column:material_key_id"`
	MaterialAlgorithm  *string   `gorm:"column:material_algorithm"`
	CreatedAt          time.Time `gorm:"column:created_at"`
	UpdatedAt          time.Time `gorm:"column:updated_at"`
}

func (TLSMaterialModel) TableName() string { return "t_database_tls_materials" }
