package audit

import (
	"bufio"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

func Archive(path string, archiveDir string) (string, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(content)
	if err := os.MkdirAll(archiveDir, 0o755); err != nil {
		return "", err
	}
	name := fmt.Sprintf("audit-%s.jsonl", time.Now().UTC().Format("20060102T150405Z"))
	target := filepath.Join(archiveDir, name)
	if err := os.WriteFile(target, content, 0o600); err != nil {
		return "", err
	}
	manifest := map[string]any{
		"archive":      name,
		"sha256":       fmt.Sprintf("%x", sum[:]),
		"archivedAt":   time.Now().UTC(),
		"sourcePath":   filepath.Base(path),
		"deleteSource": false,
	}
	encoded, err := json.Marshal(manifest)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(target+".manifest.json", encoded, 0o600); err != nil {
		return "", err
	}
	return target, nil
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
