package aiospython_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	aiospython "github.com/ai-development-kernel/ai-development-kernel/bridges/ai-os-python"
	"github.com/ai-development-kernel/ai-development-kernel/kernel/gateway"
	"github.com/ai-development-kernel/ai-development-kernel/policy"
)

func TestRuntimeReadyTargetReturnsRuntimeEvidence(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/api/v1/ready" {
			t.Fatalf("path = %s", request.URL.Path)
		}
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{
			"status":"ready",
			"database":true,
			"registry":{
				"status":"ready",
				"registered_count":371,
				"discovered_count":371,
				"missing_required_atoms":[],
				"scan_errors":[]
			}
		}`))
	}))
	defer server.Close()
	target, err := aiospython.NewRuntimeReadyTarget(aiospython.RuntimeReadyTargetConfig{BaseURL: server.URL})
	if err != nil {
		t.Fatalf("new target: %v", err)
	}
	result, err := target.Execute(context.Background(), gateway.Envelope{
		Command:        aiospython.RuntimeReadyReadCommand,
		IdempotencyKey: "aios-ready-0001",
		Actor:          policy.Actor{Subject: "operator", TenantID: "tenant-a"},
		Payload:        map[string]any{},
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if result.Reference != "aios://runtime-ready/registry-371" {
		t.Fatalf("reference = %q", result.Reference)
	}
}

func TestRuntimeReadyTargetLiveWhenConfigured(t *testing.T) {
	baseURL := os.Getenv("AI_KERNEL_AIOS_LIVE_TEST_URL")
	if baseURL == "" {
		t.Skip("AI_KERNEL_AIOS_LIVE_TEST_URL is not configured")
	}
	target, err := aiospython.NewRuntimeReadyTarget(aiospython.RuntimeReadyTargetConfig{BaseURL: baseURL})
	if err != nil {
		t.Fatalf("new live target: %v", err)
	}
	result, err := target.Execute(context.Background(), gateway.Envelope{
		Command:        aiospython.RuntimeReadyReadCommand,
		IdempotencyKey: "aios-live-ready-0001",
		Actor:          policy.Actor{Subject: "kernel.live-check", TenantID: "local"},
		Payload:        map[string]any{},
		TraceID:        "aios-live-ready",
	})
	if err != nil {
		t.Fatalf("live ready execute: %v", err)
	}
	if result.Reference == "" {
		t.Fatal("live ready result did not return an evidence reference")
	}
}
