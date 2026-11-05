// Package review owns evidence-grade reviewer decisions and integration closure.
package review

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrNotFound        = errors.New("review record was not found")
	ErrInvalidRecord   = errors.New("review record is invalid")
	ErrEvidenceMissing = errors.New("required evidence is missing")
)

type EvidenceItem struct {
	EvidenceID string `json:"evidenceId"`
	Kind       string `json:"kind"`
	Reference  string `json:"reference"`
	Hash       string `json:"hash,omitempty"`
	Required   bool   `json:"required"`
}

type Bundle struct {
	EvidenceBundleID string         `json:"evidenceBundleId"`
	MissionID        string         `json:"missionId"`
	TaskRunID        string         `json:"taskRunId"`
	Status           string         `json:"status"`
	Items            []EvidenceItem `json:"items"`
	ReviewRef        string         `json:"reviewRef,omitempty"`
	RecordedAt       time.Time      `json:"recordedAt"`
}

type Decision struct {
	ReviewDecisionID string    `json:"reviewDecisionId"`
	ReviewTaskRunID  string    `json:"reviewTaskRunId"`
	TargetTaskRunID  string    `json:"targetTaskRunId"`
	Status           string    `json:"status"`
	ReviewerRef      string    `json:"reviewerRef"`
	Reason           string    `json:"reason,omitempty"`
	EvidenceBundleID string    `json:"evidenceBundleId"`
	RecordedAt       time.Time `json:"recordedAt"`
}

type ClosureRecord struct {
	ClosureRecordID     string    `json:"closureRecordId"`
	MissionID           string    `json:"missionId"`
	TaskGraphID         string    `json:"taskGraphId"`
	IntegratorTaskRunID string    `json:"integratorTaskRunId"`
	ReviewDecisionID    string    `json:"reviewDecisionId"`
	IntegratorRef       string    `json:"integratorRef"`
	Status              string    `json:"status"`
	RecordedAt          time.Time `json:"recordedAt"`
}

func (e EvidenceItem) Validate() error {
	if strings.TrimSpace(e.EvidenceID) == "" || strings.TrimSpace(e.Reference) == "" {
		return fmt.Errorf("%w: evidence item fields are incomplete", ErrInvalidRecord)
	}
	if !evidenceKind(e.Kind) {
		return fmt.Errorf("%w: unsupported evidence kind %q", ErrInvalidRecord, e.Kind)
	}
	if e.Hash != "" && len(e.Hash) != 64 {
		return fmt.Errorf("%w: evidence hash must be SHA-256", ErrInvalidRecord)
	}
	return nil
}

func (b Bundle) Validate() error {
	if strings.TrimSpace(b.EvidenceBundleID) == "" || strings.TrimSpace(b.MissionID) == "" ||
		strings.TrimSpace(b.TaskRunID) == "" || len(b.Items) == 0 || b.RecordedAt.IsZero() {
		return fmt.Errorf("%w: evidence bundle fields are incomplete", ErrInvalidRecord)
	}
	if b.Status != "incomplete" && b.Status != "complete" && b.Status != "rejected" {
		return fmt.Errorf("%w: unsupported evidence bundle status %q", ErrInvalidRecord, b.Status)
	}
	seen := make(map[string]struct{}, len(b.Items))
	for _, item := range b.Items {
		if err := item.Validate(); err != nil {
			return err
		}
		if _, found := seen[item.EvidenceID]; found {
			return fmt.Errorf("%w: duplicate evidence item %q", ErrInvalidRecord, item.EvidenceID)
		}
		seen[item.EvidenceID] = struct{}{}
	}
	return nil
}

func (d Decision) Validate() error {
	if strings.TrimSpace(d.ReviewDecisionID) == "" || strings.TrimSpace(d.ReviewTaskRunID) == "" ||
		strings.TrimSpace(d.TargetTaskRunID) == "" || strings.TrimSpace(d.ReviewerRef) == "" ||
		strings.TrimSpace(d.EvidenceBundleID) == "" || d.RecordedAt.IsZero() {
		return fmt.Errorf("%w: review decision fields are incomplete", ErrInvalidRecord)
	}
	if d.Status != "accepted" && d.Status != "rejected" {
		return fmt.Errorf("%w: unsupported review decision status %q", ErrInvalidRecord, d.Status)
	}
	if d.Status == "rejected" && strings.TrimSpace(d.Reason) == "" {
		return fmt.Errorf("%w: rejected review requires a reason", ErrInvalidRecord)
	}
	return nil
}

func (c ClosureRecord) Validate() error {
	if strings.TrimSpace(c.ClosureRecordID) == "" || strings.TrimSpace(c.MissionID) == "" ||
		strings.TrimSpace(c.TaskGraphID) == "" || strings.TrimSpace(c.IntegratorTaskRunID) == "" ||
		strings.TrimSpace(c.ReviewDecisionID) == "" || strings.TrimSpace(c.IntegratorRef) == "" ||
		c.Status != "completed" || c.RecordedAt.IsZero() {
		return fmt.Errorf("%w: closure record fields are incomplete", ErrInvalidRecord)
	}
	return nil
}

func evidenceKind(kind string) bool {
	switch kind {
	case "command", "artifact", "test", "review", "environment":
		return true
	default:
		return false
	}
}
