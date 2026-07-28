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

func TestValidateHostAcceptsInitializedManifest(t *testing.T) {
	target := filepath.Join(t.TempDir(), "sample-host")
	if err := initProject([]string{target}); err != nil {
		t.Fatalf("init: %v", err)
	}
	if err := validateHost([]string{filepath.Join(target, "kernel-host.json")}); err != nil {
		t.Fatalf("validate host: %v", err)
	}
}

func TestValidateAcceptsIndependentExampleFileNames(t *testing.T) {
	target := t.TempDir()
	hostContent := `{
  "hostId":"example.saas",
  "version":"0.1.0",
  "capabilities":[{
    "command":"example.status.read",
    "version":"0.1.0",
    "riskLevel":"L0",
    "requiredRoles":["developer"]
  }]
}`
	workflowContent := `{
  "workflowId":"example.preflight",
  "version":"0.1.0",
  "steps":[{"stepId":"status","command":"example.status.read","payload":{}}]
}`
	if err := os.WriteFile(filepath.Join(target, "host-manifest.json"), []byte(hostContent), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "workflow.json"), []byte(workflowContent), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateProject([]string{target}); err != nil {
		t.Fatalf("validate independent example names: %v", err)
	}
}
