package mission

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/taskgraph"
)

func TestPersistentStoreReplaysMissionAfterRestart(t *testing.T) {
	root := filepath.Join(t.TempDir(), "missions")
	store, err := NewPersistentStore(root)
	if err != nil {
		t.Fatal(err)
	}
	created, err := store.Create(testMission())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.ChangeStatus(created.MissionID, StatusActive, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if _, err := store.LinkConversation(ConversationLink{
		ConversationLinkID: "link-1", MissionID: created.MissionID,
		Channel: "web", ConversationID: "conversation-1",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.LinkTaskGraph(created.MissionID, "graph-1", time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	reloaded, err := NewPersistentStore(root)
	if err != nil {
		t.Fatal(err)
	}
	found, err := reloaded.Find(created.MissionID)
	if err != nil {
		t.Fatal(err)
	}
	if found.Status != StatusActive || len(found.ConversationLinks) != 1 ||
		len(found.TaskGraphIDs) != 1 || found.Version != 4 {
		t.Fatalf("replayed mission = %#v", found)
	}
	events, err := reloaded.Events(created.MissionID)
	if err != nil || len(events) != 4 || events[0].Sequence != 1 || events[3].Sequence != 4 {
		t.Fatalf("events = %#v, err = %v", events, err)
	}
}

func TestStoreRejectsIllegalTransition(t *testing.T) {
	store := NewStore()
	created, err := store.Create(testMission())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.ChangeStatus(created.MissionID, StatusCompleted, time.Now().UTC()); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("expected invalid transition, got %v", err)
	}
}

func TestStoreCreateIsIdempotentOnlyAtLinkBoundary(t *testing.T) {
	store := NewStore()
	if _, err := store.Create(testMission()); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Create(testMission()); !errors.Is(err, ErrDuplicateEvent) {
		t.Fatalf("expected duplicate mission rejection, got %v", err)
	}
	mission, err := store.LinkTaskGraph("mission-1", "graph-1", time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	same, err := store.LinkTaskGraph("mission-1", "graph-1", time.Now().UTC())
	if err != nil || len(same.TaskGraphIDs) != len(mission.TaskGraphIDs) {
		t.Fatalf("idempotent graph link failed: %#v, %v", same, err)
	}
}

func TestPersistentOutboxResumesAtAcknowledgedSequence(t *testing.T) {
	root := filepath.Join(t.TempDir(), "missions")
	store, err := NewPersistentStore(root)
	if err != nil {
		t.Fatal(err)
	}
	created, err := store.Create(testMission())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.ChangeStatus(created.MissionID, StatusActive, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	pending, err := store.PendingOutbox(created.MissionID, 10)
	if err != nil || len(pending) != 2 {
		t.Fatalf("pending = %#v, err = %v", pending, err)
	}
	if err := store.MarkOutboxDelivered(created.MissionID, 1); err != nil {
		t.Fatal(err)
	}
	reloaded, err := NewPersistentStore(root)
	if err != nil {
		t.Fatal(err)
	}
	pending, err = reloaded.PendingOutbox(created.MissionID, 10)
	if err != nil || len(pending) != 1 || pending[0].Sequence != 2 {
		t.Fatalf("reloaded pending = %#v, err = %v", pending, err)
	}
}

func TestLinkPersistedTaskGraphRequiresMatchingMission(t *testing.T) {
	missions := NewStore()
	if _, err := missions.Create(testMission()); err != nil {
		t.Fatal(err)
	}
	graphs := taskgraph.NewStore()
	graph := taskgraph.Graph{
		TaskGraphID: "graph-1", MissionID: "mission-1", Version: 1,
		Status: "draft", CreatedAt: time.Now().UTC(),
		Tasks: []taskgraph.Task{{
			TaskID: "inspect", Role: "worker", Status: "planned",
			ReadOnly: true, Acceptance: []string{"evidence"},
		}},
	}
	if err := graphs.Save(graph); err != nil {
		t.Fatal(err)
	}
	if _, err := missions.LinkPersistedTaskGraph("mission-1", "graph-1", graphs.MissionOwns, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if _, err := missions.LinkPersistedTaskGraph("mission-1", "unknown", graphs.MissionOwns, time.Now().UTC()); !errors.Is(err, ErrInvalidMission) {
		t.Fatalf("expected ownership rejection, got %v", err)
	}
}

func TestStoreNotifiesNewEventSubscribers(t *testing.T) {
	store := NewStore()
	created, err := store.Create(testMission())
	if err != nil {
		t.Fatal(err)
	}
	events, cancel, err := store.Subscribe(created.MissionID)
	if err != nil {
		t.Fatal(err)
	}
	defer cancel()
	if _, err := store.ChangeStatus(created.MissionID, StatusActive, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	select {
	case event := <-events:
		if event.Sequence != 2 || event.Type != EventStatusChanged {
			t.Fatalf("unexpected event: %#v", event)
		}
	case <-time.After(time.Second):
		t.Fatal("expected status change notification")
	}
}

func TestExecutionUpdateReplaysAndSupportsExclusiveCursor(t *testing.T) {
	root := filepath.Join(t.TempDir(), "missions")
	store, err := NewPersistentStore(root)
	if err != nil {
		t.Fatal(err)
	}
	created, err := store.Create(testMission())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.RecordExecutionUpdate(created.MissionID, ExecutionUpdate{
		TaskGraphID: "graph-1", TaskID: "inspect", Role: "worker",
		ReadOnly: true, Status: "executing", Lifecycle: "started", Attempt: 1,
	}, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	reloaded, err := NewPersistentStore(root)
	if err != nil {
		t.Fatal(err)
	}
	events, err := reloaded.EventsAfter(created.MissionID, 1)
	if err != nil || len(events) != 1 || events[0].Sequence != 2 ||
		events[0].Type != EventExecutionUpdated {
		t.Fatalf("execution replay = %#v, err = %v", events, err)
	}
	if _, found := events[0].Payload["execution"]; !found {
		t.Fatalf("execution payload is missing: %#v", events[0])
	}
}

func testMission() Mission {
	return Mission{
		MissionID: "mission-1", ProjectID: "project-1", Title: "Repair",
		Status: StatusDraft, PolicyRef: "developer-repair-v1",
		Acceptance: []string{"tests pass"},
		CreatedAt:  time.Date(2026, 8, 8, 9, 30, 0, 0, time.UTC),
	}
}
