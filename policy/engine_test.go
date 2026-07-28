package policy_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ai-development-kernel/ai-development-kernel/policy"
)

func TestLoadFileRejectsPartialRateLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "policy.json")
	if err := os.WriteFile(path, []byte(`{"commands":{"demo.echo":{"requiredRoles":["developer"],"rateLimit":1}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := policy.LoadFile(path); err == nil {
		t.Fatal("expected invalid rate limit configuration")
	}
}

func TestLoadFileLoadsGovernedCommand(t *testing.T) {
	path := filepath.Join(t.TempDir(), "policy.json")
	if err := os.WriteFile(path, []byte(`{"commands":{"demo.echo":{"requiredRoles":["developer"],"rateLimit":2,"rateWindowSeconds":60}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	requirements, err := policy.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := requirements["demo.echo"]; got.RateLimit != 2 || got.RateWindowSeconds != 60 {
		t.Fatalf("loaded requirement = %#v", got)
	}
}
