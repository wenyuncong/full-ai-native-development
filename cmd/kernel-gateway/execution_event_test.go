package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/mission"
	"github.com/ai-development-kernel/ai-development-kernel/taskgraph"
	"github.com/ai-development-kernel/ai-development-kernel/taskrun"
)

func TestRecordTaskRunExecutionUpdateWritesDisplaySafeMissionEvent(t *testing.T) {
	missions := mission.NewStore()
	created, err := missions.Create(mission.Mission{
		MissionID: "mission-1", ProjectID: "project-1", Title: "Timeline",
		Status: mission.StatusDraft, PolicyRef: "developer-repair-v1",
		Acceptance: []string{"timeline event"}, CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	graphs := taskgraph.NewStore()
	if err := graphs.Save(taskgraph.Graph{
		TaskGraphID: "graph-1", MissionID: created.MissionID, Version: 1,
		Status: "active", CreatedAt: time.Now().UTC(),
		Tasks: []taskgraph.Task{{
			TaskID: "inspect", Role: "worker", Status: "planned",
			ReadOnly: true, Acceptance: []string{"evidence"},
		}},
	}); err != nil {
		t.Fatal(err)
	}
	run := taskrun.Run{
		TaskRunID: "run-secret", MissionID: created.MissionID, TaskGraphID: "graph-1",
		TaskID: "inspect", Attempt: 2, Status: taskrun.StatusExecuting,
		WorkerRef: "worker-secret", HostRef: "host-secret",
		InputSnapshotRef: "snapshot-secret", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	if err := recordTaskRunExecutionUpdate(missions, graphs, run, "started"); err != nil {
		t.Fatal(err)
	}
	events, err := missions.EventsAfter(created.MissionID, 1)
	if err != nil || len(events) != 1 || events[0].Type != mission.EventExecutionUpdated {
		t.Fatalf("execution event = %#v, err = %v", events, err)
	}
	response := httptest.NewRecorder()
	writeSSEEvent(response, events[0])
	body := response.Body.String()
	if !bytes.Contains([]byte(body), []byte("id: 2\n")) ||
		!bytes.Contains([]byte(body), []byte("event: execution\n")) ||
		!bytes.Contains([]byte(body), []byte(`"lifecycle":"started"`)) {
		t.Fatalf("execution SSE = %q", body)
	}
	if bytes.Contains([]byte(body), []byte("run-secret")) ||
		bytes.Contains([]byte(body), []byte("worker-secret")) ||
		bytes.Contains([]byte(body), []byte("host-secret")) ||
		bytes.Contains([]byte(body), []byte("snapshot-secret")) {
		t.Fatalf("SSE leaked execution diagnostics: %s", body)
	}
	if response.Code != http.StatusOK {
		t.Fatalf("SSE recorder status = %d", response.Code)
	}
}
