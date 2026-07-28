package host_test

import (
	"errors"
	"testing"

	"github.com/ai-development-kernel/ai-development-kernel/kernel/host"
)

func manifest(hostID, command string) host.Manifest {
	return host.Manifest{
		HostID:  hostID,
		Version: "0.1.0",
		Capabilities: []host.Capability{{
			Command:       command,
			Version:       "0.1.0",
			RiskLevel:     "L0",
			RequiredRoles: []string{"developer"},
		}},
	}
}

func TestRegistryFindsDeclaredCapability(t *testing.T) {
	registry, err := host.NewRegistry(manifest("example.one", "example.status.read"))
	if err != nil {
		t.Fatal(err)
	}
	capability, found := registry.Capability("example.status.read")
	if !found || capability.Command != "example.status.read" {
		t.Fatalf("capability = %#v, found = %t", capability, found)
	}
}

func TestRegistryRejectsDuplicateCapabilityAcrossHosts(t *testing.T) {
	_, err := host.NewRegistry(
		manifest("example.one", "example.status.read"),
		manifest("example.two", "example.status.read"),
	)
	if !errors.Is(err, host.ErrDuplicateCapability) {
		t.Fatalf("expected duplicate capability, got %v", err)
	}
}

func TestRegistryRejectsDuplicateHost(t *testing.T) {
	registry, err := host.NewRegistry(manifest("example.one", "example.status.read"))
	if err != nil {
		t.Fatal(err)
	}
	err = registry.Register(manifest("example.one", "example.other.read"))
	if !errors.Is(err, host.ErrDuplicateHost) {
		t.Fatalf("expected duplicate host, got %v", err)
	}
}
