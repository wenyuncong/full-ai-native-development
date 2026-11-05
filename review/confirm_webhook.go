package review

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ConfirmationDispatcher pushes a forced-confirmation event to the external
// conversation endpoint. It signs the raw body with HMAC-SHA256, matching the
// header style already used by webhook.Dispatcher.
type ConfirmationDispatcher struct {
	endpoint string
	secret   []byte
	client   *http.Client
	retries  int
}

// NewConfirmationDispatcher validates the endpoint and secret.
func NewConfirmationDispatcher(endpoint string, secret string) (*ConfirmationDispatcher, error) {
	parsed, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" ||
		(parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil, errors.New("confirmation webhook endpoint must be an absolute HTTP or HTTPS URL")
	}
	if strings.TrimSpace(secret) == "" {
		return nil, errors.New("confirmation webhook HMAC secret is required")
	}
	return &ConfirmationDispatcher{
		endpoint: parsed.String(),
		secret:   []byte(secret),
		client:   &http.Client{Timeout: 5 * time.Second},
		retries:  2,
	}, nil
}

// Push renders the event, signs it and POSTs it to the external endpoint.
func (d *ConfirmationDispatcher) Push(ctx context.Context, challenge ConfirmationChallenge) error {
	event, err := BuildEvent(challenge)
	if err != nil {
		return err
	}
	body, err := json.Marshal(event)
	if err != nil {
		return err
	}
	var lastErr error
	for attempt := 0; attempt <= d.retries; attempt++ {
		request, err := http.NewRequestWithContext(ctx, http.MethodPost, d.endpoint, bytes.NewReader(body))
		if err != nil {
			return err
		}
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("X-AI-Kernel-Event", "kernel.confirmation.required")
		request.Header.Set("X-AI-Kernel-Signature", "sha256="+signConfirmation(d.secret, body))
		request.Header.Set("X-AI-Kernel-Challenge", event.ChallengeID)
		response, err := d.client.Do(request)
		if err == nil && response != nil {
			response.Body.Close()
			if response.StatusCode >= 200 && response.StatusCode < 300 {
				return nil
			}
			err = fmt.Errorf("confirmation webhook returned HTTP %d", response.StatusCode)
		}
		lastErr = err
		if attempt < d.retries {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(attempt+1) * 50 * time.Millisecond):
			}
		}
	}
	return lastErr
}

func signConfirmation(secret []byte, body []byte) string {
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}
