package ratelimit

import (
	"testing"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/policy"
)

func TestLimiterUsesTenantSubjectAndCommand(t *testing.T) {
	limiter := New()
	now := time.Date(2026, 7, 28, 0, 0, 0, 0, time.UTC)
	limiter.now = func() time.Time { return now }
	requirement := policy.Requirement{RateLimit: 1, RateWindowSeconds: 60}
	actor := policy.Actor{TenantID: "tenant", Subject: "subject"}
	if !limiter.Allow(actor, "demo.echo", requirement) {
		t.Fatal("first request should pass")
	}
	if limiter.Allow(actor, "demo.echo", requirement) {
		t.Fatal("second request should be limited")
	}
	if !limiter.Allow(policy.Actor{TenantID: "tenant", Subject: "other"}, "demo.echo", requirement) {
		t.Fatal("different actor should have its own limit")
	}
}
