package aiospython

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/ai-development-kernel/ai-development-kernel/kernel/gateway"
)

const AgentRunSafeCommand = "aios.agent.run.safe"

var ErrInvalidSafeActionPayload = errors.New("AI-OS safe action payload is invalid")

type AgentSafeActionTargetConfig struct {
	BaseURL     string
	BridgeToken string
	HTTPClient  *http.Client
}

type AgentSafeActionTarget struct {
	baseURL     string
	bridgeToken string
	httpClient  *http.Client
}

type agentSafeActionPayload struct {
	Action         string `json:"action"`
	Input          string `json:"input,omitempty"`
	LifeID         string `json:"lifeId,omitempty"`
	ProjectID      string `json:"projectId,omitempty"`
	ConversationID string `json:"conversationId,omitempty"`
	Limit          int    `json:"limit,omitempty"`
}

type agentSafeActionResponse struct {
	Success     bool            `json:"success"`
	OperationID string          `json:"operation_id"`
	Action      string          `json:"action"`
	Replayed    bool            `json:"replayed"`
	Result      json.RawMessage `json:"result"`
	Evidence    struct {
		EvidenceID  string `json:"evidence_id"`
		Reference   string `json:"reference"`
		RequestHash string `json:"request_hash"`
		ResultHash  string `json:"result_hash"`
		RecordedAt  string `json:"recorded_at"`
	} `json:"evidence"`
	TruthSource string `json:"truth_source"`
	Error       string `json:"error"`
	ErrorCode   string `json:"error_code"`
}

func NewAgentSafeActionTarget(config AgentSafeActionTargetConfig) (*AgentSafeActionTarget, error) {
	readyTarget, err := NewRuntimeReadyTarget(RuntimeReadyTargetConfig{
		BaseURL:    config.BaseURL,
		HTTPClient: config.HTTPClient,
	})
	if err != nil {
		return nil, err
	}
	bridgeToken := strings.TrimSpace(config.BridgeToken)
	if bridgeToken == "" {
		return nil, errors.New("AI-OS safe action bridge token is required")
	}
	return &AgentSafeActionTarget{
		baseURL:     readyTarget.baseURL.String(),
		bridgeToken: bridgeToken,
		httpClient:  readyTarget.httpClient,
	}, nil
}

func (t *AgentSafeActionTarget) Execute(ctx context.Context, envelope gateway.Envelope) (gateway.TargetResult, error) {
	payload, err := safeActionPayloadFromEnvelope(envelope.Payload)
	if err != nil {
		return gateway.TargetResult{}, err
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return gateway.TargetResult{}, err
	}
	request, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		t.baseURL+"/api/v1/kernel/agent-safe-actions",
		bytes.NewReader(body),
	)
	if err != nil {
		return gateway.TargetResult{}, err
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-AI-Kernel-Bridge-Token", t.bridgeToken)
	request.Header.Set("X-AI-Kernel-Trace-Id", envelope.TraceID)
	request.Header.Set("X-AI-Kernel-Idempotency-Key", envelope.IdempotencyKey)
	request.Header.Set("X-AI-Kernel-Actor-Subject", envelope.Actor.Subject)
	request.Header.Set("X-AI-Kernel-Tenant-Id", envelope.Actor.TenantID)
	request.Header.Set("X-AI-Kernel-Actor-Roles", strings.Join(envelope.Actor.Roles, ","))

	response, err := t.httpClient.Do(request)
	if err != nil {
		return gateway.TargetResult{}, fmt.Errorf("%w: %v", gateway.ErrTargetUnavailable, err)
	}
	defer response.Body.Close()
	responseBody, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if err != nil {
		return gateway.TargetResult{}, err
	}
	if response.StatusCode >= http.StatusInternalServerError {
		return gateway.TargetResult{}, fmt.Errorf(
			"%w: AI-OS safe action request failed: http=%d",
			gateway.ErrTargetUnavailable,
			response.StatusCode,
		)
	}
	if response.StatusCode != http.StatusOK {
		return gateway.TargetResult{}, fmt.Errorf(
			"%w: AI-OS safe action request rejected: http=%d",
			gateway.ErrUpstreamRejected,
			response.StatusCode,
		)
	}

	var payloadResponse agentSafeActionResponse
	if err := json.Unmarshal(responseBody, &payloadResponse); err != nil {
		return gateway.TargetResult{}, err
	}
	if !payloadResponse.Success || strings.TrimSpace(payloadResponse.OperationID) == "" ||
		strings.TrimSpace(payloadResponse.Evidence.Reference) == "" {
		return gateway.TargetResult{}, fmt.Errorf(
			"%w: AI-OS safe action response was incomplete: %s",
			gateway.ErrUpstreamRejected,
			strings.TrimSpace(payloadResponse.Error),
		)
	}
	var result any
	if len(payloadResponse.Result) > 0 && string(payloadResponse.Result) != "null" {
		if err := json.Unmarshal(payloadResponse.Result, &result); err != nil {
			return gateway.TargetResult{}, fmt.Errorf("%w: decode AI-OS safe action result: %v", gateway.ErrUpstreamRejected, err)
		}
	}
	return gateway.TargetResult{
		Reference: payloadResponse.Evidence.Reference,
		Output: map[string]any{
			"source":      "aios.kernel_safe_action",
			"operationId": payloadResponse.OperationID,
			"action":      payloadResponse.Action,
			"replayed":    payloadResponse.Replayed,
			"truthSource": payloadResponse.TruthSource,
			"aiosEvidence": map[string]any{
				"evidenceId":  payloadResponse.Evidence.EvidenceID,
				"reference":   payloadResponse.Evidence.Reference,
				"requestHash": payloadResponse.Evidence.RequestHash,
				"resultHash":  payloadResponse.Evidence.ResultHash,
				"recordedAt":  payloadResponse.Evidence.RecordedAt,
			},
			"result": result,
		},
	}, nil
}

func safeActionPayloadFromEnvelope(payload map[string]any) (agentSafeActionPayload, error) {
	allowedKeys := map[string]struct{}{
		"action": {},
		"input": {},
		"lifeId": {},
		"projectId": {},
		"conversationId": {},
		"limit": {},
	}
	for key := range payload {
		if _, allowed := allowedKeys[key]; !allowed {
			return agentSafeActionPayload{}, fmt.Errorf("%w: unsupported field %q", ErrInvalidSafeActionPayload, key)
		}
	}
	action, ok := payload["action"].(string)
	if !ok || !isAllowedSafeAction(action) {
		return agentSafeActionPayload{}, fmt.Errorf("%w: action must be an allowlisted string", ErrInvalidSafeActionPayload)
	}
	input, err := optionalString(payload, "input", 2000)
	if err != nil {
		return agentSafeActionPayload{}, err
	}
	lifeID, err := optionalString(payload, "lifeId", 128)
	if err != nil {
		return agentSafeActionPayload{}, err
	}
	if action == "task.plan" && strings.TrimSpace(input) == "" {
		return agentSafeActionPayload{}, fmt.Errorf("%w: input is required for task.plan", ErrInvalidSafeActionPayload)
	}
	projectID, err := optionalString(payload, "projectId", 128)
	if err != nil {
		return agentSafeActionPayload{}, err
	}
	conversationID, err := optionalString(payload, "conversationId", 128)
	if err != nil {
		return agentSafeActionPayload{}, err
	}
	limit, err := optionalBoundedInt(payload, "limit", 20, 1, 200)
	if err != nil {
		return agentSafeActionPayload{}, err
	}
	if action == "governance.project-task-ledger.read" && strings.TrimSpace(projectID) == "" {
		return agentSafeActionPayload{}, fmt.Errorf("%w: projectId is required for project task ledger reads", ErrInvalidSafeActionPayload)
	}
	return agentSafeActionPayload{
		Action: action, Input: input, LifeID: lifeID,
		ProjectID: projectID, ConversationID: conversationID, Limit: limit,
	}, nil
}

func optionalString(payload map[string]any, key string, limit int) (string, error) {
	value, found := payload[key]
	if !found {
		return "", nil
	}
	text, ok := value.(string)
	if !ok || len(text) > limit {
		return "", fmt.Errorf("%w: %s must be a string no longer than %d characters", ErrInvalidSafeActionPayload, key, limit)
	}
	return text, nil
}

func optionalBoundedInt(payload map[string]any, key string, fallback, min, max int) (int, error) {
	value, found := payload[key]
	if !found {
		return fallback, nil
	}
	number, ok := value.(float64)
	if !ok || number != float64(int(number)) || int(number) < min || int(number) > max {
		return 0, fmt.Errorf("%w: %s must be an integer between %d and %d", ErrInvalidSafeActionPayload, key, min, max)
	}
	return int(number), nil
}

func isAllowedSafeAction(action string) bool {
	switch action {
	case "runtime.summary", "chat.capabilities.read", "task.plan", "governance.task-observability.read", "governance.atom-catalog.read", "governance.project-task-ledger.read", "governance.atom-completion.read":
		return true
	default:
		return false
	}
}
