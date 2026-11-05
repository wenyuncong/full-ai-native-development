package audit

import (
	"bufio"
	"crypto/hmac"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

func (s *Store) writeAnchor() (Anchor, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.anchorPath == "" {
		return Anchor{}, errors.New("audit anchoring is not configured")
	}
	if !s.chain.Valid {
		return Anchor{}, errors.New("audit chain is not valid")
	}
	anchor := Anchor{
		RecordedAt: time.Now().UTC(),
		Sequence:   s.chain.Records,
		ChainHash:  s.chain.LatestHash,
	}
	if len(s.signingKey) > 0 {
		anchor.Signature = signature(s.signingKey, anchor.ChainHash)
	}
	if err := os.MkdirAll(filepath.Dir(s.anchorPath), 0o755); err != nil {
		return Anchor{}, err
	}
	encoded, err := json.Marshal(anchor)
	if err != nil {
		return Anchor{}, err
	}
	file, err := os.OpenFile(s.anchorPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return Anchor{}, err
	}
	defer file.Close()
	if _, err := file.Write(append(encoded, '\n')); err != nil {
		return Anchor{}, err
	}
	if err := file.Sync(); err != nil {
		return Anchor{}, err
	}
	s.chain.Anchors++
	return anchor, nil
}

func (s *Store) loadAnchors() error {
	if s.anchorPath == "" {
		return nil
	}
	file, err := os.Open(s.anchorPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		var anchor Anchor
		if err := json.Unmarshal(scanner.Bytes(), &anchor); err != nil {
			return fmt.Errorf("decode audit anchor: %w", err)
		}
		if anchor.ChainHash == "" {
			return errors.New("audit anchor has no chain hash")
		}
		if len(s.signingKey) > 0 && !hmac.Equal([]byte(anchor.Signature), []byte(signature(s.signingKey, anchor.ChainHash))) {
			return errors.New("audit anchor signature does not match")
		}
		s.chain.Anchors++
	}
	return scanner.Err()
}
