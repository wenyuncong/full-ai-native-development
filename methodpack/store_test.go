package methodpack

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/assets"
	"github.com/ai-development-kernel/ai-development-kernel/projectmodel"
	"github.com/ai-development-kernel/ai-development-kernel/taskcontext"
)

func TestResolveKeepsOnlyFormalMethodologyProvenance(t *testing.T) {
	task := testTaskPackage()
	pack, err := Resolve(task, "enterprise-methodology")
	if err != nil {
		t.Fatal(err)
	}
	if pack.Commit != "abcdef" || len(pack.Rules) != 1 || len(pack.Skills) != 1 {
		t.Fatalf("pack = %#v", pack)
	}
	if pack.Rules[0].Path != "rules/AGENTS.md" || pack.Skills[0].ID != "ai-task-decomposer" {
		t.Fatalf("pack items = %#v %#v", pack.Rules, pack.Skills)
	}
}

func TestPersistentStoreReloadsPack(t *testing.T) {
	pack, err := Resolve(testTaskPackage(), "enterprise-methodology")
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), "method-packs")
	store, err := NewPersistentStore(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Save(pack); err != nil {
		t.Fatal(err)
	}
	reloaded, err := NewPersistentStore(root)
	if err != nil {
		t.Fatal(err)
	}
	found, err := reloaded.Find(pack.MethodPackRef)
	if err != nil || found.Commit != pack.Commit || found.MethodPackRef != pack.MethodPackRef {
		t.Fatalf("pack = %#v, err = %v", found, err)
	}
}

func testTaskPackage() taskcontext.Package {
	return taskcontext.Package{
		PreparedAt: time.Date(2026, 8, 9, 1, 0, 0, 0, time.UTC),
		Task:       projectmodel.Task{ID: "task-developer-repair-v1", Title: "Repair regression"},
		Context: assets.Context{
			Sources: []assets.SourceStatus{
				{ID: "enterprise-methodology", Owner: "Enterprise Dream System", Root: "G:/methodology", ReadOnly: true, Available: true, Fingerprint: assets.Fingerprint{Available: true, Commit: "abcdef", Branch: "main"}},
				{ID: "ai-os-runtime", ReadOnly: true, Available: true, Fingerprint: assets.Fingerprint{Available: true, Commit: "ignored"}},
			},
			Rules: []assets.File{
				{Path: "rules/AGENTS.md", SourceID: "enterprise-methodology", Content: "formal rule"},
				{Path: "AGENTS.md", SourceID: "ai-os-runtime", Content: "runtime rule"},
			},
			SelectedSkills: []assets.Skill{
				{ID: "ai-task-decomposer", Path: "skills/core/ai-task-decomposer/SKILL.md", SourceID: "enterprise-methodology", Content: "formal skill"},
				{ID: "runtime-helper", Path: "runtime/SKILL.md", SourceID: "ai-os-runtime", Content: "runtime skill"},
			},
		},
	}
}
