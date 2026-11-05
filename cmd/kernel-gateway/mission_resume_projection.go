package main

import (
	"encoding/json"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/mission"
	"github.com/ai-development-kernel/ai-development-kernel/projectmodel"
	"github.com/ai-development-kernel/ai-development-kernel/review"
	"github.com/ai-development-kernel/ai-development-kernel/taskgraph"
	"github.com/ai-development-kernel/ai-development-kernel/taskrun"
)

type missionResumeProjection struct {
	Version      string                    `json:"version"`
	GeneratedAt  time.Time                 `json:"generatedAt"`
	Project      projectResumeProjection   `json:"project"`
	Mission      mission.Mission           `json:"mission"`
	Conversation taskEntryResumeProjection `json:"conversation"`
	Review       reviewResumeProjection    `json:"review"`
	Closure      closureResumeProjection   `json:"closure"`
}

type projectResumeProjection struct {
	ProjectID         string    `json:"projectId"`
	Name              string    `json:"name,omitempty"`
	Summary           string    `json:"summary,omitempty"`
	RepositoryRoot    string    `json:"repositoryRoot,omitempty"`
	UpdatedAt         time.Time `json:"updatedAt,omitempty"`
	TaskCount         int       `json:"taskCount"`
	ConversationCount int       `json:"conversationCount"`
	MissionCount      int       `json:"missionCount"`
	TaskEntryCount    int       `json:"taskEntryCount"`
}

type taskEntryResumeProjection struct {
	EntryID        string         `json:"entryId,omitempty"`
	Text           string         `json:"text,omitempty"`
	ConversationID string         `json:"conversationId,omitempty"`
	ActorRef       string         `json:"actorRef,omitempty"`
	ProjectContext map[string]any `json:"projectContext,omitempty"`
	RecordedAt     time.Time      `json:"recordedAt,omitempty"`
}

type reviewResumeProjection struct {
	EvidenceBundleCount int    `json:"evidenceBundleCount"`
	ReviewDecisionCount int    `json:"reviewDecisionCount"`
	ClosureRecordCount  int    `json:"closureRecordCount"`
	LatestDecisionID    string `json:"latestDecisionId,omitempty"`
	LatestClosureID     string `json:"latestClosureId,omitempty"`
}

type closureResumeProjection struct {
	ReviewAction  reviewActionProjection  `json:"reviewAction"`
	ClosureAction closureActionProjection `json:"closureAction"`
}

func buildMissionResumeProjection(
	projectSnapshot projectmodel.Snapshot,
	missionValue mission.Mission,
	events []mission.Event,
	graphs []taskgraph.Graph,
	allMissions []mission.Mission,
	bundles []review.Bundle,
	decisions []review.Decision,
	closures []review.ClosureRecord,
	runs *taskrun.Store,
	at time.Time,
) missionResumeProjection {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	var taskGraph taskgraph.Graph
	if len(graphs) > 0 {
		taskGraph = graphs[0]
	}
	entry := latestTaskEntryFromEvents(events)
	taskEntryCount := 0
	for _, event := range events {
		if event.Type == mission.EventTaskEntryRequested {
			taskEntryCount++
		}
	}
	return missionResumeProjection{
		Version:     "mission-resume-projection.v1",
		GeneratedAt: at.UTC(),
		Project: projectResumeProjection{
			ProjectID:         projectSnapshot.Map.ProjectID,
			Name:              projectSnapshot.Map.Name,
			Summary:           projectSnapshot.Map.Summary,
			RepositoryRoot:    projectSnapshot.Map.RepositoryRoot,
			UpdatedAt:         projectSnapshot.Map.UpdatedAt,
			TaskCount:         len(projectSnapshot.Map.Tasks),
			ConversationCount: len(missionValue.ConversationLinks),
			MissionCount:      len(allMissions),
			TaskEntryCount:    taskEntryCount,
		},
		Mission:      missionValue,
		Conversation: latestConversationResumeProjection(missionValue, entry),
		Review: reviewResumeProjection{
			EvidenceBundleCount: len(bundles),
			ReviewDecisionCount: len(decisions),
			ClosureRecordCount:  len(closures),
			LatestDecisionID:    latestReviewDecisionID(decisions),
			LatestClosureID:     latestClosureRecordID(closures),
		},
		Closure: closureResumeProjection{
			ReviewAction:  buildReviewActionProjectionForResume(taskGraph, runs, bundles),
			ClosureAction: buildClosureActionProjectionForResume(taskGraph, runs, decisions, closures),
		},
	}
}

func latestTaskEntryFromEvents(events []mission.Event) mission.TaskEntryRequest {
	for index := len(events) - 1; index >= 0; index-- {
		if events[index].Type != mission.EventTaskEntryRequested {
			continue
		}
		raw, _ := json.Marshal(events[index].Payload["entry"])
		var entry mission.TaskEntryRequest
		_ = json.Unmarshal(raw, &entry)
		return entry
	}
	return mission.TaskEntryRequest{}
}

func latestReviewDecisionID(decisions []review.Decision) string {
	if len(decisions) == 0 {
		return ""
	}
	latest := decisions[len(decisions)-1]
	for _, decision := range decisions[:len(decisions)-1] {
		if decision.RecordedAt.After(latest.RecordedAt) {
			latest = decision
		}
	}
	return latest.ReviewDecisionID
}

func latestClosureRecordID(closures []review.ClosureRecord) string {
	if len(closures) == 0 {
		return ""
	}
	latest := closures[len(closures)-1]
	for _, closure := range closures[:len(closures)-1] {
		if closure.RecordedAt.After(latest.RecordedAt) {
			latest = closure
		}
	}
	return latest.ClosureRecordID
}

func latestConversationResumeProjection(missionValue mission.Mission, entry mission.TaskEntryRequest) taskEntryResumeProjection {
	if len(missionValue.ConversationLinks) == 0 {
		return taskEntryResumeProjection{
			EntryID:        entry.EntryID,
			Text:           entry.Text,
			ConversationID: entry.ConversationID,
			ActorRef:       entry.ActorRef,
			ProjectContext: entry.ProjectContext,
		}
	}
	latest := missionValue.ConversationLinks[len(missionValue.ConversationLinks)-1]
	return taskEntryResumeProjection{
		EntryID:        entry.EntryID,
		Text:           entry.Text,
		ConversationID: latest.ConversationID,
		ActorRef:       latest.ActorRef,
		ProjectContext: entry.ProjectContext,
		RecordedAt:     latest.CreatedAt,
	}
}

func buildReviewActionProjectionForResume(
	graph taskgraph.Graph,
	runs *taskrun.Store,
	bundles []review.Bundle,
) reviewActionProjection {
	if graph.TaskGraphID == "" {
		return reviewActionProjection{Available: false, EvidenceStatus: "not_required", Reason: "Mission has no linked TaskGraph."}
	}
	return buildReviewActionProjection(graph, runs.List(graph.MissionID), bundles)
}

func buildClosureActionProjectionForResume(
	graph taskgraph.Graph,
	runs *taskrun.Store,
	decisions []review.Decision,
	closures []review.ClosureRecord,
) closureActionProjection {
	if graph.TaskGraphID == "" {
		return closureActionProjection{Available: false, Reason: "Mission has no linked TaskGraph."}
	}
	return buildClosureActionProjection(graph, runs.List(graph.MissionID), decisions, closures)
}
