package assets_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/ai-development-kernel/ai-development-kernel/assets"
)

func TestInspectUsesReadOnlyExplicitSourceWithFingerprintAndManifest(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "AGENTS.md"), "# Project rule")
	write(t, filepath.Join(root, "rules", "AGENTS.md"), "# Delivery rule")
	write(t, filepath.Join(root, "skills", "SKILL_MANIFEST.json"), `{
  "officialSkills":[
    {"name":"ai-runtime-verify","layer":"governance","path":"skills/governance/ai-runtime-verify/SKILL.md","maturity":"verified","description":"runtime verification evidence"},
    {"name":"ai-task-decomposer","layer":"core","path":"skills/core/ai-task-decomposer/SKILL.md","maturity":"verified","description":"task delivery"}
  ]
}`)
	write(t, filepath.Join(root, "skills", "governance", "ai-runtime-verify", "SKILL.md"), "# Verify")
	write(t, filepath.Join(root, "skills", "core", "ai-task-decomposer", "SKILL.md"), "# Task")
	runGit(t, root, "init")
	runGit(t, root, "config", "user.email", "kernel@example.test")
	runGit(t, root, "config", "user.name", "Kernel Test")
	runGit(t, root, "add", ".")
	runGit(t, root, "commit", "-m", "source")
	config := filepath.Join(t.TempDir(), "sources.json")
	write(t, config, `{
  "version":"0.1.0",
  "sources":[{
    "id":"methodology","kind":"methodology","root":"`+filepath.ToSlash(root)+`",
    "manifest":"skills/SKILL_MANIFEST.json","rules":["AGENTS.md","rules/AGENTS.md"],"readOnly":true
  }]
}`)

	catalog, err := assets.Inspect(config)
	if err != nil {
		t.Fatal(err)
	}
	source := catalog.Sources[0]
	if !source.Available || !source.ReadOnly || !source.Fingerprint.Available {
		t.Fatalf("unexpected source status: %#v", source)
	}
	if len(source.Rules) != 2 || len(source.Skills) != 2 {
		t.Fatalf("rules=%d skills=%d", len(source.Rules), len(source.Skills))
	}
	if source.Rules[0].SourceID != "methodology" || source.Skills[0].SourceID != "methodology" {
		t.Fatalf("source ids were not preserved: %#v", source)
	}
}

func TestResolveSelectsRequestedSkillAndReportsUnavailableSource(t *testing.T) {
	registry := assets.Registry{
		Version: "0.1.0",
		Sources: []assets.Source{
			{ID: "missing", Kind: "runtime", Root: filepath.Join(t.TempDir(), "missing"), ReadOnly: true},
		},
	}
	catalog := assets.InspectRegistry(registry)
	if catalog.Sources[0].Available {
		t.Fatal("missing source should stay unavailable")
	}
	context := assets.ResolveCatalog(assets.Catalog{Sources: []assets.SourceStatus{{
		Available: true,
		Skills: []assets.Skill{
			{ID: "ai-runtime-verify"},
			{ID: "ai-task-decomposer"},
		},
	}}}, assets.ContextRequest{SkillIDs: []string{"ai-runtime-verify"}})
	if len(context.SelectedSkills) != 1 || context.SelectedSkills[0].ID != "ai-runtime-verify" {
		t.Fatalf("selected = %#v", context.SelectedSkills)
	}
}

func TestLoadRegistryRejectsDuplicateSourceID(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sources.json")
	write(t, path, `{"version":"0.1.0","sources":[{"id":"same","kind":"a"},{"id":"same","kind":"b"}]}`)
	if _, err := assets.LoadRegistry(path); err == nil {
		t.Fatal("expected duplicate source id error")
	}
}

func write(t *testing.T, path string, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func runGit(t *testing.T, root string, args ...string) {
	t.Helper()
	command := exec.Command("git", append([]string{"-C", root}, args...)...)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, output)
	}
}
