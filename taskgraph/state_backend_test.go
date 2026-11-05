package taskgraph

import (
	"errors"
	"sync"
	"testing"
	"time"
)

func TestTaskGraphVersionedBackendReloadsAndRejectsStaleWrites(t *testing.T) {
	backend := &memoryGraphBackend{}
	store, err := NewPersistentStoreWithBackend("", backend)
	if err != nil {
		t.Fatal(err)
	}
	graph := Graph{
		TaskGraphID: "graph-shared", MissionID: "mission", Version: 1, Status: "draft",
		CreatedAt: time.Date(2026, 8, 11, 3, 0, 0, 0, time.UTC),
		Tasks:     []Task{{TaskID: "inspect", Role: "worker", Status: "planned", ReadOnly: true, Acceptance: []string{"evidence"}}},
	}
	if err := store.Save(graph); err != nil {
		t.Fatal(err)
	}
	reloaded, err := NewPersistentStoreWithBackend("", backend)
	if err != nil {
		t.Fatal(err)
	}
	if found, err := reloaded.Find(graph.TaskGraphID); err != nil || found.Version != 1 {
		t.Fatalf("reloaded graph = %#v, err = %v", found, err)
	}
	if _, err := backend.Save(0, persisted{}); !errors.Is(err, ErrStateConflict) {
		t.Fatalf("stale graph save = %v", err)
	}
}

type memoryGraphBackend struct {
	mu sync.Mutex
	v  persisted
	n  int64
}

func (b *memoryGraphBackend) Load() (persisted, int64, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.v, b.n, nil
}

func (b *memoryGraphBackend) Save(expected int64, value persisted) (int64, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if expected != b.n {
		return 0, ErrStateConflict
	}
	b.v = value
	b.n++
	return b.n, nil
}

func (*memoryGraphBackend) Mode() string { return "memory-cas-test" }
