// catalog_reader.go reads target-database schema metadata for the AI assistant.
// It uses the v1 MySQL database rows (t_databases + t_database_credentials +
// t_database_tls_materials) and the read-only PurposeQuery/PurposeReview pool,
// so the assistant never depends on the legacy datasource service.
package assistant

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"errors"
	"strings"

	bizerr "github.com/acorndb/portcullis/backend/internal/errors"

	"github.com/acorndb/portcullis/backend/internal/crypto"
	"github.com/acorndb/portcullis/backend/internal/database"
	dbmodel "github.com/acorndb/portcullis/backend/internal/models/database"
)

// ColumnFact is the provider-safe structural description of one column.
type ColumnFact struct {
	Name            string `json:"name"`
	Ordinal         int    `json:"ordinal"`
	DataType        string `json:"data_type"`
	Nullable        bool   `json:"nullable"`
	IsPrimaryKey    bool   `json:"is_primary_key"`
	IsUnique        bool   `json:"is_unique"`
	DefaultBehavior string `json:"default_behavior"`
	Comment         string `json:"comment,omitempty"`
}

// IndexFact is the provider-safe structural description of one index.
type IndexFact struct {
	Name    string   `json:"name"`
	Primary bool     `json:"primary"`
	Unique  bool     `json:"unique"`
	Columns []string `json:"columns"`
}

// TableDescription is the metadata sent to the model for one table.
type TableDescription struct {
	Schema  string       `json:"schema"`
	Table   string       `json:"table"`
	Columns []ColumnFact `json:"columns"`
	Indexes []IndexFact  `json:"indexes,omitempty"`
}

// DatabaseInfo is the assistant's need-to-know view of one v1 database.
type DatabaseInfo struct {
	ID                int64
	Name              string
	Engine            string
	CompatibilityMode string
	DefaultSchema     string
}

// DatabaseInfo loads the database identity used to build the prompt.
func (r *CatalogReader) DatabaseInfo(ctx context.Context, databaseID int64) (*DatabaseInfo, error) {
	row, err := r.Databases.Get(ctx, databaseID)
	if err != nil {
		if errors.Is(err, bizerr.ErrNotFound) {
			return nil, bizerr.NotFound()
		}
		return nil, err
	}
	if !row.Enabled {
		return nil, bizerr.NotFound()
	}
	info := &DatabaseInfo{
		ID:                row.ID,
		Name:              row.Name,
		Engine:            row.Engine,
		CompatibilityMode: row.CompatibilityMode,
	}
	if row.DatabaseName != nil && strings.TrimSpace(*row.DatabaseName) != "" {
		info.DefaultSchema = *row.DatabaseName
	} else if row.CompatibilityMode == "postgresql" {
		info.DefaultSchema = "public"
	}
	return info, nil
}

// CatalogReader reads schema metadata from the target database using the v1
// read-only credential.
type CatalogReader struct {
	Databases *dbmodel.Repo
	Crypter   *crypto.Crypter
}

// ListTables lists the tables visible in one schema.
func (r *CatalogReader) ListTables(ctx context.Context, databaseID int64, schema string) ([]string, error) {
	adapter, pool, cleanup, err := r.open(ctx, databaseID)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	return adapter.ListTables(ctx, pool, schema)
}

// Describe returns columns and indexes for one table.
func (r *CatalogReader) Describe(ctx context.Context, databaseID int64, schema, table string) (*TableDescription, error) {
	adapter, pool, cleanup, err := r.open(ctx, databaseID)
	if err != nil {
		return nil, err
	}
	defer cleanup()

	columns, err := adapter.ListColumns(ctx, pool, schema, table)
	if err != nil {
		return nil, err
	}
	if len(columns) == 0 {
		return nil, bizerr.Validation("table metadata is empty")
	}
	indexes, err := adapter.ListIndexes(ctx, pool, schema, table)
	if err != nil {
		return nil, err
	}
	out := &TableDescription{Schema: schema, Table: table}
	for _, c := range columns {
		out.Columns = append(out.Columns, ColumnFact{
			Name:            c.ColumnName,
			Ordinal:         c.Ordinal,
			DataType:        c.DatabaseType,
			Nullable:        c.Nullable,
			IsPrimaryKey:    strings.Contains(strings.ToUpper(c.ColumnKey), "PRI"),
			IsUnique:        strings.Contains(strings.ToUpper(c.ColumnKey), "UNI"),
			DefaultBehavior: classifyDefaultBehavior(c.ColumnDeflt, c.ColumnExtra),
			Comment:         strings.TrimSpace(c.ColumnRemark),
		})
	}
	for _, idx := range indexes {
		out.Indexes = append(out.Indexes, IndexFact{
			Name:    idx.IndexName,
			Primary: idx.Primary,
			Unique:  !idx.NonUnique,
			Columns: idx.ColumnNames,
		})
	}
	return out, nil
}

func classifyDefaultBehavior(columnDefault, columnExtra string) string {
	extra := strings.ToLower(strings.TrimSpace(columnExtra))
	def := strings.ToLower(strings.TrimSpace(columnDefault))
	switch {
	case strings.Contains(extra, "auto_increment"), strings.Contains(extra, "identity"):
		return "auto_increment"
	case strings.Contains(extra, "generated"), strings.Contains(extra, "virtual"), strings.Contains(extra, "stored"):
		return "generated"
	case strings.Contains(def, "nextval("):
		return "sequence"
	case def != "" && def != "null":
		return "server_default"
	default:
		return "none"
	}
}

func (r *CatalogReader) open(ctx context.Context, databaseID int64) (database.Adapter, *database.PurposePool, func(), error) {
	if r == nil || r.Databases == nil || r.Crypter == nil {
		return nil, nil, nil, bizerr.AssistantDatabaseForbidden()
	}
	row, err := r.Databases.Get(ctx, databaseID)
	if err != nil {
		if errors.Is(err, bizerr.ErrNotFound) {
			return nil, nil, nil, bizerr.AssistantDatabaseForbidden()
		}
		return nil, nil, nil, err
	}
	if !row.Enabled {
		return nil, nil, nil, bizerr.AssistantDatabaseForbidden()
	}
	cred, purpose, err := r.openCredential(ctx, databaseID)
	if err != nil {
		return nil, nil, nil, err
	}
	mat, err := r.openTLS(ctx, databaseID)
	if err != nil {
		return nil, nil, nil, err
	}
	dbName := ""
	if row.DatabaseName != nil {
		dbName = *row.DatabaseName
	}
	ep := database.Endpoint{
		Host:             row.Host,
		Port:             row.Port,
		DatabaseName:     dbName,
		CompatibilityMod: row.CompatibilityMode,
	}
	var adapter database.Adapter
	switch row.CompatibilityMode {
	case "mysql":
		adapter = database.NewMySQLAdapter(ep, database.AdapterOptions{})
	case "postgresql":
		adapter = database.NewPostgreSQLAdapter(ep, database.AdapterOptions{})
	default:
		return nil, nil, nil, bizerr.AssistantDatabaseForbidden()
	}
	pool, err := adapter.OpenPurposePool(ctx, purpose, cred, mat)
	if err != nil {
		_ = adapter.Close()
		return nil, nil, nil, err
	}
	return adapter, pool, func() {
		_ = pool.Close()
		_ = adapter.Close()
	}, nil
}

type credentialPayload struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (r *CatalogReader) openCredential(ctx context.Context, databaseID int64) (database.Credential, database.Purpose, error) {
	for _, purpose := range []string{string(database.PurposeReview), string(database.PurposeQuery)} {
		row, err := r.Databases.Credential(ctx, databaseID, purpose)
		if err != nil {
			return database.Credential{}, "", err
		}
		if row == nil {
			continue
		}
		alg := row.CredentialAlgorithm
		if alg == "" {
			alg = "aes-256-gcm"
		}
		plain, err := r.Crypter.OpenColumn(crypto.PurposeDatabaseCredential, crypto.ColumnRef{
			Table:      "datasource_credentials",
			PrimaryKey: row.ID,
			Column:     "credential",
		}, crypto.Envelope{
			Ciphertext: row.CredentialCiphertext,
			Nonce:      row.CredentialNonce,
			KeyID:      row.CredentialKeyID,
			Algorithm:  alg,
		})
		if err != nil {
			continue
		}
		var payload credentialPayload
		if err := json.Unmarshal(plain, &payload); err != nil {
			continue
		}
		return database.Credential{Username: payload.Username, Password: payload.Password}, database.Purpose(purpose), nil
	}
	return database.Credential{}, "", bizerr.AssistantDatabaseForbidden()
}

func (r *CatalogReader) openTLS(ctx context.Context, databaseID int64) (*database.TLSMaterial, error) {
	row, err := r.Databases.TLSMaterial(ctx, databaseID)
	if err != nil {
		return nil, err
	}
	if row == nil || len(row.MaterialCiphertext) == 0 || row.MaterialKeyID == nil || *row.MaterialKeyID == "" {
		return nil, nil
	}
	alg := ""
	if row.MaterialAlgorithm != nil {
		alg = *row.MaterialAlgorithm
	}
	if alg == "" {
		alg = "aes-256-gcm"
	}
	plain, err := r.Crypter.OpenColumn(crypto.PurposeDatabaseTLS, crypto.ColumnRef{
		Table:      "datasource_tls_materials",
		PrimaryKey: row.ID,
		Column:     "material",
	}, crypto.Envelope{
		Ciphertext: row.MaterialCiphertext,
		Nonce:      row.MaterialNonce,
		KeyID:      *row.MaterialKeyID,
		Algorithm:  alg,
	})
	if err != nil {
		return nil, err
	}
	mat := &database.TLSMaterial{VerifyServer: row.VerifyServer}
	if row.ServerName != nil {
		mat.ServerName = *row.ServerName
	}
	var certs [][]byte
	rest := plain
	for {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			break
		}
		switch block.Type {
		case "CERTIFICATE":
			certs = append(certs, pem.EncodeToMemory(block))
		case "PRIVATE KEY", "RSA PRIVATE KEY", "EC PRIVATE KEY":
			mat.KeyPEM = pem.EncodeToMemory(block)
		}
	}
	if len(certs) > 0 {
		caCerts := certs
		if mat.KeyPEM != nil {
			mat.CertPEM = certs[len(certs)-1]
			caCerts = certs[:len(certs)-1]
		}
		for _, c := range caCerts {
			mat.CAPEM = append(mat.CAPEM, c...)
		}
	}
	return mat, nil
}
