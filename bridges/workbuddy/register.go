package workbuddy

import (
	"net/http"

	"github.com/ai-development-kernel/ai-development-kernel/kernel/gateway"
)

// AdapterConfig is the built-in default adapter configuration. Credentials
// are injected from the process environment; the config skeleton on disk
// never contains a key.
type AdapterConfig struct {
	BaseURL      string
	EnterpriseID string
	APIKey       string
	HTTPClient   *http.Client
}

// RegisterTargets returns the command-ID to target map the gateway owns.
// All WorkBuddy control-plane endpoints require bearer auth, so a missing
// credential degrades gracefully: an empty map plus a reason string, never
// a fatal error.
func RegisterTargets(config AdapterConfig) (map[string]gateway.Target, string, error) {
	client, err := NewClient(ClientConfig{
		BaseURL:      config.BaseURL,
		EnterpriseID: config.EnterpriseID,
		APIKey:       config.APIKey,
		HTTPClient:   config.HTTPClient,
	})
	if err != nil {
		return map[string]gateway.Target{}, err.Error(), nil
	}
	skillsTarget, err := NewSkillsReadTarget(client)
	if err != nil {
		return nil, "", err
	}
	sessionTarget, err := NewSessionSubmitTarget(client)
	if err != nil {
		return nil, "", err
	}
	observeTarget, err := NewSessionsObserveTarget(client)
	if err != nil {
		return nil, "", err
	}
	return map[string]gateway.Target{
		SkillsReadCommand:      skillsTarget,
		SessionSubmitCommand:   sessionTarget,
		SessionsObserveCommand: observeTarget,
	}, "", nil
}
