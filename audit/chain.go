package audit

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
)

func (s *Store) prepareChain(idempotencyKey string, record Record) (Record, error) {
	record.Evidence.ChainSequence = s.chain.Records + 1
	record.Evidence.PreviousChainHash = s.chain.LatestHash
	record.Evidence.ChainHash = ""
	record.Evidence.ChainSignature = ""
	hash, err := chainHash(idempotencyKey, record)
	if err != nil {
		return Record{}, err
	}
	record.Evidence.ChainHash = hash
	if len(s.signingKey) > 0 {
		record.Evidence.ChainSignature = signature(s.signingKey, hash)
	}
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
	entry.Evidence.ChainSignature = ""
	actualHash, err := chainHash(entry.IdempotencyKey, entry.Record)
	if err != nil {
		return err
	}
	if actualHash != expectedHash {
		return s.invalidateChain("audit chain hash does not match")
	}
	if len(s.signingKey) > 0 && !hmac.Equal([]byte(evidence.ChainSignature), []byte(signature(s.signingKey, expectedHash))) {
		return s.invalidateChain("audit chain signature does not match")
	}
	s.chain.Records++
	s.chain.LatestHash = expectedHash
	return nil
}

func signature(secret []byte, value string) string {
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(value))
	return fmt.Sprintf("%x", mac.Sum(nil))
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
