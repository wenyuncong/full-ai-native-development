package taskrun

import (
	"fmt"
	"sort"
	"time"
)

func (s *Store) Create(value Run) (Run, error) {
	if value.Status == "" {
		value.Status = StatusCreated
	}
	if value.CreatedAt.IsZero() {
		value.CreatedAt = time.Now().UTC()
	}
	value.UpdatedAt = value.CreatedAt
	if err := value.Validate(); err != nil {
		return Run{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return Run{}, err
	}
	if _, found := s.runs[value.TaskRunID]; found {
		return Run{}, fmt.Errorf("%w: duplicate taskRunId %q", ErrInvalidRecord, value.TaskRunID)
	}
	s.runs[value.TaskRunID] = value
	if err := s.persistLocked(); err != nil {
		return Run{}, err
	}
	return value, nil
}

func (s *Store) Find(taskRunID string) (Run, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return Run{}, err
	}
	value, found := s.runs[taskRunID]
	if !found {
		return Run{}, ErrNotFound
	}
	return value, nil
}

func (s *Store) List(missionID string) []Run {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = s.refreshBackendLocked()
	result := make([]Run, 0, len(s.runs))
	for _, value := range s.runs {
		if missionID == "" || value.MissionID == missionID {
			result = append(result, value)
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].CreatedAt.Before(result[j].CreatedAt) })
	return result
}

func (s *Store) HasSucceeded(missionID, taskGraphID, taskID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = s.refreshBackendLocked()
	for _, value := range s.runs {
		if value.MissionID == missionID && value.TaskGraphID == taskGraphID &&
			value.TaskID == taskID && value.Status == StatusSucceeded {
			return true
		}
	}
	return false
}

func (s *Store) HasUnreconciledEffects(missionID, taskGraphID, taskID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = s.refreshBackendLocked()
	for taskRunID, receipts := range s.receipts {
		run, found := s.runs[taskRunID]
		if !found || run.MissionID != missionID || run.TaskGraphID != taskGraphID || run.TaskID != taskID {
			continue
		}
		for _, receipt := range receipts {
			if receipt.Status == "prepared" || receipt.Status == "unknown" {
				return true
			}
		}
	}
	return false
}

func (s *Store) Start(taskRunID string, approvalRequired bool, at time.Time) (Run, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return Run{}, err
	}
	value, found := s.runs[taskRunID]
	if !found {
		return Run{}, ErrNotFound
	}
	if !canTransition(value.Status, StatusExecuting) {
		return Run{}, fmt.Errorf("%w: %s -> %s", ErrInvalidTransition, value.Status, StatusExecuting)
	}
	if approvalRequired && !s.approvedLocked(value.TaskRunID, at) {
		return Run{}, ErrApprovalRequired
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	value.Status = StatusExecuting
	value.UpdatedAt = at
	s.runs[taskRunID] = value
	if err := s.persistLocked(); err != nil {
		return Run{}, err
	}
	return value, nil
}

func (s *Store) CanStart(taskRunID string, approvalRequired bool, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return err
	}
	value, found := s.runs[taskRunID]
	if !found {
		return ErrNotFound
	}
	if !canTransition(value.Status, StatusExecuting) {
		return fmt.Errorf("%w: %s -> %s", ErrInvalidTransition, value.Status, StatusExecuting)
	}
	if approvalRequired && !s.approvedLocked(value.TaskRunID, at) {
		return ErrApprovalRequired
	}
	return nil
}

func (s *Store) Heartbeat(taskRunID, workerRef, leaseID string, at time.Time) (Run, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return Run{}, err
	}
	value, found := s.runs[taskRunID]
	if !found {
		return Run{}, ErrNotFound
	}
	if value.WorkerRef != workerRef || value.LeaseID != leaseID {
		return Run{}, fmt.Errorf("%w: TaskRun holder does not match", ErrInvalidRecord)
	}
	if value.Status != StatusLeased && value.Status != StatusExecuting && value.Status != StatusCheckpointed {
		return Run{}, fmt.Errorf("%w: cannot heartbeat %s", ErrInvalidTransition, value.Status)
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	value.UpdatedAt = at
	s.runs[taskRunID] = value
	if err := s.persistLocked(); err != nil {
		return Run{}, err
	}
	return value, nil
}

func (s *Store) RequestPause(taskRunID string, at time.Time) (Run, error) {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return Run{}, err
	}
	value, found := s.runs[taskRunID]
	if !found {
		return Run{}, ErrNotFound
	}
	if value.Status != StatusExecuting && value.Status != StatusCheckpointed {
		return Run{}, fmt.Errorf("%w: cannot request pause for %s", ErrInvalidTransition, value.Status)
	}
	if value.CancelRequested() {
		return Run{}, fmt.Errorf("%w: cancellation is already requested", ErrInvalidTransition)
	}
	if value.PauseRequested() {
		return value, nil
	}
	value.PauseRequestedAt, value.UpdatedAt = at, at
	s.runs[taskRunID] = value
	if err := s.persistLocked(); err != nil {
		return Run{}, err
	}
	return value, nil
}

func (s *Store) RequestCancellation(taskRunID string, at time.Time) (Run, error) {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return Run{}, err
	}
	value, found := s.runs[taskRunID]
	if !found {
		return Run{}, ErrNotFound
	}
	if value.Status != StatusExecuting && value.Status != StatusCheckpointed {
		return Run{}, fmt.Errorf("%w: cannot request cancellation for %s", ErrInvalidTransition, value.Status)
	}
	if value.CancelRequested() {
		return value, nil
	}
	value.CancelRequestedAt, value.UpdatedAt = at, at
	s.runs[taskRunID] = value
	if err := s.persistLocked(); err != nil {
		return Run{}, err
	}
	return value, nil
}

func (s *Store) Finish(taskRunID string, status Status, at time.Time) (Run, error) {
	if status != StatusSucceeded && status != StatusFailed && status != StatusCancelled && status != StatusLost {
		return Run{}, fmt.Errorf("%w: unsupported terminal status %q", ErrInvalidRecord, status)
	}
	return s.transition(taskRunID, status, at)
}

func (s *Store) transition(taskRunID string, status Status, at time.Time) (Run, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return Run{}, err
	}
	value, found := s.runs[taskRunID]
	if !found {
		return Run{}, ErrNotFound
	}
	if !canTransition(value.Status, status) {
		return Run{}, fmt.Errorf("%w: %s -> %s", ErrInvalidTransition, value.Status, status)
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	value.Status, value.UpdatedAt = status, at
	s.runs[taskRunID] = value
	if err := s.persistLocked(); err != nil {
		return Run{}, err
	}
	return value, nil
}
