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

const SubscriptionReadCommand = "saas.subscription.read"

// SubscriptionTarget reads subscription/plan status from the standalone SaaS workspace.
type SubscriptionTarget struct {
	root string
}

func NewSubscriptionTarget(root string) (*SubscriptionTarget, error) {
	resolved, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(resolved); err != nil {
		return nil, err
	}
	return &SubscriptionTarget{root: resolved}, nil
}

func (t *SubscriptionTarget) Execute(_ context.Context, _ gateway.Envelope) (gateway.TargetResult, error) {
	path := filepath.Join(t.root, "subscription.json")
	content, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return gateway.TargetResult{}, fmt.Errorf("%w: subscription.json is missing", gateway.ErrTargetUnavailable)
	}
	if err != nil {
		return gateway.TargetResult{}, err
	}
	var sub map[string]any
	if err := json.Unmarshal(content, &sub); err != nil {
		return gateway.TargetResult{}, fmt.Errorf("%w: invalid subscription.json: %v", gateway.ErrUpstreamRejected, err)
	}
	sum := sha256.Sum256(content)
	return gateway.TargetResult{
		Reference: "standalone-saas://subscription/" + hex.EncodeToString(sum[:8]),
		Output: map[string]any{
			"source":       "standalone-saas.subscription",
			"subscription": sub,
		},
	}, nil
}
