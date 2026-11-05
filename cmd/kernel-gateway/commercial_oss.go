//go:build !saas

package main

import (
	"fmt"
	"net/http"

	"github.com/ai-development-kernel/ai-development-kernel/auth"
	"github.com/ai-development-kernel/ai-development-kernel/kernel/gateway"
	"github.com/ai-development-kernel/ai-development-kernel/policy"
)

func commercialInitImpl(authMode string) (*commercialContext, auth.Authenticator, bool, error) {
	if authMode == "saas" {
		return nil, nil, false, fmt.Errorf("AI_KERNEL_AUTH_MODE=saas requires the commercial build: rebuild with -tags saas (this binary is OSS-only)")
	}
	return nil, nil, false, nil
}

func commercialRegisterImpl(mux *http.ServeMux, ctx *commercialContext, platformBootstrapped bool) {
	// no-op in OSS build.
}

func commercialStandaloneImpl() (map[string]gateway.Target, map[string]policy.Requirement, bool, error) {
	// no-op in OSS build.
	return nil, nil, false, nil
}

func commercialStatusCommandsImpl() []string { return nil }

func commercialEnabledImpl() bool { return false }
