package webhook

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

	"github.com/ai-development-kernel/ai-development-kernel/audit"
)

type Dispatcher struct {
	endpoint string
	secret   []byte
	client   *http.Client
	retries  int
}

func New(endpoint string, secret string) (*Dispatcher, error) {
	parsed, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil, errors.New("webhook endpoint must be an absolute HTTP or HTTPS URL")
	}
	if strings.TrimSpace(secret) == "" {
		return nil, errors.New("webhook HMAC secret is required")
	}
	return &Dispatcher{
		endpoint: parsed.String(),
		secret:   []byte(secret),
		client:   &http.Client{Timeout: 5 * time.Second},
		retries:  2,
	}, nil
}

func (d *Dispatcher) Dispatch(record audit.Record) {
	go func() {
		if err := d.Send(context.Background(), record); err != nil {
			fmt.Printf("kernel webhook delivery failed: %v\n", err)
		}
	}()
}

func (d *Dispatcher) Send(ctx context.Context, record audit.Record) error {
	body, err := json.Marshal(map[string]any{
		"type":       "kernel.execution.completed",
		"occurredAt": time.Now().UTC(),
		"evidence":   record.Evidence,
		"result":     record.Result,
	})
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
		request.Header.Set("X-AI-Kernel-Event", "kernel.execution.completed")
		request.Header.Set("X-AI-Kernel-Signature", "sha256="+sign(d.secret, body))
		response, err := d.client.Do(request)
		if err == nil && response != nil {
			response.Body.Close()
			if response.StatusCode >= 200 && response.StatusCode < 300 {
				return nil
			}
			err = fmt.Errorf("webhook returned HTTP %d", response.StatusCode)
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

func sign(secret []byte, body []byte) string {
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}
