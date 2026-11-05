package taskrun

import (
	"errors"
	"sync"
	"testing"
	"time"
)

func TestTaskRunUsesVersionedSharedStateBackend(t *testing.T) {
	backend := &memoryStateBackend{}
	first, err := NewPersistentStoreWithBackend("", backend)
	if err != nil {
		t.Fatal(err)
	}
	created, err := first.Create(testRun())
	if err != nil {
		t.Fatal(err)
	}
	second, err := NewPersistentStoreWithBackend("", backend)
	if err != nil {
		t.Fatal(err)
	}
	found, err := second.Find(created.TaskRunID)
	if err != nil || found.TaskRunID != created.TaskRunID {
		t.Fatalf("shared TaskRun reload = %#v, err = %v", found, err)
	}
}

func TestTaskRunSharedStatePersistsLeaseExpiry(t *testing.T) {
	backend := &memoryStateBackend{}
	first, err := NewPersistentStoreWithBackend("", backend)
	if err != nil {
		t.Fatal(err)
	}
	run := testRun()
	run.WorkerRef = "worker-lease"
	if _, err := first.Create(run); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 8, 11, 1, 0, 0, 0, time.UTC)
	if _, err := first.AcquireLease(Lease{
		LeaseID:   "lease-1",
		TaskRunID: run.TaskRunID,
		HolderRef: run.WorkerRef,
		Resource:  LeaseResource{Kind: "file", Reference: "README.md"},
		Mode:      "exclusive",
		ExpiresAt: now.Add(time.Minute),
	}, now); err != nil {
		t.Fatal(err)
	}
	second, err := NewPersistentStoreWithBackend("", backend)
	if err != nil {
		t.Fatal(err)
	}
	leases, err := second.Leases(run.TaskRunID, now.Add(2*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(leases) != 1 || leases[0].Status != "expired" {
		t.Fatalf("expired shared lease = %#v", leases)
	}
	reloaded, err := NewPersistentStoreWithBackend("", backend)
	if err != nil {
		t.Fatal(err)
	}
	leases, err = reloaded.Leases(run.TaskRunID, now.Add(3*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(leases) != 1 || leases[0].Status != "expired" {
		t.Fatalf("persisted expired lease = %#v", leases)
	}
}

func TestTaskRunVersionedSharedStateRejectsStaleSave(t *testing.T) {
	backend := &memoryStateBackend{}
	value := persisted{Runs: []Run{testRun()}}
	if _, err := backend.Save(0, value); err != nil {
		t.Fatal(err)
	}
	if _, err := backend.Save(0, value); !errors.Is(err, ErrStateConflict) {
		t.Fatalf("stale shared TaskRun save = %v", err)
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
