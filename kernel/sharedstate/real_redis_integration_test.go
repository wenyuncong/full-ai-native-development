package sharedstate_test

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/kernel/gateway"
	"github.com/ai-development-kernel/ai-development-kernel/mission"
	"github.com/ai-development-kernel/ai-development-kernel/scheduler"
)

func TestRealRedisCompatibleSharedState(t *testing.T) {
	address := strings.TrimSpace(os.Getenv("AI_KERNEL_REAL_REDIS_ADDRESS"))
	if address == "" {
		t.Skip("AI_KERNEL_REAL_REDIS_ADDRESS is not set")
	}
	prefix := strings.TrimSpace(os.Getenv("AI_KERNEL_REAL_REDIS_KEY_PREFIX"))
	if prefix == "" {
		prefix = "test:real-redis:" + time.Now().UTC().Format("20060102150405")
	}
	client := scheduler.RedisCoordinator{Address: address, Key: prefix + ":kernel"}
	defer func() {
		_, _ = client.Command([]string{"DEL",
			prefix + ":kernel",
			prefix + ":kernel:epoch",
			prefix + ":mission",
			prefix + ":idempotency:idem-a",
			prefix + ":idempotency:idem-b",
		})
	}()

	now := time.Date(2026, 8, 12, 3, 45, 0, 0, time.UTC)
	ownership, err := client.Acquire("node-a", time.Minute, now)
	if err != nil {
		t.Fatalf("acquire Redis-compatible lease: %v", err)
	}
	if ownership.NodeID != "node-a" || ownership.Epoch < 1 {
		t.Fatalf("unexpected ownership: %#v", ownership)
	}
	if _, err := client.Acquire("node-b", time.Minute, now.Add(time.Second)); !errors.Is(err, scheduler.ErrNotCoordinator) {
		t.Fatalf("second node must be fenced, got %v", err)
	}
	if _, err := client.Renew("node-a", ownership.Epoch, time.Minute, now.Add(2*time.Second)); err != nil {
		t.Fatalf("renew Redis-compatible lease: %v", err)
	}

	firstMissions, err := mission.NewPersistentStoreWithBackend("", mission.RedisStateBackend{Client: client, Key: prefix + ":mission"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := firstMissions.Create(mission.Mission{
		MissionID: "mission-real-redis", ProjectID: "project", Title: "Real Redis Mission",
		Status: mission.StatusDraft, PolicyRef: "policy://test", Acceptance: []string{"created"}, CreatedAt: now,
	}); err != nil {
		t.Fatalf("create mission in Redis-compatible store: %v", err)
	}
	secondMissions, err := mission.NewPersistentStoreWithBackend("", mission.RedisStateBackend{Client: client, Key: prefix + ":mission"})
	if err != nil {
		t.Fatal(err)
	}
	if found, err := secondMissions.Find("mission-real-redis"); err != nil || found.Version != 1 {
		t.Fatalf("mission reload from Redis-compatible store = %#v, err = %v", found, err)
	}

	firstID := gateway.RedisIdempotencyStore{Client: client, Key: prefix + ":idempotency"}
	secondID := gateway.RedisIdempotencyStore{Client: client, Key: prefix + ":idempotency"}
	_, replayed, token, err := firstID.Begin("idem-a", time.Minute)
	if err != nil || replayed || token == "" {
		t.Fatalf("idempotency begin replayed=%v token=%q err=%v", replayed, token, err)
	}
	if _, _, _, err := secondID.Begin("idem-a", time.Minute); !errors.Is(err, gateway.ErrIdempotencyInProgress) {
		t.Fatalf("pending idempotency claim must be fenced, got %v", err)
	}
}
