package doubaoark

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/kernel/gateway"
)

// ChatSubmitCommand forwards a governed model invocation to the Volcano
// Ark (Doubao) OpenAI-compatible chat completions endpoint. The Kernel
// does not reason, select models, or parse tool-call semantics; it only
// validates the payload envelope, forwards the request, and records the
// upstream reference.
const ChatSubmitCommand = "doubao.chat.submit"

const (
	defaultArkBaseURL  = "https://ark.cn-beijing.volces.com/api/v3"
	maxMessages        = 32
	maxContentRunes    = 8000
	maxTotalPayloadKB  = 32
	defaultHTTPTimeout = 60 * time.Second
)

var (
	ErrInvalidBaseURL  = errors.New("Doubao Ark base URL must be an absolute HTTP or HTTPS URL")
	ErrInvalidPayload  = errors.New("Doubao Ark chat payload is invalid")
	ErrMissingAPIKey   = errors.New("Doubao Ark API key is required")
)

type ChatSubmitTargetConfig struct {
	BaseURL      string
	APIKey       string
	DefaultModel string
	HTTPClient   *http.Client
}

type ChatSubmitTarget struct {
	baseURL      *url.URL
	apiKey       string
	defaultModel string
	httpClient   *http.Client
}

type arkChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type arkChatRequest struct {
	Model    string            `json:"model"`
	Messages []arkChatMessage  `json:"messages"`
	Tools    []json.RawMessage `json:"tools,omitempty"`
}

type arkChatResponse struct {
	ID      string `json:"id"`
	Model   string `json:"model"`
	Choices []struct {
		Index        int `json:"index"`
		Message      struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
	Error *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func NewChatSubmitTarget(config ChatSubmitTargetConfig) (*ChatSubmitTarget, error) {
	rawBase := strings.TrimSpace(config.BaseURL)
	if rawBase == "" {
		rawBase = defaultArkBaseURL
	}
	baseURL, err := url.Parse(rawBase)
	if err != nil || baseURL.Scheme == "" || baseURL.Host == "" ||
		(baseURL.Scheme != "http" && baseURL.Scheme != "https") || baseURL.User != nil {
		return nil, ErrInvalidBaseURL
	}
	apiKey := strings.TrimSpace(config.APIKey)
	if apiKey == "" {
		return nil, ErrMissingAPIKey
	}
	httpClient := config.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultHTTPTimeout}
	}
	return &ChatSubmitTarget{
		baseURL:      baseURL,
		apiKey:       apiKey,
		defaultModel: strings.TrimSpace(config.DefaultModel),
		httpClient:   httpClient,
	}, nil
}

func (t *ChatSubmitTarget) Execute(ctx context.Context, envelope gateway.Envelope) (gateway.TargetResult, error) {
	request, err := t.buildRequest(ctx, envelope)
	if err != nil {
		return gateway.TargetResult{}, err
	}
	response, err := t.httpClient.Do(request)
	if err != nil {
		return gateway.TargetResult{}, fmt.Errorf("%w: %v", gateway.ErrTargetUnavailable, err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxTotalPayloadKB<<10))
	if err != nil {
		return gateway.TargetResult{}, err
	}
	if response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden {
		return gateway.TargetResult{}, fmt.Errorf("%w: Doubao Ark rejected credential: http=%d", gateway.ErrUpstreamRejected, response.StatusCode)
	}
	if response.StatusCode >= http.StatusInternalServerError {
		return gateway.TargetResult{}, fmt.Errorf("%w: Doubao Ark chat completion failed: http=%d", gateway.ErrTargetUnavailable, response.StatusCode)
	}
	if response.StatusCode != http.StatusOK {
		return gateway.TargetResult{}, fmt.Errorf("%w: Doubao Ark chat completion rejected: http=%d", gateway.ErrUpstreamRejected, response.StatusCode)
	}
	var payload arkChatResponse
	if err := json.Unmarshal(body, &payload); err != nil {
		return gateway.TargetResult{}, fmt.Errorf("%w: decode Doubao Ark response: %v", gateway.ErrUpstreamRejected, err)
	}
	if payload.Error != nil {
		return gateway.TargetResult{}, fmt.Errorf("%w: Doubao Ark error %s: %s", gateway.ErrUpstreamRejected, payload.Error.Code, payload.Error.Message)
	}
	if strings.TrimSpace(payload.ID) == "" || len(payload.Choices) == 0 {
		return gateway.TargetResult{}, fmt.Errorf("%w: Doubao Ark response was incomplete", gateway.ErrUpstreamRejected)
	}
	choice := payload.Choices[0]
	return gateway.TargetResult{
		Reference: fmt.Sprintf("doubao://chat-completion/%s", payload.ID),
		Output: map[string]any{
			"source":        "doubao.ark.chat-completion",
			"completionId":  payload.ID,
			"model":         payload.Model,
			"finishReason":  choice.FinishReason,
			"messageContent": choice.Message.Content,
			"usage": map[string]any{
				"promptTokens":     payload.Usage.PromptTokens,
				"completionTokens": payload.Usage.CompletionTokens,
				"totalTokens":      payload.Usage.TotalTokens,
			},
		},
	}, nil
}

func (t *ChatSubmitTarget) buildRequest(ctx context.Context, envelope gateway.Envelope) (*http.Request, error) {
	chat, err := chatRequestFromEnvelope(envelope.Payload, t.defaultModel)
	if err != nil {
		return nil, err
	}
	body, err := json.Marshal(chat)
	if err != nil {
		return nil, err
	}
	endpoint := t.baseURL.JoinPath("chat/completions")
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint.String(), strings.NewReader(string(body)))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+t.apiKey)
	request.Header.Set("X-AI-Kernel-Trace-Id", envelope.TraceID)
	request.Header.Set("X-AI-Kernel-Idempotency-Key", envelope.IdempotencyKey)
	return request, nil
}

func chatRequestFromEnvelope(payload map[string]any, defaultModel string) (arkChatRequest, error) {
	allowedKeys := map[string]struct{}{
		"model":    {},
		"messages": {},
		"tools":    {},
	}
	for key := range payload {
		if _, allowed := allowedKeys[key]; !allowed {
			return arkChatRequest{}, fmt.Errorf("%w: unsupported field %q", ErrInvalidPayload, key)
		}
	}
	model := strings.TrimSpace(defaultModel)
	if rawModel, found := payload["model"]; found {
		text, ok := rawModel.(string)
		if !ok || strings.TrimSpace(text) == "" || len(text) > 128 {
			return arkChatRequest{}, fmt.Errorf("%w: model must be a non-empty model id or endpoint id", ErrInvalidPayload)
		}
		model = strings.TrimSpace(text)
	}
	if model == "" {
		return arkChatRequest{}, fmt.Errorf("%w: model is required", ErrInvalidPayload)
	}
	rawMessages, found := payload["messages"].([]any)
	if !found || len(rawMessages) == 0 {
		return arkChatRequest{}, fmt.Errorf("%w: messages must be a non-empty array", ErrInvalidPayload)
	}
	if len(rawMessages) > maxMessages {
		return arkChatRequest{}, fmt.Errorf("%w: messages must not exceed %d entries", ErrInvalidPayload, maxMessages)
	}
	messages := make([]arkChatMessage, 0, len(rawMessages))
	for index, rawMessage := range rawMessages {
		entry, ok := rawMessage.(map[string]any)
		if !ok {
			return arkChatRequest{}, fmt.Errorf("%w: message %d must be an object", ErrInvalidPayload, index)
		}
		role, _ := entry["role"].(string)
		if !isAllowedRole(role) {
			return arkChatRequest{}, fmt.Errorf("%w: message %d role must be system, user, or assistant", ErrInvalidPayload, index)
		}
		content, _ := entry["content"].(string)
		if len([]rune(content)) > maxContentRunes {
			return arkChatRequest{}, fmt.Errorf("%w: message %d content exceeds %d runes", ErrInvalidPayload, index, maxContentRunes)
		}
		messages = append(messages, arkChatMessage{Role: role, Content: content})
	}
	chat := arkChatRequest{Model: model, Messages: messages}
	if rawTools, found := payload["tools"]; found {
		entries, ok := rawTools.([]any)
		if !ok {
			return arkChatRequest{}, fmt.Errorf("%w: tools must be an array", ErrInvalidPayload)
		}
		chat.Tools = make([]json.RawMessage, 0, len(entries))
		for index, rawTool := range entries {
			encoded, err := json.Marshal(rawTool)
			if err != nil {
				return arkChatRequest{}, fmt.Errorf("%w: tool %d is not serializable", ErrInvalidPayload, index)
			}
			chat.Tools = append(chat.Tools, encoded)
		}
	}
	return chat, nil
}

func isAllowedRole(role string) bool {
	switch role {
	case "system", "user", "assistant":
		return true
	default:
		return false
	}
}
