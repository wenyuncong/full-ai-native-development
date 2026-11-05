package aiospython

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/ai-development-kernel/ai-development-kernel/kernel/gateway"
)

const ChatCapabilitiesReadCommand = "aios.chat-capabilities.read"

type ChatCapabilitiesTarget struct {
	baseURL    string
	httpClient *http.Client
}

func NewChatCapabilitiesTarget(config RuntimeReadyTargetConfig) (*ChatCapabilitiesTarget, error) {
	readyTarget, err := NewRuntimeReadyTarget(config)
	if err != nil {
		return nil, err
	}
	return &ChatCapabilitiesTarget{
		baseURL:    readyTarget.baseURL.String(),
		httpClient: readyTarget.httpClient,
	}, nil
}

func (t *ChatCapabilitiesTarget) Execute(ctx context.Context, envelope gateway.Envelope) (gateway.TargetResult, error) {
	request, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		t.baseURL+"/api/v1/agent/chat-capabilities",
		nil,
	)
	if err != nil {
		return gateway.TargetResult{}, err
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("X-AI-Kernel-Trace-Id", envelope.TraceID)
	request.Header.Set("X-AI-Kernel-Idempotency-Key", envelope.IdempotencyKey)
	response, err := t.httpClient.Do(request)
	if err != nil {
		return gateway.TargetResult{}, fmt.Errorf("%w: %v", gateway.ErrTargetUnavailable, err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if err != nil {
		return gateway.TargetResult{}, err
	}
	if response.StatusCode != http.StatusOK {
		return gateway.TargetResult{}, fmt.Errorf("%w: AI-OS chat capabilities request failed: http=%d", gateway.ErrUpstreamRejected, response.StatusCode)
	}

	var payload struct {
		Success     bool           `json:"success"`
		TruthSource string         `json:"truth_source"`
		Defaults    map[string]any `json:"defaults"`
		ToolModes   []any          `json:"tool_modes"`
		Permissions []any          `json:"permission_modes"`
		Counts      map[string]any `json:"counts"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return gateway.TargetResult{}, err
	}
	if !payload.Success {
		return gateway.TargetResult{}, fmt.Errorf("%w: AI-OS chat capabilities response was not successful", gateway.ErrUpstreamRejected)
	}

	capabilityCount := integerValue(payload.Counts["capabilities"])
	return gateway.TargetResult{
		Reference: fmt.Sprintf("aios://chat-capabilities/%d", capabilityCount),
		Output: map[string]any{
			"source":              "aios.agent.chat-capabilities",
			"truthSource":         payload.TruthSource,
			"defaults":            payload.Defaults,
			"toolModeCount":       len(payload.ToolModes),
			"permissionModeCount": len(payload.Permissions),
			"capabilityCounts":    payload.Counts,
		},
	}, nil
}

func integerValue(value any) int {
	switch number := value.(type) {
	case float64:
		return int(number)
	case int:
		return number
	default:
		return 0
	}
}
