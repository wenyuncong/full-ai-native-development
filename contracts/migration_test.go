package contracts

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestContractVersioningAndExplicitMigration verifies G-1: the compatibility
// contract is versioned and the four major-compatibility rules are enforced
// across an explicit schema migration (0.8.0 -> 0.9.0 -> 1.0.0).
func TestContractVersioningAndExplicitMigration(t *testing.T) {
	// 1) The frozen compatibility file declares a version and explicit rules.
	compatibilityPath := filepath.Join("compatibility.json")
	content, err := os.ReadFile(compatibilityPath)
	if err != nil {
		t.Fatal(err)
	}
	var declaration struct {
		ContractVersion string `json:"contractVersion"`
		Compatibility   struct {
			MinimumKernelVersion string   `json:"minimumKernelVersion"`
			Rules                 []string `json:"rules"`
		} `json:"compatibility"`
	}
	if err := json.Unmarshal(content, &declaration); err != nil {
		t.Fatal(err)
	}
	if declaration.ContractVersion == "" || declaration.Compatibility.MinimumKernelVersion == "" {
		t.Fatal("compatibility.json must declare contractVersion and minimumKernelVersion")
	}
	if len(declaration.Compatibility.Rules) < 3 {
		t.Fatalf("compatibility rules = %d, want >= 3", len(declaration.Compatibility.Rules))
	}

	// 2) Explicit migration: patch/minor changes stay compatible...
	oldSchema := map[string]any{
		"type":       "object",
		"required":   []any{"id", "command"},
		"properties": map[string]any{
			"id":      map[string]any{"type": "string"},
			"command": map[string]any{"type": "string"},
		},
	}
	minorSchema := map[string]any{
		"type":       "object",
		"required":   []any{"id", "command"},
		"properties": map[string]any{
			"id":         map[string]any{"type": "string"},
			"command":    map[string]any{"type": "string"},
			"traceId":    map[string]any{"type": "string"}, // added optional field (patch/minor allowed)
			"actor":      map[string]any{"type": "object"},
		},
	}
	if violations := CheckCompatibility(oldSchema, minorSchema); len(violations) != 0 {
		t.Fatalf("optional-field addition must stay compatible, got: %v", violations)
	}

	// 3) ...but major breaks are rejected by each explicit rule.
	removedRequired := map[string]any{
		"type":       "object",
		"required":   []any{"id"},
		"properties": map[string]any{"id": map[string]any{"type": "string"}},
	}
	if violations := CheckCompatibility(oldSchema, removedRequired); len(violations) == 0 {
		t.Fatal("removing a required field must be flagged")
	}

	addedRequired := map[string]any{
		"type":       "object",
		"required":   []any{"id", "command", "secret"},
		"properties": map[string]any{
			"id":     map[string]any{"type": "string"},
			"command": map[string]any{"type": "string"},
			"secret": map[string]any{"type": "string"},
		},
	}
	if violations := CheckCompatibility(oldSchema, addedRequired); len(violations) == 0 {
		t.Fatal("adding a required field must be flagged")
	}

	changedType := map[string]any{
		"type":       "object",
		"required":   []any{"id", "command"},
		"properties": map[string]any{
			"id":      map[string]any{"type": "string"},
			"command": map[string]any{"type": "integer"}, // type changed
		},
	}
	if violations := CheckCompatibility(oldSchema, changedType); len(violations) == 0 {
		t.Fatal("changing a field type must be flagged")
	}

	enumSchema := map[string]any{
		"type":       "object",
		"required":   []any{"kind"},
		"properties": map[string]any{"kind": map[string]any{"type": "string", "enum": []any{"read", "write", "admin"}}},
	}
	enumTrimmed := map[string]any{
		"type":       "object",
		"required":   []any{"kind"},
		"properties": map[string]any{"kind": map[string]any{"type": "string", "enum": []any{"read", "write"}}},
	}
	if violations := CheckCompatibility(enumSchema, enumTrimmed); len(violations) == 0 {
		t.Fatal("removing an enum value must be flagged")
	}
	// Enum extension stays compatible.
	enumExtended := map[string]any{
		"type":       "object",
		"required":   []any{"kind"},
		"properties": map[string]any{"kind": map[string]any{"type": "string", "enum": []any{"read", "write", "admin", "audit"}}},
	}
	if violations := CheckCompatibility(enumSchema, enumExtended); len(violations) != 0 {
		t.Fatalf("enum extension must stay compatible, got: %v", violations)
	}
}
