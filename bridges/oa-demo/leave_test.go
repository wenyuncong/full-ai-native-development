package oademo

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ai-development-kernel/ai-development-kernel/kernel/gateway"
	"github.com/ai-development-kernel/ai-development-kernel/policy"
)

func TestTargetForwardsEnvelopeToOwnedOAEndpoint(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/internal/kernel/leave/create" {
			t.Fatalf("path = %s", request.URL.Path)
		}
		var body map[string]any
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["idempotencyKey"] != "leave-001" {
			t.Fatalf("body = %#v", body)
		}
		_, _ = writer.Write([]byte(`{"request":{"id":"leave-1","status":"PENDING"}}`))
	}))
	defer server.Close()
	target, err := NewTarget(TargetConfig{BaseURL: server.URL}, LeaveRequestCreateCommand)
	if err != nil {
		t.Fatal(err)
	}
	result, err := target.Execute(context.Background(), gateway.Envelope{
		IdempotencyKey: "leave-001",
		Actor:          policy.Actor{Subject: "employee", TenantID: "demo", Roles: []string{"employee"}},
		Payload:        map[string]any{"reason": "annual leave"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Output.(map[string]any)["request"] == nil {
		t.Fatalf("result = %#v", result)
	}
}
