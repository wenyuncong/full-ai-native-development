package secrets

import (
	"errors"
	"testing"
)

func TestCrossNamespaceIsolation(t *testing.T) {
	store := New()
	// tenant A and tenant B each get their own namespace grant.
	if err := store.Grant("alice", "tenant-a"); err != nil {
		t.Fatal(err)
	}
	if err := store.Grant("bob", "tenant-b"); err != nil {
		t.Fatal(err)
	}
	if err := store.Set("tenant-a", "db.password", "secret-a", "alice"); err != nil {
		t.Fatal(err)
	}
	if err := store.Set("tenant-b", "db.password", "secret-b", "bob"); err != nil {
		t.Fatal(err)
	}
	// Same-key cross-namespace read must be denied, even though alice knows
	// tenant-b exists and uses the identical key.
	if _, err := store.Get("tenant-b", "db.password", "alice"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("cross-namespace read must be forbidden, got %v", err)
	}
	// Denied writes too.
	if err := store.Set("tenant-b", "x", "y", "alice"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("cross-namespace write must be forbidden, got %v", err)
	}
	// Ungranted subject gets nothing even in a namespace that exists.
	if _, err := store.Get("tenant-a", "db.password", "mallory"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("ungranted subject must be forbidden, got %v", err)
	}
	// Authorized reads still work and do not leak the other namespace.
	value, err := store.Get("tenant-a", "db.password", "alice")
	if err != nil || value != "secret-a" {
		t.Fatalf("authorized read failed: %v %q", err, value)
	}
	keys, err := store.NamespaceKeys("tenant-a", "alice")
	if err != nil || len(keys) != 1 || keys[0] != "db.password" {
		t.Fatalf("namespace keys = %v err=%v", keys, err)
	}
	if _, err := store.NamespaceKeys("tenant-b", "alice"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("namespace key listing across namespaces must be forbidden, got %v", err)
	}
	// Audit chain records grant/get/set/delete, and never leaks values.
	audit := store.Audit()
	seen := map[string]bool{}
	for _, entry := range audit {
		seen[entry.Action] = true
		if entry.Subject == "mallory" {
			t.Fatal("audit must not contain ungranted accesses")
		}
	}
	if !seen["grant"] || !seen["set"] || !seen["get"] {
		t.Fatalf("audit actions = %v", seen)
	}
}

func TestDeleteRequiresGrantAndRecordsAudit(t *testing.T) {
	store := New()
	_ = store.Grant("ops", "prod")
	_ = store.Set("prod", "api.key", "k", "ops")
	if err := store.Delete("prod", "api.key", "mallory"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("cross-subject delete must be forbidden, got %v", err)
	}
	if err := store.Delete("prod", "api.key", "ops"); err != nil {
		t.Fatalf("authorized delete failed: %v", err)
	}
	if _, err := store.Get("prod", "api.key", "ops"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted secret must be gone, got %v", err)
	}
}
