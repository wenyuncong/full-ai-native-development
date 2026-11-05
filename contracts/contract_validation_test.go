package contracts_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

func TestVersionedSchemasAcceptAndRejectCommandEnvelope(t *testing.T) {
	schema := loadJSON(t, filepath.Join("core", "command-envelope.schema.json"))
	valid := map[string]any{
		"command":        "demo.echo",
		"idempotencyKey": "contract-0001",
		"actor": map[string]any{
			"subject":  "developer@example.com",
			"tenantId": "tenant-a",
			"roles":    []any{"developer"},
		},
		"payload": map[string]any{"message": "verified"},
	}
	if err := validate(schema, valid, schema); err != nil {
		t.Fatalf("valid envelope rejected: %v", err)
	}

	invalid := clone(valid)
	invalid["unexpected"] = true
	if err := validate(schema, invalid, schema); err == nil {
		t.Fatal("unexpected envelope field was accepted")
	}
	invalid = clone(valid)
	invalid["idempotencyKey"] = "short"
	if err := validate(schema, invalid, schema); err == nil {
		t.Fatal("short idempotency key was accepted")
	}
}

func TestContractManifestReferencesExistingSchemas(t *testing.T) {
	compatibility := loadJSON(t, "compatibility.json")
	versionBytes, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(versionBytes)) != compatibility["contractVersion"] {
		t.Fatalf("VERSION and compatibility version differ: %q vs %#v", versionBytes, compatibility["contractVersion"])
	}
	schemas := compatibility["schemas"].([]any)
	for _, schema := range schemas {
		if _, err := os.Stat(filepath.FromSlash(schema.(string))); err != nil {
			t.Fatalf("manifest schema %q missing: %v", schema, err)
		}
	}
}

func TestTaskContextRequestSchemaAcceptsBoundedRequest(t *testing.T) {
	schema := loadJSON(t, filepath.Join("core", "task-context-request.schema.json"))
	valid := map[string]any{"taskId": "task-demo", "skillIds": []any{"runtime-verify"}}
	if err := validate(schema, valid, schema); err != nil {
		t.Fatalf("valid task context request rejected: %v", err)
	}
	invalid := map[string]any{"taskId": "task-demo", "extra": true}
	if err := validate(schema, invalid, schema); err == nil {
		t.Fatal("unexpected task context request field was accepted")
	}
}

func TestDeveloperRepairTaskPackSchemaAcceptsVersionedPack(t *testing.T) {
	schema := loadJSON(t, filepath.Join("core", "developer-repair-task-pack.schema.json"))
	valid := map[string]any{
		"packId":  "developer-repair-sample",
		"version": "v1",
		"domain":  "developer-work-agent",
		"title":   "Repair a scoped regression",
		"workspace": map[string]any{
			"repositoryRef": "declared-by-runner",
			"snapshotRef":   "sha256:sample",
			"allowedPaths":  []any{"src"},
		},
		"mission": map[string]any{
			"goal":                 "Repair a reproducible issue.",
			"riskLevel":            "L2",
			"confirmationRequired": true,
		},
		"tasks": []any{
			map[string]any{
				"taskId":    "inspect",
				"role":      "worker",
				"mode":      "read",
				"dependsOn": []any{},
				"readOnly":  true,
				"resources": []any{
					map[string]any{"kind": "workspace", "mode": "shared"},
				},
				"capabilities": []any{"workspace.inspect.readonly"},
				"evidenceRequirements": []any{
					map[string]any{"evidenceId": "inspection", "kind": "artifact", "required": true},
				},
				"acceptance": []any{"No files are modified."},
			},
		},
		"acceptance": []any{"A reviewer verifies the repair."},
		"evidence": []any{
			map[string]any{
				"evidenceId": "test-output",
				"kind":       "test",
				"required":   true,
			},
		},
	}
	if err := validate(schema, valid, schema); err != nil {
		t.Fatalf("valid developer repair task pack rejected: %v", err)
	}

	invalid := clone(valid)
	invalid["unexpected"] = true
	if err := validate(schema, invalid, schema); err == nil {
		t.Fatal("unexpected developer repair task pack field was accepted")
	}
}

func TestTaskExecutionContractsAcceptAndRejectCriticalFields(t *testing.T) {
	cases := []struct {
		name    string
		schema  string
		valid   map[string]any
		invalid map[string]any
	}{
		{
			name:   "mission",
			schema: "mission.schema.json",
			valid: map[string]any{
				"missionId": "mission-1", "projectId": "project-1", "title": "Repair",
				"status": "active", "policyRef": "policy-v1", "acceptance": []any{"Tests pass"},
				"createdAt": "2026-08-08T00:00:00Z",
			},
			invalid: map[string]any{
				"missionId": "mission-1", "projectId": "project-1", "title": "Repair",
				"status": "unknown", "policyRef": "policy-v1", "acceptance": []any{"Tests pass"},
				"createdAt": "2026-08-08T00:00:00Z",
			},
		},
		{
			name:   "scheduled-task",
			schema: "scheduled-task.schema.json",
			valid: map[string]any{
				"missionId": "mission-1", "taskGraphId": "graph-1", "taskId": "inspect",
				"dependsOn": []any{}, "readOnly": true, "status": "leased", "attempt": 1,
				"taskRunId": "run-1", "workerRef": "worker-1", "leaseId": "lease-1",
				"leaseExpiresAt": "2026-08-08T00:01:00Z",
				"createdAt":      "2026-08-08T00:00:00Z", "updatedAt": "2026-08-08T00:00:00Z",
			},
			invalid: map[string]any{
				"missionId": "mission-1", "taskGraphId": "graph-1", "taskId": "inspect",
				"dependsOn": []any{}, "readOnly": true, "status": "unknown", "attempt": 1,
				"createdAt": "2026-08-08T00:00:00Z", "updatedAt": "2026-08-08T00:00:00Z",
			},
		},
		{
			name:   "scheduler-ownership",
			schema: "scheduler-ownership.schema.json",
			valid: map[string]any{
				"nodeId": "kernel-node-a", "epoch": 2,
				"expiresAt": "2026-08-10T00:01:00Z", "updatedAt": "2026-08-10T00:00:00Z",
			},
			invalid: map[string]any{
				"nodeId": "kernel-node-a", "epoch": 0,
				"expiresAt": "2026-08-10T00:01:00Z", "updatedAt": "2026-08-10T00:00:00Z",
			},
		},
		{
			name:   "task-run",
			schema: "task-run.schema.json",
			valid: map[string]any{
				"taskRunId": "run-1", "missionId": "mission-1", "taskGraphId": "graph-1",
				"taskId": "inspect", "attempt": 1, "status": "leased", "workerRef": "worker-1",
				"inputSnapshotRef": "snapshot-1", "createdAt": "2026-08-08T00:00:00Z",
			},
			invalid: map[string]any{
				"taskRunId": "run-1", "missionId": "mission-1", "taskGraphId": "graph-1",
				"taskId": "inspect", "attempt": 0, "status": "leased", "workerRef": "worker-1",
				"inputSnapshotRef": "snapshot-1", "createdAt": "2026-08-08T00:00:00Z",
			},
		},
		{
			name:   "effect-receipt",
			schema: "effect-receipt.schema.json",
			valid: map[string]any{
				"effectReceiptId": "effect-1", "taskRunId": "run-1", "idempotencyKey": "effect-0001",
				"capability": "host.git.apply", "status": "accepted", "recordedAt": "2026-08-08T00:00:00Z",
			},
			invalid: map[string]any{
				"effectReceiptId": "effect-1", "taskRunId": "run-1", "idempotencyKey": "short",
				"capability": "host.git.apply", "status": "accepted", "recordedAt": "2026-08-08T00:00:00Z",
			},
		},
		{
			name:   "compensation-request",
			schema: "compensation-request.schema.json",
			valid: map[string]any{
				"compensationRequestId": "compensation-1", "effectReceiptId": "effect-1",
				"compensationTaskRunId": "run-reverse", "compensationCapability": "host.git.reverse",
				"status": "requested", "reason": "reverse accepted write", "requestedBy": "reviewer-1",
				"requestEvidenceRef": "evidence://request", "requestedAt": "2026-08-10T00:00:00Z",
			},
			invalid: map[string]any{
				"compensationRequestId": "compensation-1", "effectReceiptId": "effect-1",
				"compensationTaskRunId": "run-reverse", "compensationCapability": "host.git.reverse",
				"status": "invalid", "reason": "reverse accepted write", "requestedBy": "reviewer-1",
				"requestEvidenceRef": "evidence://request", "requestedAt": "2026-08-10T00:00:00Z",
			},
		},
		{
			name:   "lease",
			schema: "lease.schema.json",
			valid: map[string]any{
				"leaseId": "lease-1", "taskRunId": "run-1", "holderRef": "worker-1",
				"resource": map[string]any{"kind": "workspace", "reference": "repo-a"},
				"mode":     "exclusive", "status": "active",
				"issuedAt": "2026-08-08T00:00:00Z", "expiresAt": "2026-08-08T01:00:00Z",
			},
			invalid: map[string]any{
				"leaseId": "lease-1", "taskRunId": "run-1", "holderRef": "worker-1",
				"resource": map[string]any{"kind": "workspace", "reference": "repo-a"},
				"mode":     "invalid", "status": "active",
				"issuedAt": "2026-08-08T00:00:00Z", "expiresAt": "2026-08-08T01:00:00Z",
			},
		},
		{
			name:   "evidence-bundle",
			schema: "evidence-bundle.schema.json",
			valid: map[string]any{
				"evidenceBundleId": "bundle-1", "missionId": "mission-1", "taskRunId": "run-1",
				"status": "complete", "recordedAt": "2026-08-08T00:00:00Z",
				"items": []any{
					map[string]any{"evidenceId": "test-1", "kind": "test", "reference": "pytest"},
				},
			},
			invalid: map[string]any{
				"evidenceBundleId": "bundle-1", "missionId": "mission-1", "taskRunId": "run-1",
				"status": "complete", "recordedAt": "2026-08-08T00:00:00Z",
				"items": []any{
					map[string]any{"evidenceId": "test-1", "kind": "unknown", "reference": "pytest"},
				},
			},
		},
		{
			name:   "review-decision",
			schema: "review-decision.schema.json",
			valid: map[string]any{
				"reviewDecisionId": "review-1", "reviewTaskRunId": "run-review", "targetTaskRunId": "run-work",
				"status": "rejected", "reviewerRef": "reviewer-1", "reason": "focused test failed",
				"evidenceBundleId": "bundle-1", "recordedAt": "2026-08-10T00:00:00Z",
			},
			invalid: map[string]any{
				"reviewDecisionId": "review-1", "reviewTaskRunId": "run-review", "targetTaskRunId": "run-work",
				"status": "rejected", "reviewerRef": "reviewer-1",
				"evidenceBundleId": "bundle-1", "recordedAt": "2026-08-10T00:00:00Z",
			},
		},
		{
			name:   "closure-record",
			schema: "closure-record.schema.json",
			valid: map[string]any{
				"closureRecordId": "closure-1", "missionId": "mission-1", "taskGraphId": "graph-1",
				"integratorTaskRunId": "run-integrate", "reviewDecisionId": "review-1",
				"integratorRef": "integrator-1", "status": "completed", "recordedAt": "2026-08-10T00:00:00Z",
			},
			invalid: map[string]any{
				"closureRecordId": "closure-1", "missionId": "mission-1", "taskGraphId": "graph-1",
				"integratorTaskRunId": "run-integrate", "reviewDecisionId": "review-1",
				"integratorRef": "integrator-1", "status": "accepted", "recordedAt": "2026-08-10T00:00:00Z",
			},
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			schema := loadJSON(t, filepath.Join("core", testCase.schema))
			if err := validate(schema, testCase.valid, schema); err != nil {
				t.Fatalf("valid %s rejected: %v", testCase.name, err)
			}
			if err := validate(schema, testCase.invalid, schema); err == nil {
				t.Fatalf("invalid %s accepted", testCase.name)
			}
		})
	}
}

func TestStandaloneSaaSExampleDeclaresItsWorkflowCapabilities(t *testing.T) {
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("failed to resolve test file path")
	}
	exampleDir := filepath.Join(filepath.Dir(filename), "..", "examples", "standalone-saas")
	host := loadJSON(t, filepath.Join(exampleDir, "host-manifest.json"))
	workflow := loadJSON(t, filepath.Join(exampleDir, "workflow.json"))
	capabilities := host["capabilities"].([]any)
	commands := make(map[string]struct{}, len(capabilities))
	for _, item := range capabilities {
		command := item.(map[string]any)["command"].(string)
		commands[command] = struct{}{}
	}
	for _, item := range workflow["steps"].([]any) {
		command := item.(map[string]any)["command"].(string)
		if _, found := commands[command]; !found {
			t.Fatalf("workflow command %q is not declared by host", command)
		}
	}
}

func loadJSON(t *testing.T, path string) map[string]any {
	t.Helper()
	bytes, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var result map[string]any
	if err := json.Unmarshal(bytes, &result); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	return result
}

func clone(value map[string]any) map[string]any {
	result := make(map[string]any, len(value))
	for key, item := range value {
		result[key] = item
	}
	return result
}

func validate(schema map[string]any, value any, root map[string]any) error {
	if reference, ok := schema["$ref"].(string); ok {
		const prefix = "#/$defs/"
		if !strings.HasPrefix(reference, prefix) {
			return &validationError{message: "unsupported external reference " + reference}
		}
		definition, ok := root["$defs"].(map[string]any)[strings.TrimPrefix(reference, prefix)].(map[string]any)
		if !ok {
			return &validationError{message: "missing definition " + reference}
		}
		return validate(definition, value, root)
	}
	if expected, ok := schema["const"]; ok && expected != value {
		return &validationError{message: fmt.Sprintf("value %v does not match const", value)}
	}
	if members, ok := schema["allOf"].([]any); ok {
		for _, member := range members {
			if err := validate(member.(map[string]any), value, root); err != nil {
				return err
			}
		}
	}
	if condition, ok := schema["if"].(map[string]any); ok {
		if err := validate(condition, value, root); err == nil {
			if consequent, found := schema["then"].(map[string]any); found {
				if err := validate(consequent, value, root); err != nil {
					return err
				}
			}
		} else if alternate, found := schema["else"].(map[string]any); found {
			if err := validate(alternate, value, root); err != nil {
				return err
			}
		}
	}
	if expected, ok := schema["type"].(string); ok && !matchesType(expected, value) {
		return &validationError{message: "expected " + expected}
	}
	if expected, ok := schema["const"]; ok && !reflect.DeepEqual(expected, value) {
		return &validationError{message: fmt.Sprintf("value %v does not match const", value)}
	}
	if choices, ok := schema["enum"].([]any); ok {
		for _, choice := range choices {
			if choice == value {
				goto enumValid
			}
		}
		return &validationError{message: fmt.Sprintf("value %v is not allowed", value)}
	}
enumValid:
	if allOf, ok := schema["allOf"].([]any); ok {
		for _, item := range allOf {
			if err := validate(item.(map[string]any), value, root); err != nil {
				return err
			}
		}
	}
	if conditional, ok := schema["if"].(map[string]any); ok {
		if err := validate(conditional, value, root); err == nil {
			if consequence, found := schema["then"].(map[string]any); found {
				if err := validate(consequence, value, root); err != nil {
					return err
				}
			}
		} else if alternative, found := schema["else"].(map[string]any); found {
			if err := validate(alternative, value, root); err != nil {
				return err
			}
		}
	}
	if object, ok := value.(map[string]any); ok {
		if required, ok := schema["required"].([]any); ok {
			for _, item := range required {
				key := item.(string)
				if _, found := object[key]; !found {
					return &validationError{message: "missing required field " + key}
				}
			}
		}
		properties, _ := schema["properties"].(map[string]any)
		if additional, found := schema["additionalProperties"].(bool); found && !additional {
			for key := range object {
				if _, known := properties[key]; !known {
					return &validationError{message: "unknown field " + key}
				}
			}
		}
		for key, childSchema := range properties {
			if childValue, found := object[key]; found {
				if err := validate(childSchema.(map[string]any), childValue, root); err != nil {
					return err
				}
			}
		}
	}
	if text, ok := value.(string); ok {
		if minimum, found := schema["minLength"].(float64); found && len(text) < int(minimum) {
			return &validationError{message: "string shorter than minLength"}
		}
		if maximum, found := schema["maxLength"].(float64); found && len(text) > int(maximum) {
			return &validationError{message: "string longer than maxLength"}
		}
		if pattern, found := schema["pattern"].(string); found {
			matches, err := regexp.MatchString(pattern, text)
			if err != nil {
				return &validationError{message: "invalid schema pattern"}
			}
			if !matches {
				return &validationError{message: "string does not match pattern"}
			}
		}
	}
	if minimum, found := schema["minimum"].(float64); found {
		switch number := value.(type) {
		case float64:
			if number < minimum {
				return &validationError{message: "integer lower than minimum"}
			}
		case int:
			if number < int(minimum) {
				return &validationError{message: "integer lower than minimum"}
			}
		}
	}
	if array, ok := value.([]any); ok {
		if itemSchema, found := schema["items"].(map[string]any); found {
			for _, item := range array {
				if err := validate(itemSchema, item, root); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func matchesType(expected string, value any) bool {
	switch expected {
	case "object":
		_, ok := value.(map[string]any)
		return ok
	case "array":
		_, ok := value.([]any)
		return ok
	case "string":
		_, ok := value.(string)
		return ok
	case "boolean":
		_, ok := value.(bool)
		return ok
	case "integer":
		switch number := value.(type) {
		case float64:
			return number == float64(int(number))
		case int:
			return true
		default:
			return false
		}
	default:
		return false
	}
}

type validationError struct{ message string }

func (e *validationError) Error() string { return e.message }
