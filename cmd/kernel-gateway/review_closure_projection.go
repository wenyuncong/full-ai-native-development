package main

import (
	"net/http"
	"strings"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/review"
	"github.com/ai-development-kernel/ai-development-kernel/taskgraph"
	"github.com/ai-development-kernel/ai-development-kernel/taskrun"
)

type reviewClosureActionsProjection struct {
	Version       string                  `json:"version"`
	GeneratedAt   time.Time               `json:"generatedAt"`
	MissionID     string                  `json:"missionId"`
	TaskGraphID   string                  `json:"taskGraphId"`
	ReviewAction  reviewActionProjection  `json:"reviewAction"`
	ClosureAction closureActionProjection `json:"closureAction"`
}

type reviewActionProjection struct {
	Available              bool                            `json:"available"`
	Reason                 string                          `json:"reason,omitempty"`
	ReviewTaskID           string                          `json:"reviewTaskId,omitempty"`
	ReviewTaskRunID        string                          `json:"reviewTaskRunId,omitempty"`
	TargetTaskID           string                          `json:"targetTaskId,omitempty"`
	TargetTaskRunID        string                          `json:"targetTaskRunId,omitempty"`
	ReviewerRef            string                          `json:"reviewerRef,omitempty"`
	EvidenceStatus         string                          `json:"evidenceStatus"`
	MissingEvidence        []taskgraph.EvidenceRequirement `json:"missingEvidence,omitempty"`
	EvidenceBundleTemplate *review.Bundle                  `json:"evidenceBundleTemplate,omitempty"`
	Command                *nextRunnableCommand            `json:"command,omitempty"`
}

type closureActionProjection struct {
	Available        bool                 `json:"available"`
	Reason           string               `json:"reason,omitempty"`
	IntegratorTaskID string               `json:"integratorTaskId,omitempty"`
	IntegratorRunID  string               `json:"integratorTaskRunId,omitempty"`
	IntegratorRef    string               `json:"integratorRef,omitempty"`
	ReviewDecisionID string               `json:"reviewDecisionId,omitempty"`
	Command          *nextRunnableCommand `json:"command,omitempty"`
}

func buildReviewClosureActionsProjection(
	graph taskgraph.Graph,
	runs *taskrun.Store,
	reviews *review.Store,
	at time.Time,
) reviewClosureActionsProjection {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	runList := runs.List(graph.MissionID)
	bundles, decisions, closures := reviewRecordsWithCheckpointEvidence(reviews, runs, graph.MissionID)
	projection := reviewClosureActionsProjection{
		Version:     "review-closure-actions.v1",
		GeneratedAt: at.UTC(),
		MissionID:   graph.MissionID,
		TaskGraphID: graph.TaskGraphID,
		ReviewAction: reviewActionProjection{
			EvidenceStatus: "not_required",
		},
	}
	projection.ReviewAction = buildReviewActionProjection(graph, runList, bundles)
	projection.ClosureAction = buildClosureActionProjection(graph, runList, decisions, closures)
	return projection
}

func reviewRecordsWithCheckpointEvidence(
	reviews *review.Store,
	runs *taskrun.Store,
	missionID string,
) ([]review.Bundle, []review.Decision, []review.ClosureRecord) {
	bundles, decisions, closures := reviews.ListByMission(missionID)
	bundles = append(bundles, checkpointEvidenceBundles(runs, missionID)...)
	return bundles, decisions, closures
}

func buildReviewActionProjection(
	graph taskgraph.Graph,
	runs []taskrun.Run,
	bundles []review.Bundle,
) reviewActionProjection {
	reviewTask, found := firstTaskByRole(graph, "reviewer")
	if !found {
		return reviewActionProjection{
			Available: false, EvidenceStatus: "not_required",
			Reason: "TaskGraph has no reviewer task.",
		}
	}
	action := reviewActionProjection{
		ReviewTaskID:   reviewTask.TaskID,
		EvidenceStatus: "pending",
	}
	reviewRun, found := latestSucceededRunForTask(runs, graph.TaskGraphID, reviewTask.TaskID)
	if !found {
		action.Reason = "Reviewer TaskRun has not succeeded yet."
		return action
	}
	action.ReviewTaskRunID = reviewRun.TaskRunID
	action.ReviewerRef = reviewRun.WorkerRef
	targetTask, found := reviewTargetTask(graph, reviewTask)
	if !found {
		action.Reason = "Reviewer task has no declared dependency target."
		return action
	}
	action.TargetTaskID = targetTask.TaskID
	targetRun, found := latestSucceededRunForTask(runs, graph.TaskGraphID, targetTask.TaskID)
	if !found {
		action.Reason = "Review target TaskRun has not succeeded yet."
		return action
	}
	action.TargetTaskRunID = targetRun.TaskRunID
	items, missing := evidenceItemsForRequirements(bundles, graph.MissionID, targetRun.TaskRunID, reviewTask.EvidenceRequirements)
	action.MissingEvidence = missing
	if len(requiredEvidence(reviewTask.EvidenceRequirements)) == 0 {
		action.EvidenceStatus = "not_required"
	} else if len(missing) == 0 {
		action.EvidenceStatus = "complete"
	} else {
		action.EvidenceStatus = "pending"
	}
	if len(items) > 0 {
		action.EvidenceBundleTemplate = &review.Bundle{
			MissionID:  graph.MissionID,
			TaskRunID:  targetRun.TaskRunID,
			Status:     "complete",
			Items:      items,
			RecordedAt: time.Time{},
		}
	}
	action.Available = action.EvidenceStatus == "complete" || action.EvidenceStatus == "not_required"
	if action.Available {
		action.Command = &nextRunnableCommand{
			Command: "kernel.review.decision.record",
			Method:  http.MethodPost,
			Path:    "/v1/task-runs/" + reviewRun.TaskRunID + "/review-decisions",
		}
	} else {
		action.Reason = "Review decision requires a complete EvidenceBundle matching declared reviewer evidence requirements."
	}
	return action
}

func buildClosureActionProjection(
	graph taskgraph.Graph,
	runs []taskrun.Run,
	decisions []review.Decision,
	closures []review.ClosureRecord,
) closureActionProjection {
	integratorTask, found := firstTaskByRole(graph, "integrator")
	if !found {
		return closureActionProjection{Available: false, Reason: "TaskGraph has no integrator task."}
	}
	action := closureActionProjection{IntegratorTaskID: integratorTask.TaskID}
	integratorRun, found := latestSucceededRunForTask(runs, graph.TaskGraphID, integratorTask.TaskID)
	if !found {
		action.Reason = "Integrator TaskRun has not succeeded yet."
		return action
	}
	action.IntegratorRunID = integratorRun.TaskRunID
	action.IntegratorRef = integratorRun.WorkerRef
	reviewRun, found := closureReviewRun(runs, graph.TaskGraphID, integratorTask)
	if !found {
		action.Reason = "Integrator task has no succeeded reviewer dependency."
		return action
	}
	decision, found := latestAcceptedDecisionForReviewRun(decisions, reviewRun.TaskRunID)
	if !found {
		action.Reason = "Closure requires an accepted review decision."
		return action
	}
	action.ReviewDecisionID = decision.ReviewDecisionID
	if closureExists(closures, integratorRun.TaskRunID, decision.ReviewDecisionID) {
		action.Reason = "Closure record already exists for the accepted review decision."
		return action
	}
	action.Available = true
	action.Command = &nextRunnableCommand{
		Command: "kernel.integration.closure.record",
		Method:  http.MethodPost,
		Path:    "/v1/task-runs/" + integratorRun.TaskRunID + "/closure-records",
	}
	return action
}

func firstTaskByRole(graph taskgraph.Graph, role string) (taskgraph.Task, bool) {
	for _, task := range graph.Tasks {
		if task.Role == role {
			return task, true
		}
	}
	return taskgraph.Task{}, false
}

func reviewTargetTask(graph taskgraph.Graph, reviewTask taskgraph.Task) (taskgraph.Task, bool) {
	for _, dependency := range reviewTask.DependsOn {
		task, found := graphTask(graph, dependency)
		if found && task.Role == "worker" {
			return task, true
		}
	}
	return taskgraph.Task{}, false
}

func closureReviewRun(runs []taskrun.Run, taskGraphID string, integratorTask taskgraph.Task) (taskrun.Run, bool) {
	for _, dependency := range integratorTask.DependsOn {
		if run, found := latestSucceededRunForTask(runs, taskGraphID, dependency); found {
			return run, true
		}
	}
	return taskrun.Run{}, false
}

func evidenceItemsForRequirements(
	bundles []review.Bundle,
	missionID, taskRunID string,
	requirements []taskgraph.EvidenceRequirement,
) ([]review.EvidenceItem, []taskgraph.EvidenceRequirement) {
	items := make([]review.EvidenceItem, 0)
	missing := make([]taskgraph.EvidenceRequirement, 0)
	for _, requirement := range requirements {
		if !requirement.Required {
			continue
		}
		item, found := evidenceItemForRequirement(bundles, missionID, taskRunID, requirement)
		if !found {
			missing = append(missing, requirement)
			continue
		}
		item.Required = true
		items = append(items, item)
	}
	return items, missing
}

func evidenceItemForRequirement(
	bundles []review.Bundle,
	missionID, taskRunID string,
	requirement taskgraph.EvidenceRequirement,
) (review.EvidenceItem, bool) {
	for index := len(bundles) - 1; index >= 0; index-- {
		bundle := bundles[index]
		if bundle.MissionID != missionID || bundle.TaskRunID != taskRunID ||
			bundle.Status != "complete" {
			continue
		}
		for _, item := range bundle.Items {
			if item.EvidenceID == requirement.EvidenceID && item.Kind == requirement.Kind &&
				strings.TrimSpace(item.Reference) != "" {
				return item, true
			}
		}
	}
	return review.EvidenceItem{}, false
}

func latestAcceptedDecisionForReviewRun(decisions []review.Decision, reviewTaskRunID string) (review.Decision, bool) {
	var result review.Decision
	found := false
	for _, decision := range decisions {
		if decision.ReviewTaskRunID != reviewTaskRunID || decision.Status != "accepted" {
			continue
		}
		if !found || decision.RecordedAt.After(result.RecordedAt) {
			result = decision
			found = true
		}
	}
	return result, found
}

func closureExists(closures []review.ClosureRecord, integratorRunID, reviewDecisionID string) bool {
	for _, closure := range closures {
		if closure.IntegratorTaskRunID == integratorRunID &&
			closure.ReviewDecisionID == reviewDecisionID {
			return true
		}
	}
	return false
}
