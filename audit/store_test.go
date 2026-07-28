package audit_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/audit"
	"github.com/ai-development-kernel/ai-development-kernel/policy"
)

func TestPersistentStoreReloadsRecordAndListsNewestFirst(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	store, err := audit.NewPersistentStore(path)
	if err != nil {
		t.Fatalf("new persistent store: %v", err)
	}
	older := record("exec-old", time.Date(2026, 7, 28, 1, 0, 0, 0, time.UTC))
	newer := record("exec-new", time.Date(2026, 7, 28, 2, 0, 0, 0, time.UTC))
	if err := store.Save("key-old", older); err != nil {
		t.Fatalf("save older record: %v", err)
	}
	if err := store.Save("key-new", newer); err != nil {
		t.Fatalf("save newer record: %v", err)
	}

	reloaded, err := audit.NewPersistentStore(path)
	if err != nil {
		t.Fatalf("reload persistent store: %v", err)
	}
	found, err := reloaded.FindByExecutionID("exec-old")
	if err != nil || found.Evidence.ExecutionID != "exec-old" {
		t.Fatalf("reloaded record = %#v, err = %v", found, err)
	}
	listed := reloaded.List(1)
	if len(listed) != 1 || listed[0].Evidence.ExecutionID != "exec-new" {
		t.Fatalf("newest record = %#v", listed)
	}
}

func record(executionID string, recordedAt time.Time) audit.Record {
	return audit.Record{
		Evidence: audit.Evidence{
			ExecutionID:     executionID,
			Command:         "demo.echo",
			RequestHash:     "request",
			PolicyDecision:  policy.Decision{Allowed: true, Reason: "allowed"},
			TargetReference: "demo://target",
			ResultHash:      "result",
			RecordedAt:      recordedAt,
		},
		Result: map[string]any{"ok": true},
	}
}
