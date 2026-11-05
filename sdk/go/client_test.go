package sdk_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ai-development-kernel/ai-development-kernel/sdk/go"
)

func TestClientExecutesCommandAndReadsGovernance(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/healthz" && request.Header.Get("Authorization") != "Bearer sdk-token" {
			t.Fatalf("authorization = %q", request.Header.Get("Authorization"))
		}
		writer.Header().Set("Content-Type", "application/json")
		switch request.URL.Path {
		case "/healthz":
			_, _ = writer.Write([]byte(`{"status":"ok"}`))
		case "/v1/governance/status":
			_, _ = writer.Write([]byte(`{"contractVersion":"0.1.0","commandTimeoutMs":15000,"hosts":[],"auditChain":{"enabled":true,"valid":true,"records":1}}`))
		case "/v1/audit/chain":
			_, _ = writer.Write([]byte(`{"enabled":true,"valid":true,"records":1,"latestHash":"abc"}`))
		case "/v1/assets/sources":
			_, _ = writer.Write([]byte(`{"version":"0.1.0","sources":[{"id":"methodology","kind":"methodology","readOnly":true,"available":true,"fingerprint":{"available":true,"commit":"abc123"},"skills":[{"id":"ai-runtime-verify"}]}]}`))
		case "/v1/tasks/context":
			var task sdk.TaskContextRequest
			if err := json.NewDecoder(request.Body).Decode(&task); err != nil {
				t.Fatal(err)
			}
			if task.TaskID != "task-sdk" {
				t.Fatalf("task id = %q", task.TaskID)
			}
			_, _ = writer.Write([]byte(`{"version":"0.3.0","projectDirectory":"C:/demo","project":{"version":"0.1.0","projectId":"demo","name":"Demo","summary":"Demo"},"task":{"id":"task-sdk","title":"SDK task","scope":["sdk"],"acceptance":["works"]},"truths":[],"capabilities":[],"git":{"available":true},"sources":{"configured":false},"context":{"task":"SDK task","sources":[],"selectedSkills":[],"rules":[]}}`))
		case "/v1/commands/execute":
			var command sdk.CommandRequest
			if err := json.NewDecoder(request.Body).Decode(&command); err != nil {
				t.Fatal(err)
			}
			if command.Command != "example.status.read" {
				t.Fatalf("command = %q", command.Command)
			}
			_, _ = writer.Write([]byte(`{"replayed":false,"evidence":{"executionId":"exec-1","command":"example.status.read","targetReference":"example://1","requestHash":"hash","resultHash":"hash","recordedAt":"2026-07-28T00:00:00Z"},"result":{"status":"ok"}}`))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	client, err := sdk.New(server.URL, sdk.WithBearerToken("sdk-token"))
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Health(context.Background()); err != nil {
		t.Fatal(err)
	}
	governance, err := client.Governance(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if governance.ContractVersion != "0.1.0" {
		t.Fatalf("governance = %#v", governance)
	}
	chain, err := client.AuditChain(context.Background())
	if err != nil || !chain.Valid || chain.Records != 1 {
		t.Fatalf("chain = %#v, err = %v", chain, err)
	}
	assets, err := client.AssetSources(context.Background())
	if err != nil || len(assets.Sources) != 1 || assets.Sources[0].Skills[0].ID != "ai-runtime-verify" {
		t.Fatalf("assets = %#v, err = %v", assets, err)
	}
	task, err := client.TaskContext(context.Background(), sdk.TaskContextRequest{TaskID: "task-sdk"})
	if err != nil || task.Task.ID != "task-sdk" {
		t.Fatalf("task = %#v, err = %v", task, err)
	}
	response, err := client.ExecuteCommand(context.Background(), sdk.CommandRequest{
		Command:        "example.status.read",
		IdempotencyKey: "sdk-test-0001",
		Actor:          sdk.Actor{Subject: "developer", TenantID: "demo", Roles: []string{"developer"}},
		Payload:        map[string]any{},
	})
	if err != nil || response.Evidence.ExecutionID != "exec-1" {
		t.Fatalf("response = %#v, err = %v", response, err)
	}
}

func TestClientReturnsStructuredAPIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusForbidden)
		_, _ = writer.Write([]byte(`{"code":"COMMAND_BLOCKED","message":"confirmation required","retryable":false}`))
	}))
	defer server.Close()
	client, err := sdk.New(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.ExecuteCommand(context.Background(), sdk.CommandRequest{})
	apiError, ok := err.(*sdk.APIError)
	if !ok || apiError.Code != "COMMAND_BLOCKED" || apiError.StatusCode != http.StatusForbidden {
		t.Fatalf("err = %#v", err)
	}
}

func TestNewRejectsInvalidBaseURL(t *testing.T) {
	if _, err := sdk.New("not a URL"); err == nil {
		t.Fatal("expected invalid base URL")
	}
}
