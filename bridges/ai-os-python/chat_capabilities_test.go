package aiospython_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	aiospython "github.com/ai-development-kernel/ai-development-kernel/bridges/ai-os-python"
	"github.com/ai-development-kernel/ai-development-kernel/kernel/gateway"
	"github.com/ai-development-kernel/ai-development-kernel/policy"
)

func TestChatCapabilitiesTargetReturnsGovernanceSummary(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/api/v1/agent/chat-capabilities" {
			t.Fatalf("path = %s", request.URL.Path)
		}
		_, _ = writer.Write([]byte(`{
      "success": true,
      "truth_source": "backend_aggregator",
      "defaults": {"tool_mode":"auto","permission_mode":"auto_approval"},
      "tool_modes": [{"id":"chat"},{"id":"auto"}],
      "permission_modes": [{"id":"read_only"}],
      "counts": {"capabilities":371,"implemented":218}
    }`))
	}))
	defer server.Close()
	target, err := aiospython.NewChatCapabilitiesTarget(aiospython.RuntimeReadyTargetConfig{BaseURL: server.URL})
	if err != nil {
		t.Fatalf("new target: %v", err)
	}
	result, err := target.Execute(context.Background(), gateway.Envelope{
		Command:        aiospython.ChatCapabilitiesReadCommand,
		IdempotencyKey: "aios-capability-0001",
		Actor:          policy.Actor{Subject: "operator", TenantID: "tenant-a"},
		Payload:        map[string]any{},
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if result.Reference != "aios://chat-capabilities/371" {
		t.Fatalf("reference = %q", result.Reference)
	}
	output := result.Output.(map[string]any)
	if output["toolModeCount"] != 2 || output["permissionModeCount"] != 1 {
		t.Fatalf("output = %#v", output)
	}
}
