package taskrun

import (
	"fmt"
	"strings"
	"time"
)

func (s *Store) RecordEffect(value EffectReceipt) (EffectReceipt, error) {
	if value.RecordedAt.IsZero() {
		value.RecordedAt = time.Now().UTC()
	}
	if err := value.Validate(); err != nil {
		return EffectReceipt{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return EffectReceipt{}, err
	}
	run, found := s.runs[value.TaskRunID]
	if !found {
		return EffectReceipt{}, ErrNotFound
	}
	if run.Status != StatusExecuting && run.Status != StatusCheckpointed {
		return EffectReceipt{}, fmt.Errorf("%w: cannot record effect for %s", ErrInvalidTransition, run.Status)
	}
	for _, existing := range s.receipts[value.TaskRunID] {
		if existing.EffectReceiptID == value.EffectReceiptID {
			return EffectReceipt{}, fmt.Errorf("%w: duplicate effectReceiptId %q", ErrInvalidRecord, value.EffectReceiptID)
		}
		if existing.IdempotencyKey == value.IdempotencyKey && existing.Capability == value.Capability {
			return existing, nil
		}
	}
	for existingTaskRunID, receipts := range s.receipts {
		if existingTaskRunID == value.TaskRunID {
			continue
		}
		for _, existing := range receipts {
			if existing.IdempotencyKey == value.IdempotencyKey && existing.Capability == value.Capability {
				return EffectReceipt{}, fmt.Errorf(
					"%w: capability %q key %q belongs to TaskRun %q",
					ErrEffectIdempotencyConflict, value.Capability, value.IdempotencyKey, existingTaskRunID,
				)
			}
		}
	}
	s.receipts[value.TaskRunID] = append(s.receipts[value.TaskRunID], value)
	if err := s.persistLocked(); err != nil {
		return EffectReceipt{}, err
	}
	return value, nil
}

func (s *Store) EffectReceipts(taskRunID string) []EffectReceipt {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = s.refreshBackendLocked()
	return append([]EffectReceipt(nil), s.receipts[taskRunID]...)
}

func (s *Store) FindEffect(effectReceiptID string) (EffectReceipt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return EffectReceipt{}, err
	}
	for _, receipts := range s.receipts {
		for _, receipt := range receipts {
			if receipt.EffectReceiptID == effectReceiptID {
				return receipt, nil
			}
		}
	}
	return EffectReceipt{}, ErrNotFound
}

// MarkLost records that a worker can no longer attest to the outcome of its
// active operation. Prepared external effects become unknown and therefore
// block a later attempt until evidence-backed reconciliation completes.
func (s *Store) MarkLost(taskRunID string, at time.Time) (Run, error) {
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
	if value.Status == StatusLost {
		return value, nil
	}
	if !canTransition(value.Status, StatusLost) {
		return Run{}, fmt.Errorf("%w: %s -> %s", ErrInvalidTransition, value.Status, StatusLost)
	}
	for index, receipt := range s.receipts[taskRunID] {
		if receipt.Status != "prepared" {
			continue
		}
		receipt.Status = "unknown"
		s.receipts[taskRunID][index] = receipt
	}
	value.Status, value.UpdatedAt = StatusLost, at
	s.runs[taskRunID] = value
	if err := s.persistLocked(); err != nil {
		return Run{}, err
	}
	return value, nil
}

func (s *Store) ReconcileEffect(effectReceiptID, status, reconcilerRef, evidenceRef string, at time.Time) (EffectReceipt, error) {
	if strings.TrimSpace(reconcilerRef) == "" || strings.TrimSpace(evidenceRef) == "" {
		return EffectReceipt{}, fmt.Errorf("%w: reconciliation requires reconciler and evidence", ErrInvalidRecord)
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return EffectReceipt{}, err
	}
	for taskRunID, receipts := range s.receipts {
		for index, value := range receipts {
			if value.EffectReceiptID != effectReceiptID {
				continue
			}
			if value.Status == status && value.ReconcilerRef == reconcilerRef &&
				value.ReconciliationEvidenceRef == evidenceRef {
				return value, nil
			}
			if !canReconcileEffect(value.Status, status) {
				return EffectReceipt{}, fmt.Errorf("%w: effect reconciliation %s -> %s", ErrInvalidTransition, value.Status, status)
			}
			value.Status = status
			value.ReconcilerRef = reconcilerRef
			value.ReconciliationEvidenceRef = evidenceRef
			value.ReconciledAt = at
			if err := value.Validate(); err != nil {
				return EffectReceipt{}, err
			}
			s.receipts[taskRunID][index] = value
			if err := s.persistLocked(); err != nil {
				return EffectReceipt{}, err
			}
			return value, nil
		}
	}
	return EffectReceipt{}, ErrNotFound
}

func canReconcileEffect(from, to string) bool {
	switch from {
	case "prepared", "unknown":
		return to == "accepted" || to == "rejected" || to == "unknown"
	default:
		return false
	}
}

func (s *Store) findEffectLocked(effectReceiptID string) (EffectReceipt, bool) {
	_, _, value, found := s.findEffectLocationLocked(effectReceiptID)
	return value, found
}

func (s *Store) findEffectLocationLocked(effectReceiptID string) (string, int, EffectReceipt, bool) {
	for taskRunID, receipts := range s.receipts {
		for index, receipt := range receipts {
			if receipt.EffectReceiptID == effectReceiptID {
				return taskRunID, index, receipt, true
			}
		}
	}
	return "", 0, EffectReceipt{}, false
}
