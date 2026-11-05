//go:build saas

package standalonesaas

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/ai-development-kernel/ai-development-kernel/kernel/gateway"
)

const QuotaReadCommand = "saas.quota.read"

// QuotaTarget reads quota/limits from the standalone SaaS workspace.
type QuotaTarget struct {
	root string
}

func NewQuotaTarget(root string) (*QuotaTarget, error) {
	resolved, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(resolved); err != nil {
		return nil, err
	}
	return &QuotaTarget{root: resolved}, nil
}

func (t *QuotaTarget) Execute(_ context.Context, _ gateway.Envelope) (gateway.TargetResult, error) {
	path := filepath.Join(t.root, "quota.json")
	content, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return gateway.TargetResult{}, fmt.Errorf("%w: quota.json is missing", gateway.ErrTargetUnavailable)
	}
	if err != nil {
		return gateway.TargetResult{}, err
	}
	var quota map[string]any
	if err := json.Unmarshal(content, &quota); err != nil {
		return gateway.TargetResult{}, fmt.Errorf("%w: invalid quota.json: %v", gateway.ErrUpstreamRejected, err)
	}
	sum := sha256.Sum256(content)
	return gateway.TargetResult{
		Reference: "standalone-saas://quota/" + hex.EncodeToString(sum[:8]),
		Output: map[string]any{
			"source": "standalone-saas.quota",
			"quota":  quota,
		},
	}, nil
}
