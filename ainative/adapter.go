package ainative

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
)

type AdapterManifest struct {
	Version    string             `json:"version"`
	AdapterID  string             `json:"adapterId"`
	Runtime    Runtime            `json:"runtime"`
	Modes      []string           `json:"modes"`
	Protocol   AdapterProtocol    `json:"protocol"`
	Operations []AdapterOperation `json:"operations"`
	Evidence   AdapterEvidence    `json:"evidence"`
}

type Runtime struct {
	Owner   string `json:"owner"`
	Name    string `json:"name"`
	Version string `json:"version"`
}

type AdapterProtocol struct {
	TaskContext         string `json:"taskContext"`
	CapabilityDiscovery string `json:"capabilityDiscovery"`
	Orchestration       string `json:"orchestration"`
	Evidence            string `json:"evidence"`
}

type AdapterOperation struct {
	ID     string `json:"id"`
	Method string `json:"method"`
	Entry  string `json:"entry"`
}

type AdapterEvidence struct {
	OperationID string `json:"operationId"`
	Reference   string `json:"reference"`
}

func LoadAdapter(path string) (AdapterManifest, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return AdapterManifest{}, err
	}
	decoder := json.NewDecoder(strings.NewReader(string(content)))
	decoder.DisallowUnknownFields()
	var value AdapterManifest
	if err := decoder.Decode(&value); err != nil {
		return AdapterManifest{}, fmt.Errorf("decode Agent Adapter manifest: %w", err)
	}
	return value, nil
}

func ValidateAdapter(value AdapterManifest) error {
	if strings.TrimSpace(value.Version) == "" || strings.TrimSpace(value.AdapterID) == "" {
		return errors.New("Agent Adapter manifest requires version and adapterId")
	}
	if value.Runtime.Owner == "" || value.Runtime.Name == "" || value.Runtime.Version == "" {
		return errors.New("Agent Adapter runtime requires owner, name, and version")
	}
	if len(value.Modes) == 0 {
		return errors.New("Agent Adapter manifest requires at least one mode")
	}
	for _, mode := range value.Modes {
		if mode != "native" && mode != "third-party" {
			return fmt.Errorf("Agent Adapter has unsupported mode %q", mode)
		}
	}
	if value.Protocol.TaskContext == "" || value.Protocol.CapabilityDiscovery == "" ||
		value.Protocol.Orchestration == "" || value.Protocol.Evidence == "" {
		return errors.New("Agent Adapter protocol requires taskContext, capabilityDiscovery, orchestration, and evidence")
	}
	if len(value.Operations) == 0 {
		return errors.New("Agent Adapter manifest requires at least one operation")
	}
	operationIDs := make(map[string]struct{}, len(value.Operations))
	for _, operation := range value.Operations {
		if operation.ID == "" || operation.Entry == "" {
			return errors.New("Agent Adapter operation requires id and entry")
		}
		if operation.Method != "read" && operation.Method != "submit" &&
			operation.Method != "observe" && operation.Method != "cancel" {
			return fmt.Errorf("Agent Adapter operation %q has unsupported method %q", operation.ID, operation.Method)
		}
		if _, found := operationIDs[operation.ID]; found {
			return fmt.Errorf("Agent Adapter operation %q is duplicated", operation.ID)
		}
		operationIDs[operation.ID] = struct{}{}
	}
	if value.Evidence.OperationID == "" || value.Evidence.Reference == "" {
		return errors.New("Agent Adapter evidence requires operationId and reference")
	}
	if _, found := operationIDs[value.Evidence.OperationID]; !found {
		return fmt.Errorf("Agent Adapter evidence references unknown operation %q", value.Evidence.OperationID)
	}
	return nil
}
