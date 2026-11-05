package planner

import (
	"sort"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/scheduler"
	"github.com/ai-development-kernel/ai-development-kernel/taskgraph"
	"github.com/ai-development-kernel/ai-development-kernel/taskrun"
)

// ExecutionTimeline is a display-safe projection of durable TaskGraph,
// Scheduler, and TaskRun state. It never exposes workspace paths or commands.
type ExecutionTimeline struct {
	Version     string                   `json:"version"`
	GeneratedAt time.Time                `json:"generatedAt"`
	Items       []ExecutionTimelineEntry `json:"items"`
}

type ExecutionTimelineEntry struct {
	TaskID     string    `json:"taskId"`
	Role       string    `json:"role"`
	ReadOnly   bool      `json:"readOnly"`
	Status     string    `json:"status"`
	Attempt    int       `json:"attempt"`
	TaskRunID  string    `json:"taskRunId,omitempty"`
	WorkerRef  string    `json:"workerRef,omitempty"`
	HostRef    string    `json:"hostRef,omitempty"`
	UpdatedAt  time.Time `json:"updatedAt,omitempty"`
	LastLostAt time.Time `json:"lastLostAt,omitempty"`
}

func BuildExecutionTimeline(
	graph taskgraph.Graph,
	scheduled []scheduler.Task,
	runs []taskrun.Run,
	now time.Time,
) ExecutionTimeline {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	scheduledByTaskID := make(map[string]scheduler.Task, len(scheduled))
	for _, task := range scheduled {
		if task.TaskGraphID == graph.TaskGraphID {
			scheduledByTaskID[task.TaskID] = task
		}
	}
	latestRunByTaskID := make(map[string]taskrun.Run, len(runs))
	for _, run := range runs {
		if run.TaskGraphID != graph.TaskGraphID {
			continue
		}
		current, found := latestRunByTaskID[run.TaskID]
		if !found || run.Attempt > current.Attempt ||
			(run.Attempt == current.Attempt && run.UpdatedAt.After(current.UpdatedAt)) {
			latestRunByTaskID[run.TaskID] = run
		}
	}
	result := ExecutionTimeline{
		Version:     "execution-timeline.v1",
		GeneratedAt: now.UTC(),
		Items:       make([]ExecutionTimelineEntry, 0, len(graph.Tasks)),
	}
	for _, task := range graph.Tasks {
		entry := ExecutionTimelineEntry{
			TaskID:   task.TaskID,
			Role:     task.Role,
			ReadOnly: task.ReadOnly,
			Status:   task.Status,
		}
		if scheduledTask, found := scheduledByTaskID[task.TaskID]; found {
			entry.Status = string(scheduledTask.Status)
			entry.Attempt = scheduledTask.Attempt
			entry.TaskRunID = scheduledTask.TaskRunID
			entry.WorkerRef = scheduledTask.WorkerRef
			entry.UpdatedAt = scheduledTask.UpdatedAt
			entry.LastLostAt = scheduledTask.LastLostAt
		}
		if run, found := latestRunByTaskID[task.TaskID]; found {
			entry.Status = string(run.Status)
			entry.Attempt = run.Attempt
			entry.TaskRunID = run.TaskRunID
			entry.WorkerRef = run.WorkerRef
			entry.HostRef = run.HostRef
			entry.UpdatedAt = run.UpdatedAt
		}
		result.Items = append(result.Items, entry)
	}
	sort.SliceStable(result.Items, func(left, right int) bool {
		return result.Items[left].TaskID < result.Items[right].TaskID
	})
	return result
}
