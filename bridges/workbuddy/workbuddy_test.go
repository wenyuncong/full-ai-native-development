package workbuddy_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	workbuddy "github.com/ai-development-kernel/ai-development-kernel/bridges/workbuddy"
	"github.com/ai-development-kernel/ai-development-kernel/kernel/gateway"
	"github.com/ai-development-kernel/ai-development-kernel/policy"
)

func envelopeFor(command string, payload map[string]any) gateway.Envelope {
	return gateway.Envelope{
		Command:        command,
		IdempotencyKey: "workbuddy-test-idempotency-0001",
		TraceID:        "workbuddy-trace-0001",
		Actor:          policy.Actor{Subject: "operator@example.com", TenantID: "tenant-a"},
		Payload:        payload,
	}
}

func newTestClient(t *testing.T, serverURL string) *workbuddy.Client {
	t.Helper()
	client, err := workbuddy.NewClient(workbuddy.ClientConfig{
		BaseURL:      serverURL,
		EnterpriseID: "ent-001",
		APIKey:       "pt_app-key-001",
	})
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestSkillsReadTargetReturnsEnvelopeData(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodGet ||
			request.URL.Path != "/v2/enterprises/ent-001/managedagent/skills" {
			t.Fatalf("request = %s %s", request.Method, request.URL.Path)
		}
		if request.Header.Get("Authorization") != "Bearer pt_app-key-001" {
			t.Fatalf("authorization = %q", request.Header.Get("Authorization"))
		}
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"code":0,"data":{"skillSet":[{"skillId":"sk-001","skillName":"TestSkill"}],"totalCount":1},"msg":"OK","requestId":"req-001"}`))
	}))
	defer server.Close()

	target, err := workbuddy.NewSkillsReadTarget(newTestClient(t, server.URL))
	if err != nil {
		t.Fatal(err)
	}
	result, err := target.Execute(context.Background(), envelopeFor(workbuddy.SkillsReadCommand, map[string]any{}))
	if err != nil {
		t.Fatal(err)
	}
	if result.Reference != "workbuddy://skills/enterprise-ent-001" {
		t.Fatalf("reference = %q", result.Reference)
	}
}

func TestSessionSubmitTargetPostsAgentSession(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost ||
			request.URL.Path != "/v2/enterprises/ent-001/managedagent/agents/agent-001/sessions" {
			t.Fatalf("request = %s %s", request.Method, request.URL.Path)
		}
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"code":0,"data":{"sessionId":"sess-001"},"msg":"OK","requestId":"req-002"}`))
	}))
	defer server.Close()

	target, err := workbuddy.NewSessionSubmitTarget(newTestClient(t, server.URL))
	if err != nil {
		t.Fatal(err)
	}
	result, err := target.Execute(context.Background(), envelopeFor(workbuddy.SessionSubmitCommand, map[string]any{
		"agentId": "agent-001",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if result.Reference != "workbuddy://session/agent-001/sess-001" {
		t.Fatalf("reference = %q", result.Reference)
	}
}

func TestSessionSubmitTargetRejectsMissingAgentId(t *testing.T) {
	target, err := workbuddy.NewSessionSubmitTarget(newTestClient(t, "https://wb.example.test"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = target.Execute(context.Background(), envelopeFor(workbuddy.SessionSubmitCommand, map[string]any{}))
	if err == nil {
		t.Fatal("expected agentId required error")
	}
}

func TestSessionsObserveTargetListsSessions(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/v2/enterprises/ent-001/managedagent/sessions" {
			t.Fatalf("path = %s", request.URL.Path)
		}
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"code":0,"data":{"sessionSet":[],"totalCount":0},"msg":"OK","requestId":"req-003"}`))
	}))
	defer server.Close()

	target, err := workbuddy.NewSessionsObserveTarget(newTestClient(t, server.URL))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := target.Execute(context.Background(), envelopeFor(workbuddy.SessionsObserveCommand, map[string]any{})); err != nil {
		t.Fatal(err)
	}
}

func TestWorkBuddyRejectsAuthFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()

	target, err := workbuddy.NewSkillsReadTarget(newTestClient(t, server.URL))
	if err != nil {
		t.Fatal(err)
	}
	_, err = target.Execute(context.Background(), envelopeFor(workbuddy.SkillsReadCommand, map[string]any{}))
	if err == nil || !strings.Contains(err.Error(), gateway.ErrUpstreamRejected.Error()) {
		t.Fatalf("expected upstream rejected auth error, got %v", err)
	}
}

func TestWorkBuddyRejectsMalformedEnvelope(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{ not json`))
	}))
	defer server.Close()

	target, err := workbuddy.NewSkillsReadTarget(newTestClient(t, server.URL))
	if err != nil {
		t.Fatal(err)
	}
	_, err = target.Execute(context.Background(), envelopeFor(workbuddy.SkillsReadCommand, map[string]any{}))
	if err == nil {
		t.Fatal("expected malformed envelope error")
	}
}

func TestWorkBuddyRejectsBusinessErrorCode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"code":"ResourceNotFound.Agent","data":null,"msg":"agent not found","requestId":"req-004"}`))
	}))
	defer server.Close()

	target, err := workbuddy.NewSkillsReadTarget(newTestClient(t, server.URL))
	if err != nil {
		t.Fatal(err)
	}
	_, err = target.Execute(context.Background(), envelopeFor(workbuddy.SkillsReadCommand, map[string]any{}))
	if err == nil || !strings.Contains(err.Error(), "ResourceNotFound.Agent") {
		t.Fatalf("expected business error code propagated, got %v", err)
	}
}

func TestWorkBuddyTimesOutWhenUpstreamIsSlow(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		time.Sleep(300 * time.Millisecond)
	}))
	defer server.Close()

	client, err := workbuddy.NewClient(workbuddy.ClientConfig{
		BaseURL:      server.URL,
		EnterpriseID: "ent-001",
		APIKey:       "pt_app-key-001",
		HTTPClient:   &http.Client{Timeout: 50 * time.Millisecond},
	})
	if err != nil {
		t.Fatal(err)
	}
	target, err := workbuddy.NewSkillsReadTarget(client)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	_, err = target.Execute(context.Background(), envelopeFor(workbuddy.SkillsReadCommand, map[string]any{}))
	if err == nil {
		t.Fatal("expected timeout error")
	}
	if elapsed := time.Since(start); elapsed > 1*time.Second {
		t.Fatalf("timeout took too long: %v", elapsed)
	}
}

func TestRegisterTargetsDegradesWithoutCredentials(t *testing.T) {
	targets, reason, err := workbuddy.RegisterTargets(workbuddy.AdapterConfig{})
	if err != nil {
		t.Fatal(err)
	}
	if len(targets) != 0 {
		t.Fatalf("expected empty target map without credentials, got %d", len(targets))
	}
	if reason == "" {
		t.Fatal("expected disabled reason")
	}
}

func TestRegisterTargetsRegistersAllThreeCommandsWithCredentials(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"code":0,"data":{},"msg":"OK","requestId":"r"}`))
	}))
	defer server.Close()

	targets, reason, err := workbuddy.RegisterTargets(workbuddy.AdapterConfig{
		BaseURL:      server.URL,
		EnterpriseID: "ent-001",
		APIKey:       "pt_app-key-001",
	})
	if err != nil {
		t.Fatal(err)
	}
	if reason != "" {
		t.Fatalf("expected empty reason, got %q", reason)
	}
	for _, command := range []string{workbuddy.SkillsReadCommand, workbuddy.SessionSubmitCommand, workbuddy.SessionsObserveCommand} {
		if _, found := targets[command]; !found {
			t.Fatalf("command %q not registered", command)
		}
	}
}
