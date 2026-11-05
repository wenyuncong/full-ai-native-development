package contracts_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/audit"
	"github.com/ai-development-kernel/ai-development-kernel/contracts"
	"github.com/ai-development-kernel/ai-development-kernel/kernel/gateway"
	"github.com/ai-development-kernel/ai-development-kernel/mission"
	"github.com/ai-development-kernel/ai-development-kernel/policy"
	"github.com/ai-development-kernel/ai-development-kernel/projectmodel"
	"github.com/ai-development-kernel/ai-development-kernel/taskrun"
)

// ---- helpers (external-$ref aware validator) ----

// loadSchemaFile loads a schema JSON file and returns its parsed object plus
// the directory containing it (so relative $ref targets resolve).
func loadSchemaFile(t *testing.T, path string) (map[string]any, string) {
	t.Helper()
	bytes, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var result map[string]any
	if err := json.Unmarshal(bytes, &result); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	return result, filepath.Dir(path)
}

// validateFile validates value against the schema at path, resolving relative
// file $ref targets and in-document #/$defs references.
func validateFile(t *testing.T, path string, value any) error {
	t.Helper()
	schema, _ := loadSchemaFile(t, path)
	return validateWithBase(schema, value, filepath.Dir(path))
}

func validateWithBase(schema map[string]any, value any, base string) error {
	if reference, ok := schema["$ref"].(string); ok {
		if strings.HasPrefix(reference, "#/$defs/") {
			root := schema
			return validateWithBase(root["$defs"].(map[string]any)[strings.TrimPrefix(reference, "#/$defs/")].(map[string]any), value, base)
		}
		// Relative file reference: resolve against base, then revalidate.
		bytes, err := os.ReadFile(filepath.Join(base, reference))
		if err != nil {
			return &validationError{message: "unresolved $ref " + reference + ": " + err.Error()}
		}
		var resolved map[string]any
		if err := json.Unmarshal(bytes, &resolved); err != nil {
			return &validationError{message: "invalid $ref target " + reference}
		}
		return validateWithBase(resolved, value, filepath.Dir(filepath.Join(base, reference)))
	}
	return validate(schema, value, schema)
}

// ---- T1-6: Go struct <-> schema alignment ----

func TestAuditEvidenceAlignsWithSchema(t *testing.T) {
	evidence := audit.Evidence{
		ExecutionID:           "exec-1",
		Command:               "demo.echo",
		RequestHash:           strings.Repeat("ab", 32),
		PolicyDecision:        policy.Decision{Allowed: true, Reason: "policy allows", ConfirmationNeeded: false},
		ConfirmationReference: "confirmation://1",
		TargetReference:       "target://1",
		ResultHash:            strings.Repeat("cd", 32),
		RecordedAt:            time.Date(2026, 8, 8, 0, 0, 0, 0, time.UTC),
	}
	bytes, err := json.Marshal(evidence)
	if err != nil {
		t.Fatal(err)
	}
	var value map[string]any
	if err := json.Unmarshal(bytes, &value); err != nil {
		t.Fatal(err)
	}
	if err := validateFile(t, filepath.Join("core", "execution-evidence.schema.json"), value); err != nil {
		t.Fatalf("audit.Evidence does not align with execution-evidence.schema.json: %v", err)
	}
}

func TestCommandEnvelopeAlignsWithSchema(t *testing.T) {
	envelope := gateway.Envelope{
		Command:        "demo.echo",
		IdempotencyKey: "contract-0001",
		Actor: policy.Actor{
			Subject:  "developer@example.com",
			TenantID: "tenant-a",
			Roles:    []string{"developer"},
		},
		Payload: map[string]any{"message": "aligned"},
	}
	bytes, err := json.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}
	var value map[string]any
	if err := json.Unmarshal(bytes, &value); err != nil {
		t.Fatal(err)
	}
	if err := validateFile(t, filepath.Join("core", "command-envelope.schema.json"), value); err != nil {
		t.Fatalf("gateway.Envelope does not align with command-envelope.schema.json: %v", err)
	}
}

func TestMissionAlignsWithSchema(t *testing.T) {
	m := mission.Mission{
		MissionID:  "mission-1",
		ProjectID:  "project-1",
		Title:      "Repair scoped regression",
		Goal:       "Make the focused test pass.",
		Status:     mission.StatusActive,
		PolicyRef:  "policy-v1",
		Acceptance: []string{"Focused test passes"},
		CreatedAt:  time.Date(2026, 8, 8, 0, 0, 0, 0, time.UTC),
		Version:    1,
	}
	bytes, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	var value map[string]any
	if err := json.Unmarshal(bytes, &value); err != nil {
		t.Fatal(err)
	}
	if err := validateFile(t, filepath.Join("core", "mission.schema.json"), value); err != nil {
		t.Fatalf("mission.Mission does not align with mission.schema.json: %v", err)
	}
}

func TestTaskRunAlignsWithSchema(t *testing.T) {
	run := taskrun.Run{
		TaskRunID:        "run-1",
		MissionID:        "mission-1",
		TaskGraphID:      "graph-1",
		TaskID:           "inspect",
		Attempt:          1,
		Status:           taskrun.StatusLeased,
		WorkerRef:        "worker-1",
		HostRef:          "host-1",
		InputSnapshotRef: "snapshot-1",
		CreatedAt:        time.Date(2026, 8, 8, 0, 0, 0, 0, time.UTC),
		UpdatedAt:        time.Date(2026, 8, 8, 0, 0, 0, 0, time.UTC),
	}
	bytes, err := json.Marshal(run)
	if err != nil {
		t.Fatal(err)
	}
	var value map[string]any
	if err := json.Unmarshal(bytes, &value); err != nil {
		t.Fatal(err)
	}
	if err := validateFile(t, filepath.Join("core", "task-run.schema.json"), value); err != nil {
		t.Fatalf("taskrun.Run does not align with task-run.schema.json: %v", err)
	}
}

func TestCheckpointAlignsWithSchema(t *testing.T) {
	checkpoint := taskrun.Checkpoint{
		CheckpointID:     "checkpoint-1",
		TaskRunID:        "run-1",
		Sequence:         1,
		Status:           "safe",
		InputSnapshotRef: "snapshot-1",
		ArtifactRefs:     []string{"artifact://a"},
		RecordedAt:       time.Date(2026, 8, 8, 0, 0, 0, 0, time.UTC),
	}
	bytes, err := json.Marshal(checkpoint)
	if err != nil {
		t.Fatal(err)
	}
	var value map[string]any
	if err := json.Unmarshal(bytes, &value); err != nil {
		t.Fatal(err)
	}
	if err := validateFile(t, filepath.Join("core", "checkpoint.schema.json"), value); err != nil {
		t.Fatalf("taskrun.Checkpoint does not align with checkpoint.schema.json: %v", err)
	}
}

func TestProjectMapAlignsWithSchema(t *testing.T) {
	projectMap := projectmodel.Map{
		Version:   "0.8.0",
		ProjectID: "project-1",
		Name:      "AI Development Kernel",
		Summary:   "Kernel project map",
		Goals:     []projectmodel.Goal{{ID: "g1", Title: "Stable kernel"}},
		Truths:    []projectmodel.Truth{{ID: "t1", Name: "Kernel is read-only", Owner: "kernel", Location: "kernel/", Kind: "rule"}},
		Capabilities: []projectmodel.Capability{{
			ID: "c1", Name: "demo.echo", Owner: "kernel", Entry: "examples",
			HostCommand: "host.demo.echo", Risk: "L0", Status: "active",
		}},
		Tasks: []projectmodel.Task{{ID: "task-1", Title: "Verify", Status: "open", Scope: []string{"kernel"}}},
		Evidence: []projectmodel.Evidence{{
			ID: "e1", Kind: "check", Reference: "scripts/ps1/verify-contracts.ps1", Status: "passed", Summary: "contracts verified",
		}},
		UpdatedAt: time.Date(2026, 8, 8, 0, 0, 0, 0, time.UTC),
	}
	bytes, err := json.Marshal(projectMap)
	if err != nil {
		t.Fatal(err)
	}
	var value map[string]any
	if err := json.Unmarshal(bytes, &value); err != nil {
		t.Fatal(err)
	}
	if err := validateFile(t, filepath.Join("core", "project-map.schema.json"), value); err != nil {
		t.Fatalf("projectmodel.Map does not align with project-map.schema.json: %v", err)
	}
}

// ---- T1-6: $ref consistency ----

func TestAllSchemaReferencesResolve(t *testing.T) {
	schemaFiles, err := filepath.Glob(filepath.Join("**", "*.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(schemaFiles) == 0 {
		t.Fatal("no schema files found")
	}
	// All schema files (recursively) exist and parse; every $ref resolves
	// either to an in-document #/$defs member or to an existing sibling file.
	parsed := map[string]map[string]any{}
	for _, file := range schemaFiles {
		schema, dir := loadSchemaFile(t, file)
		parsed[file] = schema
		collectRefs(t, file, schema, schema, dir)
	}
}

func collectRefs(t *testing.T, file string, root, node map[string]any, dir string) {
	t.Helper()
	if reference, ok := node["$ref"].(string); ok {
		if strings.HasPrefix(reference, "#/$defs/") {
			defs, ok := root["$defs"].(map[string]any)
			if !ok {
				t.Fatalf("%s: %q uses $defs but schema root has no $defs", file, reference)
			}
			if _, found := defs[strings.TrimPrefix(reference, "#/$defs/")]; !found {
				t.Fatalf("%s: in-document $ref %q does not resolve", file, reference)
			}
		} else {
			// File reference, possibly with a fragment: "file.schema.json#/$defs/x".
			filePart := reference
			fragment := ""
			if hashIndex := strings.Index(reference, "#"); hashIndex >= 0 {
				filePart = reference[:hashIndex]
				fragment = reference[hashIndex:]
			}
			target := filepath.Join(dir, filePart)
			if _, statErr := os.Stat(target); statErr != nil {
				t.Fatalf("%s: file $ref %q does not resolve to %s", file, reference, target)
			}
			if strings.HasPrefix(fragment, "#/$defs/") {
				bytes, readErr := os.ReadFile(target)
				if readErr != nil {
					t.Fatalf("%s: cannot read $ref target %s: %v", file, target, readErr)
				}
				var targetRoot map[string]any
				if jsonErr := json.Unmarshal(bytes, &targetRoot); jsonErr != nil {
					t.Fatalf("%s: $ref target %s is not valid JSON: %v", file, target, jsonErr)
				}
				defs, ok := targetRoot["$defs"].(map[string]any)
				if !ok {
					t.Fatalf("%s: $ref target %s has no $defs for %q", file, target, fragment)
				}
				if _, found := defs[strings.TrimPrefix(fragment, "#/$defs/")]; !found {
					t.Fatalf("%s: $ref fragment %q does not resolve in %s", file, fragment, target)
				}
			}
		}
	}
	for key, value := range node {
		switch child := value.(type) {
		case map[string]any:
			collectRefs(t, file, root, child, dir)
		case []any:
			for _, item := range child {
				if itemMap, ok := item.(map[string]any); ok {
					collectRefs(t, file, root, itemMap, dir)
				}
			}
		}
		_ = key
	}
}

// ---- T1-6: compatibility rule enforcement ----

func TestCompatibilityRulesEnforced(t *testing.T) {
	base := map[string]any{
		"type": "object",
		"required": []any{"command", "idempotencyKey", "actor", "payload"},
		"properties": map[string]any{
			"command":        map[string]any{"type": "string", "minLength": 1},
			"idempotencyKey": map[string]any{"type": "string", "minLength": 8},
			"actor":          map[string]any{"type": "object"},
			"payload":        map[string]any{"type": "object"},
			"status":         map[string]any{"type": "string", "enum": []any{"open", "closed"}},
		},
	}

	t.Run("removed-required-field-is-major", func(t *testing.T) {
		changed := clone(base)
		changed["required"] = []any{"command", "idempotencyKey", "actor"} // payload removed from required
		violations := contracts.CheckCompatibility(base, changed)
		if len(violations) == 0 {
			t.Fatal("removing a required field must be detected as incompatible")
		}
		found := false
		for _, v := range violations {
			if strings.Contains(v, "payload") && strings.Contains(v, "major") {
				found = true
			}
		}
		if !found {
			t.Fatalf("expected payload removal violation, got %v", violations)
		}
	})

	t.Run("added-required-field-is-major", func(t *testing.T) {
		changed := clone(base)
		changed["required"] = []any{"command", "idempotencyKey", "actor", "payload", "result"}
		violations := contracts.CheckCompatibility(base, changed)
		if len(violations) == 0 {
			t.Fatal("adding a required field must be detected as incompatible")
		}
	})

	t.Run("changed-type-is-major", func(t *testing.T) {
		changed := clone(base)
		changed["properties"] = clone(base["properties"].(map[string]any))
		changed["properties"].(map[string]any)["command"] = map[string]any{"type": "integer"}
		violations := contracts.CheckCompatibility(base, changed)
		if len(violations) == 0 {
			t.Fatal("changing a field type must be detected as incompatible")
		}
	})

	t.Run("removed-enum-value-is-major", func(t *testing.T) {
		changed := clone(base)
		changed["properties"] = clone(base["properties"].(map[string]any))
		changed["properties"].(map[string]any)["status"] = map[string]any{"type": "string", "enum": []any{"open"}}
		violations := contracts.CheckCompatibility(base, changed)
		if len(violations) == 0 {
			t.Fatal("removing an enum value must be detected as incompatible")
		}
	})

	t.Run("adding-optional-field-is-compatible", func(t *testing.T) {
		changed := clone(base)
		changed["properties"] = clone(base["properties"].(map[string]any))
		changed["properties"].(map[string]any)["traceId"] = map[string]any{"type": "string", "maxLength": 128}
		violations := contracts.CheckCompatibility(base, changed)
		if len(violations) != 0 {
			t.Fatalf("adding an optional field must be compatible, got %v", violations)
		}
	})
}
