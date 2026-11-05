// Package scheduler owns durable dependency readiness and Worker claims.
// It does not perform agent reasoning, execute capabilities, or own effects.
package scheduler

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrNoReadyTask        = errors.New("no ready TaskGraph task is available")
	ErrNotFound           = errors.New("scheduled task was not found")
	ErrNotHolder          = errors.New("scheduled task holder does not match")
	ErrNotCoordinator     = errors.New("scheduler node does not own the coordination lease")
	ErrInvalidCoordinator = errors.New("scheduler coordinator requires node ID and positive lease duration")
)

type Status string

const (
	StatusQueued    Status = "queued"
	StatusPaused    Status = "paused"
	StatusLeased    Status = "leased"
	StatusExecuting Status = "executing"
	StatusSucceeded Status = "succeeded"
	StatusFailed    Status = "failed"
	StatusCancelled Status = "cancelled"
	StatusLost      Status = "lost"
)

type Task struct {
	MissionID      string    `json:"missionId"`
	TaskGraphID    string    `json:"taskGraphId"`
	TaskID         string    `json:"taskId"`
	DependsOn      []string  `json:"dependsOn"`
	ReadOnly       bool      `json:"readOnly"`
	WriteEligible  bool      `json:"writeEligible,omitempty"`
	TimeoutSeconds int       `json:"timeoutSeconds,omitempty"`
	Status         Status    `json:"status"`
	Attempt        int       `json:"attempt"`
	TaskRunID      string    `json:"taskRunId,omitempty"`
	WorkerRef      string    `json:"workerRef,omitempty"`
	LeaseID        string    `json:"leaseId,omitempty"`
	LeaseExpiresAt time.Time `json:"leaseExpiresAt,omitempty"`
	DeadlineAt     time.Time `json:"deadlineAt,omitempty"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
	LastLostAt     time.Time `json:"lastLostAt,omitempty"`
}

type Candidate struct {
	MissionID      string
	TaskGraphID    string
	TaskID         string
	DependsOn      []string
	ReadOnly       bool
	WriteEligible  bool
	TimeoutSeconds int
}

// Ownership is a fencing record for Scheduler control-state transitions. It
// never grants an Agent or Worker authority to execute external capabilities.
type Ownership struct {
	NodeID    string    `json:"nodeId"`
	Epoch     int64     `json:"epoch"`
	ExpiresAt time.Time `json:"expiresAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func (o Ownership) Active(at time.Time) bool {
	return strings.TrimSpace(o.NodeID) != "" && !o.ExpiresAt.IsZero() && o.ExpiresAt.After(at)
}

func (o Ownership) Validate() error {
	if strings.TrimSpace(o.NodeID) == "" || o.Epoch < 1 || o.ExpiresAt.IsZero() || o.UpdatedAt.IsZero() {
		return errors.New("scheduler ownership fields are incomplete")
	}
	if !o.ExpiresAt.After(o.UpdatedAt) {
		return errors.New("scheduler ownership expiry must be after update")
	}
	return nil
}

func (t Task) Key() string {
	return t.MissionID + "/" + t.TaskGraphID + "/" + t.TaskID
}

func (t Task) Validate() error {
	if strings.TrimSpace(t.MissionID) == "" || strings.TrimSpace(t.TaskGraphID) == "" ||
		strings.TrimSpace(t.TaskID) == "" || t.Attempt < 0 || t.TimeoutSeconds < 0 ||
		t.CreatedAt.IsZero() || t.UpdatedAt.IsZero() {
		return errors.New("scheduled task fields are incomplete")
	}
	switch t.Status {
	case StatusQueued, StatusPaused, StatusLeased, StatusExecuting, StatusSucceeded, StatusFailed, StatusCancelled, StatusLost:
	default:
		return fmt.Errorf("unsupported scheduled task status %q", t.Status)
	}
	if (t.Status == StatusLeased || t.Status == StatusExecuting) &&
		(strings.TrimSpace(t.TaskRunID) == "" || strings.TrimSpace(t.WorkerRef) == "" ||
			strings.TrimSpace(t.LeaseID) == "" || t.LeaseExpiresAt.IsZero()) {
		return errors.New("leased scheduled task requires run, worker, lease, and expiry")
	}
	return nil
}
