package projectmodel_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ai-development-kernel/ai-development-kernel/projectmodel"
)

func TestLoadResolvesRepositoryAndValidatesReferences(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "project-map.json")
	content := `{
  "version":"0.1.0","projectId":"demo","name":"Demo","summary":"Demo project",
  "repositoryRoot":".","updatedAt":"2026-07-28T00:00:00Z",
  "goals":[{"id":"goal","title":"Goal","acceptance":["works"],"status":"in_progress"}],
  "truths":[{"id":"truth","name":"Map","owner":"Kernel","location":"project-map.json","kind":"configuration"}],
  "capabilities":[{"id":"cap","name":"Read map","owner":"Kernel","entry":"GET /v1/project-map","risk":"L0","status":"active"}],
  "tasks":[{"id":"task","title":"Task","status":"in_progress","scope":["projectmodel"],"truthRefs":["truth"],"capabilityRefs":["cap"],"acceptance":["test"]}],
  "evidence":[{"id":"evidence","kind":"test","reference":"go test ./projectmodel","status":"passed","summary":"ok"}]
}`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	value, err := projectmodel.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if value.RepositoryRoot != root {
		t.Fatalf("repository root = %q", value.RepositoryRoot)
	}
}

func TestValidateRejectsUnknownTruthReference(t *testing.T) {
	value := validMap()
	value.Tasks[0].TruthRefs = []string{"missing"}
	if err := projectmodel.Validate(value); err == nil {
		t.Fatal("expected unknown truth validation error")
	}
}

func validMap() projectmodel.Map {
	return projectmodel.Map{
		Version: "0.1.0", ProjectID: "demo", Name: "Demo", Summary: "Demo",
		Goals:        []projectmodel.Goal{{ID: "goal", Title: "Goal", Acceptance: []string{"ok"}}},
		Truths:       []projectmodel.Truth{{ID: "truth", Owner: "Kernel", Location: "map"}},
		Capabilities: []projectmodel.Capability{{ID: "cap", Owner: "Kernel", Entry: "GET /map"}},
		Tasks:        []projectmodel.Task{{ID: "task", Title: "Task", Scope: []string{"projectmodel"}, TruthRefs: []string{"truth"}, CapabilityRefs: []string{"cap"}, Acceptance: []string{"test"}}},
		Evidence:     []projectmodel.Evidence{{ID: "evidence", Kind: "test", Reference: "go test", Status: "passed"}},
	}
}
