package planner

import (
	"testing"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/scheduler"
	"github.com/ai-development-kernel/ai-development-kernel/taskgraph"
	"github.com/ai-development-kernel/ai-development-kernel/taskrun"
)

func TestBuildExecutionTimelinePrefersLatestDurableRun(t *testing.T) {
	at := time.Date(2026, 8, 12, 4, 0, 0, 0, time.UTC)
	graph := taskgraph.Graph{
		TaskGraphID: "graph-1",
		Tasks: []taskgraph.Task{
			{TaskID: "inspect", Role: "worker", Status: "queued", ReadOnly: true},
			{TaskID: "repair", Role: "worker", Status: "planned", ReadOnly: false},
		},
	}
	result := BuildExecutionTimeline(
		graph,
		[]scheduler.Task{{
			TaskGraphID: "graph-1", TaskID: "inspect", Status: scheduler.StatusLost,
			Attempt: 1, TaskRunID: "run-old", WorkerRef: "worker-a",
			UpdatedAt: at, LastLostAt: at,
		}},
		[]taskrun.Run{
			{
				TaskRunID: "run-old", TaskGraphID: "graph-1", TaskID: "inspect",
				Attempt: 1, Status: taskrun.StatusLost, WorkerRef: "worker-a",
				InputSnapshotRef: "snapshot://old", CreatedAt: at, UpdatedAt: at,
			},
			{
				TaskRunID: "run-recovered", TaskGraphID: "graph-1", TaskID: "inspect",
				Attempt: 2, Status: taskrun.StatusExecuting, WorkerRef: "worker-b",
				HostRef: "aios.native", InputSnapshotRef: "snapshot://recovered",
				CreatedAt: at.Add(time.Minute), UpdatedAt: at.Add(2 * time.Minute),
			},
		},
		at,
	)
	if result.Version != "execution-timeline.v1" || len(result.Items) != 2 {
		t.Fatalf("timeline header mismatch: %#v", result)
	}
	inspect := result.Items[0]
	if inspect.TaskID != "inspect" || inspect.Status != string(taskrun.StatusExecuting) ||
		inspect.Attempt != 2 || inspect.TaskRunID != "run-recovered" ||
		inspect.WorkerRef != "worker-b" || inspect.HostRef != "aios.native" {
		t.Fatalf("latest taskrun was not projected: %#v", inspect)
	}
	if result.Items[1].TaskID != "repair" || result.Items[1].Status != "planned" {
		t.Fatalf("declared task fallback mismatch: %#v", result.Items[1])
	}
}
