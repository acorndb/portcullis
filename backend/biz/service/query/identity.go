// identity.go initializes the datasource identity fingerprint on demand for the
// database-first console. A datasource stores NULL until its first query session
// probes the target; the frozen fingerprint later backs drift checks.
package query

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"gorm.io/gorm"

	databasesvc "github.com/acorndb/portcullis/backend/biz/service/database"
	"github.com/acorndb/portcullis/backend/internal/addrguard"
	"github.com/acorndb/portcullis/backend/internal/crypto"
	"github.com/acorndb/portcullis/backend/internal/database"
	"github.com/acorndb/portcullis/backend/pkg/ptr"
)

// computeDatabaseIdentityFingerprint computes the canonical identifier_token HMAC
// matching databasesvc.Factory.IdentityFingerprint.
func computeDatabaseIdentityFingerprint(crypter *crypto.Crypter, ds *databasesvc.DatabaseModel, instanceMarker string) (string, error) {
	if crypter == nil || ds == nil || instanceMarker == "" {
		return "", errors.New("query: incomplete datasource identity material")
	}
	material := fmt.Sprintf("engine=%s\nhost=%s\nport=%d\ninstance=%s",
		ds.Engine, ds.Host, ds.Port, instanceMarker)
	mac, err := crypter.HMAC("identifier_token", []byte(material))
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(mac), nil
}

// bootstrapSingleDatabaseIdentity probes the target and persists the canonical
// identity fingerprint. Failures are swallowed: the caller re-reads the row and
// fails closed with DATABASE_UNAVAILABLE when the fingerprint is still absent.
func (s *Services) bootstrapSingleDatabaseIdentity(ctx context.Context, ds *databasesvc.DatabaseModel) {
	if ds == nil || !ds.Enabled || ds.Host == "" || ds.Port <= 0 {
		return
	}
	if ds.CompatibilityMode != "mysql" && ds.CompatibilityMode != "postgresql" {
		return
	}
	credRow, err := s.loadBootstrapCredential(ctx, ds)
	if err != nil {
		return
	}
	plain, err := s.openQueryCredential(credRow)
	if err != nil {
		return
	}
	var tlsMat *database.TLSMaterial
	var tlsRow databasesvc.DatabaseTLSMaterialModel
	tlsErr := s.metadataDB().WithContext(ctx).Where(
		"database_id = ? and purpose = ?", ds.ID, credRow.Purpose).First(&tlsRow).Error
	if tlsErr == nil {
		mat, merr := s.openQueryTLS(&tlsRow)
		if merr != nil {
			// Fail closed: present but unreadable TLS material must never downgrade to plaintext.
			return
		}
		tlsMat = mat
	} else if !errors.Is(tlsErr, gorm.ErrRecordNotFound) {
		return
	}

	probeCtx, cancel := context.WithTimeout(ctx, databasesvc.ProbeTimeout)
	defer cancel()

	effectiveDB := ptr.Deref(ds.DatabaseName)
	dbCred := database.Credential{Username: plain.Username, Password: plain.Password}
	ep := database.Endpoint{
		Host:             ds.Host,
		Port:             ds.Port,
		DatabaseName:     effectiveDB,
		CompatibilityMod: ds.CompatibilityMode,
	}
	if effectiveDB == "" {
		effectiveDB = plain.Username
	}
	if err := addrguard.ValidateEndpointFor(probeCtx, addrguard.PurposeDatabase, ds.Host, ds.Port, effectiveDB, nil); err != nil {
		return
	}
	var adapter database.Adapter
	if ds.CompatibilityMode == "mysql" {
		adapter = database.NewMySQLAdapter(ep, database.AdapterOptions{})
	} else {
		adapter = database.NewPostgreSQLAdapter(ep, database.AdapterOptions{})
	}
	defer func() { _ = adapter.Close() }()

	identity, err := adapter.ReadServerIdentity(probeCtx, dbCred, tlsMat)
	if err != nil || identity == nil || identity.InstanceMarker == "" {
		return
	}
	fp, err := computeDatabaseIdentityFingerprint(s.Crypter, ds, identity.InstanceMarker)
	if err != nil || !isValidIdentityFingerprint(fp) {
		return
	}
	target, _, capErr := databasesvc.ResolveCapabilities(ds.Engine, ds.CompatibilityMode, identity.ServerVersion)
	if capErr != nil {
		return
	}
	updates := map[string]any{
		"identity_fingerprint": fp,
		"updated_at":           s.now(),
	}
	if metaBytes, merr := json.Marshal(map[string]string{
		"detected_version":  identity.ServerVersion,
		"capability_target": target,
	}); merr == nil {
		updates["metadata"] = metaBytes
	}
	_ = s.metadataDB().WithContext(ctx).Model(&databasesvc.DatabaseModel{}).
		Where("id = ? and enabled = true and (identity_fingerprint is null or identity_fingerprint = '')", ds.ID).
		Updates(updates).Error
}

// loadBootstrapCredential picks the credential the probe should use, preferring
// the query purpose and falling back to review.
func (s *Services) loadBootstrapCredential(ctx context.Context, ds *databasesvc.DatabaseModel) (*databasesvc.DatabaseCredentialModel, error) {
	purposes := []string{"query"}
	if ds.TestPurpose != "" && ds.TestPurpose != "query" {
		purposes = append(purposes, ds.TestPurpose)
	}
	if ds.TestPurpose != "review" {
		purposes = append(purposes, "review")
	}
	for _, purpose := range purposes {
		var cred databasesvc.DatabaseCredentialModel
		err := s.metadataDB().WithContext(ctx).Where(
			"database_id = ? and purpose = ? and enabled = true", ds.ID, purpose).First(&cred).Error
		if err == nil {
			return &cred, nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
	}
	return nil, gorm.ErrRecordNotFound
}
