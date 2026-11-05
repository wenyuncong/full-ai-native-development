package taskgraph

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestPersistentStoreReloadsVersionedGraph(t *testing.T) {
	root := filepath.Join(t.TempDir(), "taskgraphs")
	store, err := NewPersistentStore(root)
	if err != nil {
		t.Fatal(err)
	}
	first := testGraph("mission-a", "graph-a", 1)
	if err := store.Save(first); err != nil {
		t.Fatal(err)
	}
	second := first
	second.Version = 2
	second.Status = "active"
	if err := store.Save(second); err != nil {
		t.Fatal(err)
	}
	reloaded, err := NewPersistentStore(root)
	if err != nil {
		t.Fatal(err)
	}
	found, err := reloaded.Find("graph-a")
	if err != nil || found.Version != 2 || found.Status != "active" {
		t.Fatalf("graph = %#v, err = %v", found, err)
	}
}

func TestPersistentStoreRejectsStaleVersion(t *testing.T) {
	store := NewStore()
	if err := store.Save(testGraph("mission-a", "graph-a", 2)); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(testGraph("mission-a", "graph-a", 2)); err == nil {
		t.Fatal("expected stale version failure")
	}
}

func TestPersistentStoreListsMissionGraphsAndRejectsUnknown(t *testing.T) {
	store := NewStore()
	if err := store.Save(testGraph("mission-a", "graph-a", 1)); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(testGraph("mission-b", "graph-b", 1)); err != nil {
		t.Fatal(err)
	}
	if graphs := store.List("mission-a"); len(graphs) != 1 || graphs[0].TaskGraphID != "graph-a" {
		t.Fatalf("graphs = %#v", graphs)
	}
	if _, err := store.Find("missing"); !errors.Is(err, ErrGraphNotFound) {
		t.Fatalf("expected missing graph, got %v", err)
	}
}

func testGraph(missionID string, graphID string, version int) Graph {
	return Graph{
		TaskGraphID: graphID,
		MissionID:   missionID,
		Version:     version,
		Status:      "draft",
		CreatedAt:   time.Date(2026, 8, 8, 9, 30, 0, 0, time.UTC),
		Tasks: []Task{
			{TaskID: "inspect", Role: "worker", Status: "planned", ReadOnly: true, Acceptance: []string{"Evidence"}},
		},
	}
}
