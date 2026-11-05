// Package oademo provides an explicit adapter for the independent OA demo.
package oademo

import (
	"bytes"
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

const (
	LeaveRequestReadCommand     = "oa.leave.request.read"
	LeaveRequestCreateCommand   = "oa.leave.request.create"
	LeaveRequestDecisionCommand = "oa.leave.request.decision"
)

type TargetConfig struct {
	BaseURL string
	Client  *http.Client
}

type Target struct {
	baseURL string
	client  *http.Client
	command string
}

func NewTarget(config TargetConfig, command string) (*Target, error) {
	baseURL, err := url.Parse(strings.TrimRight(strings.TrimSpace(config.BaseURL), "/"))
	if err != nil || baseURL.Scheme == "" || baseURL.Host == "" {
		return nil, errors.New("OA demo base URL is required")
	}
	switch command {
	case LeaveRequestReadCommand, LeaveRequestCreateCommand, LeaveRequestDecisionCommand:
	default:
		return nil, fmt.Errorf("unsupported OA demo command %q", command)
	}
	client := config.Client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	return &Target{baseURL: baseURL.String(), client: client, command: command}, nil
}

func (target *Target) Execute(ctx context.Context, envelope gateway.Envelope) (gateway.TargetResult, error) {
	payload := map[string]any{
		"actor": map[string]any{
			"subject":  envelope.Actor.Subject,
			"tenantId": envelope.Actor.TenantID,
			"roles":    envelope.Actor.Roles,
		},
		"idempotencyKey": envelope.IdempotencyKey,
		"payload":        envelope.Payload,
	}
	path, method := route(target.command)
	body, err := json.Marshal(payload)
	if err != nil {
		return gateway.TargetResult{}, err
	}
	request, err := http.NewRequestWithContext(ctx, method, target.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return gateway.TargetResult{}, err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := target.client.Do(request)
	if err != nil {
		return gateway.TargetResult{}, fmt.Errorf("%w: %v", gateway.ErrTargetUnavailable, err)
	}
	defer response.Body.Close()
	content, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return gateway.TargetResult{}, err
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return gateway.TargetResult{}, fmt.Errorf("%w: OA returned %d: %s", gateway.ErrUpstreamRejected, response.StatusCode, strings.TrimSpace(string(content)))
	}
	var output map[string]any
	if err := json.Unmarshal(content, &output); err != nil {
		return gateway.TargetResult{}, fmt.Errorf("%w: OA response is not JSON", gateway.ErrUpstreamRejected)
	}
	return gateway.TargetResult{
		Reference: "oa-demo://" + strings.TrimPrefix(path, "/") + "/" + envelope.IdempotencyKey,
		Output:    output,
	}, nil
}

func route(command string) (path string, method string) {
	switch command {
	case LeaveRequestReadCommand:
		return "/internal/kernel/leave/read", http.MethodPost
	case LeaveRequestCreateCommand:
		return "/internal/kernel/leave/create", http.MethodPost
	default:
		return "/internal/kernel/leave/decision", http.MethodPost
	}
}
