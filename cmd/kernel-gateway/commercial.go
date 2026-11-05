package main

// commercial.go — neutral hook surface between the OSS kernel and the
// commercial (//go:build saas) layer.
//
// This file is build-tag-free. It declares the *shape* of every call site in
// main.go that needs commercial behaviour, but never references commercial
// types. The two concrete implementations live in commercial_saas.go
// (//go:build saas) and commercial_oss.go (//go:build !saas); exactly one is
// linked per build.

import (
	"net/http"

	"github.com/ai-development-kernel/ai-development-kernel/auth"
	"github.com/ai-development-kernel/ai-development-kernel/kernel/gateway"
	"github.com/ai-development-kernel/ai-development-kernel/policy"
)

// commercialContext is an opaque handle to the commercial (SaaS) layer. In
// OSS builds it is nil; in saas builds it carries the *saas.Service needed
// for route registration and middleware. main.go never inspects its fields.
type commercialContext struct {
	inner any
}

// commercialInitFromEnvironment wires the commercial auth/service layer.
//
// Called once at gateway startup. The authMode parameter is the lowercased
// AI_KERNEL_AUTH_MODE value. When authMode != "saas" both builds return
// (nil, nil, false, nil) immediately so the caller can fall through to
// local/OSS auth. In saas builds this opens the saas DB, constructs the
// service, runs platform bootstrap, and returns the authenticator. In OSS
// builds it returns an error telling the operator to rebuild with -tags
// saas.
//
// Returns: (ctx, authenticator, platformBootstrapped, err).
func commercialInitFromEnvironment(authMode string) (*commercialContext, auth.Authenticator, bool, error) {
	return commercialInitImpl(authMode)
}

// commercialRegisterRoutes mounts the commercial HTTP routes onto mux. It is
// a no-op when ctx is nil (OSS build or saas mode disabled).
func commercialRegisterRoutes(mux *http.ServeMux, ctx *commercialContext, platformBootstrapped bool) {
	if ctx == nil {
		return
	}
	commercialRegisterImpl(mux, ctx, platformBootstrapped)
}

// commercialStandaloneTargetsFromEnvironment returns the 5 standalone-saas
// bridge targets and their policy requirements when
// AI_KERNEL_STANDALONE_SAAS_ROOT is set. In OSS builds it returns
// (nil, nil, false, nil).
func commercialStandaloneTargetsFromEnvironment() (map[string]gateway.Target, map[string]policy.Requirement, bool, error) {
	return commercialStandaloneImpl()
}

// commercialStatusCommands returns the list of standalone-saas command names
// for the /v1/saas/status endpoint when the bridge is enabled. In OSS builds
// it is always nil.
func commercialStatusCommands() []string {
	return commercialStatusCommandsImpl()
}

// commercialEnabled reports whether the commercial layer was linked into this
// binary. Used by /v1/saas/status to report enabled/disabled without
// exposing the underlying package.
func commercialEnabled() bool {
	return commercialEnabledImpl()
}
