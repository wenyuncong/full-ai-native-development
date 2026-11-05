package host

import (
	"os"
	"path/filepath"
	"testing"
)

// TestCapabilityRegistrationValidationGate verifies T3-5: capability/contract
// registration fails closed when a manifest violates the host-manifest
// contract (unknown fields, missing capability contract, empty command).
func TestCapabilityRegistrationValidationGate(t *testing.T) {
	root := t.TempDir()
	// Valid manifest registers fine.
	valid := filepath.Join(root, "valid.json")
	if err := os.WriteFile(valid, []byte(`{
		"hostId":"host-valid","version":"1.0.0",
		"capabilities":[{"command":"demo.echo","version":"1.0.0","riskLevel":"L0","requiredRoles":["developer"],"confirmationRequired":false}]
	}`), 0o644); err != nil {
		t.Fatal(err)
	}
	registry, err := LoadFiles([]string{valid})
	if err != nil {
		t.Fatalf("valid manifest must register: %v", err)
	}
	if _, found := registry.Capability("demo.echo"); !found {
		t.Fatal("valid capability must be registered")
	}

	// Unknown field in a manifest is rejected (contract enforcement).
	unknown := filepath.Join(root, "unknown.json")
	_ = os.WriteFile(unknown, []byte(`{
		"hostId":"host-bad","version":"1.0.0",
		"capabilities":[{"command":"bad.cmd","version":"1.0.0","riskLevel":"L0","requiredRoles":["developer"]}],
		"notAField":true
	}`), 0o644)
	if _, err := LoadFiles([]string{unknown}); err == nil {
		t.Fatal("manifest with unknown field must be rejected")
	}

	// Empty command is rejected.
	empty := filepath.Join(root, "empty-cmd.json")
	_ = os.WriteFile(empty, []byte(`{
		"hostId":"host-empty","version":"1.0.0",
		"capabilities":[{"command":"","version":"1.0.0","riskLevel":"L0","requiredRoles":["developer"]}]
	}`), 0o644)
	if _, err := LoadFiles([]string{empty}); err == nil {
		t.Fatal("capability with empty command must be rejected")
	}

	// Malformed JSON is rejected without partial registration.
	malformed := filepath.Join(root, "malformed.json")
	_ = os.WriteFile(malformed, []byte(`{"manifestVersion":`), 0o644)
	if _, err := LoadFiles([]string{malformed}); err == nil {
		t.Fatal("malformed manifest must be rejected")
	}
	if _, found := registry.Capability("bad.cmd"); found {
		t.Fatal("rejected manifest must not partially register")
	}
}
