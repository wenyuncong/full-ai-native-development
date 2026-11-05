package review

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

type Store struct {
	mu         sync.RWMutex
	root       string
	backend    StateBackend
	version    int64
	bundles    map[string]Bundle
	decisions  map[string]Decision
	closures   map[string]ClosureRecord
	challenges map[string]ConfirmationChallenge
}

func NewPersistentStore(root string) (*Store, error) {
	return NewPersistentStoreWithBackend(root, nil)
}

func NewPersistentStoreWithBackend(root string, backend StateBackend) (*Store, error) {
	store := &Store{
		root: strings.TrimSpace(root), backend: backend,
		bundles: make(map[string]Bundle), decisions: make(map[string]Decision),
		closures: make(map[string]ClosureRecord), challenges: make(map[string]ConfirmationChallenge),
	}
	if store.root == "" {
		if backend != nil {
			if err := store.refreshBackendLocked(); err != nil {
				return nil, err
			}
		}
		return store, nil
	}
	if err := os.MkdirAll(store.root, 0o755); err != nil {
		return nil, err
	}
	if err := store.load(); err != nil {
		return nil, err
	}
	if backend != nil {
		if err := store.refreshBackendLocked(); err != nil {
			return nil, err
		}
	}
	return store, nil
}

func (s *Store) StatePersistenceMode() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.backend != nil {
		return s.backend.Mode()
	}
	return "local-json"
}

func (s *Store) RecordBundle(value Bundle) (Bundle, error) {
	if value.RecordedAt.IsZero() {
		value.RecordedAt = time.Now().UTC()
	}
	if err := value.Validate(); err != nil {
		return Bundle{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return Bundle{}, err
	}
	if _, found := s.bundles[value.EvidenceBundleID]; found {
		return Bundle{}, fmt.Errorf("%w: duplicate evidence bundle %q", ErrInvalidRecord, value.EvidenceBundleID)
	}
	s.bundles[value.EvidenceBundleID] = value
	if err := s.persistLocked(); err != nil {
		return Bundle{}, err
	}
	return value, nil
}

func (s *Store) RecordDecision(value Decision) (Decision, error) {
	if value.RecordedAt.IsZero() {
		value.RecordedAt = time.Now().UTC()
	}
	if err := value.Validate(); err != nil {
		return Decision{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return Decision{}, err
	}
	if _, found := s.decisions[value.ReviewDecisionID]; found {
		return Decision{}, fmt.Errorf("%w: duplicate review decision %q", ErrInvalidRecord, value.ReviewDecisionID)
	}
	if _, found := s.bundles[value.EvidenceBundleID]; !found {
		return Decision{}, fmt.Errorf("%w: review decision references unknown evidence bundle", ErrInvalidRecord)
	}
	s.decisions[value.ReviewDecisionID] = value
	if err := s.persistLocked(); err != nil {
		return Decision{}, err
	}
	return value, nil
}

func (s *Store) FindDecision(id string) (Decision, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return Decision{}, err
	}
	value, found := s.decisions[id]
	if !found {
		return Decision{}, ErrNotFound
	}
	return value, nil
}

// ListByMission returns Kernel-owned review truth for a Mission. Hosts read
// this projection and must not reconstruct review or closure state locally.
func (s *Store) ListByMission(missionID string) ([]Bundle, []Decision, []ClosureRecord) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = s.refreshBackendLocked()
	bundles := make([]Bundle, 0)
	decisions := make([]Decision, 0)
	closures := make([]ClosureRecord, 0)
	for _, bundle := range s.bundles {
		if bundle.MissionID == missionID {
			bundles = append(bundles, bundle)
		}
	}
	for _, decision := range s.decisions {
		bundle, found := s.bundles[decision.EvidenceBundleID]
		if found && bundle.MissionID == missionID {
			decisions = append(decisions, decision)
		}
	}
	for _, closure := range s.closures {
		if closure.MissionID == missionID {
			closures = append(closures, closure)
		}
	}
	sort.Slice(bundles, func(i, j int) bool { return bundles[i].RecordedAt.Before(bundles[j].RecordedAt) })
	sort.Slice(decisions, func(i, j int) bool { return decisions[i].RecordedAt.Before(decisions[j].RecordedAt) })
	sort.Slice(closures, func(i, j int) bool { return closures[i].RecordedAt.Before(closures[j].RecordedAt) })
	return bundles, decisions, closures
}

func (s *Store) RecordClosure(value ClosureRecord) (ClosureRecord, error) {
	if value.RecordedAt.IsZero() {
		value.RecordedAt = time.Now().UTC()
	}
	if err := value.Validate(); err != nil {
		return ClosureRecord{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return ClosureRecord{}, err
	}
	if _, found := s.closures[value.ClosureRecordID]; found {
		return ClosureRecord{}, fmt.Errorf("%w: duplicate closure record %q", ErrInvalidRecord, value.ClosureRecordID)
	}
	if _, found := s.decisions[value.ReviewDecisionID]; !found {
		return ClosureRecord{}, fmt.Errorf("%w: closure references unknown review decision", ErrInvalidRecord)
	}
	s.closures[value.ClosureRecordID] = value
	if err := s.persistLocked(); err != nil {
		return ClosureRecord{}, err
	}
	return value, nil
}
