package gerpjava

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/ai-development-kernel/ai-development-kernel/kernel/gateway"
)

const DocumentCapabilitiesReadCommand = "gerp.document-capabilities.read"

type DocumentCapabilitiesTarget struct {
	baseURL               *url.URL
	httpClient            *http.Client
	authorizationProvider AuthorizationProvider
}

type documentCapabilitiesResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    []struct {
		DocumentType             string `json:"documentType"`
		BusinessCode             string `json:"businessCode"`
		FieldPackageBacked       bool   `json:"fieldPackageBacked"`
		ActionDecisionRegistered bool   `json:"actionDecisionRegistered"`
		Pilot                    bool   `json:"pilot"`
	} `json:"data"`
}

func NewDocumentCapabilitiesTarget(config AccessProfileTargetConfig) (*DocumentCapabilitiesTarget, error) {
	accessProfileTarget, err := NewAccessProfileTarget(config)
	if err != nil {
		return nil, err
	}
	return &DocumentCapabilitiesTarget{
		baseURL:               accessProfileTarget.baseURL,
		httpClient:            accessProfileTarget.httpClient,
		authorizationProvider: accessProfileTarget.authorizationProvider,
	}, nil
}

func (t *DocumentCapabilitiesTarget) Execute(ctx context.Context, envelope gateway.Envelope) (gateway.TargetResult, error) {
	authorization, err := t.authorizationProvider.Authorization(ctx, envelope)
	if err != nil {
		return gateway.TargetResult{}, fmt.Errorf("%w: %v", ErrMissingAuthorization, err)
	}
	if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(authorization)), "bearer ") {
		return gateway.TargetResult{}, ErrMissingAuthorization
	}
	endpoint := t.baseURL.JoinPath("/api/v1/document-capabilities")
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return gateway.TargetResult{}, err
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Authorization", authorization)
	request.Header.Set("X-AI-Kernel-Trace-Id", envelope.TraceID)
	request.Header.Set("X-AI-Kernel-Idempotency-Key", envelope.IdempotencyKey)
	response, err := t.httpClient.Do(request)
	if err != nil {
		return gateway.TargetResult{}, fmt.Errorf("%w: %v", gateway.ErrTargetUnavailable, err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 2<<20))
	if err != nil {
		return gateway.TargetResult{}, err
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return gateway.TargetResult{}, fmt.Errorf(
			"%w: %w http=%d",
			gateway.ErrUpstreamRejected,
			ErrGERPRejectedRequest,
			response.StatusCode,
		)
	}

	var payload documentCapabilitiesResponse
	if err := json.Unmarshal(body, &payload); err != nil {
		return gateway.TargetResult{}, fmt.Errorf("%w: %v", ErrUnexpectedResponse, err)
	}
	if payload.Code != http.StatusOK {
		return gateway.TargetResult{}, fmt.Errorf(
			"%w: %w code=%d message=%s",
			gateway.ErrUpstreamRejected,
			ErrGERPRejectedRequest,
			payload.Code,
			payload.Message,
		)
	}
	profiles := make([]map[string]any, 0, len(payload.Data))
	for _, profile := range payload.Data {
		profiles = append(profiles, map[string]any{
			"documentType":             profile.DocumentType,
			"businessCode":             profile.BusinessCode,
			"fieldPackageBacked":       profile.FieldPackageBacked,
			"actionDecisionRegistered": profile.ActionDecisionRegistered,
			"pilot":                    profile.Pilot,
		})
	}
	return gateway.TargetResult{
		Reference: fmt.Sprintf("gerp://document-capabilities/%d", len(profiles)),
		Output: map[string]any{
			"source":       "gerp.document-capabilities",
			"profileCount": len(profiles),
			"profiles":     profiles,
		},
	}, nil
}
