// Package taskcontext builds bounded AI task packages from declared project truth.
package taskcontext

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/assets"
	"github.com/ai-development-kernel/ai-development-kernel/kernel/host"
	"github.com/ai-development-kernel/ai-development-kernel/projectmodel"
)

const Version = "0.3.0"

var ErrTaskNotFound = errors.New("Project Map task was not found")

const (
	MaxTaskIDLength  = 128
	MaxSkillIDs      = 5
	MaxSkillIDLength = 128
)

type Request struct {
	TaskID   string   `json:"taskId"`
	SkillIDs []string `json:"skillIds,omitempty"`
}

func (r Request) Validate() error {
	if len(strings.TrimSpace(r.TaskID)) == 0 || len(r.TaskID) > MaxTaskIDLength {
		return fmt.Errorf("taskId must contain 1-%d characters", MaxTaskIDLength)
	}
	if len(r.SkillIDs) > MaxSkillIDs {
		return fmt.Errorf("skillIds cannot contain more than %d items", MaxSkillIDs)
	}
	seen := make(map[string]struct{}, len(r.SkillIDs))
	for _, skillID := range r.SkillIDs {
		normalized := strings.TrimSpace(skillID)
		if normalized == "" || len(normalized) > MaxSkillIDLength {
			return fmt.Errorf("each skillId must contain 1-%d characters", MaxSkillIDLength)
		}
		if _, found := seen[normalized]; found {
			return fmt.Errorf("skillIds must be unique")
		}
		seen[normalized] = struct{}{}
	}
	return nil
}

type SourceSummary struct {
	RegistryPath string `json:"registryPath,omitempty"`
	Configured   bool   `json:"configured"`
	Available    int    `json:"available"`
	Unavailable  int    `json:"unavailable"`
}

type ProjectSummary struct {
	Version   string    `json:"version"`
	ProjectID string    `json:"projectId"`
	Name      string    `json:"name"`
	Summary   string    `json:"summary"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type Package struct {
	Version          string                    `json:"version"`
	ProjectDirectory string                    `json:"projectDirectory"`
	PreparedAt       time.Time                 `json:"preparedAt"`
	Project          ProjectSummary            `json:"project"`
	Task             projectmodel.Task         `json:"task"`
	Truths           []projectmodel.Truth      `json:"truths"`
	Capabilities     []projectmodel.Capability `json:"capabilities"`
	Git              projectmodel.GitStatus    `json:"git"`
	Sources          SourceSummary             `json:"sources"`
	Context          assets.Context            `json:"context"`
	Runtime          *Runtime                  `json:"runtime,omitempty"`
}

type Runtime struct {
	Gateway    string      `json:"gateway"`
	CheckedAt  time.Time   `json:"checkedAt"`
	Healthy    bool        `json:"healthy"`
	Ready      bool        `json:"ready"`
	Host       RuntimeHost `json:"host"`
	AuditChain *AuditChain `json:"auditChain,omitempty"`
	Blockers   []string    `json:"blockers"`
}

type RuntimeHost struct {
	HostID       string              `json:"hostId"`
	Required     bool                `json:"required"`
	Loaded       bool                `json:"loaded"`
	Capabilities []RuntimeCapability `json:"capabilities"`
}

type RuntimeCapability struct {
	Command       string   `json:"command"`
	RiskLevel     string   `json:"riskLevel"`
	RequiredRoles []string `json:"requiredRoles"`
	Active        bool     `json:"active"`
	PolicyAligned bool     `json:"policyAligned"`
	Owner         string   `json:"owner,omitempty"`
}

type HostStatus struct {
	HostID       string                 `json:"hostId"`
	Capabilities []HostCapabilityStatus `json:"capabilities"`
}

type HostCapabilityStatus struct {
	Command       string `json:"command"`
	Active        bool   `json:"active"`
	Owner         string `json:"owner"`
	RiskLevel     string `json:"riskLevel"`
	PolicyAligned bool   `json:"policyAligned"`
}

type AuditChain struct {
	Enabled       bool   `json:"enabled"`
	Valid         bool   `json:"valid"`
	Records       int64  `json:"records"`
	LegacyRecords int64  `json:"legacyRecords"`
	LatestHash    string `json:"latestHash,omitempty"`
	Failure       string `json:"failure,omitempty"`
}

type RuntimeInput struct {
	Gateway       string
	CheckedAt     time.Time
	Healthy       bool
	HealthFailure string
	Hosts         []HostStatus
	HostsFailure  string
	AuditChain    *AuditChain
	AuditFailure  string
}

func Build(projectMapPath string, assetRegistryPath string, request Request) (Package, error) {
	if strings.TrimSpace(assetRegistryPath) == "" {
		return BuildWithCatalog(projectMapPath, "", assets.Catalog{}, request)
	}
	catalog, err := assets.Inspect(assetRegistryPath)
	if err != nil {
		return Package{}, err
	}
	return BuildWithCatalog(projectMapPath, assetRegistryPath, catalog, request)
}

// BuildWithCatalog builds a bounded task package from a caller-owned,
// read-only source snapshot. Gateways can take the snapshot at startup so a
// task request never scans external projects or runs Git commands repeatedly.
func BuildWithCatalog(
	projectMapPath string,
	assetRegistryPath string,
	catalog assets.Catalog,
	request Request,
) (Package, error) {
	if err := request.Validate(); err != nil {
		return Package{}, err
	}
	project, err := projectmodel.Load(projectMapPath)
	if err != nil {
		return Package{}, err
	}
	task, found := findTask(project.Tasks, request.TaskID)
	if !found {
		return Package{}, fmt.Errorf("%w: %q", ErrTaskNotFound, request.TaskID)
	}
	directory, err := filepath.Abs(filepath.Dir(projectMapPath))
	if err != nil {
		return Package{}, err
	}
	result := Package{
		Version:          Version,
		ProjectDirectory: directory,
		PreparedAt:       time.Now().UTC(),
		Project: ProjectSummary{
			Version:   project.Version,
			ProjectID: project.ProjectID,
			Name:      project.Name,
			Summary:   project.Summary,
			UpdatedAt: project.UpdatedAt,
		},
		Task:         task,
		Truths:       truthsFor(project.Truths, task.TruthRefs),
		Capabilities: capabilitiesFor(project.Capabilities, task.CapabilityRefs),
		Git:          projectmodel.InspectGit(project.RepositoryRoot),
		Context: assets.Context{
			Task:           task.Title,
			Sources:        []assets.SourceStatus{},
			SelectedSkills: []assets.Skill{},
			Rules:          []assets.File{},
		},
	}
	if strings.TrimSpace(assetRegistryPath) == "" {
		return result, nil
	}
	result.Sources = summarizeSources(assetRegistryPath, catalog)
	result.Context = assets.ResolveCatalog(catalog, assets.ContextRequest{
		Task:     task.Title,
		SkillIDs: request.SkillIDs,
	})
	return result, nil
}

func InspectSources(path string) (SourceSummary, error) {
	if strings.TrimSpace(path) == "" {
		return SourceSummary{}, nil
	}
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return SourceSummary{}, nil
		}
		return SourceSummary{}, err
	}
	catalog, err := assets.Inspect(path)
	if err != nil {
		return SourceSummary{RegistryPath: path}, err
	}
	return summarizeSources(path, catalog), nil
}

func summarizeSources(path string, catalog assets.Catalog) SourceSummary {
	result := SourceSummary{RegistryPath: path, Configured: strings.TrimSpace(path) != ""}
	for _, source := range catalog.Sources {
		if source.Available {
			result.Available++
		} else {
			result.Unavailable++
		}
	}
	return result
}

func HostCommands(capabilities []projectmodel.Capability) []string {
	seen := make(map[string]struct{}, len(capabilities))
	result := make([]string, 0, len(capabilities))
	for _, capability := range capabilities {
		command := strings.TrimSpace(capability.HostCommand)
		if command == "" {
			continue
		}
		if _, found := seen[command]; found {
			continue
		}
		seen[command] = struct{}{}
		result = append(result, command)
	}
	return result
}

func BuildRuntime(manifest host.Manifest, commands []string, input RuntimeInput) Runtime {
	runtime := Runtime{
		Gateway:   strings.TrimSpace(input.Gateway),
		CheckedAt: input.CheckedAt.UTC(),
		Healthy:   input.Healthy,
		Host: RuntimeHost{
			HostID:       manifest.HostID,
			Required:     len(commands) > 0,
			Capabilities: declaredCapabilities(manifest, commands),
		},
		Blockers: []string{},
	}
	if runtime.CheckedAt.IsZero() {
		runtime.CheckedAt = time.Now().UTC()
	}
	if !input.Healthy {
		runtime.Blockers = append(runtime.Blockers, emptyOr(input.HealthFailure, "Kernel health check failed."))
		return runtime
	}
	if runtime.Host.Required {
		if input.HostsFailure != "" {
			runtime.Blockers = append(runtime.Blockers, input.HostsFailure)
		} else if loaded, found := findHost(input.Hosts, manifest.HostID); !found {
			runtime.Blockers = append(runtime.Blockers, fmt.Sprintf("Host %q is not loaded by the Kernel.", manifest.HostID))
		} else {
			runtime.Host.Loaded = true
			runtime.Host.Capabilities = mergeCapabilities(manifest, loaded, commands)
			for _, capability := range runtime.Host.Capabilities {
				if !capability.Active || !capability.PolicyAligned {
					runtime.Blockers = append(runtime.Blockers,
						fmt.Sprintf("Host capability %q is inactive or policy-misaligned.", capability.Command),
					)
				}
			}
		}
	}
	if input.AuditFailure != "" {
		runtime.Blockers = append(runtime.Blockers, input.AuditFailure)
	} else if input.AuditChain == nil {
		runtime.Blockers = append(runtime.Blockers, "Kernel audit chain is unavailable.")
	} else {
		runtime.AuditChain = input.AuditChain
		if !input.AuditChain.Enabled {
			runtime.Blockers = append(runtime.Blockers, "Kernel audit chain is disabled.")
		} else if !input.AuditChain.Valid {
			runtime.Blockers = append(runtime.Blockers, "Kernel audit chain is invalid: "+input.AuditChain.Failure)
		}
	}
	runtime.Ready = runtime.Healthy &&
		(!runtime.Host.Required || runtime.Host.Loaded) &&
		len(runtime.Blockers) == 0
	return runtime
}

func findTask(tasks []projectmodel.Task, taskID string) (projectmodel.Task, bool) {
	for _, task := range tasks {
		if task.ID == taskID {
			return task, true
		}
	}
	return projectmodel.Task{}, false
}

func truthsFor(all []projectmodel.Truth, references []string) []projectmodel.Truth {
	result := make([]projectmodel.Truth, 0, len(references))
	for _, reference := range references {
		for _, truth := range all {
			if truth.ID == reference {
				result = append(result, truth)
				break
			}
		}
	}
	return result
}

func capabilitiesFor(all []projectmodel.Capability, references []string) []projectmodel.Capability {
	result := make([]projectmodel.Capability, 0, len(references))
	for _, reference := range references {
		for _, capability := range all {
			if capability.ID == reference {
				result = append(result, capability)
				break
			}
		}
	}
	return result
}

func declaredCapabilities(manifest host.Manifest, commands []string) []RuntimeCapability {
	selected := make(map[string]struct{}, len(commands))
	for _, command := range commands {
		selected[command] = struct{}{}
	}
	result := make([]RuntimeCapability, 0, len(commands))
	for _, capability := range manifest.Capabilities {
		if _, found := selected[capability.Command]; !found {
			continue
		}
		result = append(result, RuntimeCapability{
			Command:       capability.Command,
			RiskLevel:     capability.RiskLevel,
			RequiredRoles: append([]string(nil), capability.RequiredRoles...),
		})
	}
	return result
}

func findHost(hosts []HostStatus, hostID string) (HostStatus, bool) {
	for _, item := range hosts {
		if item.HostID == hostID {
			return item, true
		}
	}
	return HostStatus{}, false
}

func mergeCapabilities(manifest host.Manifest, runtimeHost HostStatus, commands []string) []RuntimeCapability {
	statuses := make(map[string]HostCapabilityStatus, len(runtimeHost.Capabilities))
	for _, capability := range runtimeHost.Capabilities {
		statuses[capability.Command] = capability
	}
	result := declaredCapabilities(manifest, commands)
	for index := range result {
		status, found := statuses[result[index].Command]
		if !found {
			continue
		}
		result[index].Active = status.Active
		result[index].PolicyAligned = status.PolicyAligned
		result[index].Owner = status.Owner
	}
	return result
}

func emptyOr(value string, fallback string) string {
	if strings.TrimSpace(value) != "" {
		return value
	}
	return fallback
}
