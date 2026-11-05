package taskrun

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

type persisted struct {
	Runs          []Run                      `json:"runs"`
	Approvals     []Approval                 `json:"approvals"`
	Checkpoints   map[string][]Checkpoint    `json:"checkpoints"`
	Receipts      map[string][]EffectReceipt `json:"effectReceipts"`
	Compensations []CompensationRequest      `json:"compensations"`
	Leases        []Lease                    `json:"leases"`
}

func (s *Store) load() error {
	content, err := os.ReadFile(filepath.Join(s.root, "task-runs.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var value persisted
	if err := json.Unmarshal(content, &value); err != nil {
		return fmt.Errorf("decode TaskRun store: %w", err)
	}
	for _, run := range value.Runs {
		if err := run.Validate(); err != nil {
			return err
		}
		s.runs[run.TaskRunID] = run
	}
	for _, approval := range value.Approvals {
		if err := approval.Validate(); err != nil {
			return err
		}
		if _, found := s.runs[approval.TaskRunID]; !found {
			return fmt.Errorf("%w: approval references unknown TaskRun", ErrInvalidRecord)
		}
		s.approvals[approval.ApprovalID] = approval
	}
	for taskRunID, checkpoints := range value.Checkpoints {
		if _, found := s.runs[taskRunID]; !found {
			return fmt.Errorf("%w: checkpoint references unknown TaskRun", ErrInvalidRecord)
		}
		for _, checkpoint := range checkpoints {
			if err := checkpoint.Validate(); err != nil {
				return err
			}
		}
		s.checkpoints[taskRunID] = checkpoints
	}
	for taskRunID, receipts := range value.Receipts {
		if _, found := s.runs[taskRunID]; !found {
			return fmt.Errorf("%w: effect receipt references unknown TaskRun", ErrInvalidRecord)
		}
		for _, receipt := range receipts {
			if err := receipt.Validate(); err != nil {
				return err
			}
		}
		s.receipts[taskRunID] = receipts
	}
	for _, compensation := range value.Compensations {
		if err := compensation.Validate(); err != nil {
			return err
		}
		if _, found := s.compensations[compensation.CompensationRequestID]; found {
			return fmt.Errorf("%w: duplicate compensation request %q", ErrInvalidRecord, compensation.CompensationRequestID)
		}
		if _, found := s.findEffectLocked(compensation.EffectReceiptID); !found {
			return fmt.Errorf("%w: compensation references unknown effect receipt", ErrInvalidRecord)
		}
		if _, found := s.runs[compensation.CompensationTaskRunID]; !found {
			return fmt.Errorf("%w: compensation references unknown TaskRun", ErrInvalidRecord)
		}
		s.compensations[compensation.CompensationRequestID] = compensation
	}
	for _, lease := range value.Leases {
		if err := lease.Validate(); err != nil {
			return err
		}
		if _, found := s.runs[lease.TaskRunID]; !found {
			return fmt.Errorf("%w: lease references unknown TaskRun", ErrInvalidRecord)
		}
		if _, found := s.leases[lease.LeaseID]; found {
			return fmt.Errorf("%w: duplicate leaseId %q", ErrInvalidRecord, lease.LeaseID)
		}
		s.leases[lease.LeaseID] = lease
	}
	return nil
}

func (s *Store) persistLocked() error {
	if s.backend != nil {
		next, err := s.backend.Save(s.version, s.snapshotLocked())
		if err != nil {
			return err
		}
		s.version = next
		return nil
	}
	if s.root == "" {
		return nil
	}
	value := s.snapshotLocked()
	encoded, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	temporary, err := os.CreateTemp(s.root, ".task-runs-*.json")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if _, err := temporary.Write(append(encoded, '\n')); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(temporaryPath, filepath.Join(s.root, "task-runs.json"))
}

func (s *Store) refreshBackendLocked() error {
	if s.backend == nil {
		return nil
	}
	value, version, err := s.backend.Load()
	if err != nil {
		return err
	}
	s.clearLocked()
	if err := s.restoreLocked(value); err != nil {
		return err
	}
	s.version = version
	return nil
}

func (s *Store) snapshotLocked() persisted {
	value := persisted{
		Checkpoints: cloneCheckpointMap(s.checkpoints),
		Receipts:    cloneReceiptMap(s.receipts),
	}
	for _, run := range s.runs {
		value.Runs = append(value.Runs, run)
	}
	for _, approval := range s.approvals {
		value.Approvals = append(value.Approvals, approval)
	}
	for _, lease := range s.leases {
		value.Leases = append(value.Leases, lease)
	}
	for _, compensation := range s.compensations {
		value.Compensations = append(value.Compensations, compensation)
	}
	sort.Slice(value.Runs, func(i, j int) bool { return value.Runs[i].TaskRunID < value.Runs[j].TaskRunID })
	sort.Slice(value.Approvals, func(i, j int) bool { return value.Approvals[i].ApprovalID < value.Approvals[j].ApprovalID })
	sort.Slice(value.Leases, func(i, j int) bool { return value.Leases[i].LeaseID < value.Leases[j].LeaseID })
	sort.Slice(value.Compensations, func(i, j int) bool {
		return value.Compensations[i].CompensationRequestID < value.Compensations[j].CompensationRequestID
	})
	return value
}

func (s *Store) restoreLocked(value persisted) error {
	for _, run := range value.Runs {
		if err := run.Validate(); err != nil {
			return err
		}
		if _, found := s.runs[run.TaskRunID]; found {
			return fmt.Errorf("%w: duplicate taskRunId %q", ErrInvalidRecord, run.TaskRunID)
		}
		s.runs[run.TaskRunID] = run
	}
	for _, approval := range value.Approvals {
		if err := approval.Validate(); err != nil {
			return err
		}
		if _, found := s.runs[approval.TaskRunID]; !found {
			return fmt.Errorf("%w: approval references unknown TaskRun", ErrInvalidRecord)
		}
		if _, found := s.approvals[approval.ApprovalID]; found {
			return fmt.Errorf("%w: duplicate approvalId %q", ErrInvalidRecord, approval.ApprovalID)
		}
		s.approvals[approval.ApprovalID] = approval
	}
	for taskRunID, checkpoints := range value.Checkpoints {
		if _, found := s.runs[taskRunID]; !found {
			return fmt.Errorf("%w: checkpoint references unknown TaskRun", ErrInvalidRecord)
		}
		for _, checkpoint := range checkpoints {
			if err := checkpoint.Validate(); err != nil {
				return err
			}
		}
		s.checkpoints[taskRunID] = append([]Checkpoint(nil), checkpoints...)
	}
	for taskRunID, receipts := range value.Receipts {
		if _, found := s.runs[taskRunID]; !found {
			return fmt.Errorf("%w: effect receipt references unknown TaskRun", ErrInvalidRecord)
		}
		for _, receipt := range receipts {
			if err := receipt.Validate(); err != nil {
				return err
			}
		}
		s.receipts[taskRunID] = append([]EffectReceipt(nil), receipts...)
	}
	for _, compensation := range value.Compensations {
		if err := compensation.Validate(); err != nil {
			return err
		}
		if _, found := s.compensations[compensation.CompensationRequestID]; found {
			return fmt.Errorf("%w: duplicate compensation request %q", ErrInvalidRecord, compensation.CompensationRequestID)
		}
		if _, found := s.findEffectLocked(compensation.EffectReceiptID); !found {
			return fmt.Errorf("%w: compensation references unknown effect receipt", ErrInvalidRecord)
		}
		if _, found := s.runs[compensation.CompensationTaskRunID]; !found {
			return fmt.Errorf("%w: compensation references unknown TaskRun", ErrInvalidRecord)
		}
		s.compensations[compensation.CompensationRequestID] = compensation
	}
	for _, lease := range value.Leases {
		if err := lease.Validate(); err != nil {
			return err
		}
		if _, found := s.runs[lease.TaskRunID]; !found {
			return fmt.Errorf("%w: lease references unknown TaskRun", ErrInvalidRecord)
		}
		if _, found := s.leases[lease.LeaseID]; found {
			return fmt.Errorf("%w: duplicate leaseId %q", ErrInvalidRecord, lease.LeaseID)
		}
		s.leases[lease.LeaseID] = lease
	}
	return nil
}

func (s *Store) clearLocked() {
	s.runs = make(map[string]Run)
	s.approvals = make(map[string]Approval)
	s.checkpoints = make(map[string][]Checkpoint)
	s.receipts = make(map[string][]EffectReceipt)
	s.compensations = make(map[string]CompensationRequest)
	s.leases = make(map[string]Lease)
}

func cloneCheckpointMap(value map[string][]Checkpoint) map[string][]Checkpoint {
	result := make(map[string][]Checkpoint, len(value))
	for key, checkpoints := range value {
		result[key] = append([]Checkpoint(nil), checkpoints...)
	}
	return result
}

func cloneReceiptMap(value map[string][]EffectReceipt) map[string][]EffectReceipt {
	result := make(map[string][]EffectReceipt, len(value))
	for key, receipts := range value {
		result[key] = append([]EffectReceipt(nil), receipts...)
	}
	return result
}
