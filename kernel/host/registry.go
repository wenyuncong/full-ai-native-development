package host

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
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

func (r *Registry) CapabilityOwner(command string) (string, bool) {
	for hostID, manifest := range r.manifests {
		for _, capability := range manifest.Capabilities {
			if capability.Command == command {
				return hostID, true
			}
		}
	}
	return "", false
}

func (r *Registry) Declared(command string) (Capability, string, bool) {
	capability, found := r.Capability(command)
	if !found {
		return Capability{}, "", false
	}
	owner, _ := r.CapabilityOwner(command)
	return capability, owner, true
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

func LoadFile(path string) (Manifest, error) {
	resolved, err := filepath.Abs(path)
	if err != nil {
		return Manifest{}, err
	}
	file, err := os.Open(resolved)
	if err != nil {
		return Manifest{}, err
	}
	defer file.Close()

	var manifest Manifest
	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil {
		return Manifest{}, fmt.Errorf("decode host manifest %s: %w", resolved, err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		if err == nil {
			return Manifest{}, fmt.Errorf("decode host manifest %s: multiple JSON values are not allowed", resolved)
		}
		return Manifest{}, fmt.Errorf("decode host manifest %s: %w", resolved, err)
	}
	if err := validateManifest(manifest); err != nil {
		return Manifest{}, fmt.Errorf("validate host manifest %s: %w", resolved, err)
	}
	return manifest, nil
}

func LoadFiles(paths []string) (*Registry, error) {
	registry, err := NewRegistry()
	if err != nil {
		return nil, err
	}
	for _, path := range paths {
		if strings.TrimSpace(path) == "" {
			continue
		}
		manifest, err := LoadFile(path)
		if err != nil {
			return nil, err
		}
		if err := registry.Register(manifest); err != nil {
			return nil, err
		}
	}
	return registry, nil
}

func validateManifest(manifest Manifest) error {
	if len(strings.TrimSpace(manifest.HostID)) < 3 ||
		strings.TrimSpace(manifest.Version) == "" ||
		len(manifest.Capabilities) == 0 {
		return ErrInvalidManifest
	}
	commands := make(map[string]struct{}, len(manifest.Capabilities))
	for _, capability := range manifest.Capabilities {
		if len(strings.TrimSpace(capability.Command)) < 3 ||
			strings.TrimSpace(capability.Version) == "" ||
			!validLevel(capability.RiskLevel) {
			return fmt.Errorf("%w: incomplete capability", ErrInvalidManifest)
		}
		if capability.EvidenceLevel != "" && !validLevel(capability.EvidenceLevel) {
			return fmt.Errorf("%w: invalid evidence level %q", ErrInvalidManifest, capability.EvidenceLevel)
		}
		roles := make(map[string]struct{}, len(capability.RequiredRoles))
		for _, role := range capability.RequiredRoles {
			if strings.TrimSpace(role) == "" {
				return fmt.Errorf("%w: empty required role", ErrInvalidManifest)
			}
			if _, found := roles[role]; found {
				return fmt.Errorf("%w: duplicate required role %q", ErrInvalidManifest, role)
			}
			roles[role] = struct{}{}
		}
		if _, found := commands[capability.Command]; found {
			return fmt.Errorf("%w: %s", ErrDuplicateCapability, capability.Command)
		}
		commands[capability.Command] = struct{}{}
	}
	return nil
}

func validLevel(level string) bool {
	switch level {
	case "L0", "L1", "L2", "L3":
		return true
	default:
		return false
	}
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
