package host

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

var (
	ErrInvalidManifest     = errors.New("host manifest requires host id, version, and capabilities")
	ErrDuplicateHost       = errors.New("host id is already registered")
	ErrDuplicateCapability = errors.New("capability command is already registered")
)

// Capability is the runtime representation of contracts/core/capability.schema.json.
type Capability struct {
	Command              string   `json:"command"`
	Version              string   `json:"version"`
	RiskLevel            string   `json:"riskLevel"`
	RequiredRoles        []string `json:"requiredRoles"`
	ConfirmationRequired bool     `json:"confirmationRequired"`
	InputSchema          string   `json:"inputSchema,omitempty"`
	EvidenceLevel        string   `json:"evidenceLevel,omitempty"`
}

// Manifest is the runtime representation of contracts/core/host-manifest.schema.json.
type Manifest struct {
	HostID       string       `json:"hostId"`
	Version      string       `json:"version"`
	Capabilities []Capability `json:"capabilities"`
}

type Registry struct {
	manifests    map[string]Manifest
	capabilities map[string]Capability
}

func NewRegistry(manifests ...Manifest) (*Registry, error) {
	registry := &Registry{
		manifests:    make(map[string]Manifest, len(manifests)),
		capabilities: make(map[string]Capability),
	}
	for _, manifest := range manifests {
		if err := registry.Register(manifest); err != nil {
			return nil, err
		}
	}
	return registry, nil
}

func (r *Registry) Register(manifest Manifest) error {
	if err := validateManifest(manifest); err != nil {
		return err
	}
	if _, found := r.manifests[manifest.HostID]; found {
		return fmt.Errorf("%w: %s", ErrDuplicateHost, manifest.HostID)
	}
	for _, capability := range manifest.Capabilities {
		if _, found := r.capabilities[capability.Command]; found {
			return fmt.Errorf("%w: %s", ErrDuplicateCapability, capability.Command)
		}
	}
	r.manifests[manifest.HostID] = cloneManifest(manifest)
	for _, capability := range manifest.Capabilities {
		r.capabilities[capability.Command] = cloneCapability(capability)
	}
	return nil
}

func (r *Registry) Capability(command string) (Capability, bool) {
	capability, found := r.capabilities[command]
	return cloneCapability(capability), found
}

func (r *Registry) Manifests() []Manifest {
	result := make([]Manifest, 0, len(r.manifests))
	for _, manifest := range r.manifests {
		result = append(result, cloneManifest(manifest))
	}
	slices.SortFunc(result, func(left, right Manifest) int {
		return strings.Compare(left.HostID, right.HostID)
	})
	return result
}

func validateManifest(manifest Manifest) error {
	if strings.TrimSpace(manifest.HostID) == "" ||
		strings.TrimSpace(manifest.Version) == "" ||
		len(manifest.Capabilities) == 0 {
		return ErrInvalidManifest
	}
	commands := make(map[string]struct{}, len(manifest.Capabilities))
	for _, capability := range manifest.Capabilities {
		if strings.TrimSpace(capability.Command) == "" ||
			strings.TrimSpace(capability.Version) == "" ||
			strings.TrimSpace(capability.RiskLevel) == "" {
			return fmt.Errorf("%w: incomplete capability", ErrInvalidManifest)
		}
		if _, found := commands[capability.Command]; found {
			return fmt.Errorf("%w: %s", ErrDuplicateCapability, capability.Command)
		}
		commands[capability.Command] = struct{}{}
	}
	return nil
}

func cloneManifest(manifest Manifest) Manifest {
	result := manifest
	result.Capabilities = make([]Capability, len(manifest.Capabilities))
	for index, capability := range manifest.Capabilities {
		result.Capabilities[index] = cloneCapability(capability)
	}
	return result
}

func cloneCapability(capability Capability) Capability {
	capability.RequiredRoles = append([]string(nil), capability.RequiredRoles...)
	return capability
}
