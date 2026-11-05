package taskrun

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestApprovalGatesWriteRunAndPersistsRecovery(t *testing.T) {
	root := filepath.Join(t.TempDir(), "runs")
	store, err := NewPersistentStore(root)
	if err != nil {
		t.Fatal(err)
	}
	run, err := store.Create(testRun())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Start(run.TaskRunID, true, time.Now().UTC()); !errors.Is(err, ErrApprovalRequired) {
		t.Fatalf("expected approval gate, got %v", err)
	}
	approval, err := store.RequestApproval(Approval{
		ApprovalID: "approval-1", MissionID: run.MissionID, TaskRunID: run.TaskRunID,
		RiskReason: "write capability", ExpiresAt: time.Now().UTC().Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.DecideApproval(approval.ApprovalID, "approved", "reviewer-1", "evidence://approval-1", time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Start(run.TaskRunID, true, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Checkpoint(Checkpoint{
		CheckpointID: "checkpoint-1", TaskRunID: run.TaskRunID, Sequence: 1,
		Status: "safe", InputSnapshotRef: run.InputSnapshotRef,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.RecordEffect(EffectReceipt{
		EffectReceiptID: "effect-1", TaskRunID: run.TaskRunID, IdempotencyKey: "effect-key-0001",
		Capability: "host.example.write", Status: "accepted",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Finish(run.TaskRunID, StatusSucceeded, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	reloaded, err := NewPersistentStore(root)
	if err != nil {
		t.Fatal(err)
	}
	found, err := reloaded.Find(run.TaskRunID)
	if err != nil || found.Status != StatusSucceeded || len(reloaded.Approvals(run.TaskRunID)) != 1 ||
		len(reloaded.Checkpoints(run.TaskRunID)) != 1 || len(reloaded.EffectReceipts(run.TaskRunID)) != 1 {
		t.Fatalf("reloaded state = %#v, err = %v", found, err)
	}
}

func TestStoreRejectsInvalidCheckpointSequence(t *testing.T) {
	store := NewStore()
	run, err := store.Create(testRun())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Start(run.TaskRunID, false, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	for _, sequence := range []int{1, 1} {
		_, err = store.Checkpoint(Checkpoint{
			CheckpointID: "checkpoint-" + string(rune('0'+sequence)), TaskRunID: run.TaskRunID,
			Sequence: sequence, Status: "safe", InputSnapshotRef: run.InputSnapshotRef,
		})
	}
	if err == nil {
		t.Fatal("expected checkpoint sequence rejection")
	}
}

func TestCancelledRunAcceptsOnlyCancelledTerminalCheckpoint(t *testing.T) {
	store := NewStore()
	run, err := store.Create(testRun())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Start(run.TaskRunID, false, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Finish(run.TaskRunID, StatusCancelled, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Checkpoint(Checkpoint{
		CheckpointID: "cancelled-safe", TaskRunID: run.TaskRunID, Sequence: 1,
		Status: "safe", InputSnapshotRef: run.InputSnapshotRef,
	}); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("expected safe checkpoint rejection for cancelled TaskRun, got %v", err)
	}
	checkpoint, err := store.Checkpoint(Checkpoint{
		CheckpointID: "cancelled-final", TaskRunID: run.TaskRunID, Sequence: 1,
		Status: "cancelled", InputSnapshotRef: run.InputSnapshotRef,
	})
	if err != nil || checkpoint.Status != "cancelled" {
		t.Fatalf("cancelled checkpoint = %#v, err = %v", checkpoint, err)
	}
	found, err := store.Find(run.TaskRunID)
	if err != nil || found.Status != StatusCancelled {
		t.Fatalf("TaskRun status must remain cancelled: %#v, err = %v", found, err)
	}
}

func TestStorePersistsCooperativePauseAndCancellationAcknowledgements(t *testing.T) {
	root := filepath.Join(t.TempDir(), "runs")
	store, err := NewPersistentStore(root)
	if err != nil {
		t.Fatal(err)
	}
	run, err := store.Create(testRun())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if _, err := store.Start(run.TaskRunID, false, now); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Checkpoint(Checkpoint{
		CheckpointID: "paused-without-request", TaskRunID: run.TaskRunID, Sequence: 1,
		Status: "paused", InputSnapshotRef: run.InputSnapshotRef,
	}); err == nil {
		t.Fatal("expected paused checkpoint request rejection")
	}
	requestedPause, err := store.RequestPause(run.TaskRunID, now.Add(time.Second))
	if err != nil || !requestedPause.PauseRequested() {
		t.Fatalf("pause request = %#v, err = %v", requestedPause, err)
	}
	if _, err := store.Checkpoint(Checkpoint{
		CheckpointID: "paused", TaskRunID: run.TaskRunID, Sequence: 1,
		Status: "paused", InputSnapshotRef: run.InputSnapshotRef,
	}); err != nil {
		t.Fatal(err)
	}
	paused, err := store.Find(run.TaskRunID)
	if err != nil || paused.Status != StatusCheckpointed || paused.PauseAcknowledgedAt.IsZero() {
		t.Fatalf("paused acknowledgement = %#v, err = %v", paused, err)
	}
	if _, err := store.Start(run.TaskRunID, false, now.Add(2*time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := store.RequestCancellation(run.TaskRunID, now.Add(3*time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Checkpoint(Checkpoint{
		CheckpointID: "cancelled", TaskRunID: run.TaskRunID, Sequence: 2,
		Status: "cancelled", InputSnapshotRef: run.InputSnapshotRef,
	}); err != nil {
		t.Fatal(err)
	}
	reloaded, err := NewPersistentStore(root)
	if err != nil {
		t.Fatal(err)
	}
	cancelled, err := reloaded.Find(run.TaskRunID)
	if err != nil || cancelled.Status != StatusCancelled || cancelled.CancelAcknowledgedAt.IsZero() {
		t.Fatalf("cancel acknowledgement = %#v, err = %v", cancelled, err)
	}
}

func TestEffectReconciliationRequiresEvidenceAndPersists(t *testing.T) {
	root := filepath.Join(t.TempDir(), "runs")
	store, err := NewPersistentStore(root)
	if err != nil {
		t.Fatal(err)
	}
	run, err := store.Create(testRun())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Start(run.TaskRunID, false, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	receipt, err := store.RecordEffect(EffectReceipt{
		EffectReceiptID: "effect-unknown", TaskRunID: run.TaskRunID, IdempotencyKey: "effect-key-unknown",
		Capability: "host.example.write", Status: "unknown", ReconciliationTaskID: "reconcile-effect",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.ReconcileEffect(receipt.EffectReceiptID, "accepted", "", "", time.Now().UTC()); err == nil {
		t.Fatal("expected reconciliation evidence rejection")
	}
	reconciled, err := store.ReconcileEffect(
		receipt.EffectReceiptID, "accepted", "worker-reconciler",
		"evidence://effect-unknown", time.Now().UTC(),
	)
	if err != nil || reconciled.Status != "accepted" || reconciled.ReconciledAt.IsZero() {
		t.Fatalf("reconciled effect = %#v, err = %v", reconciled, err)
	}
	if _, err := store.ReconcileEffect(
		receipt.EffectReceiptID, "rejected", "worker-reconciler",
		"evidence://effect-rejected", time.Now().UTC(),
	); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("expected terminal reconciliation rejection, got %v", err)
	}
	reloaded, err := NewPersistentStore(root)
	if err != nil {
		t.Fatal(err)
	}
	receipts := reloaded.EffectReceipts(run.TaskRunID)
	if len(receipts) != 1 || receipts[0].Status != "accepted" ||
		receipts[0].ReconcilerRef != "worker-reconciler" ||
		receipts[0].ReconciliationEvidenceRef != "evidence://effect-unknown" {
		t.Fatalf("reloaded effect receipts = %#v", receipts)
	}
}

func TestLostRunMarksPreparedEffectUnknownAndBlocksRetryUntilReconciled(t *testing.T) {
	store := NewStore()
	run, err := store.Create(testRun())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Start(run.TaskRunID, false, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if _, err := store.RecordEffect(EffectReceipt{
		EffectReceiptID: "effect-prepared", TaskRunID: run.TaskRunID, IdempotencyKey: "effect-key-prepared",
		Capability: "host.example.write", Status: "prepared", ReconciliationTaskID: "reconcile-write",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.MarkLost(run.TaskRunID, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	receipts := store.EffectReceipts(run.TaskRunID)
	if len(receipts) != 1 || receipts[0].Status != "unknown" ||
		!store.HasUnreconciledEffects(run.MissionID, run.TaskGraphID, run.TaskID) {
		t.Fatalf("lost effect state = %#v", receipts)
	}
	if _, err := store.ReconcileEffect(
		"effect-prepared", "accepted", "reconciler-1", "evidence://reconcile-write", time.Now().UTC(),
	); err != nil {
		t.Fatal(err)
	}
	if store.HasUnreconciledEffects(run.MissionID, run.TaskGraphID, run.TaskID) {
		t.Fatal("accepted reconciliation should unblock the next task attempt")
	}
}

func TestPreparedEffectRequiresReconciliationTask(t *testing.T) {
	store := NewStore()
	run, err := store.Create(testRun())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Start(run.TaskRunID, false, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if _, err := store.RecordEffect(EffectReceipt{
		EffectReceiptID: "effect-invalid-prepared", TaskRunID: run.TaskRunID, IdempotencyKey: "effect-key-prepared",
		Capability: "host.example.write", Status: "prepared",
	}); !errors.Is(err, ErrInvalidRecord) {
		t.Fatalf("expected reconciliation task validation, got %v", err)
	}
}
func TestLeasesPreventExclusiveConflictAndRecoverExpiredResource(t *testing.T) {
	store, err := NewPersistentStore(filepath.Join(t.TempDir(), "runs"))
	if err != nil {
		t.Fatal(err)
	}
	first, err := store.Create(testRun())
	if err != nil {
		t.Fatal(err)
	}
	second := testRun()
	second.TaskRunID, second.WorkerRef = "run-2", "worker-2"
	if _, err := store.Create(second); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if _, err := store.AcquireLease(Lease{
		LeaseID: "lease-created", TaskRunID: first.TaskRunID, HolderRef: first.WorkerRef,
		Resource: LeaseResource{Kind: "declared-file-set", Reference: "file-a"}, Mode: "exclusive",
		ExpiresAt: now.Add(time.Minute),
	}, now); err != nil {
		t.Fatalf("created TaskRun must be able to acquire declared resources before start: %v", err)
	}
	if _, err := store.Start(first.TaskRunID, false, now); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Start(second.TaskRunID, false, now); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AcquireLease(Lease{
		LeaseID: "lease-1", TaskRunID: first.TaskRunID, HolderRef: first.WorkerRef,
		Resource: LeaseResource{Kind: "workspace", Reference: "repo-a"}, Mode: "exclusive",
		ExpiresAt: now.Add(time.Minute),
	}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AcquireLease(Lease{
		LeaseID: "lease-2", TaskRunID: second.TaskRunID, HolderRef: second.WorkerRef,
		Resource: LeaseResource{Kind: "workspace", Reference: "repo-a"}, Mode: "shared",
		ExpiresAt: now.Add(time.Minute),
	}, now); !errors.Is(err, ErrLeaseConflict) {
		t.Fatalf("expected exclusive conflict, got %v", err)
	}
	if _, err := store.AcquireLease(Lease{
		LeaseID: "lease-3", TaskRunID: second.TaskRunID, HolderRef: second.WorkerRef,
		Resource: LeaseResource{Kind: "workspace", Reference: "repo-a"}, Mode: "shared",
		ExpiresAt: now.Add(2 * time.Minute),
	}, now.Add(time.Minute)); err != nil {
		t.Fatalf("expired lease should release resource: %v", err)
	}
	reloaded, err := NewPersistentStore(store.root)
	if err != nil {
		t.Fatal(err)
	}
	leases, err := reloaded.Leases(second.TaskRunID, now.Add(time.Minute))
	if err != nil || len(leases) != 1 || leases[0].Status != "active" {
		t.Fatalf("reloaded leases = %#v, err = %v", leases, err)
	}
}

func TestEffectIdempotencyCannotMoveToAnotherTaskRun(t *testing.T) {
	store := NewStore()
	first, err := store.Create(testRun())
	if err != nil {
		t.Fatal(err)
	}
	second := testRun()
	second.TaskRunID, second.WorkerRef = "run-2", "worker-2"
	if _, err := store.Create(second); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	for _, run := range []Run{first, second} {
		if _, err := store.Start(run.TaskRunID, false, now); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.RecordEffect(EffectReceipt{
		EffectReceiptID: "effect-first", TaskRunID: first.TaskRunID, IdempotencyKey: "effect-key-global",
		Capability: "host.example.write", Status: "accepted",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.RecordEffect(EffectReceipt{
		EffectReceiptID: "effect-second", TaskRunID: second.TaskRunID, IdempotencyKey: "effect-key-global",
		Capability: "host.example.write", Status: "accepted",
	}); !errors.Is(err, ErrEffectIdempotencyConflict) {
		t.Fatalf("expected cross-run idempotency conflict, got %v", err)
	}
}

func TestCompensationRequestRequiresSeparateWorkerEffectAndPersists(t *testing.T) {
	root := filepath.Join(t.TempDir(), "runs")
	store, err := NewPersistentStore(root)
	if err != nil {
		t.Fatal(err)
	}
	original, err := store.Create(testRun())
	if err != nil {
		t.Fatal(err)
	}
	compensation := testRun()
	compensation.TaskRunID, compensation.TaskID, compensation.WorkerRef = "run-reverse", "reverse", "worker-reverse"
	if _, err := store.Create(compensation); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if _, err := store.Start(original.TaskRunID, false, now); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Start(compensation.TaskRunID, false, now); err != nil {
		t.Fatal(err)
	}
	if _, err := store.RecordEffect(EffectReceipt{
		EffectReceiptID: "effect-original", TaskRunID: original.TaskRunID, IdempotencyKey: "effect-key-original",
		Capability: "host.example.write", Status: "accepted",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ReconcileEffect("effect-original", "compensated", "worker-original", "evidence://bypass", now); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("direct compensated reconciliation must be rejected, got %v", err)
	}
	request, err := store.RequestCompensation(CompensationRequest{
		CompensationRequestID: "compensation-1", EffectReceiptID: "effect-original",
		CompensationTaskRunID: compensation.TaskRunID, CompensationCapability: "host.example.reverse",
		Reason: "reverse accepted write", RequestedBy: "reviewer-1", RequestEvidenceRef: "evidence://request",
	})
	if err != nil || request.Status != "requested" {
		t.Fatalf("request compensation = %#v, err = %v", request, err)
	}
	if _, err := store.AcknowledgeCompensation(
		request.CompensationRequestID, compensation.WorkerRef, "effect-reverse", "evidence://ack", now,
	); err == nil {
		t.Fatal("compensation acknowledgement must require an accepted Worker effect receipt")
	}
	if _, err := store.RecordEffect(EffectReceipt{
		EffectReceiptID: "effect-reverse", TaskRunID: compensation.TaskRunID, IdempotencyKey: "effect-key-reverse",
		Capability: "host.example.reverse", Status: "accepted",
	}); err != nil {
		t.Fatal(err)
	}
	acknowledged, err := store.AcknowledgeCompensation(
		request.CompensationRequestID, compensation.WorkerRef, "effect-reverse", "evidence://ack", now,
	)
	if err != nil || acknowledged.Status != "compensated" {
		t.Fatalf("acknowledge compensation = %#v, err = %v", acknowledged, err)
	}
	reloaded, err := NewPersistentStore(root)
	if err != nil {
		t.Fatal(err)
	}
	found, err := reloaded.FindCompensation(request.CompensationRequestID)
	if err != nil || found.Status != "compensated" || found.CompensationEffectReceiptID != "effect-reverse" {
		t.Fatalf("reloaded compensation = %#v, err = %v", found, err)
	}
	receipt, err := reloaded.FindEffect("effect-original")
	if err != nil || receipt.Status != "compensated" || receipt.ReconcilerRef != compensation.WorkerRef {
		t.Fatalf("original effect was not evidence-backed compensated: %#v, err = %v", receipt, err)
	}
}
func testRun() Run {
	return Run{
		TaskRunID: "run-1", MissionID: "mission-1", TaskGraphID: "graph-1", TaskID: "write",
		Attempt: 1, WorkerRef: "worker-1", InputSnapshotRef: "snapshot-1",
	}
}
