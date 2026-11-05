package aiospython_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// manifestSchemaRules is a hand-rolled subset of
// contracts/core/agent-adapter.schema.json (stdlib-only; the schema uses
// only object properties, required, minLength, minItems, uniqueItems, enum,
// and additionalProperties:false — all of which this test enforces).
var manifestAllowedRootKeys = map[string]struct{}{
	"version": {}, "adapterId": {}, "runtime": {}, "modes": {},
	"protocol": {}, "operations": {}, "evidence": {},
}

var validMethods = map[string]struct{}{
	"read": {}, "submit": {}, "observe": {}, "cancel": {},
}

var validModes = map[string]struct{}{"native": {}, "third-party": {}}

func requireString(t *testing.T, object map[string]any, key, manifest string) string {
	t.Helper()
	value, found := object[key]
	if !found {
		t.Fatalf("manifest %s: missing required key %q", manifest, key)
	}
	text, ok := value.(string)
	if !ok || strings.TrimSpace(text) == "" {
		t.Fatalf("manifest %s: key %q must be a non-empty string", manifest, key)
	}
	return text
}

func validateManifest(t *testing.T, raw []byte, manifest string) {
	t.Helper()
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatalf("manifest %s: invalid JSON: %v", manifest, err)
	}
	for key := range root {
		if _, allowed := manifestAllowedRootKeys[key]; !allowed {
			t.Fatalf("manifest %s: additionalProperties violation: %q", manifest, key)
		}
	}
	requireString(t, root, "version", manifest)
	requireString(t, root, "adapterId", manifest)
	if len(root["adapterId"].(string)) < 3 {
		t.Fatalf("manifest %s: adapterId must be at least 3 chars", manifest)
	}
	runtime, _ := root["runtime"].(map[string]any)
	if runtime == nil {
		t.Fatalf("manifest %s: runtime must be an object", manifest)
	}
	for _, field := range []string{"owner", "name", "version"} {
		requireString(t, runtime, field, manifest+"/runtime")
	}
	modes, _ := root["modes"].([]any)
	if len(modes) < 1 {
		t.Fatalf("manifest %s: modes must have at least 1 entry", manifest)
	}
	seenModes := map[string]struct{}{}
	for _, mode := range modes {
		text, ok := mode.(string)
		if !ok {
			t.Fatalf("manifest %s: modes must be strings", manifest)
		}
		if _, allowed := validModes[text]; !allowed {
			t.Fatalf("manifest %s: invalid mode %q", manifest, text)
		}
		if _, dup := seenModes[text]; dup {
			t.Fatalf("manifest %s: duplicate mode %q", manifest, text)
		}
		seenModes[text] = struct{}{}
	}
	protocol, _ := root["protocol"].(map[string]any)
	if protocol == nil {
		t.Fatalf("manifest %s: protocol must be an object", manifest)
	}
	for _, field := range []string{"taskContext", "capabilityDiscovery", "orchestration", "evidence"} {
		requireString(t, protocol, field, manifest+"/protocol")
	}
	operations, _ := root["operations"].([]any)
	if len(operations) < 1 {
		t.Fatalf("manifest %s: operations must have at least 1 entry", manifest)
	}
	for index, rawOperation := range operations {
		operation, ok := rawOperation.(map[string]any)
		if !ok {
			t.Fatalf("manifest %s: operation %d must be an object", manifest, index)
		}
		requireString(t, operation, "id", fmt.Sprintf("%s/operations[%d]", manifest, index))
		method := requireString(t, operation, "method", fmt.Sprintf("%s/operations[%d]", manifest, index))
		if _, allowed := validMethods[method]; !allowed {
			t.Fatalf("manifest %s: operation %d method %q is not in read/submit/observe/cancel", manifest, index, method)
		}
		requireString(t, operation, "entry", fmt.Sprintf("%s/operations[%d]", manifest, index))
	}
	evidence, _ := root["evidence"].(map[string]any)
	if evidence == nil {
		t.Fatalf("manifest %s: evidence must be an object", manifest)
	}
	requireString(t, evidence, "operationId", manifest+"/evidence")
	requireString(t, evidence, "reference", manifest+"/evidence")
}

func TestAgentAdapterManifestsValidateAgainstCoreSchema(t *testing.T) {
	manifests := []string{
		"doubao-ark.manifest.json",
		"workbuddy-enterprise.manifest.json",
		"aios-runtime.manifest.json",
	}
	for _, manifest := range manifests {
		path := filepath.Join("..", "..", "config", "agents", manifest)
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read manifest %s: %v", manifest, err)
		}
		validateManifest(t, raw, manifest)
	}
}

func TestDefaultConfigFilesContainNoSecretsAndReferenceEnv(t *testing.T) {
	configs := []string{
		"doubao.default.json",
		"workbuddy.default.json",
		"aios.default.json",
	}
	for _, config := range configs {
		path := filepath.Join("..", "..", "config", "agents", config)
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read config %s: %v", config, err)
		}
		var root map[string]any
		if err := json.Unmarshal(raw, &root); err != nil {
			t.Fatalf("config %s: invalid JSON: %v", config, err)
		}
		credentials, _ := root["credentials"].(map[string]any)
		keys := make([]string, 0, len(credentials))
		for key := range credentials {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			entry, _ := credentials[key].(map[string]any)
			if entry == nil {
				t.Fatalf("config %s: credential %s must be an object", config, key)
			}
			if _, found := entry["fromEnv"]; !found {
				t.Fatalf("config %s: credential %s must reference fromEnv", config, key)
			}
		}
	}
}
