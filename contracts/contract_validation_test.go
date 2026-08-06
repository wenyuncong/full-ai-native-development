package contracts_test

import (
	"encoding/json"
	"os"
	"path/filepath"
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

func TestStandaloneSaaSExampleDeclaresItsWorkflowCapabilities(t *testing.T) {
	host := loadJSON(t, filepath.Join("..", "examples", "standalone-saas", "host-manifest.json"))
	workflow := loadJSON(t, filepath.Join("..", "examples", "standalone-saas", "workflow.json"))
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
	if expected, ok := schema["type"].(string); ok && !matchesType(expected, value) {
		return &validationError{message: "expected " + expected}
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
	default:
		return false
	}
}

type validationError struct{ message string }

func (e *validationError) Error() string { return e.message }
