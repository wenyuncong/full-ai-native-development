// Package adapters implements the versioned verifier/evidence adapter
// registry (G-4). Verifiers are pluggable: any implementation registered
// under a name+version can be selected by policy, and unknown versions fail
// closed.
package adapters

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
)

// Verifier is the pluggable evidence verifier interface. A verifier checks
// that evidence for an artifact satisfies a declared schema/rule version.
type Verifier interface {
	// Verify returns nil when evidence is valid for the artifact, or a
	// descriptive error. It must never panic on malformed input.
	Verify(artifact string, evidence []byte) error
	// Name is the stable verifier name, e.g. "audit-chain".
	Name() string
	// Version is the semantic version of this verifier implementation.
	Version() string
}

// EvidenceAdapter converts evidence produced by one runtime into the kernel
// evidence format, preserving provenance.
type EvidenceAdapter interface {
	// Adapt converts foreign evidence into kernel evidence with a new
	// version tag; the original bytes are preserved for audit.
	Adapt(runtime string, evidence []byte) (AdaptedEvidence, error)
}

// AdaptedEvidence is the normalized evidence record.
type AdaptedEvidence struct {
	Runtime   string `json:"runtime"`
	Version   string `json:"version"`
	Payload   []byte `json:"payload"`
	Original  []byte `json:"original"`
	AdaptedAt string `json:"adaptedAt"`
}

// Registry is the versioned verifier/evidence adapter registry.
type Registry struct {
	mu        sync.RWMutex
	verifiers map[string][]Verifier        // name -> versions (sorted desc)
	adapters  map[string][]EvidenceAdapter // runtime -> versions (sorted desc)
}

// NewRegistry creates an empty registry. It fails closed: a lookup for an
// unregistered name or a missing version returns an error.
func NewRegistry() *Registry {
	return &Registry{
		verifiers: map[string][]Verifier{},
		adapters:  map[string][]EvidenceAdapter{},
	}
}

// RegisterVerifier registers a verifier implementation.
func (registry *Registry) RegisterVerifier(verifier Verifier) error {
	if verifier == nil || strings.TrimSpace(verifier.Name()) == "" {
		return errors.New("verifier name is required")
	}
	if strings.TrimSpace(verifier.Version()) == "" {
		return fmt.Errorf("verifier %q requires a version", verifier.Name())
	}
	registry.mu.Lock()
	defer registry.mu.Unlock()
	for _, existing := range registry.verifiers[verifier.Name()] {
		if existing.Version() == verifier.Version() {
			return fmt.Errorf("verifier %q version %s already registered", verifier.Name(), verifier.Version())
		}
	}
	registry.verifiers[verifier.Name()] = append(registry.verifiers[verifier.Name()], verifier)
	sortVersions(registry.verifiers[verifier.Name()], func(item Verifier) string { return item.Version() })
	return nil
}

// RegisterAdapter registers an evidence adapter for a runtime.
func (registry *Registry) RegisterAdapter(runtime string, adapter EvidenceAdapter) error {
	runtime = strings.TrimSpace(runtime)
	if runtime == "" {
		return errors.New("adapter runtime is required")
	}
	registry.mu.Lock()
	defer registry.mu.Unlock()
	for _, existing := range registry.adapters[runtime] {
		if existingVersion(existing) == existingVersion(adapter) {
			return fmt.Errorf("adapter for %q version %s already registered", runtime, existingVersion(adapter))
		}
	}
	registry.adapters[runtime] = append(registry.adapters[runtime], adapter)
	sortVersioned(registry.adapters[runtime])
	return nil
}

// SelectVerifier returns the verifier for name at exactly version, or an
// error when absent (fail closed).
func (registry *Registry) SelectVerifier(name, version string) (Verifier, error) {
	registry.mu.RLock()
	defer registry.mu.RUnlock()
	for _, verifier := range registry.verifiers[name] {
		if verifier.Version() == version {
			return verifier, nil
		}
	}
	if version == "" && len(registry.verifiers[name]) > 0 {
		return registry.verifiers[name][0], nil // newest (sorted desc)
	}
	return nil, fmt.Errorf("verifier %q version %q is not registered", name, version)
}

// SelectAdapter returns the evidence adapter for a runtime.
func (registry *Registry) SelectAdapter(runtime string) (EvidenceAdapter, error) {
	registry.mu.RLock()
	defer registry.mu.RUnlock()
	if len(registry.adapters[runtime]) == 0 {
		return nil, fmt.Errorf("evidence adapter for runtime %q is not registered", runtime)
	}
	return registry.adapters[runtime][0], nil
}

// VerifierNames lists registered verifier names.
func (registry *Registry) VerifierNames() []string {
	registry.mu.RLock()
	defer registry.mu.RUnlock()
	names := make([]string, 0, len(registry.verifiers))
	for name := range registry.verifiers {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// AdapterRuntimes lists registered adapter runtimes.
func (registry *Registry) AdapterRuntimes() []string {
	registry.mu.RLock()
	defer registry.mu.RUnlock()
	runtimes := make([]string, 0, len(registry.adapters))
	for runtime := range registry.adapters {
		runtimes = append(runtimes, runtime)
	}
	sort.Strings(runtimes)
	return runtimes
}

func existingVersion(adapter EvidenceAdapter) string {
	return adapterVersion(adapter)
}

func adapterVersion(adapter EvidenceAdapter) string {
	type versioned interface{ Version() string }
	if value, ok := adapter.(versioned); ok {
		return value.Version()
	}
	return ""
}

func sortVersioned(items []EvidenceAdapter) {
	sort.Slice(items, func(i, j int) bool {
		return adapterVersion(items[i]) > adapterVersion(items[j])
	})
}

func sortVersions[T any](items []T, versionOf func(T) string) {
	sort.Slice(items, func(i, j int) bool {
		return versionOf(items[i]) > versionOf(items[j])
	})
}
