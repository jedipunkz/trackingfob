package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// TestOpenAPIUpToDate fails when openapi/openapi.json at the repository root
// differs from the generated document. Regenerate it with:
//
//	go run ./cmd/server openapi > ../openapi/openapi.json
func TestOpenAPIUpToDate(t *testing.T) {
	var buf bytes.Buffer
	if err := printOpenAPI(&buf); err != nil {
		t.Fatal(err)
	}
	committed, err := os.ReadFile(filepath.Join("..", "..", "..", "openapi", "openapi.json"))
	if err != nil {
		t.Skipf("openapi.json not found: %v", err)
	}
	if !bytes.Equal(buf.Bytes(), committed) {
		t.Fatal("openapi/openapi.json is stale; regenerate it with: go run ./cmd/server openapi > ../openapi/openapi.json")
	}
}

func TestRunRejectsUnknownCommand(t *testing.T) {
	if err := run([]string{"bogus"}); err == nil {
		t.Fatal("unknown command accepted")
	}
	if err := run([]string{"admin", "delete"}); err == nil {
		t.Fatal("unknown admin command accepted")
	}
}
