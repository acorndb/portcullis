package database

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/acorndb/portcullis/backend/internal/crypto"
)

const (
	migTestDeploy = "deploy-mig-consumer"
	migTestKeyID  = "mig-key-1"
)

var migTestKey = []byte(strings.Repeat("q", 32))

func migRuntimeCrypter(t *testing.T) *crypto.Crypter {
	t.Helper()
	kr := map[string]any{
		"contract_version": 1,
		"deployment_id":    migTestDeploy,
		"keys": []map[string]any{{
			"key_id": migTestKeyID, "purpose": "payload",
			"status": "encrypt_decrypt", "created_at": "2026-01-01T00:00:00Z",
			"key_base64": base64.StdEncoding.EncodeToString(migTestKey),
		}},
	}
	raw, err := json.Marshal(kr)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "keyring.json")
	if err := os.WriteFile(p, raw, 0o400); err != nil {
		t.Fatal(err)
	}
	ring, err := crypto.LoadKeyring(p)
	if err != nil {
		t.Fatalf("load keyring: %v", err)
	}
	c, err := crypto.NewCrypter(ring)
	if err != nil {
		t.Fatal(err)
	}
	return c
}
