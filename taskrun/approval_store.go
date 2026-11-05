package taskrun

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

func (s *Store) RequestApproval(value Approval) (Approval, error) {
	if value.Status == "" {
		value.Status = "requested"
	}
	if value.RequestedAt.IsZero() {
		value.RequestedAt = time.Now().UTC()
	}
	if err := value.Validate(); err != nil {
		return Approval{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return Approval{}, err
	}
	run, found := s.runs[value.TaskRunID]
	if !found || run.MissionID != value.MissionID {
		return Approval{}, ErrNotFound
	}
	if _, found := s.approvals[value.ApprovalID]; found {
		return Approval{}, fmt.Errorf("%w: duplicate approvalId %q", ErrInvalidRecord, value.ApprovalID)
	}
	s.approvals[value.ApprovalID] = value
	if err := s.persistLocked(); err != nil {
		return Approval{}, err
	}
	return value, nil
}

func (s *Store) DecideApproval(approvalID, status, approverRef, evidenceRef string, at time.Time) (Approval, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return Approval{}, err
	}
	value, found := s.approvals[approvalID]
	if !found {
		return Approval{}, ErrNotFound
	}
	if value.Status != "requested" {
		return Approval{}, fmt.Errorf("%w: approval is already %s", ErrInvalidTransition, value.Status)
	}
	if status != "approved" && status != "rejected" {
		return Approval{}, fmt.Errorf("%w: approval decision must be approved or rejected", ErrInvalidRecord)
	}
	if strings.TrimSpace(approverRef) == "" || strings.TrimSpace(evidenceRef) == "" {
		return Approval{}, fmt.Errorf("%w: approverRef and decisionEvidenceRef are required", ErrInvalidRecord)
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	value.Status, value.ApproverRef, value.DecisionEvidenceRef, value.DecidedAt = status, approverRef, evidenceRef, at
	s.approvals[approvalID] = value
	if err := s.persistLocked(); err != nil {
		return Approval{}, err
	}
	return value, nil
}

func (s *Store) Approvals(taskRunID string) []Approval {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = s.refreshBackendLocked()
	result := make([]Approval, 0)
	for _, value := range s.approvals {
		if value.TaskRunID == taskRunID {
			result = append(result, value)
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].RequestedAt.Before(result[j].RequestedAt) })
	return result
}

func (s *Store) approvedLocked(taskRunID string, now time.Time) bool {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	for _, value := range s.approvals {
		if value.TaskRunID == taskRunID && value.Status == "approved" && !value.ExpiresAt.Before(now) {
			return true
		}
	}
	return false
}
