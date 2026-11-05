package gerpjava_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	gerpjava "github.com/ai-development-kernel/ai-development-kernel/bridges/gerp-java"
	"github.com/ai-development-kernel/ai-development-kernel/kernel/gateway"
	"github.com/ai-development-kernel/ai-development-kernel/policy"
)

type authorizationProvider string

func (provider authorizationProvider) Authorization(context.Context, gateway.Envelope) (string, error) {
	return string(provider), nil
}

func testEnvelope() gateway.Envelope {
	return gateway.Envelope{
		Command:        gerpjava.AccessProfileReadCommand,
		IdempotencyKey: "gerp-profile-read-0001",
		TraceID:        "trace-gerp-001",
		Actor: policy.Actor{
			Subject:  "operator@example.com",
			TenantID: "tenant-a",
		},
		Payload: map[string]any{},
	}
}

func TestAccessProfileTargetUsesDelegatedAuthorizationAndProducesEvidenceReference(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/api/v1/access-profile/current" {
			t.Fatalf("path = %s", request.URL.Path)
		}
		if got := request.Header.Get("Authorization"); got != "Bearer delegated-token" {
			t.Fatalf("authorization = %q", got)
		}
		if got := request.Header.Get("X-AI-Kernel-Trace-Id"); got != "trace-gerp-001" {
			t.Fatalf("trace id = %q", got)
		}
		if got := request.Header.Get("X-AI-Kernel-Idempotency-Key"); got != "gerp-profile-read-0001" {
			t.Fatalf("idempotency key = %q", got)
		}
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{
			"code": 200,
			"message": "ok",
			"data": {
				"profileVersion": "ap:v1:1:7:123abc",
				"compiledAt": "2026-07-28T03:00:00Z",
				"tenant": {"id": 1, "schema": "tenant_demo"},
				"user": {"id": 7, "username": "operator", "roles": ["ROLE_USER"]}
			}
		}`))
	}))
	defer server.Close()

	target, err := gerpjava.NewAccessProfileTarget(gerpjava.AccessProfileTargetConfig{
		BaseURL:               server.URL,
		AuthorizationProvider: authorizationProvider("Bearer delegated-token"),
	})
	if err != nil {
		t.Fatalf("new target: %v", err)
	}
	result, err := target.Execute(context.Background(), testEnvelope())
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if result.Reference != "gerp://access-profile/ap:v1:1:7:123abc" {
		t.Fatalf("reference = %q", result.Reference)
	}
	output := result.Output.(map[string]any)
	if output["profileVersion"] != "ap:v1:1:7:123abc" {
		t.Fatalf("profile version = %#v", output["profileVersion"])
	}
}

func TestAccessProfileTargetRejectsMissingDelegatedAuthorization(t *testing.T) {
	_, err := gerpjava.NewAccessProfileTarget(gerpjava.AccessProfileTargetConfig{
		BaseURL: "https://gerp.example.test",
	})
	if !errors.Is(err, gerpjava.ErrMissingAuthorization) {
		t.Fatalf("expected missing authorization, got %v", err)
	}
}

func TestAccessProfileTargetRejectsGERPBusinessFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"code":403,"message":"forbidden","reasonCode":"ACTION_DENIED"}`))
	}))
	defer server.Close()
	target, err := gerpjava.NewAccessProfileTarget(gerpjava.AccessProfileTargetConfig{
		BaseURL:               server.URL,
		AuthorizationProvider: authorizationProvider("Bearer delegated-token"),
	})
	if err != nil {
		t.Fatalf("new target: %v", err)
	}
	_, err = target.Execute(context.Background(), testEnvelope())
	if !errors.Is(err, gerpjava.ErrGERPRejectedRequest) {
		t.Fatalf("expected GERP rejection, got %v", err)
	}
}
