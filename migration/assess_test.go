package migration

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAssessDetectsStackAndDataRisk(t *testing.T) {
	root := t.TempDir()
	for name := range map[string]string{
		"go.mod": "module sample\n", "frontend/App.vue": "<template />", "database/init.sql": "create table demo(id int);",
		"api/openapi.yaml": "openapi: 3.0.0\n",
	} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	report, err := Assess(root)
	if err != nil {
		t.Fatal(err)
	}
	if report.RecommendedGate != "L3" || len(report.Technologies) == 0 {
		t.Fatalf("report = %#v", report)
	}
}

func TestAssessDetectsSourceRoutesAndFrontendCalls(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"backend/main.go": `http.HandleFunc("GET /api/items", handler)`,
		"frontend/app.js": `fetch("/api/items"); const copy = "delete";`,
	}
	for name, content := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	report, err := Assess(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Signals["api"]) == 0 || len(report.Signals["frontendCalls"]) == 0 {
		t.Fatalf("signals = %#v", report.Signals)
	}
	if len(report.Signals["data"]) != 0 {
		t.Fatalf("frontend text must not be treated as data access: %#v", report.Signals)
	}
}

func TestPlanProducesNonMutatingDraft(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "package.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan, err := Plan(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Steps) != 4 || plan.ProjectMapDraft["projectId"] == "" {
		t.Fatalf("plan = %#v", plan)
	}
}
