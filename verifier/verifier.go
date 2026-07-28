package verifier

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"

	"github.com/ai-development-kernel/ai-development-kernel/audit"
)

var (
	ErrMissingReference = errors.New("evidence target reference is required")
	ErrRequestHash      = errors.New("evidence request hash does not match")
	ErrResultHash       = errors.New("evidence result hash does not match")
)

func Hash(value any) (string, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:]), nil
}

func Verify(record audit.Record, request any) error {
	if record.Evidence.TargetReference == "" {
		return ErrMissingReference
	}
	requestHash, err := Hash(request)
	if err != nil {
		return err
	}
	if requestHash != record.Evidence.RequestHash {
		return ErrRequestHash
	}
	resultHash, err := Hash(record.Result)
	if err != nil {
		return err
	}
	if resultHash != record.Evidence.ResultHash {
		return ErrResultHash
	}
	return nil
}
