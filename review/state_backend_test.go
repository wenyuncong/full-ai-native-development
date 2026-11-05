package review

import (
	"errors"
	"sync"
	"testing"
	"time"
)

func TestReviewUsesVersionedSharedStateBackend(t *testing.T) {
	backend := &memoryStateBackend{}
	first, err := NewPersistentStoreWithBackend("", backend)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 8, 11, 1, 0, 0, 0, time.UTC)
	bundle, err := first.RecordBundle(Bundle{
		EvidenceBundleID: "bundle-1", MissionID: "mission-1", TaskRunID: "run-1",
		Status: "complete", RecordedAt: now,
		Items: []EvidenceItem{{EvidenceID: "test-output", Kind: "test", Reference: "artifact://test-output", Required: true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	decision, err := first.RecordDecision(Decision{
		ReviewDecisionID: "decision-1", ReviewTaskRunID: "review-run", TargetTaskRunID: "run-1",
		Status: "accepted", ReviewerRef: "reviewer", EvidenceBundleID: bundle.EvidenceBundleID, RecordedAt: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := first.RecordClosure(ClosureRecord{
		ClosureRecordID: "closure-1", MissionID: "mission-1", TaskGraphID: "graph-1",
		IntegratorTaskRunID: "integrator-run", ReviewDecisionID: decision.ReviewDecisionID,
		IntegratorRef: "integrator", Status: "completed", RecordedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	second, err := NewPersistentStoreWithBackend("", backend)
	if err != nil {
		t.Fatal(err)
	}
	found, err := second.FindDecision(decision.ReviewDecisionID)
	if err != nil || found.ReviewDecisionID != decision.ReviewDecisionID {
		t.Fatalf("shared review decision = %#v, err = %v", found, err)
	}
	bundles, decisions, closures := second.ListByMission("mission-1")
	if len(bundles) != 1 || len(decisions) != 1 || len(closures) != 1 {
		t.Fatalf("shared review projection = bundles %#v decisions %#v closures %#v", bundles, decisions, closures)
	}
}

func TestReviewVersionedSharedStateRejectsStaleSave(t *testing.T) {
	backend := &memoryStateBackend{}
	now := time.Date(2026, 8, 11, 1, 0, 0, 0, time.UTC)
	value := persisted{Bundles: []Bundle{{
		EvidenceBundleID: "bundle-1", MissionID: "mission-1", TaskRunID: "run-1",
		Status: "complete", RecordedAt: now,
		Items: []EvidenceItem{{EvidenceID: "test-output", Kind: "test", Reference: "artifact://test-output", Required: true}},
	}}}
	if _, err := backend.Save(0, value); err != nil {
		t.Fatal(err)
	}
	if _, err := backend.Save(0, value); !errors.Is(err, ErrStateConflict) {
		t.Fatalf("stale shared review save = %v", err)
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
