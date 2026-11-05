package audit

import (
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/policy"
)

var ErrNotFound = errors.New("audit record not found")
var ErrStateConflict = errors.New("audit shared state version conflict")

type Evidence struct {
	ExecutionID           string          `json:"executionId"`
	Command               string          `json:"command"`
	RequestHash           string          `json:"requestHash"`
	PolicyDecision        policy.Decision `json:"policyDecision"`
	ConfirmationReference string          `json:"confirmationReference,omitempty"`
	TargetReference       string          `json:"targetReference"`
	ResultHash            string          `json:"resultHash"`
	RecordedAt            time.Time       `json:"recordedAt"`
	ChainSequence         int64           `json:"chainSequence,omitempty"`
	PreviousChainHash     string          `json:"previousChainHash,omitempty"`
	ChainHash             string          `json:"chainHash,omitempty"`
	ChainSignature        string          `json:"chainSignature,omitempty"`
}

type Record struct {
	Evidence Evidence `json:"evidence"`
	Result   any      `json:"result"`
}

type persistedRecord struct {
	IdempotencyKey string `json:"idempotencyKey"`
	Record
}

type persisted struct {
	Records []persistedRecord `json:"records"`
}

type ChainStatus struct {
	Enabled       bool   `json:"enabled"`
	Valid         bool   `json:"valid"`
	Records       int64  `json:"records"`
	LegacyRecords int64  `json:"legacyRecords"`
	LatestHash    string `json:"latestHash,omitempty"`
	Signed        bool   `json:"signed"`
	AnchorPath    string `json:"anchorPath,omitempty"`
	Anchors       int64  `json:"anchors,omitempty"`
	Failure       string `json:"failure,omitempty"`
}

type Store struct {
	mu            sync.RWMutex
	byExecutionID map[string]Record
	byIdempotency map[string]Record
	path          string
	backend       StateBackend
	version       int64
	chain         ChainStatus
	signingKey    []byte
	anchorPath    string
}

func NewStore() *Store {
	return &Store{
		byExecutionID: make(map[string]Record),
		byIdempotency: make(map[string]Record),
		chain: ChainStatus{
			Enabled: true,
			Valid:   true,
		},
	}
}

func NewPersistentStore(path string) (*Store, error) {
	return NewPersistentStoreWithOptions(path, Options{})
}

type Options struct {
	HMACSecret string
	AnchorPath string
	Backend    StateBackend
}

type Anchor struct {
	RecordedAt time.Time `json:"recordedAt"`
	Sequence   int64     `json:"sequence"`
	ChainHash  string    `json:"chainHash"`
	Signature  string    `json:"signature,omitempty"`
}

func NewPersistentStoreWithOptions(path string, options Options) (*Store, error) {
	store := NewStore()
	store.path = path
	store.backend = options.Backend
	store.signingKey = []byte(options.HMACSecret)
	store.anchorPath = options.AnchorPath
	store.chain.Signed = len(store.signingKey) > 0
	store.chain.AnchorPath = store.anchorPath
	if path == "" {
		if store.backend != nil {
			if err := store.refreshBackendLocked(); err != nil {
				return nil, err
			}
		}
		return store, nil
	}
	if err := store.load(); err != nil {
		return nil, err
	}
	if err := store.loadAnchors(); err != nil {
		return nil, err
	}
	if store.backend != nil {
		if err := store.refreshBackendLocked(); err != nil {
			return nil, err
		}
	}
	return store, nil
}

func (s *Store) FindByExecutionID(executionID string) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return Record{}, err
	}
	record, found := s.byExecutionID[executionID]
	if !found {
		return Record{}, ErrNotFound
	}
	return record, nil
}

func (s *Store) FindByIdempotency(key string) (Record, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = s.refreshBackendLocked()
	record, found := s.byIdempotency[key]
	return record, found
}

func (s *Store) Save(idempotencyKey string, record Record) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.backend != nil {
		return s.saveSharedLocked(idempotencyKey, record)
	}
	if existing, found := s.byIdempotency[idempotencyKey]; found {
		s.byExecutionID[existing.Evidence.ExecutionID] = existing
		return nil
	}
	chainedRecord, err := s.prepareChain(idempotencyKey, record)
	if err != nil {
		return fmt.Errorf("prepare audit chain: %w", err)
	}
	if err := s.append(persistedRecord{IdempotencyKey: idempotencyKey, Record: chainedRecord}); err != nil {
		return fmt.Errorf("persist audit record: %w", err)
	}
	s.chain.Records++
	s.chain.LatestHash = chainedRecord.Evidence.ChainHash
	s.byExecutionID[chainedRecord.Evidence.ExecutionID] = chainedRecord
	s.byIdempotency[idempotencyKey] = chainedRecord
	return nil
}

func (s *Store) List(limit int) []Record {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = s.refreshBackendLocked()
	records := make([]Record, 0, len(s.byExecutionID))
	for _, record := range s.byExecutionID {
		records = append(records, record)
	}
	sort.Slice(records, func(left, right int) bool {
		return records[left].Evidence.RecordedAt.After(records[right].Evidence.RecordedAt)
	})
	if limit > 0 && len(records) > limit {
		return records[:limit]
	}
	return records
}

func (s *Store) ChainStatus() ChainStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = s.refreshBackendLocked()
	return s.chain
}

func (s *Store) StatePersistenceMode() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.backend != nil {
		return s.backend.Mode()
	}
	return "local-jsonl"
}

func (s *Store) Anchor() (Anchor, error) {
	return s.writeAnchor()
}
