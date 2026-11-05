package workbuddy

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/ai-development-kernel/ai-development-kernel/kernel/gateway"
)

// SkillsReadTarget lists available skills for the enterprise (capability
// discovery, method=read).
type SkillsReadTarget struct {
	client *Client
}

func NewSkillsReadTarget(client *Client) (*SkillsReadTarget, error) {
	if client == nil {
		return nil, ErrMissingAPIKey
	}
	return &SkillsReadTarget{client: client}, nil
}

func (t *SkillsReadTarget) Execute(ctx context.Context, envelope gateway.Envelope) (gateway.TargetResult, error) {
	query := url.Values{}
	query.Set("page", "1")
	query.Set("pageSize", strconv.Itoa(defaultPageSize))
	endpoint := t.client.endpoint("skills")
	endpoint.RawQuery = query.Encode()
	request, err := t.client.newRequest(http.MethodGet, endpoint, nil, envelope.TraceID, envelope.IdempotencyKey)
	if err != nil {
		return gateway.TargetResult{}, err
	}
	data, requestID, err := t.client.do(request)
	if err != nil {
		return gateway.TargetResult{}, err
	}
	return gateway.TargetResult{
		Reference: fmt.Sprintf("workbuddy://skills/enterprise-%s", t.client.enterpriseID),
		Output: map[string]any{
			"source":    "workbuddy.enterprise.skills",
			"requestId": requestID,
			"skills":    data,
		},
	}, nil
}

// SessionSubmitTarget creates an Agent session (method=submit). The request
// body schema beyond the path agentId is 未查到（公开文档未返回可抓取的入参表），
// so the adapter forwards only the validated path parameter and an empty
// JSON body until the caller supplies a confirmed body contract.
type SessionSubmitTarget struct {
	client *Client
}

func NewSessionSubmitTarget(client *Client) (*SessionSubmitTarget, error) {
	if client == nil {
		return nil, ErrMissingAPIKey
	}
	return &SessionSubmitTarget{client: client}, nil
}

func (t *SessionSubmitTarget) Execute(ctx context.Context, envelope gateway.Envelope) (gateway.TargetResult, error) {
	agentID, _ := envelope.Payload["agentId"].(string)
	if agentID == "" || len(agentID) > 128 {
		return gateway.TargetResult{}, fmt.Errorf("%w: agentId is required", ErrInvalidPayload)
	}
	endpoint := t.client.endpoint("agents/" + url.PathEscape(agentID) + "/sessions")
	request, err := t.client.newRequest(http.MethodPost, endpoint, strings.NewReader("{}"), envelope.TraceID, envelope.IdempotencyKey)
	if err != nil {
		return gateway.TargetResult{}, err
	}
	request.Header.Set("Content-Type", "application/json")
	data, requestID, err := t.client.do(request)
	if err != nil {
		return gateway.TargetResult{}, err
	}
	var sessionID string
	var parsed struct {
		SessionID string `json:"sessionId"`
	}
	_ = json.Unmarshal(data, &parsed)
	sessionID = parsed.SessionID
	reference := fmt.Sprintf("workbuddy://session/%s/%s", agentID, sessionID)
	if sessionID == "" {
		reference = fmt.Sprintf("workbuddy://session/%s/%s", agentID, requestID)
	}
	return gateway.TargetResult{
		Reference: reference,
		Output: map[string]any{
			"source":    "workbuddy.enterprise.session",
			"agentId":   agentID,
			"requestId": requestID,
			"session":   data,
		},
	}, nil
}

// SessionsObserveTarget lists sessions for the enterprise (method=observe).
type SessionsObserveTarget struct {
	client *Client
}

func NewSessionsObserveTarget(client *Client) (*SessionsObserveTarget, error) {
	if client == nil {
		return nil, ErrMissingAPIKey
	}
	return &SessionsObserveTarget{client: client}, nil
}

func (t *SessionsObserveTarget) Execute(ctx context.Context, envelope gateway.Envelope) (gateway.TargetResult, error) {
	query := url.Values{}
	query.Set("page", "1")
	query.Set("pageSize", strconv.Itoa(defaultPageSize))
	endpoint := t.client.endpoint("sessions")
	endpoint.RawQuery = query.Encode()
	request, err := t.client.newRequest(http.MethodGet, endpoint, nil, envelope.TraceID, envelope.IdempotencyKey)
	if err != nil {
		return gateway.TargetResult{}, err
	}
	data, requestID, err := t.client.do(request)
	if err != nil {
		return gateway.TargetResult{}, err
	}
	return gateway.TargetResult{
		Reference: fmt.Sprintf("workbuddy://sessions/enterprise-%s", t.client.enterpriseID),
		Output: map[string]any{
			"source":    "workbuddy.enterprise.sessions",
			"requestId": requestID,
			"sessions":  data,
		},
	}, nil
}
