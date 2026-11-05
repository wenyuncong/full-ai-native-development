package adapters

import (
	"errors"
	"strings"
	"testing"
)

type testVerifier struct{ name, version string }

func (v testVerifier) Verify(_ string, evidence []byte) error {
	if len(evidence) == 0 {
		return errors.New("empty evidence")
	}
	if !strings.Contains(string(evidence), v.version) {
		return errors.New("evidence does not match verifier version")
	}
	return nil
}
func (v testVerifier) Name() string    { return v.name }
func (v testVerifier) Version() string { return v.version }

type testAdapter struct{ version string }

func (a testAdapter) Adapt(_ string, evidence []byte) (AdaptedEvidence, error) {
	return AdaptedEvidence{Runtime: "foreign", Version: a.version, Payload: evidence, Original: evidence, AdaptedAt: "t"}, nil
}
func (a testAdapter) Version() string { return a.version }

func TestRegistrySelectsExactVersionAndFailsClosed(t *testing.T) {
	registry := NewRegistry()
	_ = registry.RegisterVerifier(testVerifier{name: "audit-chain", version: "1.0.0"})
	_ = registry.RegisterVerifier(testVerifier{name: "audit-chain", version: "2.0.0"})

	verifier, err := registry.SelectVerifier("audit-chain", "1.0.0")
	if err != nil || verifier.Version() != "1.0.0" {
		t.Fatalf("exact select = %v err=%v", verifier, err)
	}
	// Missing version fails closed.
	if _, err := registry.SelectVerifier("audit-chain", "9.9.9"); err == nil {
		t.Fatal("unknown version must fail closed")
	}
	// Unknown name fails closed.
	if _, err := registry.SelectVerifier("does-not-exist", "1.0.0"); err == nil {
		t.Fatal("unknown verifier name must fail closed")
	}
	// Empty version selects newest (sorted desc).
	verifier, err = registry.SelectVerifier("audit-chain", "")
	if err != nil || verifier.Version() != "2.0.0" {
		t.Fatalf("newest select = %v err=%v", verifier, err)
	}
	// Duplicate registration is rejected.
	if err := registry.RegisterVerifier(testVerifier{name: "audit-chain", version: "2.0.0"}); err == nil {
		t.Fatal("duplicate registration must be rejected")
	}
}

func TestRegistryAdaptersAndVerify(t *testing.T) {
	registry := NewRegistry()
	_ = registry.RegisterAdapter("ai-os", testAdapter{version: "1.0.0"})
	adapter, err := registry.SelectAdapter("ai-os")
	if err != nil {
		t.Fatal(err)
	}
	adapted, err := adapter.Adapt("ai-os", []byte(`{"ok":true}`))
	if err != nil || adapted.Runtime != "foreign" {
		t.Fatalf("adapt = %+v err=%v", adapted, err)
	}
	if _, err := registry.SelectAdapter("gerp"); err == nil {
		t.Fatal("unknown runtime adapter must fail closed")
	}

	_ = registry.RegisterVerifier(testVerifier{name: "audit-chain", version: "1.0.0"})
	verifier, _ := registry.SelectVerifier("audit-chain", "1.0.0")
	if err := verifier.Verify("artifact", []byte("1.0.0")); err != nil {
		t.Fatalf("verify ok = %v", err)
	}
	if err := verifier.Verify("artifact", []byte("other")); err == nil {
		t.Fatal("verify mismatch must error")
	}
	if err := verifier.Verify("artifact", nil); err == nil {
		t.Fatal("verify empty evidence must error")
	}
}
