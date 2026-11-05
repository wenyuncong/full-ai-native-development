package mission

import (
	"errors"
	"sync"
	"testing"
	"time"
)

func TestMissionVersionedBackendReloadsEventTruthAndRejectsStaleWrites(t *testing.T) {
	backend := &memoryBackend{}
	store, err := NewPersistentStoreWithBackend("", backend)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 8, 11, 2, 0, 0, 0, time.UTC)
	if _, err := store.Create(Mission{
		MissionID: "mission-shared", ProjectID: "project", Title: "Shared",
		PolicyRef: "policy", Acceptance: []string{"verified"}, CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	reloaded, err := NewPersistentStoreWithBackend("", backend)
	if err != nil {
		t.Fatal(err)
	}
	value, err := reloaded.Find("mission-shared")
	if err != nil || value.Version != 1 {
		t.Fatalf("reloaded mission = %#v, err = %v", value, err)
	}
	if _, err := backend.Save(0, persisted{}); !errors.Is(err, ErrStateConflict) {
		t.Fatalf("stale mission save = %v", err)
	}
}

type memoryBackend struct {
	mu sync.Mutex
	v  persisted
	n  int64
}

func (b *memoryBackend) Load() (persisted, int64, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.v, b.n, nil
}

func (b *memoryBackend) Save(expected int64, value persisted) (int64, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if expected != b.n {
		return 0, ErrStateConflict
	}
	b.v = value
	b.n++
	return b.n, nil
}

func (*memoryBackend) Mode() string { return "memory-cas-test" }
