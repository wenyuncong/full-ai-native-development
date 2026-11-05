// Package aiosworkspace is the governed bridge over the AI-OS workspace
// REST surface (projects and project conversations). The Kernel only
// validates envelopes, forwards bounded requests and records evidence; it
// never reasons or holds the workspace data. Mutating commands are gated by
// the external human-confirmation protocol before they execute.
package aiosworkspace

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

const defaultBaseURL = "http://127.0.0.1:8000"

var (
	// ErrInvalidBaseURL is returned when the configured base URL is not a
	// valid absolute HTTP(S) URL.
	ErrInvalidBaseURL = errors.New("AI-OS workspace base URL must be an absolute HTTP or HTTPS URL")
	// ErrInvalidPayload is returned when an envelope carries an unknown or
	// malformed field.
	ErrInvalidPayload = errors.New("AI-OS workspace payload is invalid")
	// ErrUpstream is returned when the AI-OS endpoint rejects the request.
	ErrUpstream = errors.New("AI-OS workspace upstream rejected the request")
)

// Client is the shared HTTP client for the AI-OS workspace surface.
type Client struct {
	baseURL    *url.URL
	httpClient *http.Client
}

// ClientConfig configures the shared client.
type ClientConfig struct {
	BaseURL    string
	HTTPClient *http.Client
}

// NewClient validates and builds the shared client.
func NewClient(config ClientConfig) (*Client, error) {
	raw := strings.TrimSpace(config.BaseURL)
	if raw == "" {
		raw = defaultBaseURL
	}
	baseURL, err := url.Parse(raw)
	if err != nil || baseURL.Scheme == "" || baseURL.Host == "" ||
		(baseURL.Scheme != "http" && baseURL.Scheme != "https") || baseURL.User != nil {
		return nil, ErrInvalidBaseURL
	}
	httpClient := config.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	return &Client{baseURL: baseURL, httpClient: httpClient}, nil
}

// do performs a bounded request and returns the decoded JSON body. A non-2xx
// status is mapped to an upstream error rather than silently accepted.
func (c *Client) do(ctx context.Context, method, path string, body any, envelope gateway.Envelope) (map[string]any, error) {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(encoded)
	}
	endpoint := c.baseURL.JoinPath(path)
	request, err := http.NewRequestWithContext(ctx, method, endpoint.String(), reader)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/json")
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	// The AI-OS local identity issues its loopback personal identity for
	// state-changing methods only when a trusted local Origin is present
	// (CSRF/Host-binding). The Kernel is a local governed client, so it
	// identifies the local surface as the request origin.
	request.Header.Set("Origin", c.baseURL.String())
	request.Header.Set("X-AI-Kernel-Trace-Id", envelope.TraceID)
	request.Header.Set("X-AI-Kernel-Idempotency-Key", envelope.IdempotencyKey)

	response, err := c.httpClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", gateway.ErrTargetUnavailable, err)
	}
	defer response.Body.Close()
	rawBody, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("%w: http=%d body=%s", ErrUpstream, response.StatusCode, strings.TrimSpace(string(rawBody)))
	}
	result := map[string]any{}
	if len(bytes.TrimSpace(rawBody)) > 0 {
		if err := json.Unmarshal(rawBody, &result); err != nil {
			return nil, fmt.Errorf("%w: decode response: %v", ErrUpstream, err)
		}
	}
	return result, nil
}

func stringField(payload map[string]any, key string, required bool, maxLen int) (string, error) {
	value, found := payload[key]
	if !found {
		if required {
			return "", fmt.Errorf("%w: %s is required", ErrInvalidPayload, key)
		}
		return "", nil
	}
	text, ok := value.(string)
	if !ok || len(text) > maxLen {
		return "", fmt.Errorf("%w: %s must be a string no longer than %d characters", ErrInvalidPayload, key, maxLen)
	}
	return strings.TrimSpace(text), nil
}

func rejectUnknownFields(payload map[string]any, allowed map[string]struct{}) error {
	for key := range payload {
		if _, ok := allowed[key]; !ok {
			return fmt.Errorf("%w: unsupported field %q", ErrInvalidPayload, key)
		}
	}
	return nil
}
