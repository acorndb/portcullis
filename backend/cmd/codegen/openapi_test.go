package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"gopkg.in/yaml.v3"
)

// TestGeneratedDocumentIsCurrent is the OpenAPI drift gate: the checked-in
// idl/api/portcullis-v1.yaml must be exactly what cmd/codegen produces from
// idl/thrift. Regenerate with `go run ./cmd/codegen` (from backend/) when this
// fails.
func TestGeneratedDocumentIsCurrent(t *testing.T) {
	idlDir := filepath.Join("..", "..", "..", "idl", "thrift")
	checkedIn := filepath.Join("..", "..", "..", "idl", "api", "portcullis-v1.yaml")

	doc, err := buildDocument(idlDir)
	if err != nil {
		t.Fatalf("buildDocument(%s): %v", idlDir, err)
	}
	generated, err := yaml.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal generated document: %v", err)
	}
	want, err := os.ReadFile(checkedIn)
	if err != nil {
		t.Fatalf("read checked-in document %s: %v", checkedIn, err)
	}
	if !bytes.Equal(generated, want) {
		t.Fatalf("%s is out of date with %s; run `go run ./cmd/codegen` from backend/", checkedIn, idlDir)
	}
}
