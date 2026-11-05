//go:build saas

// Package standalonesaas contains a self-contained adapter example for adopters.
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
	"strings"

	"github.com/ai-development-kernel/ai-development-kernel/kernel/gateway"
)

const WorkspaceStatusReadCommand = "example.workspace.status.read"

var ErrInvalidRoot = errors.New("standalone SaaS root directory is required")

type WorkspaceStatusTarget struct {
	root string
}

func NewWorkspaceStatusTarget(root string) (*WorkspaceStatusTarget, error) {
	resolved, err := filepath.Abs(strings.TrimSpace(root))
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, ErrInvalidRoot
	}
	return &WorkspaceStatusTarget{root: resolved}, nil
}

func (t *WorkspaceStatusTarget) Execute(_ context.Context, _ gateway.Envelope) (gateway.TargetResult, error) {
	path := filepath.Join(t.root, "kernel-status.json")
	content, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return gateway.TargetResult{}, fmt.Errorf("%w: kernel-status.json is missing", gateway.ErrTargetUnavailable)
	}
	if err != nil {
		return gateway.TargetResult{}, err
	}
	var status map[string]any
	if err := json.Unmarshal(content, &status); err != nil {
		return gateway.TargetResult{}, fmt.Errorf("%w: invalid kernel-status.json: %v", gateway.ErrUpstreamRejected, err)
	}
	sum := sha256.Sum256(content)
	return gateway.TargetResult{
		Reference: "standalone-saas://workspace-status/" + hex.EncodeToString(sum[:8]),
		Output: map[string]any{
			"source": "standalone-saas.workspace-status",
			"status": status,
		},
	}, nil
}
