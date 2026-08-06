package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ai-development-kernel/ai-development-kernel/assets"
	"github.com/ai-development-kernel/ai-development-kernel/projectmodel"
	sdk "github.com/ai-development-kernel/ai-development-kernel/sdk/go"
	"github.com/ai-development-kernel/ai-development-kernel/taskcontext"
)

type stubKernelClient struct {
	task taskcontext.Package
	err  error
}

func (s stubKernelClient) Governance(context.Context) (sdk.GovernanceStatus, error) {
	return sdk.GovernanceStatus{}, nil
}

func (s stubKernelClient) AssetSources(context.Context) (sdk.AssetCatalog, error) {
	return sdk.AssetCatalog{}, nil
}

func (s stubKernelClient) TaskContext(context.Context, sdk.TaskContextRequest) (taskcontext.Package, error) {
	return s.task, s.err
}

func (s stubKernelClient) ExecuteCommand(context.Context, sdk.CommandRequest) (sdk.CommandResponse, error) {
	return sdk.CommandResponse{}, nil
}

func TestStatusReadsProjectOwnedTruth(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "kernel-status.json"), []byte(`{"service":"ready"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	app := &server{root: root}
	response := httptest.NewRecorder()
	app.status(response, httptest.NewRequest(http.MethodGet, "/api/status", nil))
	if response.Code != http.StatusOK || response.Body.String() == "" {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
}

func TestTaskSummaryDoesNotExposeSourceRuleOrSkillBodies(t *testing.T) {
	app := &server{kernel: stubKernelClient{task: taskcontext.Package{
		Task: projectmodel.Task{
			ID: "task-demo", Title: "Demo task", Status: "completed",
			Scope: []string{"demo"}, Acceptance: []string{"safe"},
		},
		Truths:       []projectmodel.Truth{{ID: "truth", Name: "Truth", Owner: "demo", Kind: "domain"}},
		Capabilities: []projectmodel.Capability{{ID: "cap", Name: "Capability", Risk: "L0"}},
		Sources:      taskcontext.SourceSummary{Configured: true, Available: 2},
		Context: assets.Context{
			Rules:          []assets.File{{Path: "rules/secret.md", Content: "must-not-leak"}},
			SelectedSkills: []assets.Skill{{ID: "secret-skill", Content: "must-not-leak"}},
		},
		Runtime: &taskcontext.Runtime{Ready: true},
	}}}
	response := httptest.NewRecorder()
	app.taskSummary(response, httptest.NewRequest(http.MethodGet, "/api/task-summary", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("task summary = %d, body = %s", response.Code, response.Body.String())
	}
	for _, hidden := range []string{"must-not-leak", "secret-skill", "rules/secret.md"} {
		if strings.Contains(response.Body.String(), hidden) {
			t.Fatalf("task summary leaked %q: %s", hidden, response.Body.String())
		}
	}
}
