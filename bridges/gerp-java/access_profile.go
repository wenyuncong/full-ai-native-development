package gerpjava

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

const AccessProfileReadCommand = "gerp.access-profile.read"

var (
	ErrInvalidBaseURL        = errors.New("GERP base URL must be an absolute HTTP or HTTPS URL")
	ErrMissingAuthorization  = errors.New("GERP bridge requires delegated authorization")
	ErrUnexpectedResponse    = errors.New("GERP bridge received an unexpected response")
	ErrGERPRejectedRequest   = errors.New("GERP rejected access profile request")
	ErrMissingProfileVersion = errors.New("GERP access profile response did not include a profile version")
)

type AuthorizationProvider interface {
	Authorization(context.Context, gateway.Envelope) (string, error)
}

type AccessProfileTargetConfig struct {
	BaseURL               string
	HTTPClient            *http.Client
	AuthorizationProvider AuthorizationProvider
}

type AccessProfileTarget struct {
	baseURL               *url.URL
	httpClient            *http.Client
	authorizationProvider AuthorizationProvider
}

type accessProfileResponse struct {
	Code       int                  `json:"code"`
	Message    string               `json:"message"`
	ReasonCode string               `json:"reasonCode"`
	Data       accessProfilePayload `json:"data"`
}

type accessProfilePayload struct {
	ProfileVersion string `json:"profileVersion"`
	CompiledAt     string `json:"compiledAt"`
	Tenant         struct {
		ID     any    `json:"id"`
		Schema string `json:"schema"`
	} `json:"tenant"`
	User struct {
		ID       any      `json:"id"`
		Username string   `json:"username"`
		Roles    []string `json:"roles"`
	} `json:"user"`
}

func NewAccessProfileTarget(config AccessProfileTargetConfig) (*AccessProfileTarget, error) {
	baseURL, err := url.Parse(config.BaseURL)
	if err != nil || baseURL.Scheme == "" || baseURL.Host == "" ||
		(baseURL.Scheme != "http" && baseURL.Scheme != "https") || baseURL.User != nil {
		return nil, ErrInvalidBaseURL
	}
	if config.AuthorizationProvider == nil {
		return nil, ErrMissingAuthorization
	}
	httpClient := config.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	return &AccessProfileTarget{
		baseURL:               baseURL,
		httpClient:            httpClient,
		authorizationProvider: config.AuthorizationProvider,
	}, nil
}

func (t *AccessProfileTarget) BaseURL() string {
	return t.baseURL.String()
}

func (t *AccessProfileTarget) Execute(ctx context.Context, envelope gateway.Envelope) (gateway.TargetResult, error) {
	authorization, err := t.authorizationProvider.Authorization(ctx, envelope)
	if err != nil {
		return gateway.TargetResult{}, fmt.Errorf("%w: %v", ErrMissingAuthorization, err)
	}
	if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(authorization)), "bearer ") {
		return gateway.TargetResult{}, ErrMissingAuthorization
	}
	endpoint := t.baseURL.JoinPath("/api/v1/access-profile/current")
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
	// The access-profile is a full governance aggregate (tenant, user, roles,
	// route and field permissions); real deployments exceed 1 MiB, so cap the
	// bounded read at 8 MiB.
	body, err := io.ReadAll(io.LimitReader(response.Body, 8<<20))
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
	var payload accessProfileResponse
	if err := json.Unmarshal(body, &payload); err != nil {
		return gateway.TargetResult{}, fmt.Errorf("%w: %v", ErrUnexpectedResponse, err)
	}
	if payload.Code != http.StatusOK {
		return gateway.TargetResult{}, fmt.Errorf(
			"%w: %w code=%d reason=%s message=%s",
			gateway.ErrUpstreamRejected,
			ErrGERPRejectedRequest,
			payload.Code,
			payload.ReasonCode,
			payload.Message,
		)
	}
	if strings.TrimSpace(payload.Data.ProfileVersion) == "" {
		return gateway.TargetResult{}, ErrMissingProfileVersion
	}
	return gateway.TargetResult{
		Reference: "gerp://access-profile/" + url.PathEscape(payload.Data.ProfileVersion),
		Output: map[string]any{
			"source":         "gerp.access-profile.current",
			"profileVersion": payload.Data.ProfileVersion,
			"compiledAt":     payload.Data.CompiledAt,
			"tenant": map[string]any{
				"id":     payload.Data.Tenant.ID,
				"schema": payload.Data.Tenant.Schema,
			},
			"upstreamUser": map[string]any{
				"id":       payload.Data.User.ID,
				"username": payload.Data.User.Username,
				"roles":    payload.Data.User.Roles,
			},
		},
	}, nil
}
