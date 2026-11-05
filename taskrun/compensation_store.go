package taskrun

import (
	"fmt"
	"strings"
	"time"
)

func (s *Store) RequestCompensation(value CompensationRequest) (CompensationRequest, error) {
	if value.Status == "" {
		value.Status = "requested"
	}
	if value.RequestedAt.IsZero() {
		value.RequestedAt = time.Now().UTC()
	}
	if err := value.Validate(); err != nil {
		return CompensationRequest{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return CompensationRequest{}, err
	}
	if _, found := s.compensations[value.CompensationRequestID]; found {
		return CompensationRequest{}, fmt.Errorf("%w: duplicate compensationRequestId %q", ErrInvalidRecord, value.CompensationRequestID)
	}
	receipt, found := s.findEffectLocked(value.EffectReceiptID)
	if !found || receipt.Status != "accepted" {
		return CompensationRequest{}, fmt.Errorf("%w: compensation requires an accepted effect receipt", ErrInvalidTransition)
	}
	if _, found := s.runs[value.CompensationTaskRunID]; !found {
		return CompensationRequest{}, ErrNotFound
	}
	s.compensations[value.CompensationRequestID] = value
	if err := s.persistLocked(); err != nil {
		return CompensationRequest{}, err
	}
	return value, nil
}

func (s *Store) FindCompensation(compensationRequestID string) (CompensationRequest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return CompensationRequest{}, err
	}
	value, found := s.compensations[compensationRequestID]
	if !found {
		return CompensationRequest{}, ErrNotFound
	}
	return value, nil
}

func (s *Store) AcknowledgeCompensation(compensationRequestID, workerRef, compensationEffectReceiptID, evidenceRef string, at time.Time) (CompensationRequest, error) {
	if strings.TrimSpace(workerRef) == "" || strings.TrimSpace(compensationEffectReceiptID) == "" || strings.TrimSpace(evidenceRef) == "" {
		return CompensationRequest{}, fmt.Errorf("%w: compensation acknowledgement requires Worker, effect receipt, and evidence", ErrInvalidRecord)
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return CompensationRequest{}, err
	}
	value, found := s.compensations[compensationRequestID]
	if !found {
		return CompensationRequest{}, ErrNotFound
	}
	if value.Status == "compensated" {
		if value.AcknowledgedBy == workerRef && value.CompensationEffectReceiptID == compensationEffectReceiptID &&
			value.AcknowledgementEvidenceRef == evidenceRef {
			return value, nil
		}
		return CompensationRequest{}, fmt.Errorf("%w: compensation request is already compensated", ErrInvalidTransition)
	}
	run, found := s.runs[value.CompensationTaskRunID]
	if !found || run.WorkerRef != workerRef {
		return CompensationRequest{}, fmt.Errorf("%w: compensation Worker does not own TaskRun", ErrInvalidRecord)
	}
	compensationEffect, found := s.findEffectLocked(compensationEffectReceiptID)
	if !found || compensationEffect.TaskRunID != value.CompensationTaskRunID ||
		compensationEffect.Capability != value.CompensationCapability || compensationEffect.Status != "accepted" {
		return CompensationRequest{}, fmt.Errorf("%w: compensation effect receipt is not accepted for declared TaskRun and capability", ErrInvalidRecord)
	}
	originalTaskRunID, originalIndex, original, found := s.findEffectLocationLocked(value.EffectReceiptID)
	if !found || original.Status != "accepted" {
		return CompensationRequest{}, fmt.Errorf("%w: original effect is not accepted", ErrInvalidTransition)
	}
	original.Status = "compensated"
	original.ReconcilerRef = workerRef
	original.ReconciliationEvidenceRef = evidenceRef
	original.ReconciledAt = at
	if err := original.Validate(); err != nil {
		return CompensationRequest{}, err
	}
	s.receipts[originalTaskRunID][originalIndex] = original
	value.Status = "compensated"
	value.CompensationEffectReceiptID = compensationEffectReceiptID
	value.AcknowledgedBy = workerRef
	value.AcknowledgementEvidenceRef = evidenceRef
	value.AcknowledgedAt = at
	if err := value.Validate(); err != nil {
		return CompensationRequest{}, err
	}
	s.compensations[compensationRequestID] = value
	if err := s.persistLocked(); err != nil {
		return CompensationRequest{}, err
	}
	return value, nil
}
