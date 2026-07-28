package aiospython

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

const RuntimeReadyReadCommand = "aios.runtime.ready.read"

var (
	ErrInvalidBaseURL = errors.New("AI-OS base URL must be an absolute HTTP or HTTPS URL")
	ErrNotReady       = errors.New("AI-OS runtime is not ready")
)

type RuntimeReadyTargetConfig struct {
	BaseURL    string
	HTTPClient *http.Client
}

type RuntimeReadyTarget struct {
	baseURL    *url.URL
	httpClient *http.Client
}

type readyResponse struct {
	Status   string `json:"status"`
	Database bool   `json:"database"`
	Registry struct {
		Status          string   `json:"status"`
		RegisteredCount int      `json:"registered_count"`
		DiscoveredCount int      `json:"discovered_count"`
		MissingRequired []string `json:"missing_required_atoms"`
		ScanErrors      []string `json:"scan_errors"`
	} `json:"registry"`
}

func NewRuntimeReadyTarget(config RuntimeReadyTargetConfig) (*RuntimeReadyTarget, error) {
	baseURL, err := url.Parse(config.BaseURL)
	if err != nil || baseURL.Scheme == "" || baseURL.Host == "" ||
		(baseURL.Scheme != "http" && baseURL.Scheme != "https") || baseURL.User != nil {
		return nil, ErrInvalidBaseURL
	}
	httpClient := config.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	return &RuntimeReadyTarget{baseURL: baseURL, httpClient: httpClient}, nil
}

func (t *RuntimeReadyTarget) Execute(ctx context.Context, envelope gateway.Envelope) (gateway.TargetResult, error) {
	endpoint := t.baseURL.JoinPath("/api/v1/ready")
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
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
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return gateway.TargetResult{}, err
	}
	if response.StatusCode != http.StatusOK {
		return gateway.TargetResult{}, fmt.Errorf("%w: %v http=%d", gateway.ErrTargetUnavailable, ErrNotReady, response.StatusCode)
	}
	var ready readyResponse
	if err := json.Unmarshal(body, &ready); err != nil {
		return gateway.TargetResult{}, err
	}
	if !strings.EqualFold(ready.Status, "ready") || !ready.Database ||
		!strings.EqualFold(ready.Registry.Status, "ready") || len(ready.Registry.MissingRequired) > 0 {
		return gateway.TargetResult{}, fmt.Errorf("%w: %v", gateway.ErrTargetUnavailable, ErrNotReady)
	}
	return gateway.TargetResult{
		Reference: fmt.Sprintf(
			"aios://runtime-ready/registry-%d",
			ready.Registry.RegisteredCount,
		),
		Output: map[string]any{
			"source":          "aios.runtime.ready",
			"status":          ready.Status,
			"databaseReady":   ready.Database,
			"registryStatus":  ready.Registry.Status,
			"registeredCount": ready.Registry.RegisteredCount,
			"discoveredCount": ready.Registry.DiscoveredCount,
			"missingRequired": ready.Registry.MissingRequired,
			"scanErrors":      ready.Registry.ScanErrors,
		},
	}, nil
}
