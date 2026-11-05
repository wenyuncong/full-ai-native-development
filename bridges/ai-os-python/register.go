package aiospython

import (
	"net/http"

	"github.com/ai-development-kernel/ai-development-kernel/kernel/gateway"
)

// AdapterConfig is the built-in default adapter configuration. The base URL
// defaults to the local AI-OS runtime; the bridge token is injected from the
// process environment and never written to the config skeleton.
type AdapterConfig struct {
	BaseURL     string
	BridgeToken string
	HTTPClient  *http.Client
}

// RegisterTargets returns the command-ID to target map the gateway owns.
// Runtime readiness and chat-capability reads are registered when the base
// URL is present; the governed safe-action target is only registered when the
// bridge token pair is configured. A missing base URL degrades gracefully
// with an empty map plus a reason, never a fatal error.
func RegisterTargets(config AdapterConfig) (map[string]gateway.Target, string, error) {
	baseURL := config.BaseURL
	if baseURL == "" {
		baseURL = "http://127.0.0.1:8000"
	}
	readyTarget, err := NewRuntimeReadyTarget(RuntimeReadyTargetConfig{
		BaseURL:    baseURL,
		HTTPClient: config.HTTPClient,
	})
	if err != nil {
		return map[string]gateway.Target{}, "AI-OS base URL is not configured", nil
	}
	targets := map[string]gateway.Target{
		RuntimeReadyReadCommand: readyTarget,
	}
	capabilityTarget, err := NewChatCapabilitiesTarget(RuntimeReadyTargetConfig{
		BaseURL:    baseURL,
		HTTPClient: config.HTTPClient,
	})
	if err != nil {
		return targets, "AI-OS base URL is not configured", nil
	}
	targets[ChatCapabilitiesReadCommand] = capabilityTarget
	if config.BridgeToken == "" {
		return targets, "AI-OS bridge token is not configured; aios.agent.run.safe disabled", nil
	}
	safeActionTarget, err := NewAgentSafeActionTarget(AgentSafeActionTargetConfig{
		BaseURL:     baseURL,
		BridgeToken: config.BridgeToken,
		HTTPClient:  config.HTTPClient,
	})
	if err != nil {
		return targets, "AI-OS bridge token is invalid; aios.agent.run.safe disabled", nil
	}
	targets[AgentRunSafeCommand] = safeActionTarget
	return targets, "", nil
}
