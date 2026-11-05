package taskrun

import (
	"fmt"
	"time"
)

func (s *Store) Checkpoint(value Checkpoint) (Checkpoint, error) {
	if value.RecordedAt.IsZero() {
		value.RecordedAt = time.Now().UTC()
	}
	if err := value.Validate(); err != nil {
		return Checkpoint{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return Checkpoint{}, err
	}
	run, found := s.runs[value.TaskRunID]
	if !found {
		return Checkpoint{}, ErrNotFound
	}
	if run.Status == StatusCancelled {
		if value.Status != "cancelled" {
			return Checkpoint{}, fmt.Errorf("%w: cancelled TaskRun requires cancelled checkpoint", ErrInvalidTransition)
		}
	} else if run.Status != StatusExecuting && run.Status != StatusCheckpointed {
		return Checkpoint{}, fmt.Errorf("%w: cannot checkpoint %s", ErrInvalidTransition, run.Status)
	}
	if value.Status == "paused" && !run.PauseRequested() {
		return Checkpoint{}, fmt.Errorf("%w: paused checkpoint requires a pause request", ErrInvalidTransition)
	}
	if value.Status == "cancelled" && !run.CancelRequested() && run.Status != StatusCancelled {
		return Checkpoint{}, fmt.Errorf("%w: cancelled checkpoint requires a cancellation request", ErrInvalidTransition)
	}
	if len(s.checkpoints[value.TaskRunID]) > 0 && value.Sequence <= s.checkpoints[value.TaskRunID][len(s.checkpoints[value.TaskRunID])-1].Sequence {
		return Checkpoint{}, fmt.Errorf("%w: checkpoint sequence must increase", ErrInvalidRecord)
	}
	s.checkpoints[value.TaskRunID] = append(s.checkpoints[value.TaskRunID], value)
	if value.Status == "cancelled" {
		run.Status = StatusCancelled
		run.CancelAcknowledgedAt = value.RecordedAt
	} else if run.Status != StatusCancelled {
		run.Status = StatusCheckpointed
		if value.Status == "paused" {
			run.PauseAcknowledgedAt = value.RecordedAt
		}
	}
	run.UpdatedAt = value.RecordedAt
	s.runs[value.TaskRunID] = run
	if err := s.persistLocked(); err != nil {
		return Checkpoint{}, err
	}
	return value, nil
}

func (s *Store) Checkpoints(taskRunID string) []Checkpoint {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = s.refreshBackendLocked()
	return append([]Checkpoint(nil), s.checkpoints[taskRunID]...)
}
