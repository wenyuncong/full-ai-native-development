package doubaoark

import (
	"context"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/kernel/gateway"
)

// CapabilitiesReadCommand declares the adapter's own capability manifest.
// Volcano Ark does not expose a public model-list REST endpoint (the model
// catalogue is a static documentation list), so discovery is local and does
// not call a remote endpoint.
const CapabilitiesReadCommand = "doubao.capabilities.read"

type CapabilitiesReadTargetConfig struct {
	DefaultModel string
}

type CapabilitiesReadTarget struct {
	defaultModel string
}

func NewCapabilitiesReadTarget(config CapabilitiesReadTargetConfig) *CapabilitiesReadTarget {
	return &CapabilitiesReadTarget{defaultModel: config.DefaultModel}
}

func (t *CapabilitiesReadTarget) Execute(_ context.Context, _ gateway.Envelope) (gateway.TargetResult, error) {
	output := map[string]any{
		"source":              "doubao.ark.capabilities",
		"auth":                "Authorization: Bearer <ARK_API_KEY>",
		"chatCompletionsPath": "/chat/completions",
		"toolCallSupported":   true,
		"modelsListEndpoint":  "未查到：火山方舟未提供公开的模型列表 REST 接口；模型清单见官方文档 https://www.volcengine.com/docs/82379/1799865",
		"documents":           []string{"https://www.volcengine.com/docs/82379/1554677"},
		"observedAt":          time.Now().UTC().Format(time.RFC3339),
	}
	if t.defaultModel != "" {
		output["defaultModel"] = t.defaultModel
	}
	return gateway.TargetResult{
		Reference: "doubao://capabilities/manifest",
		Output:    output,
	}, nil
}
