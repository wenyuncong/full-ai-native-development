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

const UsageReadCommand = "saas.usage.read"

// UsageTarget reads usage statistics from the standalone SaaS workspace.
type UsageTarget struct {
	root string
}

func NewUsageTarget(root string) (*UsageTarget, error) {
	resolved, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(resolved); err != nil {
		return nil, err
	}
	return &UsageTarget{root: resolved}, nil
}

func (t *UsageTarget) Execute(_ context.Context, _ gateway.Envelope) (gateway.TargetResult, error) {
	path := filepath.Join(t.root, "usage.json")
	content, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return gateway.TargetResult{}, fmt.Errorf("%w: usage.json is missing", gateway.ErrTargetUnavailable)
	}
	if err != nil {
		return gateway.TargetResult{}, err
	}
	var usage map[string]any
	if err := json.Unmarshal(content, &usage); err != nil {
		return gateway.TargetResult{}, fmt.Errorf("%w: invalid usage.json: %v", gateway.ErrUpstreamRejected, err)
	}
	sum := sha256.Sum256(content)
	return gateway.TargetResult{
		Reference: "standalone-saas://usage/" + hex.EncodeToString(sum[:8]),
		Output: map[string]any{
			"source": "standalone-saas.usage",
			"usage":  usage,
		},
	}, nil
}
