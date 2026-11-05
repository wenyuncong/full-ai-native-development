package host_test

import (
	"errors"
	"os"
	"path/filepath"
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

func TestLoadFileRejectsUnknownField(t *testing.T) {
	path := filepath.Join(t.TempDir(), "kernel-host.json")
	content := `{
  "hostId": "example.host",
  "version": "0.1.0",
  "capabilities": [{
    "command": "example.status.read",
    "version": "0.1.0",
    "riskLevel": "L0",
    "requiredRoles": ["developer"]
  }],
  "unexpected": true
}`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := host.LoadFile(path); err == nil {
		t.Fatal("expected unknown field rejection")
	}
}

func TestLoadFilesRegistersIndependentManifests(t *testing.T) {
	directory := t.TempDir()
	first := filepath.Join(directory, "first.json")
	second := filepath.Join(directory, "second.json")
	for path, content := range map[string]string{
		first:  `{"hostId":"example.first","version":"0.1.0","capabilities":[{"command":"example.first.read","version":"0.1.0","riskLevel":"L0","requiredRoles":["developer"]}]}`,
		second: `{"hostId":"example.second","version":"0.1.0","capabilities":[{"command":"example.second.read","version":"0.1.0","riskLevel":"L1","requiredRoles":["operator"]}]}`,
	} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	registry, err := host.LoadFiles([]string{first, second})
	if err != nil {
		t.Fatal(err)
	}
	if owner, found := registry.CapabilityOwner("example.second.read"); !found || owner != "example.second" {
		t.Fatalf("owner = %q, found = %t", owner, found)
	}
}
