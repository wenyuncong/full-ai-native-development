package aiospython_test

import (
	"testing"

	aiospython "github.com/ai-development-kernel/ai-development-kernel/bridges/ai-os-python"
)

func TestRegisterTargetsRegistersReadWithoutBridgeToken(t *testing.T) {
	targets, reason, err := aiospython.RegisterTargets(aiospython.AdapterConfig{
		BaseURL: "https://aios.example.test",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, found := targets[aiospython.RuntimeReadyReadCommand]; !found {
		t.Fatal("runtime ready read must be registered with a base URL")
	}
	if _, found := targets[aiospython.ChatCapabilitiesReadCommand]; !found {
		t.Fatal("chat capabilities read must be registered with a base URL")
	}
	if _, found := targets[aiospython.AgentRunSafeCommand]; found {
		t.Fatal("safe action must not be registered without a bridge token")
	}
	if reason == "" {
		t.Fatal("expected disabled reason when bridge token is missing")
	}
}

func TestRegisterTargetsRegistersSafeActionWithBridgeToken(t *testing.T) {
	targets, reason, err := aiospython.RegisterTargets(aiospython.AdapterConfig{
		BaseURL:     "https://aios.example.test",
		BridgeToken: "bridge-secret",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, found := targets[aiospython.AgentRunSafeCommand]; !found {
		t.Fatal("safe action must be registered when bridge token is present")
	}
	if reason != "" {
		t.Fatalf("expected empty reason when fully enabled, got %q", reason)
	}
}

func TestRegisterTargetsDegradesWithoutBaseURL(t *testing.T) {
	targets, reason, err := aiospython.RegisterTargets(aiospython.AdapterConfig{BaseURL: "not a url"})
	if err != nil {
		t.Fatal(err)
	}
	if len(targets) != 0 {
		t.Fatalf("expected empty target map on invalid base URL, got %d", len(targets))
	}
	if reason == "" {
		t.Fatal("expected disabled reason on invalid base URL")
	}
}
