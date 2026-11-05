package taskrun

import (
	"os"
	"strings"
	"sync"
)

type Store struct {
	mu            sync.RWMutex
	root          string
	backend       StateBackend
	version       int64
	runs          map[string]Run
	approvals     map[string]Approval
	checkpoints   map[string][]Checkpoint
	receipts      map[string][]EffectReceipt
	compensations map[string]CompensationRequest
	leases        map[string]Lease
}

func NewStore() *Store {
	return &Store{
		runs:          make(map[string]Run),
		approvals:     make(map[string]Approval),
		checkpoints:   make(map[string][]Checkpoint),
		receipts:      make(map[string][]EffectReceipt),
		compensations: make(map[string]CompensationRequest),
		leases:        make(map[string]Lease),
	}
}

func NewPersistentStore(root string) (*Store, error) {
	return NewPersistentStoreWithBackend(root, nil)
}

func NewPersistentStoreWithBackend(root string, backend StateBackend) (*Store, error) {
	store := NewStore()
	store.root = strings.TrimSpace(root)
	store.backend = backend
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
