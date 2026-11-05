// Package mission owns the durable Mission aggregate and its append-only
// event log. Agent runtimes may propose work, but they do not own Mission
// state transitions.
package mission

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrMissionNotFound   = errors.New("Mission was not found")
	ErrInvalidMission    = errors.New("Mission is invalid")
	ErrInvalidTransition = errors.New("Mission status transition is invalid")
	ErrDuplicateEvent    = errors.New("Mission event already exists")
	ErrSequenceConflict  = errors.New("Mission event sequence conflict")
	ErrStateConflict     = errors.New("Mission shared state version conflict")
)

type Status string

const (
	StatusDraft           Status = "draft"
	StatusActive          Status = "active"
	StatusWaitingApproval Status = "waiting_approval"
	StatusReview          Status = "review"
	StatusCompleted       Status = "completed"
	StatusCancelled       Status = "cancelled"
	StatusFailed          Status = "failed"
)

type Mission struct {
	MissionID         string             `json:"missionId"`
	ProjectID         string             `json:"projectId"`
	Title             string             `json:"title"`
	Goal              string             `json:"goal,omitempty"`
	Status            Status             `json:"status"`
	PolicyRef         string             `json:"policyRef"`
	MethodPackRef     string             `json:"methodPackRef,omitempty"`
	Acceptance        []string           `json:"acceptance"`
	CreatedAt         time.Time          `json:"createdAt"`
	UpdatedAt         time.Time          `json:"updatedAt"`
	ConversationLinks []ConversationLink `json:"conversationLinks,omitempty"`
	TaskGraphIDs      []string           `json:"taskGraphIds,omitempty"`
	Version           uint64             `json:"version"`
}

type ConversationLink struct {
	ConversationLinkID string    `json:"conversationLinkId"`
	MissionID          string    `json:"missionId"`
	Channel            string    `json:"channel"`
	ConversationID     string    `json:"conversationId"`
	ActorRef           string    `json:"actorRef,omitempty"`
	CreatedAt          time.Time `json:"createdAt"`
}

type Event struct {
	EventID   string         `json:"eventId"`
	Sequence  uint64         `json:"sequence"`
	MissionID string         `json:"missionId"`
	Type      string         `json:"type"`
	At        time.Time      `json:"at"`
	Payload   map[string]any `json:"payload,omitempty"`
}

// ExecutionUpdate is a display-safe TaskRun lifecycle notification persisted
// in the owning Mission journal. It intentionally excludes workspace paths,
// command arguments, terminal output, TaskRun IDs, Worker IDs, and Host IDs.
type ExecutionUpdate struct {
	TaskGraphID string `json:"taskGraphId"`
	TaskID      string `json:"taskId"`
	Role        string `json:"role"`
	ReadOnly    bool   `json:"readOnly"`
	Status      string `json:"status"`
	Lifecycle   string `json:"lifecycle"`
	Attempt     int    `json:"attempt"`
}

// TaskEntryRequest is the durable, display-safe record of a user work request.
// It is not a TaskGraph and cannot authorize execution by itself.
type TaskEntryRequest struct {
	EntryID        string `json:"entryId"`
	Text           string `json:"text"`
	ConversationID string `json:"conversationId,omitempty"`
	ActorRef       string `json:"actorRef,omitempty"`
	ProjectContext map[string]any `json:"projectContext,omitempty"`
}

const (
	EventMissionCreated     = "mission.created"
	EventStatusChanged      = "mission.status_changed"
	EventConversationLinked = "mission.conversation_linked"
	EventTaskGraphLinked    = "mission.task_graph_linked"
	EventExecutionUpdated   = "taskrun.updated"
	EventTaskEntryRequested = "task_entry.requested"
)

func (m Mission) Validate() error {
	if strings.TrimSpace(m.MissionID) == "" || strings.TrimSpace(m.ProjectID) == "" ||
		strings.TrimSpace(m.Title) == "" || strings.TrimSpace(m.PolicyRef) == "" {
		return fmt.Errorf("%w: missionId, projectId, title and policyRef are required", ErrInvalidMission)
	}
	if !validStatus(m.Status) || len(m.Acceptance) == 0 || m.CreatedAt.IsZero() {
		return fmt.Errorf("%w: status, acceptance and createdAt are required", ErrInvalidMission)
	}
	for _, acceptance := range m.Acceptance {
		if strings.TrimSpace(acceptance) == "" {
			return fmt.Errorf("%w: acceptance cannot contain empty values", ErrInvalidMission)
		}
	}
	return nil
}

func validStatus(status Status) bool {
	switch status {
	case StatusDraft, StatusActive, StatusWaitingApproval, StatusReview,
		StatusCompleted, StatusCancelled, StatusFailed:
		return true
	default:
		return false
	}
}

func CanTransition(from, to Status) bool {
	if from == to {
		return true
	}
	switch from {
	case StatusDraft:
		return to == StatusActive || to == StatusCancelled
	case StatusActive:
		return to == StatusWaitingApproval || to == StatusReview || to == StatusCompleted ||
			to == StatusCancelled || to == StatusFailed
	case StatusWaitingApproval:
		return to == StatusActive || to == StatusReview || to == StatusCompleted ||
			to == StatusCancelled || to == StatusFailed
	case StatusReview:
		return to == StatusActive || to == StatusCompleted || to == StatusCancelled || to == StatusFailed
	default:
		return false
	}
}
