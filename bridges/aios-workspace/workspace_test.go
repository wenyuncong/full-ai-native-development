package aiosworkspace_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	aiosworkspace "github.com/ai-development-kernel/ai-development-kernel/bridges/aios-workspace"
	"github.com/ai-development-kernel/ai-development-kernel/kernel/gateway"
	"github.com/ai-development-kernel/ai-development-kernel/policy"
)

func envelopeFor(command string, payload map[string]any) gateway.Envelope {
	return gateway.Envelope{
		Command:        command,
		IdempotencyKey: "aios-workspace-idem-0001",
		TraceID:        "aios-workspace-trace-0001",
		Actor:          policy.Actor{Subject: "operator@example.com", TenantID: "tenant-a"},
		Payload:        payload,
	}
}

func newTestClient(t *testing.T, serverURL string) *aiosworkspace.Client {
	t.Helper()
	client, err := aiosworkspace.NewClient(aiosworkspace.ClientConfig{BaseURL: serverURL})
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func mockServer() *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/projects", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			_ = json.NewEncoder(w).Encode(map[string]any{"projects": []map[string]any{{"id": "proj-1", "name": "demo"}}})
		case http.MethodPost:
			var body map[string]string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if body["path"] == "" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true,
				"project": map[string]any{"id": "proj-new", "name": "proj-new", "path": body["path"]},
			})
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	})
	mux.HandleFunc("/api/v1/projects/", func(w http.ResponseWriter, r *http.Request) {
		// project-scoped subroutes
		if r.URL.Path == "/api/v1/projects/proj-1/files" {
			_ = json.NewEncoder(w).Encode(map[string]any{"files": []map[string]any{{"name": "main.go", "type": "file"}}})
			return
		}
		if r.URL.Path == "/api/v1/projects/proj-1/conversations" {
			switch r.Method {
			case http.MethodGet:
				_ = json.NewEncoder(w).Encode(map[string]any{
					"conversations": []map[string]any{{"id": "conv-1", "title": "t"}},
					"sidebar":       map[string]any{"count": 1},
				})
			case http.MethodPost:
				_ = json.NewEncoder(w).Encode(map[string]any{
					"success":      true,
					"conversation": map[string]any{"id": "conv-new", "title": "Kernel 治理会话"},
				})
			}
			return
		}
		if r.URL.Path == "/api/v1/projects/proj-1/conversations/conv-1" && r.Method == http.MethodDelete {
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true})
			return
		}
		if len(r.URL.Path) > len("/api/v1/projects/") && r.Method == http.MethodDelete && r.URL.Path != "/api/v1/projects/proj-1/conversations/conv-1" {
			// project delete: /api/v1/projects/{id}
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})
	return httptest.NewServer(mux)
}

func TestRegisterTargetsRegistersAllCommands(t *testing.T) {
	server := mockServer()
	defer server.Close()
	targets, reason, err := aiosworkspace.RegisterTargets(aiosworkspace.AdapterConfig{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	if reason != "" {
		t.Fatalf("unexpected reason %q", reason)
	}
	if len(targets) != 7 {
		t.Fatalf("targets = %d, want 7", len(targets))
	}
}

func TestProjectsListTarget(t *testing.T) {
	server := mockServer()
	defer server.Close()
	target := aiosworkspace.NewProjectsListTarget(newTestClient(t, server.URL))
	result, err := target.Execute(context.Background(), envelopeFor(aiosworkspace.ProjectsListCommand, map[string]any{}))
	if err != nil {
		t.Fatal(err)
	}
	if result.Reference != "aios://projects/list" {
		t.Fatalf("reference = %q", result.Reference)
	}
}

func TestProjectFilesListTarget(t *testing.T) {
	server := mockServer()
	defer server.Close()
	target := aiosworkspace.NewProjectFilesListTarget(newTestClient(t, server.URL))
	result, err := target.Execute(context.Background(), envelopeFor(aiosworkspace.ProjectFilesListCommand, map[string]any{"projectId": "proj-1"}))
	if err != nil {
		t.Fatal(err)
	}
	if result.Reference != "aios://project/proj-1/files" {
		t.Fatalf("reference = %q", result.Reference)
	}
}

func TestConversationsListTarget(t *testing.T) {
	server := mockServer()
	defer server.Close()
	target := aiosworkspace.NewConversationsListTarget(newTestClient(t, server.URL))
	result, err := target.Execute(context.Background(), envelopeFor(aiosworkspace.ConversationsListCommand, map[string]any{"projectId": "proj-1"}))
	if err != nil {
		t.Fatal(err)
	}
	if result.Reference != "aios://project/proj-1/conversations" {
		t.Fatalf("reference = %q", result.Reference)
	}
}

func TestProjectCreateTarget(t *testing.T) {
	server := mockServer()
	defer server.Close()
	target := aiosworkspace.NewProjectCreateTarget(newTestClient(t, server.URL))
	result, err := target.Execute(context.Background(), envelopeFor(aiosworkspace.ProjectCreateCommand, map[string]any{"path": "E:\\work"}))
	if err != nil {
		t.Fatal(err)
	}
	if result.Reference != "aios://project/proj-new" {
		t.Fatalf("reference = %q", result.Reference)
	}
}

func TestConversationCreateTarget(t *testing.T) {
	server := mockServer()
	defer server.Close()
	target := aiosworkspace.NewConversationCreateTarget(newTestClient(t, server.URL))
	result, err := target.Execute(context.Background(), envelopeFor(aiosworkspace.ConversationCreateCommand, map[string]any{"projectId": "proj-1", "title": "新会话"}))
	if err != nil {
		t.Fatal(err)
	}
	if result.Reference != "aios://conversation/conv-new" {
		t.Fatalf("reference = %q", result.Reference)
	}
}

func TestProjectDeleteTarget(t *testing.T) {
	server := mockServer()
	defer server.Close()
	target := aiosworkspace.NewProjectDeleteTarget(newTestClient(t, server.URL))
	result, err := target.Execute(context.Background(), envelopeFor(aiosworkspace.ProjectDeleteCommand, map[string]any{"projectId": "proj-9"}))
	if err != nil {
		t.Fatal(err)
	}
	if result.Reference != "aios://project/proj-9/deleted" {
		t.Fatalf("reference = %q", result.Reference)
	}
}

func TestConversationDeleteTarget(t *testing.T) {
	server := mockServer()
	defer server.Close()
	target := aiosworkspace.NewConversationDeleteTarget(newTestClient(t, server.URL))
	result, err := target.Execute(context.Background(), envelopeFor(aiosworkspace.ConversationDeleteCommand, map[string]any{"projectId": "proj-1", "conversationId": "conv-1"}))
	if err != nil {
		t.Fatal(err)
	}
	if result.Reference != "aios://conversation/conv-1/deleted" {
		t.Fatalf("reference = %q", result.Reference)
	}
}

func TestRejectsUnknownField(t *testing.T) {
	server := mockServer()
	defer server.Close()
	target := aiosworkspace.NewProjectsListTarget(newTestClient(t, server.URL))
	if _, err := target.Execute(context.Background(), envelopeFor(aiosworkspace.ProjectsListCommand, map[string]any{"bogus": 1})); err == nil {
		t.Fatal("expected unknown field error")
	}
}

func TestRejectsMissingRequiredField(t *testing.T) {
	server := mockServer()
	defer server.Close()
	target := aiosworkspace.NewProjectFilesListTarget(newTestClient(t, server.URL))
	if _, err := target.Execute(context.Background(), envelopeFor(aiosworkspace.ProjectFilesListCommand, map[string]any{})); err == nil {
		t.Fatal("expected missing projectId error")
	}
}

func TestUpstreamErrorMapped(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()
	target := aiosworkspace.NewProjectsListTarget(newTestClient(t, server.URL))
	if _, err := target.Execute(context.Background(), envelopeFor(aiosworkspace.ProjectsListCommand, map[string]any{})); err == nil {
		t.Fatal("expected upstream error")
	}
}

func TestInvalidBaseURL(t *testing.T) {
	if _, err := aiosworkspace.NewClient(aiosworkspace.ClientConfig{BaseURL: "not-a-url"}); err == nil {
		t.Fatal("expected invalid base URL error")
	}
}
