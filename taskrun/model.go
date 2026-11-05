// Package taskrun owns durable execution-control records. It never performs
// agent reasoning, model inference, scheduling, or capability execution.
package taskrun

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrNotFound                  = errors.New("TaskRun was not found")
	ErrInvalidTransition         = errors.New("TaskRun status transition is invalid")
	ErrApprovalRequired          = errors.New("approved confirmation is required before execution")
	ErrInvalidRecord             = errors.New("TaskRun record is invalid")
	ErrLeaseConflict             = errors.New("resource lease conflicts with an active holder")
	ErrUnreconciledEffect        = errors.New("TaskRun has an unreconciled external effect")
	ErrEffectIdempotencyConflict = errors.New("external effect idempotency key already belongs to another TaskRun")
	ErrCompensationRequired      = errors.New("accepted external effect requires a compensation request")
)

type Status string

const (
	StatusCreated      Status = "created"
	StatusLeased       Status = "leased"
	StatusExecuting    Status = "executing"
	StatusCheckpointed Status = "checkpointed"
	StatusSucceeded    Status = "succeeded"
	StatusFailed       Status = "failed"
	StatusCancelled    Status = "cancelled"
	StatusLost         Status = "lost"
)

type Run struct {
	TaskRunID            string    `json:"taskRunId"`
	MissionID            string    `json:"missionId"`
	TaskGraphID          string    `json:"taskGraphId"`
	TaskID               string    `json:"taskId"`
	Attempt              int       `json:"attempt"`
	Status               Status    `json:"status"`
	WorkerRef            string    `json:"workerRef"`
	HostRef              string    `json:"hostRef,omitempty"`
	InputSnapshotRef     string    `json:"inputSnapshotRef"`
	LeaseID              string    `json:"leaseId,omitempty"`
	PauseRequestedAt     time.Time `json:"pauseRequestedAt,omitempty"`
	PauseAcknowledgedAt  time.Time `json:"pauseAcknowledgedAt,omitempty"`
	CancelRequestedAt    time.Time `json:"cancelRequestedAt,omitempty"`
	CancelAcknowledgedAt time.Time `json:"cancelAcknowledgedAt,omitempty"`
	CreatedAt            time.Time `json:"createdAt"`
	UpdatedAt            time.Time `json:"updatedAt"`
}

type Approval struct {
	ApprovalID          string    `json:"approvalId"`
	MissionID           string    `json:"missionId"`
	TaskRunID           string    `json:"taskRunId"`
	Status              string    `json:"status"`
	RiskReason          string    `json:"riskReason"`
	RequestedAt         time.Time `json:"requestedAt"`
	ExpiresAt           time.Time `json:"expiresAt"`
	DecidedAt           time.Time `json:"decidedAt,omitempty"`
	ApproverRef         string    `json:"approverRef,omitempty"`
	DecisionEvidenceRef string    `json:"decisionEvidenceRef,omitempty"`
}

type Checkpoint struct {
	CheckpointID     string    `json:"checkpointId"`
	TaskRunID        string    `json:"taskRunId"`
	Sequence         int       `json:"sequence"`
	Status           string    `json:"status"`
	InputSnapshotRef string    `json:"inputSnapshotRef"`
	StateRef         string    `json:"stateRef,omitempty"`
	ArtifactRefs     []string  `json:"artifactRefs,omitempty"`
	RecordedAt       time.Time `json:"recordedAt"`
}

type EffectReceipt struct {
	EffectReceiptID           string    `json:"effectReceiptId"`
	TaskRunID                 string    `json:"taskRunId"`
	IdempotencyKey            string    `json:"idempotencyKey"`
	Capability                string    `json:"capability"`
	TargetReference           string    `json:"targetReference,omitempty"`
	Status                    string    `json:"status"`
	ResultHash                string    `json:"resultHash,omitempty"`
	ReconciliationTaskID      string    `json:"reconciliationTaskId,omitempty"`
	ReconcilerRef             string    `json:"reconcilerRef,omitempty"`
	ReconciliationEvidenceRef string    `json:"reconciliationEvidenceRef,omitempty"`
	ReconciledAt              time.Time `json:"reconciledAt,omitempty"`
	RecordedAt                time.Time `json:"recordedAt"`
}

// CompensationRequest is durable control state for a Worker-owned reverse
// effect. Kernel records admission and evidence; it never performs the effect.
type CompensationRequest struct {
	CompensationRequestID       string    `json:"compensationRequestId"`
	EffectReceiptID             string    `json:"effectReceiptId"`
	CompensationTaskRunID       string    `json:"compensationTaskRunId"`
	CompensationCapability      string    `json:"compensationCapability"`
	Status                      string    `json:"status"`
	Reason                      string    `json:"reason"`
	RequestedBy                 string    `json:"requestedBy"`
	RequestEvidenceRef          string    `json:"requestEvidenceRef"`
	CompensationEffectReceiptID string    `json:"compensationEffectReceiptId,omitempty"`
	AcknowledgedBy              string    `json:"acknowledgedBy,omitempty"`
	AcknowledgementEvidenceRef  string    `json:"acknowledgementEvidenceRef,omitempty"`
	RequestedAt                 time.Time `json:"requestedAt"`
	AcknowledgedAt              time.Time `json:"acknowledgedAt,omitempty"`
}

type LeaseResource struct {
	Kind      string `json:"kind"`
	Reference string `json:"reference"`
}

type Lease struct {
	LeaseID    string        `json:"leaseId"`
	TaskRunID  string        `json:"taskRunId"`
	Resource   LeaseResource `json:"resource"`
	HolderRef  string        `json:"holderRef"`
	Mode       string        `json:"mode"`
	Status     string        `json:"status"`
	IssuedAt   time.Time     `json:"issuedAt"`
	ExpiresAt  time.Time     `json:"expiresAt"`
	ReleasedAt time.Time     `json:"releasedAt,omitempty"`
}

func (r Run) Validate() error {
	if strings.TrimSpace(r.TaskRunID) == "" || strings.TrimSpace(r.MissionID) == "" ||
		strings.TrimSpace(r.TaskGraphID) == "" || strings.TrimSpace(r.TaskID) == "" ||
		strings.TrimSpace(r.WorkerRef) == "" || strings.TrimSpace(r.InputSnapshotRef) == "" {
		return fmt.Errorf("%w: taskRunId, Mission, TaskGraph, task, worker, and snapshot are required", ErrInvalidRecord)
	}
	if r.Attempt < 1 || !validStatus(r.Status) || r.CreatedAt.IsZero() {
		return fmt.Errorf("%w: attempt, status, and createdAt are required", ErrInvalidRecord)
	}
	return nil
}

func validStatus(value Status) bool {
	switch value {
	case StatusCreated, StatusLeased, StatusExecuting, StatusCheckpointed, StatusSucceeded, StatusFailed, StatusCancelled, StatusLost:
		return true
	default:
		return false
	}
}

func canTransition(from, to Status) bool {
	if from == to {
		return true
	}
	switch from {
	case StatusCreated:
		return to == StatusLeased || to == StatusExecuting || to == StatusCancelled
	case StatusLeased:
		return to == StatusExecuting || to == StatusCancelled || to == StatusLost
	case StatusExecuting:
		return to == StatusCheckpointed || to == StatusSucceeded || to == StatusFailed || to == StatusCancelled || to == StatusLost
	case StatusCheckpointed:
		return to == StatusExecuting || to == StatusSucceeded || to == StatusFailed || to == StatusCancelled || to == StatusLost
	default:
		return false
	}
}

func (r Run) PauseRequested() bool {
	return !r.PauseRequestedAt.IsZero() && r.PauseAcknowledgedAt.IsZero()
}

func (r Run) CancelRequested() bool {
	return !r.CancelRequestedAt.IsZero() && r.CancelAcknowledgedAt.IsZero()
}

func (a Approval) Validate() error {
	if strings.TrimSpace(a.ApprovalID) == "" || strings.TrimSpace(a.MissionID) == "" ||
		strings.TrimSpace(a.TaskRunID) == "" || strings.TrimSpace(a.RiskReason) == "" ||
		a.RequestedAt.IsZero() || a.ExpiresAt.IsZero() || a.ExpiresAt.Before(a.RequestedAt) {
		return fmt.Errorf("%w: approval fields are incomplete", ErrInvalidRecord)
	}
	switch a.Status {
	case "requested", "approved", "rejected", "expired", "cancelled":
		return nil
	default:
		return fmt.Errorf("%w: unsupported approval status %q", ErrInvalidRecord, a.Status)
	}
}

func (c Checkpoint) Validate() error {
	if strings.TrimSpace(c.CheckpointID) == "" || strings.TrimSpace(c.TaskRunID) == "" ||
		strings.TrimSpace(c.InputSnapshotRef) == "" || c.Sequence < 1 || c.RecordedAt.IsZero() {
		return fmt.Errorf("%w: checkpoint fields are incomplete", ErrInvalidRecord)
	}
	switch c.Status {
	case "safe", "waiting_approval", "paused", "lost", "cancelled":
		return nil
	default:
		return fmt.Errorf("%w: unsupported checkpoint status %q", ErrInvalidRecord, c.Status)
	}
}

func (r EffectReceipt) Validate() error {
	if strings.TrimSpace(r.EffectReceiptID) == "" || strings.TrimSpace(r.TaskRunID) == "" ||
		len(strings.TrimSpace(r.IdempotencyKey)) < 8 || strings.TrimSpace(r.Capability) == "" ||
		r.RecordedAt.IsZero() {
		return fmt.Errorf("%w: effect receipt fields are incomplete", ErrInvalidRecord)
	}
	switch r.Status {
	case "prepared", "accepted", "rejected", "unknown", "compensated":
	default:
		return fmt.Errorf("%w: unsupported effect receipt status %q", ErrInvalidRecord, r.Status)
	}
	if r.ResultHash != "" && len(r.ResultHash) != 64 {
		return fmt.Errorf("%w: resultHash must be SHA-256", ErrInvalidRecord)
	}
	if (r.Status == "prepared" || r.Status == "unknown") && strings.TrimSpace(r.ReconciliationTaskID) == "" {
		return fmt.Errorf("%w: %s effect requires reconciliationTaskId", ErrInvalidRecord, r.Status)
	}
	reconciled := !r.ReconciledAt.IsZero() || strings.TrimSpace(r.ReconcilerRef) != "" ||
		strings.TrimSpace(r.ReconciliationEvidenceRef) != ""
	if reconciled && (r.ReconciledAt.IsZero() || strings.TrimSpace(r.ReconcilerRef) == "" ||
		strings.TrimSpace(r.ReconciliationEvidenceRef) == "") {
		return fmt.Errorf("%w: reconciled effect requires reconciler, evidence, and timestamp", ErrInvalidRecord)
	}
	return nil
}

func (r CompensationRequest) Validate() error {
	if strings.TrimSpace(r.CompensationRequestID) == "" || strings.TrimSpace(r.EffectReceiptID) == "" ||
		strings.TrimSpace(r.CompensationTaskRunID) == "" || strings.TrimSpace(r.CompensationCapability) == "" ||
		strings.TrimSpace(r.Reason) == "" || strings.TrimSpace(r.RequestedBy) == "" ||
		strings.TrimSpace(r.RequestEvidenceRef) == "" || r.RequestedAt.IsZero() {
		return fmt.Errorf("%w: compensation request fields are incomplete", ErrInvalidRecord)
	}
	switch r.Status {
	case "requested":
		if !r.AcknowledgedAt.IsZero() || r.AcknowledgedBy != "" || r.AcknowledgementEvidenceRef != "" ||
			r.CompensationEffectReceiptID != "" {
			return fmt.Errorf("%w: requested compensation cannot contain acknowledgement", ErrInvalidRecord)
		}
	case "compensated":
		if r.AcknowledgedAt.IsZero() || strings.TrimSpace(r.AcknowledgedBy) == "" ||
			strings.TrimSpace(r.AcknowledgementEvidenceRef) == "" ||
			strings.TrimSpace(r.CompensationEffectReceiptID) == "" {
			return fmt.Errorf("%w: compensated request requires Worker, effect receipt, evidence, and timestamp", ErrInvalidRecord)
		}
	default:
		return fmt.Errorf("%w: unsupported compensation request status %q", ErrInvalidRecord, r.Status)
	}
	return nil
}

func (l Lease) Validate() error {
	if strings.TrimSpace(l.LeaseID) == "" || strings.TrimSpace(l.TaskRunID) == "" ||
		strings.TrimSpace(l.Resource.Kind) == "" || strings.TrimSpace(l.Resource.Reference) == "" ||
		strings.TrimSpace(l.HolderRef) == "" || l.IssuedAt.IsZero() || l.ExpiresAt.IsZero() ||
		!l.ExpiresAt.After(l.IssuedAt) {
		return fmt.Errorf("%w: lease fields are incomplete", ErrInvalidRecord)
	}
	if l.Mode != "shared" && l.Mode != "exclusive" {
		return fmt.Errorf("%w: unsupported lease mode %q", ErrInvalidRecord, l.Mode)
	}
	switch l.Status {
	case "active", "released", "expired", "reclaimed":
		return nil
	default:
		return fmt.Errorf("%w: unsupported lease status %q", ErrInvalidRecord, l.Status)
	}
}
