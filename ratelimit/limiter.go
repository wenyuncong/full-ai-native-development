package ratelimit

import (
	"sync"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/policy"
)

type bucket struct {
	start time.Time
	count int
}

type Limiter struct {
	mu      sync.Mutex
	buckets map[string]bucket
	now     func() time.Time
}

func New() *Limiter {
	return &Limiter{buckets: make(map[string]bucket), now: time.Now}
}

func (l *Limiter) Allow(actor policy.Actor, command string, requirement policy.Requirement) bool {
	if requirement.RateLimit == 0 {
		return true
	}
	now := l.now()
	key := actor.TenantID + "\x00" + actor.Subject + "\x00" + command
	window := time.Duration(requirement.RateWindowSeconds) * time.Second
	l.mu.Lock()
	defer l.mu.Unlock()
	entry := l.buckets[key]
	if entry.start.IsZero() || now.Sub(entry.start) >= window {
		l.buckets[key] = bucket{start: now, count: 1}
		return true
	}
	if entry.count >= requirement.RateLimit {
		return false
	}
	entry.count++
	l.buckets[key] = entry
	return true
}
