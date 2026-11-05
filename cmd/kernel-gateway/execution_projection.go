package main

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/review"
	"github.com/ai-development-kernel/ai-development-kernel/scheduler"
	"github.com/ai-development-kernel/ai-development-kernel/taskgraph"
	"github.com/ai-development-kernel/ai-development-kernel/taskrun"
)

type nextRunnableExecutionProjection struct {
	Available       bool                  `json:"available"`
	Reason          string                `json:"reason,omitempty"`
	MissionID       string                `json:"missionId,omitempty"`
	TaskGraphID     string                `json:"taskGraphId,omitempty"`
	TaskID          string                `json:"taskId,omitempty"`
	Role            string                `json:"role,omitempty"`
	Status          string                `json:"status,omitempty"`
	Attempt         int                   `json:"attempt,omitempty"`
	ReadOnly        bool                  `json:"readOnly"`
	WriteEligible   bool                  `json:"writeEligible"`
	Capabilities    []string              `json:"capabilities,omitempty"`
	Resources       []taskgraph.Resource  `json:"resources,omitempty"`
	Gates           nextRunnableGates     `json:"gates"`
	Evidence        []review.EvidenceItem `json:"evidence,omitempty"`
	RequiredActions []nextRunnableAction  `json:"requiredActions,omitempty"`
	Command         *nextRunnableCommand  `json:"command,omitempty"`
	UpdatedAt       time.Time             `json:"updatedAt,omitempty"`
}

type nextRunnableGates struct {
	ApprovalRequired bool   `json:"approvalRequired"`
	ApprovalStatus   string `json:"approvalStatus"`
	LeaseRequired    bool   `json:"leaseRequired"`
	LeaseStatus      string `json:"leaseStatus"`
	EvidenceRequired bool   `json:"evidenceRequired"`
	EvidenceStatus   string `json:"evidenceStatus"`
	CanStart         bool   `json:"canStart"`
}

type nextRunnableAction struct {
	Command string `json:"command"`
	Method  string `json:"method"`
	Path    string `json:"path"`
	Reason  string `json:"reason"`
}

type nextRunnableCommand struct {
	Command string `json:"command"`
	Method  string `json:"method"`
	Path    string `json:"path"`
}

func buildNextRunnableExecutionProjection(
	graph taskgraph.Graph,
	scheduled []scheduler.Task,
	runs *taskrun.Store,
	reviews *review.Store,
	at time.Time,
) (nextRunnableExecutionProjection, error) {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	for _, scheduledTask := range scheduled {
		if scheduledTask.TaskGraphID != graph.TaskGraphID || scheduledTask.ReadOnly ||
			!scheduledTask.WriteEligible ||
			(scheduledTask.Status != scheduler.StatusQueued &&
				scheduledTask.Status != scheduler.StatusLost &&
				scheduledTask.Status != scheduler.StatusLeased) ||
			!scheduledDependenciesSucceeded(scheduled, scheduledTask) {
			continue
		}
		task, found := graphTask(graph, scheduledTask.TaskID)
		if !found {
			return nextRunnableExecutionProjection{}, fmt.Errorf("scheduled task %q is not declared by TaskGraph", scheduledTask.TaskID)
		}
		projection := nextRunnableExecutionProjection{
			Available:     true,
			MissionID:     graph.MissionID,
			TaskGraphID:   graph.TaskGraphID,
			TaskID:        task.TaskID,
			Role:          task.Role,
			Status:        string(scheduledTask.Status),
			Attempt:       scheduledTask.Attempt,
			ReadOnly:      task.ReadOnly,
			WriteEligible: !task.ReadOnly,
			Capabilities:  append([]string(nil), task.Capabilities...),
			Resources:     append([]taskgraph.Resource(nil), task.Resources...),
			UpdatedAt:     scheduledTask.UpdatedAt,
		}
		projection.Gates.ApprovalRequired = task.ConfirmationRequired
		projection.Gates.ApprovalStatus = "not_required"
		projection.Gates.LeaseRequired = len(task.Resources) > 0
		projection.Gates.LeaseStatus = "not_required"
		projection.Gates.EvidenceRequired = len(requiredEvidence(task.EvidenceRequirements)) > 0
		projection.Gates.EvidenceStatus = "not_required"
		if projection.Gates.ApprovalRequired {
			projection.Gates.ApprovalStatus = "missing_taskrun"
		}
		if projection.Gates.LeaseRequired {
			projection.Gates.LeaseStatus = "missing_taskrun"
		}
		if projection.Gates.EvidenceRequired {
			projection.Gates.EvidenceStatus = "pending"
		}
		if scheduledTask.TaskRunID == "" {
			if latestRun, found := latestTaskRunForTask(
				runs.List(graph.MissionID), graph.TaskGraphID, task.TaskID); found {
				scheduledTask.TaskRunID = latestRun.TaskRunID
			}
		}
		if scheduledTask.TaskRunID == "" {
			projection.RequiredActions = append(projection.RequiredActions, nextRunnableAction{
				Command: "kernel.taskrun.create",
				Method:  http.MethodPost,
				Path:    "/v1/task-runs",
				Reason:  "Create a durable TaskRun before approval, lease, or execution gates can be evaluated.",
			})
			return projection, nil
		}
		run, err := runs.Find(scheduledTask.TaskRunID)
		if err != nil {
			projection.Available = false
			projection.Reason = "Scheduled task references a TaskRun that is not recoverable."
			return projection, nil
		}
		projection.Attempt = run.Attempt
		projection.Status = string(run.Status)
		if projection.Gates.ApprovalRequired {
			projection.Gates.ApprovalStatus = approvalGateStatus(runs.Approvals(run.TaskRunID), at)
			if projection.Gates.ApprovalStatus != "approved" {
				projection.RequiredActions = append(projection.RequiredActions, nextRunnableAction{
					Command: "kernel.taskrun.approval.request",
					Method:  http.MethodPost,
					Path:    "/v1/task-runs/" + run.TaskRunID + "/approvals",
					Reason:  "Write execution requires an explicit approved Kernel approval record.",
				})
			}
		}
		if projection.Gates.LeaseRequired {
			leases, err := runs.Leases(run.TaskRunID, at)
			if err != nil {
				return nextRunnableExecutionProjection{}, err
			}
			projection.Gates.LeaseStatus = leaseGateStatus(leases, task.Resources)
			if projection.Gates.LeaseStatus != "active" {
				projection.RequiredActions = append(projection.RequiredActions, nextRunnableAction{
					Command: "kernel.taskrun.lease.acquire",
					Method:  http.MethodPost,
					Path:    "/v1/task-runs/" + run.TaskRunID + "/leases",
					Reason:  "Write execution requires active leases for every declared resource.",
				})
			}
		}
		if projection.Gates.EvidenceRequired {
			projection.Evidence = completedEvidenceForTask(reviews, graph.MissionID, run.TaskRunID, task.EvidenceRequirements)
			projection.Gates.EvidenceStatus = evidenceGateStatus(task.EvidenceRequirements, projection.Evidence)
		}
		projection.Gates.CanStart = runStartReady(run, task, projection.Gates)
		if projection.Gates.CanStart {
			projection.Command = &nextRunnableCommand{
				Command: "kernel.taskrun.start",
				Method:  http.MethodPost,
				Path:    "/v1/task-runs/" + run.TaskRunID + "/start",
			}
		}
		return projection, nil
	}
	return nextRunnableExecutionProjection{
		Available: false,
		Reason:    "No non-read-only scheduled task is ready for Kernel-governed execution.",
	}, nil
}

func scheduledDependenciesSucceeded(tasks []scheduler.Task, task scheduler.Task) bool {
	for _, dependency := range task.DependsOn {
		matched := false
		for _, value := range tasks {
			if value.MissionID == task.MissionID && value.TaskGraphID == task.TaskGraphID &&
				value.TaskID == dependency && value.Status == scheduler.StatusSucceeded {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

func latestTaskRunForTask(runs []taskrun.Run, taskGraphID, taskID string) (taskrun.Run, bool) {
	var result taskrun.Run
	found := false
	for _, run := range runs {
		if run.TaskGraphID != taskGraphID || run.TaskID != taskID {
			continue
		}
		if !found || run.CreatedAt.After(result.CreatedAt) ||
			(run.CreatedAt.Equal(result.CreatedAt) && run.Attempt > result.Attempt) {
			result = run
			found = true
		}
	}
	return result, found
}

func latestSucceededRunForTask(runs []taskrun.Run, taskGraphID, taskID string) (taskrun.Run, bool) {
	var result taskrun.Run
	found := false
	for _, run := range runs {
		if run.TaskGraphID != taskGraphID || run.TaskID != taskID ||
			run.Status != taskrun.StatusSucceeded {
			continue
		}
		if !found || run.UpdatedAt.After(result.UpdatedAt) ||
			(run.UpdatedAt.Equal(result.UpdatedAt) && run.Attempt > result.Attempt) {
			result = run
			found = true
		}
	}
	return result, found
}

func requiredEvidence(requirements []taskgraph.EvidenceRequirement) []taskgraph.EvidenceRequirement {
	result := make([]taskgraph.EvidenceRequirement, 0)
	for _, requirement := range requirements {
		if requirement.Required {
			result = append(result, requirement)
		}
	}
	return result
}

func approvalGateStatus(approvals []taskrun.Approval, at time.Time) string {
	status := "missing"
	for _, approval := range approvals {
		if approval.Status == "approved" && approval.ExpiresAt.After(at) {
			return "approved"
		}
		if approval.Status == "requested" && approval.ExpiresAt.After(at) {
			status = "requested"
		} else if approval.Status == "rejected" {
			status = "rejected"
		} else if approval.Status == "expired" || !approval.ExpiresAt.After(at) {
			status = "expired"
		}
	}
	return status
}

func leaseGateStatus(leases []taskrun.Lease, resources []taskgraph.Resource) string {
	for _, resource := range resources {
		matched := false
		for _, lease := range leases {
			if lease.Status == "active" && lease.Resource.Kind == resource.Kind && lease.Mode == resource.Mode {
				matched = true
				break
			}
		}
		if !matched {
			return "missing"
		}
	}
	return "active"
}

func completedEvidenceForTask(
	store *review.Store,
	missionID, taskRunID string,
	requirements []taskgraph.EvidenceRequirement,
) []review.EvidenceItem {
	required := requiredEvidence(requirements)
	if len(required) == 0 {
		return nil
	}
	bundles, _, _ := store.ListByMission(missionID)
	result := make([]review.EvidenceItem, 0)
	for _, bundle := range bundles {
		if bundle.TaskRunID != taskRunID || bundle.Status != "complete" {
			continue
		}
		for _, item := range bundle.Items {
			for _, requirement := range required {
				if item.EvidenceID == requirement.EvidenceID && item.Kind == requirement.Kind &&
					strings.TrimSpace(item.Reference) != "" {
					result = append(result, item)
				}
			}
		}
	}
	return result
}

func evidenceGateStatus(requirements []taskgraph.EvidenceRequirement, items []review.EvidenceItem) string {
	for _, requirement := range requirements {
		if !requirement.Required {
			continue
		}
		matched := false
		for _, item := range items {
			if item.EvidenceID == requirement.EvidenceID && item.Kind == requirement.Kind &&
				strings.TrimSpace(item.Reference) != "" {
				matched = true
				break
			}
		}
		if !matched {
			return "pending"
		}
	}
	return "complete"
}

func runStartReady(run taskrun.Run, task taskgraph.Task, gates nextRunnableGates) bool {
	if run.Status != taskrun.StatusCreated && run.Status != taskrun.StatusLeased &&
		run.Status != taskrun.StatusCheckpointed {
		return false
	}
	if task.ConfirmationRequired && gates.ApprovalStatus != "approved" {
		return false
	}
	if len(task.Resources) > 0 && gates.LeaseStatus != "active" {
		return false
	}
	return true
}
