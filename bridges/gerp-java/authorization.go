package gerpjava

import (
	"context"
	"strings"

	"github.com/wenyuncong/full-ai-native-development/kernel/gateway"
)

type StaticAuthorizationProvider struct {
	Value string
}

func (p StaticAuthorizationProvider) Authorization(_ context.Context, _ gateway.Envelope) (string, error) {
	return strings.TrimSpace(p.Value), nil
}
