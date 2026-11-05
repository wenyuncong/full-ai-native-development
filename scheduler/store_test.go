package scheduler

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestSchedulerClaimsIndependentReadOnlyTasksThenUnblocksDependency(t *testing.T) {
	store, err := NewPersistentStore(filepath.Join(t.TempDir(), "scheduler"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 8, 8, 0, 0, 0, 0, time.UTC)
	_, err = store.Enqueue([]Candidate{
		{MissionID: "mission", TaskGraphID: "graph", TaskID: "inspect", ReadOnly: true},
		{MissionID: "mission", TaskGraphID: "graph", TaskID: "research", ReadOnly: true},
		{MissionID: "mission", TaskGraphID: "graph", TaskID: "plan", ReadOnly: true, DependsOn: []string{"inspect", "research"}},
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	first, err := store.Claim("mission", "graph", "worker-a", "lease-a", "run-a", time.Minute, now)
	if err != nil || first.TaskID != "inspect" {
		t.Fatalf("first claim = %#v, %v", first, err)
	}
	second, err := store.Claim("mission", "graph", "worker-b", "lease-b", "run-b", time.Minute, now)
	if err != nil || second.TaskID != "research" {
		t.Fatalf("second claim = %#v, %v", second, err)
	}
	if _, err := store.Claim("mission", "graph", "worker-c", "lease-c", "run-c", time.Minute, now); !errors.Is(err, ErrNoReadyTask) {
		t.Fatalf("blocked claim err = %v", err)
	}
	if _, err := store.Start(first.TaskRunID, first.WorkerRef, first.LeaseID, now); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Finish(first.TaskRunID, first.WorkerRef, StatusSucceeded, now); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Start(second.TaskRunID, second.WorkerRef, second.LeaseID, now); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Finish(second.TaskRunID, second.WorkerRef, StatusSucceeded, now); err != nil {
		t.Fatal(err)
	}
	third, err := store.Claim("mission", "graph", "worker-c", "lease-c", "run-c", time.Minute, now)
	if err != nil || third.TaskID != "plan" {
		t.Fatalf("unblocked claim = %#v, %v", third, err)
	}
}

func TestSchedulerRecoversLostHeartbeatForRetry(t *testing.T) {
	root := filepath.Join(t.TempDir(), "scheduler")
	store, err := NewPersistentStore(root)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 8, 8, 0, 0, 0, 0, time.UTC)
	if _, err := store.Enqueue([]Candidate{{MissionID: "mission", TaskGraphID: "graph", TaskID: "inspect", ReadOnly: true}}, now); err != nil {
		t.Fatal(err)
	}
	first, err := store.Claim("mission", "graph", "worker-a", "lease-a", "run-a", time.Second, now)
	if err != nil {
		t.Fatal(err)
	}
	retry, err := store.Claim("mission", "graph", "worker-b", "lease-b", "run-b", time.Minute, now.Add(2*time.Second))
	if err != nil || retry.Attempt != 2 || retry.TaskRunID != "run-b" {
		t.Fatalf("retry = %#v, %v", retry, err)
	}
	if first.Attempt != 1 {
		t.Fatalf("first attempt = %#v", first)
	}
	reloaded, err := NewPersistentStore(root)
	if err != nil {
		t.Fatal(err)
	}
	tasks, err := reloaded.List("mission", now.Add(2*time.Second))
	if err != nil || len(tasks) != 1 || tasks[0].TaskRunID != "run-b" || tasks[0].Attempt != 2 {
		t.Fatalf("reloaded scheduler tasks = %#v, err = %v", tasks, err)
	}
}

func TestSchedulerEnforcesTaskTimeoutAcrossHeartbeatsAndRetry(t *testing.T) {
	store, err := NewPersistentStore(filepath.Join(t.TempDir(), "scheduler"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 8, 9, 0, 0, 0, 0, time.UTC)
	if _, err := store.Enqueue([]Candidate{{
		MissionID: "mission", TaskGraphID: "graph", TaskID: "inspect",
		ReadOnly: true, TimeoutSeconds: 10,
	}}, now); err != nil {
		t.Fatal(err)
	}
	first, err := store.Claim("mission", "graph", "worker-a", "lease-a", "run-a", time.Minute, now)
	if err != nil {
		t.Fatal(err)
	}
	expectedDeadline := now.Add(10 * time.Second)
	if !first.DeadlineAt.Equal(expectedDeadline) || !first.LeaseExpiresAt.Equal(expectedDeadline) {
		t.Fatalf("timeout-bounded claim = %#v", first)
	}
	heartbeat, err := store.Heartbeat("run-a", "worker-a", "lease-a", time.Minute, now.Add(5*time.Second))
	if err != nil || !heartbeat.LeaseExpiresAt.Equal(expectedDeadline) {
		t.Fatalf("timeout-bounded heartbeat = %#v, err = %v", heartbeat, err)
	}
	retry, err := store.Claim(
		"mission", "graph", "worker-b", "lease-b", "run-b",
		time.Minute, expectedDeadline.Add(time.Second),
	)
	if err != nil || retry.Attempt != 2 || retry.TaskRunID != "run-b" {
		t.Fatalf("timeout retry = %#v, err = %v", retry, err)
	}
	if !retry.DeadlineAt.Equal(expectedDeadline.Add(11 * time.Second)) {
		t.Fatalf("retry deadline = %s", retry.DeadlineAt)
	}
}

func TestSchedulerPausesUnclaimedTaskAndPersistsResume(t *testing.T) {
	root := filepath.Join(t.TempDir(), "scheduler")
	store, err := NewPersistentStore(root)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 8, 9, 0, 0, 0, 0, time.UTC)
	if _, err := store.Enqueue([]Candidate{{
		MissionID: "mission", TaskGraphID: "graph", TaskID: "inspect", ReadOnly: true,
	}}, now); err != nil {
		t.Fatal(err)
	}
	paused, err := store.Pause("mission", "graph", "inspect", now.Add(time.Second))
	if err != nil || paused.Status != StatusPaused {
		t.Fatalf("paused task = %#v, err = %v", paused, err)
	}
	if _, err := store.Claim(
		"mission", "graph", "worker-a", "lease-a", "run-a", time.Minute, now.Add(2*time.Second),
	); !errors.Is(err, ErrNoReadyTask) {
		t.Fatalf("paused claim err = %v", err)
	}
	reloaded, err := NewPersistentStore(root)
	if err != nil {
		t.Fatal(err)
	}
	items, err := reloaded.List("mission", now.Add(2*time.Second))
	if err != nil || len(items) != 1 || items[0].Status != StatusPaused {
		t.Fatalf("reloaded paused task = %#v, err = %v", items, err)
	}
	resumed, err := reloaded.Resume("mission", "graph", "inspect", now.Add(3*time.Second))
	if err != nil || resumed.Status != StatusQueued {
		t.Fatalf("resumed task = %#v, err = %v", resumed, err)
	}
	claimed, err := reloaded.Claim(
		"mission", "graph", "worker-a", "lease-a", "run-a", time.Minute, now.Add(4*time.Second),
	)
	if err != nil || claimed.TaskID != "inspect" {
		t.Fatalf("resumed claim = %#v, err = %v", claimed, err)
	}
	if _, err := reloaded.Pause("mission", "graph", "inspect", now.Add(5*time.Second)); err == nil {
		t.Fatal("expected active claim pause rejection")
	}
}

func TestSchedulerRequeuesTerminalTaskAndPreservesAttemptHistory(t *testing.T) {
	store, err := NewPersistentStore(filepath.Join(t.TempDir(), "scheduler"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 8, 10, 1, 0, 0, 0, time.UTC)
	if _, err := store.Enqueue([]Candidate{{
		MissionID: "mission", TaskGraphID: "graph", TaskID: "repair", ReadOnly: true,
	}}, now); err != nil {
		t.Fatal(err)
	}
	claimed, err := store.Claim("mission", "graph", "worker-a", "lease-a", "run-a", time.Minute, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Start(claimed.TaskRunID, claimed.WorkerRef, claimed.LeaseID, now); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Finish(claimed.TaskRunID, claimed.WorkerRef, StatusSucceeded, now); err != nil {
		t.Fatal(err)
	}
	requeued, err := store.Requeue("mission", "graph", "repair", now.Add(time.Second))
	if err != nil || requeued.Status != StatusQueued || requeued.Attempt != 1 || requeued.TaskRunID != "" {
		t.Fatalf("requeued task = %#v, err = %v", requeued, err)
	}
	retry, err := store.Claim("mission", "graph", "worker-b", "lease-b", "run-b", time.Minute, now.Add(2*time.Second))
	if err != nil || retry.Attempt != 2 || retry.TaskRunID != "run-b" {
		t.Fatalf("requeued claim = %#v, err = %v", retry, err)
	}
	if _, err := store.Requeue("mission", "graph", "repair", now.Add(3*time.Second)); err == nil {
		t.Fatal("expected executing task requeue rejection")
	}
}

func TestSchedulerCoordinatorFencesSecondNodeUntilLeaseExpires(t *testing.T) {
	root := filepath.Join(t.TempDir(), "scheduler")
	now := time.Date(2026, 8, 10, 0, 0, 0, 0, time.UTC)
	first, err := NewPersistentStore(root)
	if err != nil {
		t.Fatal(err)
	}
	ownership, err := first.ConfigureCoordinator("node-a", 10*time.Second, now)
	if err != nil || ownership.NodeID != "node-a" || ownership.Epoch != 1 {
		t.Fatalf("configure node-a = %#v, err = %v", ownership, err)
	}
	if _, err := first.Enqueue([]Candidate{{
		MissionID: "mission", TaskGraphID: "graph", TaskID: "inspect", ReadOnly: true,
	}}, now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	second, err := NewPersistentStore(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := second.ConfigureCoordinator("node-b", 10*time.Second, now.Add(2*time.Second)); !errors.Is(err, ErrNotCoordinator) {
		t.Fatalf("active node-a lease must fence node-b, got %v", err)
	}
	takeover, err := second.ConfigureCoordinator("node-b", 10*time.Second, now.Add(12*time.Second))
	if err != nil || takeover.NodeID != "node-b" || takeover.Epoch != 2 {
		t.Fatalf("expired lease takeover = %#v, err = %v", takeover, err)
	}
	if _, err := first.Claim(
		"mission", "graph", "worker-a", "lease-a", "run-a", time.Minute, now.Add(12*time.Second),
	); !errors.Is(err, ErrNotCoordinator) {
		t.Fatalf("old coordinator must be fenced after takeover, got %v", err)
	}
	claimed, err := second.Claim(
		"mission", "graph", "worker-b", "lease-b", "run-b", time.Minute, now.Add(13*time.Second),
	)
	if err != nil || claimed.TaskRunID != "run-b" {
		t.Fatalf("new coordinator claim = %#v, err = %v", claimed, err)
	}
	reloaded, err := NewPersistentStore(root)
	if err != nil {
		t.Fatal(err)
	}
	found := reloaded.Ownership(now.Add(13 * time.Second))
	if found.NodeID != "node-b" || found.Epoch != 2 {
		t.Fatalf("reloaded ownership = %#v", found)
	}
}
