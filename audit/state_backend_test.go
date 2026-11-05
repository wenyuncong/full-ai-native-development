package audit

import (
	"sync"
	"testing"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/policy"
)

func TestAuditUsesVersionedSharedStateBackend(t *testing.T) {
	backend := &memoryAuditBackend{}
	first, err := NewPersistentStoreWithOptions("", Options{Backend: backend})
	if err != nil {
		t.Fatal(err)
	}
	if err := first.Save("key-1", testRecord("exec-1", time.Date(2026, 8, 11, 1, 0, 0, 0, time.UTC))); err != nil {
		t.Fatal(err)
	}
	second, err := NewPersistentStoreWithOptions("", Options{Backend: backend})
	if err != nil {
		t.Fatal(err)
	}
	found, err := second.FindByExecutionID("exec-1")
	if err != nil || found.Evidence.ExecutionID != "exec-1" || found.Evidence.ChainSequence != 1 {
		t.Fatalf("shared audit record = %#v, err = %v", found, err)
	}
	if status := second.ChainStatus(); !status.Valid || status.Records != 1 || status.LatestHash == "" {
		t.Fatalf("shared audit chain status = %#v", status)
	}
}

func TestAuditSharedStateRecomputesChainAfterConflict(t *testing.T) {
	backend := &conflictOnceAuditBackend{memoryAuditBackend: &memoryAuditBackend{}}
	store, err := NewPersistentStoreWithOptions("", Options{Backend: backend})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save("key-local", testRecord("exec-local", time.Date(2026, 8, 11, 2, 0, 0, 0, time.UTC))); err != nil {
		t.Fatal(err)
	}
	reloaded, err := NewPersistentStoreWithOptions("", Options{Backend: backend.memoryAuditBackend})
	if err != nil {
		t.Fatal(err)
	}
	if status := reloaded.ChainStatus(); !status.Valid || status.Records != 2 {
		t.Fatalf("recomputed chain status = %#v", status)
	}
	found, err := reloaded.FindByExecutionID("exec-local")
	if err != nil || found.Evidence.ChainSequence != 2 {
		t.Fatalf("recomputed record = %#v, err = %v", found, err)
	}
}

type memoryAuditBackend struct {
	mu      sync.Mutex
	value   persisted
	version int64
}

func (b *memoryAuditBackend) Load() (persisted, int64, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.value, b.version, nil
}

func (b *memoryAuditBackend) Save(expectedVersion int64, value persisted) (int64, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if expectedVersion != b.version {
		return 0, ErrStateConflict
	}
	b.value = value
	b.version++
	return b.version, nil
}

func (*memoryAuditBackend) Mode() string { return "memory-cas-test" }

type conflictOnceAuditBackend struct {
	*memoryAuditBackend
	conflicted bool
}

func (b *conflictOnceAuditBackend) Save(expectedVersion int64, value persisted) (int64, error) {
	b.mu.Lock()
	if !b.conflicted {
		b.conflicted = true
		b.mu.Unlock()
		seed, err := NewPersistentStoreWithOptions("", Options{Backend: b.memoryAuditBackend})
		if err != nil {
			return 0, err
		}
		if err := seed.Save("key-remote", testRecord("exec-remote", time.Date(2026, 8, 11, 1, 0, 0, 0, time.UTC))); err != nil {
			return 0, err
		}
		return 0, ErrStateConflict
	}
	b.mu.Unlock()
	return b.memoryAuditBackend.Save(expectedVersion, value)
}

func testRecord(executionID string, recordedAt time.Time) Record {
	return Record{
		Evidence: Evidence{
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
