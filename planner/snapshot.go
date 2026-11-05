// Package planner builds Host-ready task planning snapshots from Kernel truth.
// It does not schedule tasks or execute capabilities.
package planner

import (
	"strings"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/methodpack"
	"github.com/ai-development-kernel/ai-development-kernel/mission"
	"github.com/ai-development-kernel/ai-development-kernel/scheduler"
	"github.com/ai-development-kernel/ai-development-kernel/taskgraph"
	"github.com/ai-development-kernel/ai-development-kernel/taskrun"
)

type Action struct {
	Command              string `json:"command"`
	Available            bool   `json:"available"`
	ConfirmationRequired bool   `json:"confirmationRequired"`
	RiskLevel            string `json:"riskLevel"`
	Reason               string `json:"reason,omitempty"`
}

type Budget struct {
	DeclaredTaskCount   int `json:"declaredTaskCount"`
	UnboundedTaskCount  int `json:"unboundedTaskCount"`
	TotalTimeoutSeconds int `json:"totalTimeoutSeconds"`
	ReadOnlyTaskCount   int `json:"readOnlyTaskCount"`
}

type Task struct {
	TaskID         string               `json:"taskId"`
	Role           string               `json:"role"`
	ReadOnly       bool                 `json:"readOnly"`
	DependsOn      []string             `json:"dependsOn"`
	Resources      []taskgraph.Resource `json:"resources,omitempty"`
	Capabilities   []string             `json:"capabilities,omitempty"`
	TimeoutSeconds int                  `json:"timeoutSeconds,omitempty"`
	Acceptance     []string             `json:"acceptance"`
	Status         string               `json:"status"`
}

// ExecutionBinding is a display-safe link to Kernel-owned execution control
// state. It intentionally excludes local paths, command arguments, and
// workspace contents.
type ExecutionBinding struct {
	TaskID    string `json:"taskId"`
	TaskRunID string `json:"taskRunId"`
	Status    string `json:"status"`
	WorkerRef string `json:"workerRef"`
	HostRef   string `json:"hostRef,omitempty"`
	LeaseID   string `json:"leaseId,omitempty"`
}

type Snapshot struct {
	Version                 string             `json:"version"`
	GeneratedAt             time.Time          `json:"generatedAt"`
	Mission                 mission.Mission    `json:"mission"`
	TaskGraph               taskgraph.Graph    `json:"taskGraph"`
	MethodPack              methodpack.Pack    `json:"methodPack"`
	TaskEntryProjectContext map[string]any     `json:"taskEntryProjectContext,omitempty"`
	Stage                   string             `json:"stage"`
	Budget                  Budget             `json:"budget"`
	Tasks                   []Task             `json:"tasks"`
	ExecutionBindings       []ExecutionBinding `json:"executionBindings"`
	ScheduleAction          Action             `json:"scheduleAction"`
}

func Build(
	value mission.Mission,
	graph taskgraph.Graph,
	pack methodpack.Pack,
	scheduled []scheduler.Task,
	runs []taskrun.Run,
	now time.Time,
) Snapshot {
	return BuildWithTaskEntryProjectContext(value, graph, pack, scheduled, runs, nil, now)
}

func BuildWithTaskEntryProjectContext(
	value mission.Mission,
	graph taskgraph.Graph,
	pack methodpack.Pack,
	scheduled []scheduler.Task,
	runs []taskrun.Run,
	taskEntryProjectContext map[string]any,
	now time.Time,
) Snapshot {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	statusByTaskID := make(map[string]scheduler.Status, len(scheduled))
	for _, task := range scheduled {
		if task.TaskGraphID == graph.TaskGraphID {
			statusByTaskID[task.TaskID] = task.Status
		}
	}
	result := Snapshot{
		Version:                 "planner-snapshot.v2",
		GeneratedAt:             now.UTC(),
		Mission:                 value,
		TaskGraph:               graph,
		MethodPack:              pack,
		TaskEntryProjectContext: mapForSnapshot(taskEntryProjectContext),
		Tasks:                   make([]Task, 0, len(graph.Tasks)),
		ExecutionBindings:       executionBindingsForSnapshot(graph.TaskGraphID, runs),
	}
	for _, task := range graph.Tasks {
		result.Tasks = append(result.Tasks, Task{
			TaskID: task.TaskID, Role: task.Role, ReadOnly: task.ReadOnly,
			DependsOn:      stringsForSnapshot(task.DependsOn),
			Resources:      resourcesForSnapshot(task.Resources),
			Capabilities:   stringsForSnapshot(task.Capabilities),
			TimeoutSeconds: task.TimeoutSeconds,
			Acceptance:     stringsForSnapshot(task.Acceptance),
			Status:         taskStatus(task, statusByTaskID),
		})
		if task.TimeoutSeconds > 0 {
			result.Budget.DeclaredTaskCount++
			result.Budget.TotalTimeoutSeconds += task.TimeoutSeconds
		} else {
			result.Budget.UnboundedTaskCount++
		}
		if task.ReadOnly {
			result.Budget.ReadOnlyTaskCount++
		}
	}
	result.Stage, result.ScheduleAction = stage(graph, scheduled)
	return result
}

func mapForSnapshot(values map[string]any) map[string]any {
	if len(values) == 0 {
		return nil
	}
	result := make(map[string]any, len(values))
	for key, value := range values {
		result[key] = value
	}
	return result
}

func executionBindingsForSnapshot(graphID string, runs []taskrun.Run) []ExecutionBinding {
	result := make([]ExecutionBinding, 0, len(runs))
	for _, run := range runs {
		if run.TaskGraphID != graphID {
			continue
		}
		result = append(result, ExecutionBinding{
			TaskID:    run.TaskID,
			TaskRunID: run.TaskRunID,
			Status:    string(run.Status),
			WorkerRef: run.WorkerRef,
			HostRef:   run.HostRef,
			LeaseID:   run.LeaseID,
		})
	}
	return result
}

func stringsForSnapshot(values []string) []string {
	if len(values) == 0 {
		return []string{}
	}
	return append([]string(nil), values...)
}

func resourcesForSnapshot(values []taskgraph.Resource) []taskgraph.Resource {
	if len(values) == 0 {
		return []taskgraph.Resource{}
	}
	return append([]taskgraph.Resource(nil), values...)
}

func taskStatus(task taskgraph.Task, scheduled map[string]scheduler.Status) string {
	if status, found := scheduled[task.TaskID]; found {
		return string(status)
	}
	return task.Status
}

func stage(graph taskgraph.Graph, scheduled []scheduler.Task) (string, Action) {
	action := Action{
		Command:              "kernel.taskgraph.schedule.confirm",
		ConfirmationRequired: true,
		RiskLevel:            "L1",
	}
	if graph.Status != "active" {
		action.Reason = "TaskGraph is not active"
		return strings.ToLower(graph.Status), action
	}
	if len(scheduled) == 0 {
		action.Available = true
		return "ready_for_confirmation", action
	}
	allSucceeded := true
	active := false
	for _, task := range scheduled {
		if task.Status != scheduler.StatusSucceeded {
			allSucceeded = false
		}
		switch task.Status {
		case scheduler.StatusQueued, scheduler.StatusLeased, scheduler.StatusExecuting, scheduler.StatusLost:
			active = true
		}
	}
	if allSucceeded {
		action.Reason = "TaskGraph has already completed"
		return "completed", action
	}
	if active {
		action.Reason = "TaskGraph is already scheduled"
		return "executing", action
	}
	action.Reason = "TaskGraph is already scheduled"
	return "scheduled", action
}
