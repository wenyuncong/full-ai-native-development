package doubaoark

import (
	"net/http"

	"github.com/ai-development-kernel/ai-development-kernel/kernel/gateway"
)

// AdapterConfig is the built-in default adapter configuration. Credentials
// are injected from the process environment; the config skeleton on disk
// never contains a key.
type AdapterConfig struct {
	BaseURL      string
	APIKey       string
	DefaultModel string
	HTTPClient   *http.Client
}

// RegisterTargets returns the command-ID to target map the gateway owns.
// The read capability target is always registered; the governed model
// invocation target is only registered when an API key is present, and a
// missing key degrades gracefully (empty map entry + reason) instead of
// failing startup.
func RegisterTargets(config AdapterConfig) (map[string]gateway.Target, string, error) {
	targets := map[string]gateway.Target{
		CapabilitiesReadCommand: NewCapabilitiesReadTarget(CapabilitiesReadTargetConfig{
			DefaultModel: config.DefaultModel,
		}),
	}
	if config.APIKey == "" {
		return targets, "Doubao Ark API key is not configured; doubao.chat.submit disabled", nil
	}
	submitTarget, err := NewChatSubmitTarget(ChatSubmitTargetConfig{
		BaseURL:      config.BaseURL,
		APIKey:       config.APIKey,
		DefaultModel: config.DefaultModel,
		HTTPClient:   config.HTTPClient,
	})
	if err != nil {
		return nil, "", err
	}
	targets[ChatSubmitCommand] = submitTarget
	return targets, "", nil
}
