package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestMCPHardeningBodyLimit verifies T3-4 request body size cap: a JSON-RPC
// payload beyond 1 MiB is rejected instead of being processed.
func TestMCPHardeningBodyLimit(t *testing.T) {
	server, err := newServer()
	if err != nil {
		t.Fatal(err)
	}
	oversized := `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"padding":"` +
		strings.Repeat("x", 2<<20) + `"}}`
	response := httptest.NewRecorder()
	server.Handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/mcp",
		bytes.NewBufferString(oversized)))
	if response.Code != http.StatusRequestEntityTooLarge && response.Code != http.StatusBadRequest && response.Code != http.StatusOK {
		t.Fatalf("oversized body status = %d", response.Code)
	}
	// Whether 413/400 or JSON-RPC error, the oversized payload must never be
	// processed as a valid tools/list.
	if strings.Contains(response.Body.String(), `"tools":[`) {
		t.Fatalf("oversized payload must not be processed: %s", response.Body.String())
	}
}

// TestMCPHardeningUnknownToolFailsClosed verifies unknown governed tools are
// rejected and the catalog never fabricates tools outside registered commands.
func TestMCPHardeningUnknownToolFailsClosed(t *testing.T) {
	server, err := newServer()
	if err != nil {
		t.Fatal(err)
	}
	call := httptest.NewRecorder()
	server.Handler.ServeHTTP(call, httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewBufferString(`{
		"jsonrpc":"2.0","id":1,"method":"tools/call",
		"params":{"name":"command.not.a.real.command","arguments":{"command":"not.a.real.command"}}
	}`)))
	body := call.Body.String()
	if !strings.Contains(body, `-32602`) {
		t.Fatalf("unknown tool must fail closed with -32602, got: %s", body)
	}
	// Command name mismatch between tool name and envelope is also rejected.
	mismatch := httptest.NewRecorder()
	server.Handler.ServeHTTP(mismatch, httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewBufferString(`{
		"jsonrpc":"2.0","id":2,"method":"tools/call",
		"params":{"name":"command.demo.echo","arguments":{"command":"different.command"}}
	}`)))
	if !strings.Contains(mismatch.Body.String(), `-32602`) {
		t.Fatalf("name/command mismatch must fail closed, got: %s", mismatch.Body.String())
	}
}
