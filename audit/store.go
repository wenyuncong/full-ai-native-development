package audit

import (
	"bufio"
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
}

type Record struct {
	Evidence Evidence `json:"evidence"`
	Result   any      `json:"result"`
}

type persistedRecord struct {
	IdempotencyKey string `json:"idempotencyKey"`
	Record
}

type Store struct {
	mu            sync.RWMutex
	byExecutionID map[string]Record
	byIdempotency map[string]Record
	path          string
}

func NewStore() *Store {
	return &Store{
		byExecutionID: make(map[string]Record),
		byIdempotency: make(map[string]Record),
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
	if err := s.append(persistedRecord{IdempotencyKey: idempotencyKey, Record: record}); err != nil {
		return fmt.Errorf("persist audit record: %w", err)
	}
	s.byExecutionID[record.Evidence.ExecutionID] = record
	s.byIdempotency[idempotencyKey] = record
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
	for scanner.Scan() {
		var entry persistedRecord
		if err := json.Unmarshal(scanner.Bytes(), &entry); err != nil {
			return fmt.Errorf("decode audit journal: %w", err)
		}
		if entry.IdempotencyKey == "" || entry.Evidence.ExecutionID == "" {
			return errors.New("audit journal contains an incomplete record")
		}
		s.byExecutionID[entry.Evidence.ExecutionID] = entry.Record
		s.byIdempotency[entry.IdempotencyKey] = entry.Record
	}
	return scanner.Err()
}

func (s *Store) append(entry persistedRecord) error {
	if s.path == "" {
		return nil
	}
	encoded, err := json.Marshal(entry)
	if err != nil {
		return err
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
