package planner

import (
	"testing"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/methodpack"
	"github.com/ai-development-kernel/ai-development-kernel/mission"
	"github.com/ai-development-kernel/ai-development-kernel/scheduler"
	"github.com/ai-development-kernel/ai-development-kernel/taskgraph"
	"github.com/ai-development-kernel/ai-development-kernel/taskrun"
)

func TestBuildReturnsKernelOwnedConfirmationAndBudget(t *testing.T) {
	graph := taskgraph.Graph{
		TaskGraphID: "graph", MissionID: "mission", Version: 1, Status: "active",
		Tasks: []taskgraph.Task{
			{TaskID: "inspect", Role: "worker", Status: "queued", ReadOnly: true, TimeoutSeconds: 60, Acceptance: []string{"evidence"}},
			{TaskID: "review", Role: "reviewer", Status: "planned", ReadOnly: true, DependsOn: []string{"inspect"}, Acceptance: []string{"review"}},
		},
	}
	result := Build(
		mission.Mission{MissionID: "mission"},
		graph,
		methodpack.Pack{MethodPackRef: "pack"},
		nil,
		nil,
		time.Date(2026, 8, 9, 0, 0, 0, 0, time.UTC),
	)
	if result.Stage != "ready_for_confirmation" || !result.ScheduleAction.Available ||
		!result.ScheduleAction.ConfirmationRequired {
		t.Fatalf("unexpected schedule action: %#v", result.ScheduleAction)
	}
	if result.Budget.DeclaredTaskCount != 1 || result.Budget.UnboundedTaskCount != 1 ||
		result.Budget.TotalTimeoutSeconds != 60 || result.Budget.ReadOnlyTaskCount != 2 {
		t.Fatalf("unexpected budget: %#v", result.Budget)
	}
	if result.Tasks[0].DependsOn == nil || result.Tasks[0].Resources == nil ||
		result.Tasks[0].Capabilities == nil {
		t.Fatalf("snapshot arrays must be non-nil: %#v", result.Tasks[0])
	}
}

func TestBuildWithTaskEntryProjectContextExposesDisplaySafeContext(t *testing.T) {
	graph := taskgraph.Graph{
		TaskGraphID: "graph", MissionID: "mission", Version: 1, Status: "active",
		Tasks: []taskgraph.Task{
			{TaskID: "inspect", Role: "worker", Status: "queued", ReadOnly: true, Acceptance: []string{"evidence"}},
		},
	}
	context := map[string]any{
		"source":      "aios-native-host",
		"readOnly":    true,
		"ruleFiles":   float64(1),
		"skillTitles": []any{"# Command Skill"},
	}
	result := BuildWithTaskEntryProjectContext(
		mission.Mission{MissionID: "mission"},
		graph,
		methodpack.Pack{MethodPackRef: "pack"},
		nil,
		nil,
		context,
		time.Date(2026, 8, 9, 0, 0, 0, 0, time.UTC),
	)
	if result.TaskEntryProjectContext["source"] != "aios-native-host" ||
		result.TaskEntryProjectContext["ruleFiles"] != float64(1) {
		t.Fatalf("unexpected task entry project context: %#v", result.TaskEntryProjectContext)
	}
	if result.Tasks[0].DependsOn == nil || result.Tasks[0].Resources == nil ||
		result.Tasks[0].Capabilities == nil {
		t.Fatalf("snapshot arrays must be non-nil: %#v", result.Tasks[0])
	}
	context["source"] = "mutated"
	if result.TaskEntryProjectContext["source"] != "aios-native-host" {
		t.Fatalf("snapshot must not retain caller-owned map: %#v", result.TaskEntryProjectContext)
	}
}

func TestBuildReportsScheduledExecutionState(t *testing.T) {
	graph := taskgraph.Graph{
		TaskGraphID: "graph", MissionID: "mission", Version: 1, Status: "active",
		Tasks: []taskgraph.Task{{TaskID: "inspect", Role: "worker", Status: "queued", ReadOnly: true, Acceptance: []string{"evidence"}}},
	}
	result := Build(
		mission.Mission{MissionID: "mission"},
		graph,
		methodpack.Pack{MethodPackRef: "pack"},
		[]scheduler.Task{{TaskGraphID: "graph", TaskID: "inspect", Status: scheduler.StatusExecuting}},
		[]taskrun.Run{{
			TaskRunID: "run-inspect", MissionID: "mission", TaskGraphID: "graph",
			TaskID: "inspect", Attempt: 1, Status: taskrun.StatusExecuting,
			WorkerRef: "worker-1", HostRef: "aios.native", LeaseID: "lease-1",
			InputSnapshotRef: "snapshot://inspect", CreatedAt: time.Now().UTC(),
		}},
		time.Time{},
	)
	if result.Stage != "executing" || result.ScheduleAction.Available || result.Tasks[0].Status != "executing" {
		t.Fatalf("unexpected scheduled snapshot: %#v", result)
	}
	if result.Version != "planner-snapshot.v2" || len(result.ExecutionBindings) != 1 ||
		result.ExecutionBindings[0].TaskRunID != "run-inspect" ||
		result.ExecutionBindings[0].HostRef != "aios.native" {
		t.Fatalf("unexpected execution bindings: %#v", result.ExecutionBindings)
	}
}
