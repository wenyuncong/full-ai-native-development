package aiospython_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	aiospython "github.com/ai-development-kernel/ai-development-kernel/bridges/ai-os-python"
	"github.com/ai-development-kernel/ai-development-kernel/kernel/gateway"
	"github.com/ai-development-kernel/ai-development-kernel/policy"
)

func TestAgentSafeActionTargetForwardsGovernedContextAndAIOSReference(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost || request.URL.Path != "/api/v1/kernel/agent-safe-actions" {
			t.Fatalf("request = %s %s", request.Method, request.URL.Path)
		}
		if request.Header.Get("X-AI-Kernel-Bridge-Token") != "bridge-secret" ||
			request.Header.Get("X-AI-Kernel-Actor-Subject") != "operator@example.com" ||
			request.Header.Get("X-AI-Kernel-Tenant-Id") != "tenant-a" ||
			request.Header.Get("X-AI-Kernel-Actor-Roles") != "aios_operator" {
			t.Fatalf("headers = %#v", request.Header)
		}
		var payload map[string]any
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		if payload["action"] != "task.plan" || payload["input"] != "Plan the runtime migration." {
			t.Fatalf("payload = %#v", payload)
		}
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{
		  "success":true,
		  "operation_id":"aios_safe_001",
		  "action":"task.plan",
		  "replayed":false,
		  "result":{"task_spec":{"goal":"Plan the runtime migration."}},
		  "evidence":{
		    "evidence_id":"aios_safe_ev_001",
		    "reference":"aios://kernel-safe-action/aios_safe_001",
		    "request_hash":"request-hash",
		    "result_hash":"result-hash",
		    "recorded_at":"2026-07-30T00:00:00Z"
		  },
		  "truth_source":"aios.kernel_safe_action"
		}`))
	}))
	defer server.Close()

	target, err := aiospython.NewAgentSafeActionTarget(aiospython.AgentSafeActionTargetConfig{
		BaseURL:     server.URL,
		BridgeToken: "bridge-secret",
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := target.Execute(context.Background(), gateway.Envelope{
		Command:        aiospython.AgentRunSafeCommand,
		IdempotencyKey: "kernel-safe-plan-0001",
		TraceID:        "kernel-trace-001",
		Actor: policy.Actor{
			Subject:  "operator@example.com",
			TenantID: "tenant-a",
			Roles:    []string{"aios_operator"},
		},
		Payload: map[string]any{
			"action": "task.plan",
			"input":  "Plan the runtime migration.",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Reference != "aios://kernel-safe-action/aios_safe_001" {
		t.Fatalf("reference = %q", result.Reference)
	}
	output := result.Output.(map[string]any)
	if output["operationId"] != "aios_safe_001" || output["action"] != "task.plan" {
		t.Fatalf("output = %#v", output)
	}
}

func TestAgentSafeActionTargetRejectsUnsafeOrMalformedPayloadBeforeCallingAIOS(t *testing.T) {
	target, err := aiospython.NewAgentSafeActionTarget(aiospython.AgentSafeActionTargetConfig{
		BaseURL:     "https://aios.example.test",
		BridgeToken: "bridge-secret",
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = target.Execute(context.Background(), gateway.Envelope{
		Command:        aiospython.AgentRunSafeCommand,
		IdempotencyKey: "kernel-safe-bad-0001",
		Actor:          policy.Actor{Subject: "operator@example.com", TenantID: "tenant-a"},
		Payload: map[string]any{
			"action":  "shell.execute",
			"command": "Remove-Item",
		},
	})
	if err == nil {
		t.Fatal("expected invalid safe action payload error")
	}
}

func TestAgentSafeActionTargetForwardsBoundedObservabilityScope(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var payload map[string]any
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		if payload["action"] != "governance.task-observability.read" ||
			payload["projectId"] != "project-a" ||
			payload["conversationId"] != "conversation-a" ||
			payload["limit"] != float64(20) {
			t.Fatalf("payload = %#v", payload)
		}
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{
		  "success":true,
		  "operation_id":"aios_safe_observability",
		  "action":"governance.task-observability.read",
		  "replayed":false,
		  "result":{"truth_source":"aios.task_observability"},
		  "evidence":{
		    "evidence_id":"aios_safe_ev_observability",
		    "reference":"aios://kernel-safe-action/aios_safe_observability",
		    "request_hash":"request-hash",
		    "result_hash":"result-hash",
		    "recorded_at":"2026-08-06T00:00:00Z"
		  },
		  "truth_source":"aios.kernel_safe_action"
		}`))
	}))
	defer server.Close()

	target, err := aiospython.NewAgentSafeActionTarget(aiospython.AgentSafeActionTargetConfig{
		BaseURL: server.URL, BridgeToken: "bridge-secret",
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := target.Execute(context.Background(), gateway.Envelope{
		Command: aiospython.AgentRunSafeCommand, IdempotencyKey: "kernel-observability-0001",
		Actor: policy.Actor{Subject: "operator@example.com", TenantID: "tenant-a", Roles: []string{"aios_operator"}},
		Payload: map[string]any{
			"action": "governance.task-observability.read",
			"projectId": "project-a", "conversationId": "conversation-a", "limit": float64(20),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Reference != "aios://kernel-safe-action/aios_safe_observability" {
		t.Fatalf("reference = %q", result.Reference)
	}
}

func TestAgentSafeActionTargetForwardsAtomCatalogRead(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var payload map[string]any
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		if payload["action"] != "governance.atom-catalog.read" || payload["limit"] != float64(10) {
			t.Fatalf("payload = %#v", payload)
		}
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{
		  "success":true,
		  "operation_id":"aios_safe_catalog",
		  "action":"governance.atom-catalog.read",
		  "replayed":false,
		  "result":{"truth_source":"runtime.capability_ledger","catalog_hash":"abc"},
		  "evidence":{
		    "evidence_id":"aios_safe_ev_catalog",
		    "reference":"aios://kernel-safe-action/aios_safe_catalog",
		    "request_hash":"request-hash",
		    "result_hash":"result-hash",
		    "recorded_at":"2026-08-06T00:00:00Z"
		  },
		  "truth_source":"aios.kernel_safe_action"
		}`))
	}))
	defer server.Close()

	target, err := aiospython.NewAgentSafeActionTarget(aiospython.AgentSafeActionTargetConfig{
		BaseURL: server.URL, BridgeToken: "bridge-secret",
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := target.Execute(context.Background(), gateway.Envelope{
		Command: aiospython.AgentRunSafeCommand, IdempotencyKey: "kernel-catalog-0001",
		Actor: policy.Actor{Subject: "operator@example.com", TenantID: "tenant-a", Roles: []string{"aios_operator"}},
		Payload: map[string]any{"action": "governance.atom-catalog.read", "limit": float64(10)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Reference != "aios://kernel-safe-action/aios_safe_catalog" {
		t.Fatalf("reference = %q", result.Reference)
	}
}

func TestAgentSafeActionTargetForwardsProjectTaskLedgerRead(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var payload map[string]any
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		if payload["action"] != "governance.project-task-ledger.read" ||
			payload["projectId"] != "project-a" ||
			payload["limit"] != float64(20) {
			t.Fatalf("payload = %#v", payload)
		}
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{
		  "success":true,
		  "operation_id":"aios_safe_project_ledger",
		  "action":"governance.project-task-ledger.read",
		  "replayed":false,
		  "result":{"truth_source":"aios.project_task_ledger","ledger_hash":"abc"},
		  "evidence":{
		    "evidence_id":"aios_safe_ev_project_ledger",
		    "reference":"aios://kernel-safe-action/aios_safe_project_ledger",
		    "request_hash":"request-hash",
		    "result_hash":"result-hash",
		    "recorded_at":"2026-08-06T00:00:00Z"
		  },
		  "truth_source":"aios.kernel_safe_action"
		}`))
	}))
	defer server.Close()

	target, err := aiospython.NewAgentSafeActionTarget(aiospython.AgentSafeActionTargetConfig{
		BaseURL: server.URL, BridgeToken: "bridge-secret",
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := target.Execute(context.Background(), gateway.Envelope{
		Command: aiospython.AgentRunSafeCommand, IdempotencyKey: "kernel-project-ledger-0001",
		Actor: policy.Actor{Subject: "operator@example.com", TenantID: "tenant-a", Roles: []string{"aios_operator"}},
		Payload: map[string]any{
			"action": "governance.project-task-ledger.read",
			"projectId": "project-a", "limit": float64(20),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Reference != "aios://kernel-safe-action/aios_safe_project_ledger" {
		t.Fatalf("reference = %q", result.Reference)
	}
}

func TestAgentSafeActionTargetRequiresProjectForProjectTaskLedger(t *testing.T) {
	target, err := aiospython.NewAgentSafeActionTarget(aiospython.AgentSafeActionTargetConfig{
		BaseURL: "https://aios.example.test", BridgeToken: "bridge-secret",
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = target.Execute(context.Background(), gateway.Envelope{
		Command: aiospython.AgentRunSafeCommand, IdempotencyKey: "kernel-project-ledger-bad-0001",
		Actor: policy.Actor{Subject: "operator@example.com", TenantID: "tenant-a"},
		Payload: map[string]any{"action": "governance.project-task-ledger.read"},
	})
	if err == nil {
		t.Fatal("expected projectId validation error")
	}
}

func TestAgentSafeActionTargetForwardsAtomCompletionRead(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var payload map[string]any
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		if payload["action"] != "governance.atom-completion.read" {
			t.Fatalf("payload = %#v", payload)
		}
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{
		  "success":true,
		  "operation_id":"aios_safe_completion",
		  "action":"governance.atom-completion.read",
		  "replayed":false,
		  "result":{"truth_source":"aios.atom_completion_summary","matrix_hash":"abc"},
		  "evidence":{
		    "evidence_id":"aios_safe_ev_completion",
		    "reference":"aios://kernel-safe-action/aios_safe_completion",
		    "request_hash":"request-hash",
		    "result_hash":"result-hash",
		    "recorded_at":"2026-08-06T00:00:00Z"
		  },
		  "truth_source":"aios.kernel_safe_action"
		}`))
	}))
	defer server.Close()

	target, err := aiospython.NewAgentSafeActionTarget(aiospython.AgentSafeActionTargetConfig{
		BaseURL: server.URL, BridgeToken: "bridge-secret",
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := target.Execute(context.Background(), gateway.Envelope{
		Command: aiospython.AgentRunSafeCommand, IdempotencyKey: "kernel-completion-0001",
		Actor: policy.Actor{Subject: "operator@example.com", TenantID: "tenant-a", Roles: []string{"aios_operator"}},
		Payload: map[string]any{"action": "governance.atom-completion.read"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Reference != "aios://kernel-safe-action/aios_safe_completion" {
		t.Fatalf("reference = %q", result.Reference)
	}
}
