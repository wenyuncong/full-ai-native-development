package scheduler

import (
	"errors"
	"sync"
	"testing"
	"time"
)

func TestSchedulerUsesVersionedSharedStateBackend(t *testing.T) {
	backend := &memoryStateBackend{}
	first, err := NewPersistentStoreWithCoordinatorAndBackend("", nil, backend)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 8, 11, 1, 0, 0, 0, time.UTC)
	if _, err := first.Enqueue([]Candidate{{
		MissionID: "mission", TaskGraphID: "graph", TaskID: "inspect", ReadOnly: true,
	}}, now); err != nil {
		t.Fatal(err)
	}
	second, err := NewPersistentStoreWithCoordinatorAndBackend("", nil, backend)
	if err != nil {
		t.Fatal(err)
	}
	items, err := second.List("mission", now)
	if err != nil || len(items) != 1 || items[0].TaskID != "inspect" {
		t.Fatalf("shared state reload = %#v, err = %v", items, err)
	}
}

func TestVersionedSharedStateRejectsStaleSave(t *testing.T) {
	backend := &memoryStateBackend{}
	value := persisted{Tasks: []Task{{
		MissionID: "mission", TaskGraphID: "graph", TaskID: "inspect",
		ReadOnly: true, Status: StatusQueued, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}}}
	if _, err := backend.Save(0, value); err != nil {
		t.Fatal(err)
	}
	if _, err := backend.Save(0, value); !errors.Is(err, ErrStateConflict) {
		t.Fatalf("stale shared state save = %v", err)
	}
}

type memoryStateBackend struct {
	mu      sync.Mutex
	value   persisted
	version int64
}

func (b *memoryStateBackend) Load() (persisted, int64, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.value, b.version, nil
}

func (b *memoryStateBackend) Save(expectedVersion int64, value persisted) (int64, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.version != expectedVersion {
		return 0, ErrStateConflict
	}
	b.value = value
	b.version++
	return b.version, nil
}

func (*memoryStateBackend) Mode() string {
	return "memory-cas-test"
}
