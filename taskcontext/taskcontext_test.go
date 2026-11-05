package taskcontext_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ai-development-kernel/ai-development-kernel/assets"
	"github.com/ai-development-kernel/ai-development-kernel/projectmodel"
	"github.com/ai-development-kernel/ai-development-kernel/taskcontext"
)

func TestBuildReturnsOnlyRequestedTaskScope(t *testing.T) {
	root := t.TempDir()
	mapPath := writeProjectMap(t, root)

	result, err := taskcontext.Build(mapPath, "", taskcontext.Request{TaskID: "task-one"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Task.ID != "task-one" || len(result.Truths) != 1 || result.Truths[0].ID != "truth-one" ||
		len(result.Capabilities) != 1 || result.Capabilities[0].ID != "cap-one" {
		t.Fatalf("unexpected task scope: %#v", result)
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	for _, hidden := range []string{"task-two", "truth-two", "cap-two", "goal-two", "evidence-two"} {
		if strings.Contains(string(encoded), hidden) {
			t.Fatalf("task context leaked unrelated project entry %q: %s", hidden, encoded)
		}
	}
}

func TestBuildRejectsUnknownTask(t *testing.T) {
	_, err := taskcontext.Build(writeProjectMap(t, t.TempDir()), "", taskcontext.Request{TaskID: "missing"})
	if !errors.Is(err, taskcontext.ErrTaskNotFound) {
		t.Fatalf("err = %v", err)
	}
}

func TestBuildRejectsTaskContextRequestsOutsideBoundedLimits(t *testing.T) {
	mapPath := writeProjectMap(t, t.TempDir())
	tooManySkills := []string{"one", "two", "three", "four", "five", "six"}
	for _, request := range []taskcontext.Request{
		{TaskID: ""},
		{TaskID: strings.Repeat("x", taskcontext.MaxTaskIDLength+1)},
		{TaskID: "task-one", SkillIDs: tooManySkills},
		{TaskID: "task-one", SkillIDs: []string{"duplicate", "duplicate"}},
	} {
		if _, err := taskcontext.Build(mapPath, "", request); err == nil {
			t.Fatalf("request %#v was accepted", request)
		}
	}
}

func TestBuildWithCatalogUsesCallerOwnedSourceSnapshot(t *testing.T) {
	root := t.TempDir()
	mapPath := writeProjectMap(t, root)
	catalog := assets.Catalog{
		Version: "0.1.0",
		Sources: []assets.SourceStatus{{
			ID: "methodology", Available: true, ReadOnly: true,
			Skills: []assets.Skill{{ID: "ai-runtime-verify", Path: "skills/verify.md"}},
		}},
	}
	result, err := taskcontext.BuildWithCatalog(mapPath, "sources.json", catalog, taskcontext.Request{
		TaskID: "task-one", SkillIDs: []string{"ai-runtime-verify"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Sources.Configured || result.Sources.Available != 1 ||
		len(result.Context.SelectedSkills) != 1 || result.Context.SelectedSkills[0].ID != "ai-runtime-verify" {
		t.Fatalf("task context snapshot = %#v", result)
	}
}

func TestHostCommandsTrimsAndDeduplicatesDeclaredCommands(t *testing.T) {
	commands := taskcontext.HostCommands([]projectmodel.Capability{
		{HostCommand: " example.status.read "},
		{HostCommand: "example.status.read"},
		{HostCommand: ""},
		{HostCommand: "example.audit.read"},
	})
	if got, want := strings.Join(commands, ","), "example.status.read,example.audit.read"; got != want {
		t.Fatalf("commands = %q, want %q", got, want)
	}
}

func writeProjectMap(t *testing.T, root string) string {
	t.Helper()
	path := filepath.Join(root, "project-map.json")
	content := `{
  "version":"0.1.0",
  "projectId":"taskcontext-test",
  "name":"Task Context Test",
  "summary":"Tests bounded task contexts.",
  "repositoryRoot":".",
  "goals":[
    {"id":"goal-one","title":"goal one","acceptance":["one"],"status":"active"},
    {"id":"goal-two","title":"goal two","acceptance":["two"],"status":"active"}
  ],
  "truths":[
    {"id":"truth-one","name":"truth one","owner":"test","location":"one","kind":"configuration"},
    {"id":"truth-two","name":"truth two","owner":"test","location":"two","kind":"configuration"}
  ],
  "capabilities":[
    {"id":"cap-one","name":"cap one","owner":"test","entry":"GET /one","hostCommand":"example.status.read","risk":"L0","status":"active"},
    {"id":"cap-two","name":"cap two","owner":"test","entry":"GET /two","hostCommand":"example.audit.read","risk":"L0","status":"active"}
  ],
  "tasks":[
    {"id":"task-one","title":"task one","status":"active","scope":["one"],"truthRefs":["truth-one"],"capabilityRefs":["cap-one"],"acceptance":["one"]},
    {"id":"task-two","title":"task two","status":"active","scope":["two"],"truthRefs":["truth-two"],"capabilityRefs":["cap-two"],"acceptance":["two"]}
  ],
  "evidence":[
    {"id":"evidence-one","kind":"test","reference":"one","status":"passed","summary":"one"},
    {"id":"evidence-two","kind":"test","reference":"two","status":"passed","summary":"two"}
  ]
}`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
