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

const TenantInfoReadCommand = "saas.tenant.info.read"

// TenantInfoTarget reads tenant metadata from the standalone SaaS workspace.
type TenantInfoTarget struct {
	root string
}

func NewTenantInfoTarget(root string) (*TenantInfoTarget, error) {
	resolved, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(resolved); err != nil {
		return nil, err
	}
	return &TenantInfoTarget{root: resolved}, nil
}

func (t *TenantInfoTarget) Execute(_ context.Context, _ gateway.Envelope) (gateway.TargetResult, error) {
	path := filepath.Join(t.root, "tenant-info.json")
	content, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return gateway.TargetResult{}, fmt.Errorf("%w: tenant-info.json is missing", gateway.ErrTargetUnavailable)
	}
	if err != nil {
		return gateway.TargetResult{}, err
	}
	var info map[string]any
	if err := json.Unmarshal(content, &info); err != nil {
		return gateway.TargetResult{}, fmt.Errorf("%w: invalid tenant-info.json: %v", gateway.ErrUpstreamRejected, err)
	}
	sum := sha256.Sum256(content)
	return gateway.TargetResult{
		Reference: "standalone-saas://tenant-info/" + hex.EncodeToString(sum[:8]),
		Output: map[string]any{
			"source": "standalone-saas.tenant-info",
			"tenant": info,
		},
	}, nil
}
