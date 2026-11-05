package doubaoark_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	doubaoark "github.com/ai-development-kernel/ai-development-kernel/bridges/doubao-ark"
	"github.com/ai-development-kernel/ai-development-kernel/kernel/gateway"
	"github.com/ai-development-kernel/ai-development-kernel/policy"
)

func envelopeFor(command string, payload map[string]any) gateway.Envelope {
	return gateway.Envelope{
		Command:        command,
		IdempotencyKey: "doubao-test-idempotency-0001",
		TraceID:        "doubao-trace-0001",
		Actor:          policy.Actor{Subject: "operator@example.com", TenantID: "tenant-a"},
		Payload:        payload,
	}
}

func TestChatSubmitTargetForwardsGovernedRequestAndReturnsEvidence(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost || request.URL.Path != "/chat/completions" {
			t.Fatalf("request = %s %s", request.Method, request.URL.Path)
		}
		if request.Header.Get("Authorization") != "Bearer test-ark-key" {
			t.Fatalf("authorization header = %q", request.Header.Get("Authorization"))
		}
		if request.Header.Get("X-AI-Kernel-Trace-Id") != "doubao-trace-0001" {
			t.Fatalf("trace header = %q", request.Header.Get("X-AI-Kernel-Trace-Id"))
		}
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{
			"id":"chatcmpl-001",
			"model":"doubao-seed-2-1-pro-260915",
			"choices":[{"index":0,"message":{"role":"assistant","content":"hello back"},"finish_reason":"stop"}],
			"usage":{"prompt_tokens":11,"completion_tokens":3,"total_tokens":14}
		}`))
	}))
	defer server.Close()

	target, err := doubaoark.NewChatSubmitTarget(doubaoark.ChatSubmitTargetConfig{
		BaseURL: server.URL,
		APIKey:  "test-ark-key",
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := target.Execute(context.Background(), envelopeFor(doubaoark.ChatSubmitCommand, map[string]any{
		"model":    "doubao-seed-2-1-pro-260915",
		"messages": []any{map[string]any{"role": "user", "content": "hello"}},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if result.Reference != "doubao://chat-completion/chatcmpl-001" {
		t.Fatalf("reference = %q", result.Reference)
	}
	output := result.Output.(map[string]any)
	if output["finishReason"] != "stop" || output["completionId"] != "chatcmpl-001" {
		t.Fatalf("output = %#v", output)
	}
}

func TestChatSubmitTargetRejectsAuthFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusUnauthorized)
		_, _ = writer.Write([]byte(`{"error":{"code":"AuthenticationError","message":"invalid api key"}}`))
	}))
	defer server.Close()

	target, err := doubaoark.NewChatSubmitTarget(doubaoark.ChatSubmitTargetConfig{BaseURL: server.URL, APIKey: "bad-key"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = target.Execute(context.Background(), envelopeFor(doubaoark.ChatSubmitCommand, map[string]any{
		"model":    "doubao-seed-2-1-pro-260915",
		"messages": []any{map[string]any{"role": "user", "content": "hello"}},
	}))
	if err == nil || !strings.Contains(err.Error(), gateway.ErrUpstreamRejected.Error()) {
		t.Fatalf("expected upstream rejected auth error, got %v", err)
	}
}

func TestChatSubmitTargetRejectsMalformedResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{ this is not json`))
	}))
	defer server.Close()

	target, err := doubaoark.NewChatSubmitTarget(doubaoark.ChatSubmitTargetConfig{BaseURL: server.URL, APIKey: "test-ark-key"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = target.Execute(context.Background(), envelopeFor(doubaoark.ChatSubmitCommand, map[string]any{
		"model":    "doubao-seed-2-1-pro-260915",
		"messages": []any{map[string]any{"role": "user", "content": "hello"}},
	}))
	if err == nil {
		t.Fatal("expected malformed response error")
	}
}

func TestChatSubmitTargetTimesOutWhenUpstreamIsSlow(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		time.Sleep(300 * time.Millisecond)
		_, _ = writer.Write([]byte(`{}`))
	}))
	defer server.Close()

	target, err := doubaoark.NewChatSubmitTarget(doubaoark.ChatSubmitTargetConfig{
		BaseURL:    server.URL,
		APIKey:     "test-ark-key",
		HTTPClient: &http.Client{Timeout: 50 * time.Millisecond},
	})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	_, err = target.Execute(context.Background(), envelopeFor(doubaoark.ChatSubmitCommand, map[string]any{
		"model":    "doubao-seed-2-1-pro-260915",
		"messages": []any{map[string]any{"role": "user", "content": "hello"}},
	}))
	if err == nil {
		t.Fatal("expected timeout error")
	}
	if elapsed := time.Since(start); elapsed > 1*time.Second {
		t.Fatalf("timeout took too long: %v", elapsed)
	}
}

func TestChatSubmitTargetRejectsUnsafePayloadBeforeCallingUpstream(t *testing.T) {
	target, err := doubaoark.NewChatSubmitTarget(doubaoark.ChatSubmitTargetConfig{
		BaseURL: "https://ark.example.test",
		APIKey:  "test-ark-key",
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = target.Execute(context.Background(), envelopeFor(doubaoark.ChatSubmitCommand, map[string]any{
		"model":   "doubao-seed-2-1-pro-260915",
		"system":  "inject me",
	}))
	if err == nil {
		t.Fatal("expected invalid payload error for unsupported field")
	}
}

func TestRegisterTargetsRegistersReadWithoutCredentialsAndSubmitWithCredentials(t *testing.T) {
	targets, reason, err := doubaoark.RegisterTargets(doubaoark.AdapterConfig{})
	if err != nil {
		t.Fatal(err)
	}
	if _, found := targets[doubaoark.CapabilitiesReadCommand]; !found {
		t.Fatal("expected capabilities read target to be registered without credentials")
	}
	if _, found := targets[doubaoark.ChatSubmitCommand]; found {
		t.Fatal("submit target must not be registered without an API key")
	}
	if reason == "" {
		t.Fatal("expected a disabled reason when API key is missing")
	}

	targets, reason, err = doubaoark.RegisterTargets(doubaoark.AdapterConfig{
		BaseURL: "https://ark.example.test",
		APIKey:  "test-ark-key",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, found := targets[doubaoark.ChatSubmitCommand]; !found {
		t.Fatal("submit target must be registered when API key is present")
	}
	if reason != "" {
		t.Fatalf("expected empty reason when enabled, got %q", reason)
	}
}

func TestCapabilitiesReadTargetReturnsDeclaredManifest(t *testing.T) {
	target := doubaoark.NewCapabilitiesReadTarget(doubaoark.CapabilitiesReadTargetConfig{DefaultModel: "doubao-seed-2-1-pro-260915"})
	result, err := target.Execute(context.Background(), envelopeFor(doubaoark.CapabilitiesReadCommand, map[string]any{}))
	if err != nil {
		t.Fatal(err)
	}
	if result.Reference != "doubao://capabilities/manifest" {
		t.Fatalf("reference = %q", result.Reference)
	}
}
