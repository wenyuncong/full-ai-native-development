package taskrun

import (
	"fmt"
	"sort"
	"time"
)

func (s *Store) AcquireLease(value Lease, at time.Time) (Lease, error) {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	if value.Status == "" {
		value.Status = "active"
	}
	value.IssuedAt = at
	if err := value.Validate(); err != nil {
		return Lease{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return Lease{}, err
	}
	if err := s.expireLeasesLocked(at); err != nil {
		return Lease{}, err
	}
	run, found := s.runs[value.TaskRunID]
	if !found {
		return Lease{}, ErrNotFound
	}
	if run.Status != StatusCreated && run.Status != StatusLeased &&
		run.Status != StatusExecuting && run.Status != StatusCheckpointed {
		return Lease{}, fmt.Errorf("%w: cannot lease resource for %s", ErrInvalidTransition, run.Status)
	}
	if run.WorkerRef != value.HolderRef {
		return Lease{}, fmt.Errorf("%w: lease holder must match TaskRun worker", ErrInvalidRecord)
	}
	if _, found := s.leases[value.LeaseID]; found {
		return Lease{}, fmt.Errorf("%w: duplicate leaseId %q", ErrInvalidRecord, value.LeaseID)
	}
	for _, existing := range s.leases {
		if existing.Status != "active" || existing.TaskRunID == value.TaskRunID ||
			existing.Resource != value.Resource {
			continue
		}
		if existing.Mode == "exclusive" || value.Mode == "exclusive" {
			return Lease{}, fmt.Errorf("%w: %s/%s", ErrLeaseConflict, value.Resource.Kind, value.Resource.Reference)
		}
	}
	s.leases[value.LeaseID] = value
	if err := s.persistLocked(); err != nil {
		return Lease{}, err
	}
	return value, nil
}

func (s *Store) RenewLease(leaseID, holderRef string, expiresAt, at time.Time) (Lease, error) {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return Lease{}, err
	}
	if err := s.expireLeasesLocked(at); err != nil {
		return Lease{}, err
	}
	value, found := s.leases[leaseID]
	if !found {
		return Lease{}, ErrNotFound
	}
	if value.Status != "active" {
		return Lease{}, fmt.Errorf("%w: lease is %s", ErrInvalidTransition, value.Status)
	}
	if value.HolderRef != holderRef || !expiresAt.After(at) {
		return Lease{}, fmt.Errorf("%w: invalid lease renewal", ErrInvalidRecord)
	}
	value.ExpiresAt = expiresAt
	s.leases[leaseID] = value
	if err := s.persistLocked(); err != nil {
		return Lease{}, err
	}
	return value, nil
}

func (s *Store) ReleaseLease(leaseID, holderRef string, at time.Time) (Lease, error) {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return Lease{}, err
	}
	if err := s.expireLeasesLocked(at); err != nil {
		return Lease{}, err
	}
	value, found := s.leases[leaseID]
	if !found {
		return Lease{}, ErrNotFound
	}
	if value.Status != "active" {
		return Lease{}, fmt.Errorf("%w: lease is %s", ErrInvalidTransition, value.Status)
	}
	if value.HolderRef != holderRef {
		return Lease{}, fmt.Errorf("%w: lease holder does not match", ErrInvalidRecord)
	}
	value.Status, value.ReleasedAt = "released", at
	s.leases[leaseID] = value
	if err := s.persistLocked(); err != nil {
		return Lease{}, err
	}
	return value, nil
}

func (s *Store) Leases(taskRunID string, at time.Time) ([]Lease, error) {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return nil, err
	}
	if err := s.expireLeasesLocked(at); err != nil {
		return nil, err
	}
	result := make([]Lease, 0)
	for _, value := range s.leases {
		if value.TaskRunID == taskRunID {
			result = append(result, value)
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].IssuedAt.Before(result[j].IssuedAt) })
	return result, nil
}

func (s *Store) expireLeasesLocked(now time.Time) error {
	changed := false
	for id, value := range s.leases {
		if value.Status == "active" && !value.ExpiresAt.After(now) {
			value.Status, value.ReleasedAt = "expired", now
			s.leases[id] = value
			changed = true
		}
	}
	if changed {
		return s.persistLocked()
	}
	return nil
}
