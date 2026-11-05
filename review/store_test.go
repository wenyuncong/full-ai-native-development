package review

import (
	"path/filepath"
	"testing"
	"time"
)

func TestPersistentStoreRequiresRejectedReasonAndRetainsLinkedRecords(t *testing.T) {
	root := filepath.Join(t.TempDir(), "review")
	store, err := NewPersistentStore(root)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 8, 10, 1, 0, 0, 0, time.UTC)
	bundle, err := store.RecordBundle(Bundle{
		EvidenceBundleID: "bundle-1", MissionID: "mission-1", TaskRunID: "run-1",
		Status: "rejected", RecordedAt: now,
		Items: []EvidenceItem{{EvidenceID: "focused-test-output", Kind: "test", Reference: "artifact://test-1"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.RecordDecision(Decision{
		ReviewDecisionID: "decision-1", ReviewTaskRunID: "review-run", TargetTaskRunID: "run-1",
		Status: "rejected", ReviewerRef: "reviewer", EvidenceBundleID: bundle.EvidenceBundleID, RecordedAt: now,
	}); err == nil {
		t.Fatal("expected rejected decision without reason to fail")
	}
	decision, err := store.RecordDecision(Decision{
		ReviewDecisionID: "decision-1", ReviewTaskRunID: "review-run", TargetTaskRunID: "run-1",
		Status: "rejected", ReviewerRef: "reviewer", Reason: "focused test failed",
		EvidenceBundleID: bundle.EvidenceBundleID, RecordedAt: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.RecordClosure(ClosureRecord{
		ClosureRecordID: "closure-1", MissionID: "mission-1", TaskGraphID: "graph-1",
		IntegratorTaskRunID: "integrator-run", ReviewDecisionID: decision.ReviewDecisionID,
		IntegratorRef: "integrator", Status: "completed", RecordedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	reloaded, err := NewPersistentStore(root)
	if err != nil {
		t.Fatal(err)
	}
	found, err := reloaded.FindDecision(decision.ReviewDecisionID)
	if err != nil || found.Reason != "focused test failed" || found.EvidenceBundleID != bundle.EvidenceBundleID {
		t.Fatalf("persisted decision = %#v, err = %v", found, err)
	}
	if len(reloaded.closures) != 1 {
		t.Fatalf("persisted closures = %#v", reloaded.closures)
	}
	bundles, decisions, closures := reloaded.ListByMission("mission-1")
	if len(bundles) != 1 || len(decisions) != 1 || len(closures) != 1 {
		t.Fatalf("mission review projection = bundles %#v decisions %#v closures %#v", bundles, decisions, closures)
	}
}
