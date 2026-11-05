package audit_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/audit"
	"github.com/ai-development-kernel/ai-development-kernel/policy"
)

func TestPersistentStoreReloadsRecordAndListsNewestFirst(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	store, err := audit.NewPersistentStore(path)
	if err != nil {
		t.Fatalf("new persistent store: %v", err)
	}
	older := record("exec-old", time.Date(2026, 7, 28, 1, 0, 0, 0, time.UTC))
	newer := record("exec-new", time.Date(2026, 7, 28, 2, 0, 0, 0, time.UTC))
	if err := store.Save("key-old", older); err != nil {
		t.Fatalf("save older record: %v", err)
	}
	if err := store.Save("key-new", newer); err != nil {
		t.Fatalf("save newer record: %v", err)
	}

	reloaded, err := audit.NewPersistentStore(path)
	if err != nil {
		t.Fatalf("reload persistent store: %v", err)
	}
	found, err := reloaded.FindByExecutionID("exec-old")
	if err != nil || found.Evidence.ExecutionID != "exec-old" {
		t.Fatalf("reloaded record = %#v, err = %v", found, err)
	}
	listed := reloaded.List(1)
	if len(listed) != 1 || listed[0].Evidence.ExecutionID != "exec-new" {
		t.Fatalf("newest record = %#v", listed)
	}
	status := reloaded.ChainStatus()
	if !status.Valid || status.Records != 2 || status.LegacyRecords != 0 || status.LatestHash == "" {
		t.Fatalf("chain status = %#v", status)
	}
}

func TestPersistentStoreRejectsTamperedChainOnLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	store, err := audit.NewPersistentStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save("key-tamper", record("exec-tamper", time.Now().UTC())); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	tampered := strings.Replace(string(content), `"command":"demo.echo"`, `"command":"demo.changed"`, 1)
	if tampered == string(content) {
		t.Fatal("test journal did not contain expected command")
	}
	if err := os.WriteFile(path, []byte(tampered), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := audit.NewPersistentStore(path); err == nil || !strings.Contains(err.Error(), "audit chain hash") {
		t.Fatalf("expected chain integrity error, got %v", err)
	}
}

func TestPersistentStoreLoadsLegacyRecordsAndStartsNewChain(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	legacy := `{"idempotencyKey":"legacy-key","evidence":{"executionId":"exec-legacy","command":"demo.echo","requestHash":"request","policyDecision":{"allowed":true,"reason":"allowed","confirmationRequired":false},"targetReference":"demo://target","resultHash":"result","recordedAt":"2026-07-28T01:00:00Z"},"result":{"ok":true}}
`
	if err := os.WriteFile(path, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := audit.NewPersistentStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save("new-chain-key", record("exec-new-chain", time.Now().UTC())); err != nil {
		t.Fatal(err)
	}
	reloaded, err := audit.NewPersistentStore(path)
	if err != nil {
		t.Fatal(err)
	}
	status := reloaded.ChainStatus()
	if !status.Valid || status.LegacyRecords != 1 || status.Records != 1 || status.LatestHash == "" {
		t.Fatalf("chain status = %#v", status)
	}
}

func TestPersistentStoreSignsAndAnchorsChain(t *testing.T) {
	root := t.TempDir()
	store, err := audit.NewPersistentStoreWithOptions(filepath.Join(root, "audit.jsonl"), audit.Options{
		HMACSecret: "local-test-secret",
		AnchorPath: filepath.Join(root, "anchors.jsonl"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save("signed-key", record("exec-signed", time.Now().UTC())); err != nil {
		t.Fatal(err)
	}
	anchor, err := store.Anchor()
	if err != nil || anchor.Signature == "" {
		t.Fatalf("anchor = %#v, err = %v", anchor, err)
	}
	reloaded, err := audit.NewPersistentStoreWithOptions(filepath.Join(root, "audit.jsonl"), audit.Options{
		HMACSecret: "local-test-secret",
		AnchorPath: filepath.Join(root, "anchors.jsonl"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reloaded.ChainStatus().Signed || reloaded.ChainStatus().Anchors != 1 {
		t.Fatalf("status = %#v, err = %v", reloaded.ChainStatus(), err)
	}
}

func record(executionID string, recordedAt time.Time) audit.Record {
	return audit.Record{
		Evidence: audit.Evidence{
			ExecutionID:     executionID,
			Command:         "demo.echo",
			RequestHash:     "request",
			PolicyDecision:  policy.Decision{Allowed: true, Reason: "allowed"},
			TargetReference: "demo://target",
			ResultHash:      "result",
			RecordedAt:      recordedAt,
		},
		Result: map[string]any{"ok": true},
	}
}
