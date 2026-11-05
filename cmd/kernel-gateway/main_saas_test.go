//go:build saas

package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestGatewayExecutesStandaloneSaaSReadOnlyAdapter(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "kernel-status.json"), []byte(`{"service":"ready"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AI_KERNEL_AUDIT_PATH", filepath.Join(t.TempDir(), "audit.jsonl"))
	t.Setenv("AI_KERNEL_STANDALONE_SAAS_ROOT", root)
	server, err := newServer()
	if err != nil {
		t.Fatal(err)
	}
	body := []byte(`{
		"command":"example.workspace.status.read",
		"idempotencyKey":"standalone-saas-0001",
		"actor":{"subject":"developer@example.com","tenantId":"demo","roles":["developer"]},
		"payload":{}
	}`)
	response := httptest.NewRecorder()
	server.Handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/v1/commands/execute", bytes.NewReader(body)))
	if response.Code != http.StatusOK || !bytes.Contains(response.Body.Bytes(), []byte(`"standalone-saas.workspace-status"`)) {
		t.Fatalf("status = %d body = %s", response.Code, response.Body.String())
	}
}
