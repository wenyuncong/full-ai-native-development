// Package workbuddy is the Kernel adapter for the Tencent WorkBuddy
// Enterprise open platform (2026-09 release). The Kernel only governs
// actions: it validates the envelope, forwards bearer-authenticated calls,
// and records the upstream reference. It does not reason, route agents, or
// interpret WorkBuddy session semantics.
//
// Grounded facts (https://cloud.tencent.com/document/product/1831/140342):
//   - Base path: /v2/enterprises/{enterpriseId}/managedagent
//   - Auth:      Authorization: Bearer pt_<appKey> (application identity) or
//               Authorization: Bearer <ck_keyID>.<secret> (personal identity)
//   - Envelope:  {"code":0,"data":<business>,"msg":"OK","requestId":"..."};
//               business errors carry a non-zero/string code.
//   - 401 missing/invalid/expired credential, 403 enterprise mismatch,
//               429 rate limited.
//   - Control-plane host: 未查到（公开文档仅给出 base path；tencentcloudapi.com
//     域名对应 TC3-HMAC 签名面，非本 Bearer 面）。BaseURL 必须由配置填入。
package workbuddy

import (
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

const (
	// SkillsReadCommand lists available skills (capability discovery).
	SkillsReadCommand = "workbuddy.skills.read"
	// SessionSubmitCommand creates an Agent session (submit a task).
	SessionSubmitCommand = "workbuddy.session.submit"
	// SessionsObserveCommand lists sessions (observe).
	SessionsObserveCommand = "workbuddy.sessions.observe"
)

const (
	defaultPageSize    = 20
	maxResponseBytes   = 1 << 20
	defaultHTTPTimeout = 30 * time.Second
)

var (
	ErrInvalidBaseURL    = errors.New("WorkBuddy base URL must be an absolute HTTP or HTTPS URL")
	ErrInvalidEnterprise = errors.New("WorkBuddy enterprise id is required")
	ErrMissingAPIKey    = errors.New("WorkBuddy API key is required (pt_ app key or ck_ personal key)")
	ErrInvalidPayload   = errors.New("WorkBuddy request payload is invalid")
)

// Client is the shared HTTP client for the WorkBuddy managedagent surface.
type Client struct {
	baseURL      *url.URL
	enterpriseID string
	apiKey       string
	httpClient   *http.Client
}

type ClientConfig struct {
	BaseURL      string
	EnterpriseID string
	APIKey       string
	HTTPClient   *http.Client
}

type responseEnvelope struct {
	Code      json.RawMessage `json:"code"`
	Data      json.RawMessage `json:"data"`
	Msg       string          `json:"msg"`
	RequestID string          `json:"requestId"`
}

func NewClient(config ClientConfig) (*Client, error) {
	rawBase := strings.TrimSpace(config.BaseURL)
	if rawBase == "" {
		return nil, ErrInvalidBaseURL
	}
	baseURL, err := url.Parse(rawBase)
	if err != nil || baseURL.Scheme == "" || baseURL.Host == "" ||
		(baseURL.Scheme != "http" && baseURL.Scheme != "https") || baseURL.User != nil {
		return nil, ErrInvalidBaseURL
	}
	if strings.TrimSpace(config.EnterpriseID) == "" {
		return nil, ErrInvalidEnterprise
	}
	if strings.TrimSpace(config.APIKey) == "" {
		return nil, ErrMissingAPIKey
	}
	httpClient := config.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultHTTPTimeout}
	}
	return &Client{
		baseURL:      baseURL,
		enterpriseID: strings.TrimSpace(config.EnterpriseID),
		apiKey:       strings.TrimSpace(config.APIKey),
		httpClient:   httpClient,
	}, nil
}

// endpoint joins the managedagent base path with the given suffix.
func (c *Client) endpoint(suffix string) *url.URL {
	resolved := *c.baseURL
	resolved.Path = strings.TrimSuffix(resolved.Path, "/") +
		"/v2/enterprises/" + url.PathEscape(c.enterpriseID) +
		"/managedagent/" + strings.TrimPrefix(suffix, "/")
	return &resolved
}

func (c *Client) newRequest(method string, endpoint *url.URL, body io.Reader, traceID, idempotencyKey string) (*http.Request, error) {
	request, err := http.NewRequest(method, endpoint.String(), body)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Authorization", "Bearer "+c.apiKey)
	request.Header.Set("X-AI-Kernel-Trace-Id", traceID)
	request.Header.Set("X-AI-Kernel-Idempotency-Key", idempotencyKey)
	return request, nil
}

// do executes the request and unwraps the WorkBuddy envelope.
// The caller owns request construction; this handles status codes, envelope
// decoding, and error mapping.
func (c *Client) do(request *http.Request) (data json.RawMessage, requestID string, err error) {
	response, err := c.httpClient.Do(request)
	if err != nil {
		return nil, "", fmt.Errorf("%w: %v", gateway.ErrTargetUnavailable, err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))
	if err != nil {
		return nil, "", err
	}
	switch response.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, "", fmt.Errorf("%w: WorkBuddy rejected credential: http=%d", gateway.ErrUpstreamRejected, response.StatusCode)
	case http.StatusTooManyRequests:
		return nil, "", fmt.Errorf("%w: WorkBuddy rate limited: http=%d", gateway.ErrUpstreamRejected, response.StatusCode)
	}
	if response.StatusCode >= http.StatusInternalServerError {
		return nil, "", fmt.Errorf("%w: WorkBuddy request failed: http=%d", gateway.ErrTargetUnavailable, response.StatusCode)
	}
	if response.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("%w: WorkBuddy request rejected: http=%d", gateway.ErrUpstreamRejected, response.StatusCode)
	}
	var envelope responseEnvelope
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, "", fmt.Errorf("%w: decode WorkBuddy envelope: %v", gateway.ErrUpstreamRejected, err)
	}
	if !isEnvelopeOK(envelope.Code) {
		return nil, envelope.RequestID, fmt.Errorf(
			"%w: WorkBuddy business error code=%s msg=%s",
			gateway.ErrUpstreamRejected, strings.Trim(string(envelope.Code), `"`), envelope.Msg,
		)
	}
	return envelope.Data, envelope.RequestID, nil
}

func isEnvelopeOK(raw json.RawMessage) bool {
	var number int
	if err := json.Unmarshal(raw, &number); err == nil {
		return number == 0
	}
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return false
	}
	return false
}
