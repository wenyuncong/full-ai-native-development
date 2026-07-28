package audit

import (
	"bufio"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/policy"
)

var ErrNotFound = errors.New("audit record not found")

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
}

type Record struct {
	Evidence Evidence `json:"evidence"`
	Result   any      `json:"result"`
}

type persistedRecord struct {
	IdempotencyKey string `json:"idempotencyKey"`
	Record
}

type ChainStatus struct {
	Enabled       bool   `json:"enabled"`
	Valid         bool   `json:"valid"`
	Records       int64  `json:"records"`
	LegacyRecords int64  `json:"legacyRecords"`
	LatestHash    string `json:"latestHash,omitempty"`
	Failure       string `json:"failure,omitempty"`
}

type Store struct {
	mu            sync.RWMutex
	byExecutionID map[string]Record
	byIdempotency map[string]Record
	path          string
	chain         ChainStatus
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
	store := NewStore()
	store.path = path
	if path == "" {
		return store, nil
	}
	if err := store.load(); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *Store) FindByExecutionID(executionID string) (Record, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	record, found := s.byExecutionID[executionID]
	if !found {
		return Record{}, ErrNotFound
	}
	return record, nil
}

func (s *Store) FindByIdempotency(key string) (Record, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	record, found := s.byIdempotency[key]
	return record, found
}

func (s *Store) Save(idempotencyKey string, record Record) error {
	s.mu.Lock()
	defer s.mu.Unlock()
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
	s.mu.RLock()
	defer s.mu.RUnlock()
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
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.chain
}

func (s *Store) load() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	file, err := os.Open(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 2<<20)
	seenChainedRecord := false
	for scanner.Scan() {
		var entry persistedRecord
		if err := json.Unmarshal(scanner.Bytes(), &entry); err != nil {
			return fmt.Errorf("decode audit journal: %w", err)
		}
		if entry.IdempotencyKey == "" || entry.Evidence.ExecutionID == "" {
			return errors.New("audit journal contains an incomplete record")
		}
		if entry.Evidence.ChainHash == "" {
			if seenChainedRecord {
				return s.invalidateChain("legacy audit record appears after chained audit record")
			}
			s.chain.LegacyRecords++
		} else {
			seenChainedRecord = true
			if err := s.verifyAndAdvanceChain(entry); err != nil {
				return err
			}
		}
		s.byExecutionID[entry.Evidence.ExecutionID] = entry.Record
		s.byIdempotency[entry.IdempotencyKey] = entry.Record
	}
	return scanner.Err()
}

func (s *Store) append(entry persistedRecord) error {
	encoded, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	if s.path == "" {
		return nil
	}
	file, err := os.OpenFile(s.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer file.Close()
	if _, err := file.Write(append(encoded, '\n')); err != nil {
		return err
	}
	return file.Sync()
}

func (s *Store) prepareChain(idempotencyKey string, record Record) (Record, error) {
	record.Evidence.ChainSequence = s.chain.Records + 1
	record.Evidence.PreviousChainHash = s.chain.LatestHash
	record.Evidence.ChainHash = ""
	hash, err := chainHash(idempotencyKey, record)
	if err != nil {
		return Record{}, err
	}
	record.Evidence.ChainHash = hash
	return record, nil
}

func (s *Store) verifyAndAdvanceChain(entry persistedRecord) error {
	evidence := entry.Evidence
	if evidence.ChainSequence != s.chain.Records+1 {
		return s.invalidateChain("audit chain sequence is not contiguous")
	}
	if evidence.PreviousChainHash != s.chain.LatestHash {
		return s.invalidateChain("audit chain previous hash does not match")
	}
	expectedHash := evidence.ChainHash
	entry.Evidence.ChainHash = ""
	actualHash, err := chainHash(entry.IdempotencyKey, entry.Record)
	if err != nil {
		return err
	}
	if actualHash != expectedHash {
		return s.invalidateChain("audit chain hash does not match")
	}
	s.chain.Records++
	s.chain.LatestHash = expectedHash
	return nil
}

func (s *Store) invalidateChain(message string) error {
	s.chain.Valid = false
	s.chain.Failure = message
	return errors.New(message)
}

func chainHash(idempotencyKey string, record Record) (string, error) {
	payload := struct {
		IdempotencyKey string `json:"idempotencyKey"`
		Record
	}{
		IdempotencyKey: idempotencyKey,
		Record:         record,
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(encoded)
	return fmt.Sprintf("%x", sum[:]), nil
}
