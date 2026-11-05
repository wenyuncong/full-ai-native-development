package audit

import (
	"errors"
	"fmt"
	"sort"
)

func (s *Store) refreshBackendLocked() error {
	if s.backend == nil {
		return nil
	}
	value, version, err := s.backend.Load()
	if err != nil {
		return err
	}
	s.clearRecordsLocked()
	for _, entry := range value.Records {
		if entry.IdempotencyKey == "" || entry.Evidence.ExecutionID == "" {
			return errors.New("audit shared state contains an incomplete record")
		}
		if entry.Evidence.ChainHash == "" {
			if s.chain.Records > 0 {
				return s.invalidateChain("legacy audit record appears after chained audit record")
			}
			s.chain.LegacyRecords++
		} else if err := s.verifyAndAdvanceChain(entry); err != nil {
			return err
		}
		s.byExecutionID[entry.Evidence.ExecutionID] = entry.Record
		s.byIdempotency[entry.IdempotencyKey] = entry.Record
	}
	s.version = version
	return nil
}

func (s *Store) saveSharedLocked(idempotencyKey string, record Record) error {
	for attempt := 0; attempt < 2; attempt++ {
		if err := s.refreshBackendLocked(); err != nil {
			return err
		}
		if existing, found := s.byIdempotency[idempotencyKey]; found {
			s.byExecutionID[existing.Evidence.ExecutionID] = existing
			return nil
		}
		chainedRecord, err := s.prepareChain(idempotencyKey, record)
		if err != nil {
			return fmt.Errorf("prepare audit chain: %w", err)
		}
		entry := persistedRecord{IdempotencyKey: idempotencyKey, Record: chainedRecord}
		value := s.snapshotLocked()
		value.Records = append(value.Records, entry)
		nextVersion, err := s.backend.Save(s.version, value)
		if errors.Is(err, ErrStateConflict) {
			continue
		}
		if err != nil {
			return fmt.Errorf("persist audit shared state: %w", err)
		}
		s.version = nextVersion
		s.chain.Records++
		s.chain.LatestHash = chainedRecord.Evidence.ChainHash
		s.byExecutionID[chainedRecord.Evidence.ExecutionID] = chainedRecord
		s.byIdempotency[idempotencyKey] = chainedRecord
		return nil
	}
	return ErrStateConflict
}

func (s *Store) snapshotLocked() persisted {
	entries := make([]persistedRecord, 0, len(s.byIdempotency))
	for key, record := range s.byIdempotency {
		entries = append(entries, persistedRecord{IdempotencyKey: key, Record: record})
	}
	sort.Slice(entries, func(left, right int) bool {
		return entries[left].Evidence.ChainSequence < entries[right].Evidence.ChainSequence
	})
	return persisted{Records: entries}
}

func (s *Store) clearRecordsLocked() {
	s.byExecutionID = make(map[string]Record)
	s.byIdempotency = make(map[string]Record)
	s.chain = ChainStatus{
		Enabled:    true,
		Valid:      true,
		Signed:     len(s.signingKey) > 0,
		AnchorPath: s.anchorPath,
		Anchors:    s.chain.Anchors,
	}
}
