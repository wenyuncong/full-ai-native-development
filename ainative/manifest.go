// Package ainative validates the portable AI-native project declaration.
package ainative

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ai-development-kernel/ai-development-kernel/kernel/host"
	"github.com/ai-development-kernel/ai-development-kernel/projectmodel"
)

type Manifest struct {
	Version             string         `json:"version"`
	ProjectID           string         `json:"projectId"`
	AIRecognizable      bool           `json:"aiRecognizable"`
	SupportedAgentModes []string       `json:"supportedAgentModes"`
	Context             Context        `json:"context"`
	AgentRuntimes       []AgentRuntime `json:"agentRuntimes"`
	Orchestration       Orchestration  `json:"orchestration"`
}

type Context struct {
	ProjectMap   string `json:"projectMap"`
	HostManifest string `json:"hostManifest"`
	EvidenceRoot string `json:"evidenceRoot"`
}

type AgentRuntime struct {
	ID              string `json:"id"`
	Mode            string `json:"mode"`
	AdapterManifest string `json:"adapterManifest"`
}

type Orchestration struct {
	CapabilityRefs []string `json:"capabilityRefs"`
	Verification   []string `json:"verification"`
}

func Load(path string) (Manifest, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return Manifest{}, err
	}
	decoder := json.NewDecoder(strings.NewReader(string(content)))
	decoder.DisallowUnknownFields()
	var value Manifest
	if err := decoder.Decode(&value); err != nil {
		return Manifest{}, fmt.Errorf("decode AI-native project manifest: %w", err)
	}
	return value, nil
}

func Validate(value Manifest, project projectmodel.Map, manifest host.Manifest) error {
	if strings.TrimSpace(value.Version) == "" || strings.TrimSpace(value.ProjectID) == "" {
		return errors.New("AI-native project manifest requires version and projectId")
	}
	if value.ProjectID != project.ProjectID {
		return fmt.Errorf("AI-native project projectId %q does not match Project Map %q", value.ProjectID, project.ProjectID)
	}
	if !value.AIRecognizable {
		return errors.New("AI-native project must declare aiRecognizable=true")
	}
	if !hasBothModes(value.SupportedAgentModes) {
		return errors.New("AI-native project must support native and third-party agent modes")
	}
	if strings.TrimSpace(value.Context.ProjectMap) == "" || strings.TrimSpace(value.Context.HostManifest) == "" ||
		strings.TrimSpace(value.Context.EvidenceRoot) == "" {
		return errors.New("AI-native project context requires projectMap, hostManifest, and evidenceRoot")
	}
	if len(value.AgentRuntimes) == 0 {
		return errors.New("AI-native project requires at least one agent runtime adapter")
	}
	runtimeModes := make(map[string]struct{}, len(value.AgentRuntimes))
	for _, runtime := range value.AgentRuntimes {
		if strings.TrimSpace(runtime.ID) == "" || strings.TrimSpace(runtime.AdapterManifest) == "" {
			return errors.New("AI-native agent runtime requires id and adapterManifest")
		}
		if runtime.Mode != "native" && runtime.Mode != "third-party" {
			return fmt.Errorf("AI-native agent runtime %q has unsupported mode %q", runtime.ID, runtime.Mode)
		}
		runtimeModes[runtime.Mode] = struct{}{}
	}
	if !hasBothRuntimeModes(runtimeModes) {
		return errors.New("AI-native project must declare native and third-party runtime adapters")
	}
	if len(value.Orchestration.CapabilityRefs) == 0 || len(value.Orchestration.Verification) == 0 {
		return errors.New("AI-native project orchestration requires capabilityRefs and verification")
	}
	for _, capabilityID := range value.Orchestration.CapabilityRefs {
		capability, found := projectCapability(project, capabilityID)
		if !found {
			return fmt.Errorf("AI-native orchestration references unknown Project Map capability %q", capabilityID)
		}
		if strings.TrimSpace(capability.HostCommand) == "" {
			return fmt.Errorf("AI-native orchestration capability %q does not declare hostCommand", capabilityID)
		}
		if !hostCommand(manifest, capability.HostCommand) {
			return fmt.Errorf("AI-native orchestration command %q is not declared by Host", capability.HostCommand)
		}
	}
	return nil
}

func ValidateFiles(directory string) (Manifest, error) {
	path := filepath.Join(directory, "ai-native-project.json")
	value, err := Load(path)
	if err != nil {
		return Manifest{}, err
	}
	project, err := projectmodel.Load(filepath.Join(directory, value.Context.ProjectMap))
	if err != nil {
		return Manifest{}, fmt.Errorf("AI-native project Project Map: %w", err)
	}
	hostPath := filepath.Join(directory, value.Context.HostManifest)
	manifest, err := host.LoadFile(hostPath)
	if err != nil {
		return Manifest{}, fmt.Errorf("AI-native project Host manifest: %w", err)
	}
	if err := Validate(value, project, manifest); err != nil {
		return Manifest{}, err
	}
	for _, runtime := range value.AgentRuntimes {
		adapter, err := LoadAdapter(filepath.Join(directory, runtime.AdapterManifest))
		if err != nil {
			return Manifest{}, fmt.Errorf("AI-native project adapter %q: %w", runtime.ID, err)
		}
		if err := ValidateAdapter(adapter); err != nil {
			return Manifest{}, fmt.Errorf("AI-native project adapter %q: %w", runtime.ID, err)
		}
		if !adapterSupportsMode(adapter, runtime.Mode) {
			return Manifest{}, fmt.Errorf(
				"AI-native project adapter %q does not support runtime mode %q",
				runtime.ID,
				runtime.Mode,
			)
		}
	}
	return value, nil
}

func adapterSupportsMode(adapter AdapterManifest, mode string) bool {
	for _, candidate := range adapter.Modes {
		if candidate == mode {
			return true
		}
	}
	return false
}

func hasBothModes(modes []string) bool {
	found := make(map[string]struct{}, len(modes))
	for _, mode := range modes {
		found[mode] = struct{}{}
	}
	return hasBothRuntimeModes(found)
}

func hasBothRuntimeModes(modes map[string]struct{}) bool {
	_, native := modes["native"]
	_, thirdParty := modes["third-party"]
	return native && thirdParty
}

func projectCapability(project projectmodel.Map, id string) (projectmodel.Capability, bool) {
	for _, capability := range project.Capabilities {
		if capability.ID == id {
			return capability, true
		}
	}
	return projectmodel.Capability{}, false
}

func hostCommand(manifest host.Manifest, command string) bool {
	for _, capability := range manifest.Capabilities {
		if capability.Command == command {
			return true
		}
	}
	return false
}
