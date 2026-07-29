package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestStatusReadsProjectOwnedTruth(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "kernel-status.json"), []byte(`{"service":"ready"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	app := &server{root: root}
	response := httptest.NewRecorder()
	app.status(response, httptest.NewRequest(http.MethodGet, "/api/status", nil))
	if response.Code != http.StatusOK || response.Body.String() == "" {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
}
