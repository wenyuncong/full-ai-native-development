package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInitThenValidateIndependentProject(t *testing.T) {
	target := filepath.Join(t.TempDir(), "sample-host")
	if err := initProject([]string{target}); err != nil {
		t.Fatalf("init: %v", err)
	}
	if err := validateProject([]string{target}); err != nil {
		t.Fatalf("validate: %v", err)
	}
	if _, err := os.Stat(filepath.Join(target, "kernel-host.json")); err != nil {
		t.Fatalf("host manifest: %v", err)
	}
}

func TestValidateRejectsUndeclaredWorkflowCommand(t *testing.T) {
	target := filepath.Join(t.TempDir(), "sample-host")
	if err := initProject([]string{target}); err != nil {
		t.Fatalf("init: %v", err)
	}
	content := `{
  "workflowId": "replace.preflight",
  "version": "0.1.0",
  "steps": [{"stepId": "bad", "command": "undeclared.command"}]
}`
	if err := os.WriteFile(filepath.Join(target, "kernel-workflow.json"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateProject([]string{target}); err == nil {
		t.Fatal("expected validation failure")
	}
}
