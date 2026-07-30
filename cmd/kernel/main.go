package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/assets"
	"github.com/ai-development-kernel/ai-development-kernel/audit"
	"github.com/ai-development-kernel/ai-development-kernel/kernel/host"
	"github.com/ai-development-kernel/ai-development-kernel/projectmodel"
	"github.com/ai-development-kernel/ai-development-kernel/sdk/go"
)

const version = "0.3.0"

type adoptionCheck struct {
	ID       string `json:"id"`
	Required bool   `json:"required"`
	Passed   bool   `json:"passed"`
	Summary  string `json:"summary"`
}

type adoptionReport struct {
	Version          string                 `json:"version"`
	ProjectDirectory string                 `json:"projectDirectory"`
	CheckedAt        time.Time              `json:"checkedAt"`
	Passed           bool                   `json:"passed"`
	Gateway          string                 `json:"gateway,omitempty"`
	Project          projectmodel.Map       `json:"project"`
	Host             host.Manifest          `json:"host"`
	Sources          adoptionSourceSummary  `json:"sources"`
	Git              projectmodel.GitStatus `json:"git"`
	Checks           []adoptionCheck        `json:"checks"`
}

type adoptionSourceSummary struct {
	RegistryPath string `json:"registryPath,omitempty"`
	Configured   bool   `json:"configured"`
	Available    int    `json:"available"`
	Unavailable  int    `json:"unavailable"`
}

type taskPackage struct {
	Version          string                    `json:"version"`
	ProjectDirectory string                    `json:"projectDirectory"`
	PreparedAt       time.Time                 `json:"preparedAt"`
	Project          taskProjectSummary        `json:"project"`
	Task             projectmodel.Task         `json:"task"`
	Truths           []projectmodel.Truth      `json:"truths"`
	Capabilities     []projectmodel.Capability `json:"capabilities"`
	Git              projectmodel.GitStatus    `json:"git"`
	Sources          adoptionSourceSummary     `json:"sources"`
	Context          assets.Context            `json:"context"`
	Runtime          *taskRuntime              `json:"runtime,omitempty"`
}

type taskProjectSummary struct {
	Version   string    `json:"version"`
	ProjectID string    `json:"projectId"`
	Name      string    `json:"name"`
	Summary   string    `json:"summary"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type taskRuntime struct {
	Gateway    string          `json:"gateway"`
	CheckedAt  time.Time       `json:"checkedAt"`
	Healthy    bool            `json:"healthy"`
	Ready      bool            `json:"ready"`
	Host       taskRuntimeHost `json:"host"`
	AuditChain *sdk.AuditChain `json:"auditChain,omitempty"`
	Blockers   []string        `json:"blockers"`
}

type taskRuntimeHost struct {
	HostID       string                  `json:"hostId"`
	Required     bool                    `json:"required"`
	Loaded       bool                    `json:"loaded"`
	Capabilities []taskRuntimeCapability `json:"capabilities"`
}

type taskRuntimeCapability struct {
	Command       string   `json:"command"`
	RiskLevel     string   `json:"riskLevel"`
	RequiredRoles []string `json:"requiredRoles"`
	Active        bool     `json:"active"`
	PolicyAligned bool     `json:"policyAligned"`
	Owner         string   `json:"owner,omitempty"`
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "init":
		err = initProject(os.Args[2:])
	case "validate":
		err = validateProject(os.Args[2:])
	case "verify-adoption":
		err = verifyAdoption(os.Args[2:])
	case "prepare-task":
		err = prepareTask(os.Args[2:])
	case "validate-host":
		err = validateHost(os.Args[2:])
	case "check-host":
		err = checkHost(os.Args[2:])
	case "check-audit":
		err = checkAudit(os.Args[2:])
	case "execute":
		err = executeCommand(os.Args[2:])
	case "execute-workflow":
		err = executeWorkflow(os.Args[2:])
	case "anchor-audit":
		err = anchorAudit(os.Args[2:])
	case "archive-audit":
		err = archiveAudit(os.Args[2:])
	case "validate-project-map":
		err = validateProjectMap(os.Args[2:])
	case "inspect-project":
		err = inspectProject(os.Args[2:])
	case "inspect-assets":
		err = inspectAssets(os.Args[2:])
	case "resolve-context":
		err = resolveContext(os.Args[2:])
	case "doctor":
		err = doctor()
	case "version":
		fmt.Println(version)
		return
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "kernel:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `AI Development Kernel CLI

Usage:
  kernel init <directory>       Create an independent Kernel adopter scaffold.
  kernel validate <directory>   Validate the Project Map, source registry, Host, and Workflow.
  kernel verify-adoption <directory> [--gateway <url>] [--output <report.json>]
                                Generate local or runtime adoption evidence as JSON.
  kernel prepare-task <directory> --task <task-id> [--skills id,id] [--gateway <url>] [--output <package.json>]
                                Build one AI-ready task package from Project Map and read-only sources.
  kernel validate-host <file>   Validate one explicit Host manifest.
  kernel check-host <url> <id>  Verify one Host is loaded by a live Kernel.
  kernel check-audit <url>      Verify the live local audit chain state.
  kernel execute <url> <json>   Execute a governed command JSON file.
  kernel execute-workflow <url> <json>
                                Execute a governed workflow JSON file.
  kernel anchor-audit <audit.jsonl> <anchors.jsonl> [hmac-secret]
                                Write a local audit-chain anchor.
  kernel archive-audit <audit.jsonl> <archive-directory>
                                Copy audit journal with SHA-256 manifest.
  kernel validate-project-map <file>
                                Validate one structured Project Map.
  kernel inspect-project <file> Print Project Map plus Git evidence for people or AI.
  kernel inspect-assets <registry.json>
                                Inspect read-only external rules and skill sources.
  kernel resolve-context <registry.json> --task <description> [--skills id,id]
                                Resolve task context with source provenance.
  kernel doctor                 Check local Kernel CLI prerequisites.
  kernel version                Print the CLI contract version.`)
}

func validateProjectMap(args []string) error {
	if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
		return errors.New("validate-project-map requires one JSON file")
	}
	value, err := projectmodel.Load(args[0])
	if err != nil {
		return err
	}
	fmt.Printf("Project Map validation passed: %s (%d goals, %d truths, %d capabilities, %d tasks, %d evidence)\n",
		value.Name, len(value.Goals), len(value.Truths), len(value.Capabilities), len(value.Tasks), len(value.Evidence))
	return nil
}

func inspectProject(args []string) error {
	if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
		return errors.New("inspect-project requires one JSON file")
	}
	snapshot, err := projectmodel.SnapshotFor(args[0])
	if err != nil {
		return err
	}
	return printJSON(snapshot)
}

func inspectAssets(args []string) error {
	if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
		return errors.New("inspect-assets requires one source registry JSON file")
	}
	catalog, err := assets.Inspect(args[0])
	if err != nil {
		return err
	}
	return printJSON(catalog.Metadata())
}

func resolveContext(args []string) error {
	if len(args) < 3 || strings.TrimSpace(args[0]) == "" {
		return errors.New("resolve-context requires a registry, --task, and task description")
	}
	request := assets.ContextRequest{}
	for index := 1; index < len(args); index++ {
		switch args[index] {
		case "--task":
			if index+1 >= len(args) {
				return errors.New("--task requires a description")
			}
			request.Task = args[index+1]
			index++
		case "--skills":
			if index+1 >= len(args) {
				return errors.New("--skills requires comma-separated skill IDs")
			}
			request.SkillIDs = strings.Split(args[index+1], ",")
			index++
		default:
			return fmt.Errorf("unknown resolve-context argument %q", args[index])
		}
	}
	if strings.TrimSpace(request.Task) == "" {
		return errors.New("--task requires a description")
	}
	context, err := assets.Resolve(args[0], request)
	if err != nil {
		return err
	}
	return printJSON(context)
}

func executeCommand(args []string) error {
	if len(args) != 2 {
		return errors.New("execute requires a gateway URL and command JSON file")
	}
	client, err := kernelClient(args[0])
	if err != nil {
		return err
	}
	content, err := os.ReadFile(args[1])
	if err != nil {
		return err
	}
	var request sdk.CommandRequest
	if err := json.Unmarshal(content, &request); err != nil {
		return fmt.Errorf("decode command JSON: %w", err)
	}
	result, err := client.ExecuteCommand(context.Background(), request)
	if err != nil {
		return err
	}
	return printJSON(result)
}

func executeWorkflow(args []string) error {
	if len(args) != 2 {
		return errors.New("execute-workflow requires a gateway URL and workflow JSON file")
	}
	client, err := kernelClient(args[0])
	if err != nil {
		return err
	}
	content, err := os.ReadFile(args[1])
	if err != nil {
		return err
	}
	var request sdk.WorkflowRequest
	if err := json.Unmarshal(content, &request); err != nil {
		return fmt.Errorf("decode workflow JSON: %w", err)
	}
	result, err := client.ExecuteWorkflow(context.Background(), request)
	if err != nil {
		return err
	}
	return printJSON(result)
}

func anchorAudit(args []string) error {
	if len(args) < 2 || len(args) > 3 {
		return errors.New("anchor-audit requires audit path, anchor path, and optional HMAC secret")
	}
	secret := ""
	if len(args) == 3 {
		secret = args[2]
	}
	store, err := audit.NewPersistentStoreWithOptions(args[0], audit.Options{
		HMACSecret: secret,
		AnchorPath: args[1],
	})
	if err != nil {
		return err
	}
	anchor, err := store.Anchor()
	if err != nil {
		return err
	}
	return printJSON(anchor)
}

func archiveAudit(args []string) error {
	if len(args) != 2 {
		return errors.New("archive-audit requires audit path and archive directory")
	}
	target, err := audit.Archive(args[0], args[1])
	if err != nil {
		return err
	}
	fmt.Printf("Audit archive created without deleting source: %s\n", target)
	return nil
}

func printJSON(value any) error {
	encoded, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(encoded))
	return nil
}

func initProject(args []string) error {
	if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
		return errors.New("init requires exactly one target directory")
	}
	target, err := filepath.Abs(args[0])
	if err != nil {
		return err
	}
	if _, err := os.Stat(target); err == nil {
		return fmt.Errorf("target already exists: %s", target)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	files := map[string]string{
		"AGENTS.md": "# Kernel Adopter Rules\n\n" +
			"## Start Here\n\n" +
			"1. Read `project-map.json`.\n" +
			"2. Run `kernel validate .`.\n" +
			"3. Configure external methodology and runtime roots in `config/sources.local.json`.\n" +
			"4. Use `kernel resolve-context config/sources.local.json --task \"<task>\"` before changing code.\n\n" +
			"## Boundaries\n\n" +
			"- This project owns its domain facts, data, code, and release decisions.\n" +
			"- External rules and skills remain read-only source assets.\n" +
			"- Kernel Host pages, adapters, and prompts do not become a second source of business truth.\n" +
			"- Every change needs declared scope, verification, and Git evidence.\n",
		".gitignore": `config/sources.local.json
data/
`,
		"project-map.json": `{
  "version": "0.1.0",
  "projectId": "replace-with-project-id",
  "name": "Replace with project name",
  "summary": "Describe the product outcome, domain truth, and first governed capability.",
  "repositoryRoot": ".",
  "updatedAt": "2026-07-28T00:00:00Z",
  "goals": [
    {
      "id": "goal-first-capability",
      "title": "Deliver one safe, verifiable capability",
      "acceptance": ["Project Map validates", "Read-only capability is verifiable", "Git evidence is recorded"],
      "status": "planned"
    }
  ],
  "truths": [
    {
      "id": "truth-project-map",
      "name": "Project scope and delivery state",
      "owner": "Project owner",
      "location": "project-map.json",
      "kind": "configuration"
    },
    {
      "id": "truth-domain",
      "name": "Replace with domain source of truth",
      "owner": "Domain project",
      "location": "Replace with authoritative service, configuration, or database boundary",
      "kind": "domain"
    }
  ],
  "capabilities": [
    {
      "id": "cap-status-read",
      "name": "Read project status",
      "owner": "Project adapter",
      "entry": "replace.status.read",
      "hostCommand": "replace.status.read",
      "risk": "L0",
      "status": "planned"
    }
  ],
  "tasks": [
    {
      "id": "task-adopt-kernel",
      "title": "Adopt the Kernel scaffold",
      "status": "planned",
      "scope": ["project-map.json", "kernel-host.json", "kernel-workflow.json", "config/"],
      "truthRefs": ["truth-project-map", "truth-domain"],
      "capabilityRefs": ["cap-status-read"],
      "acceptance": ["Validate scaffold", "Configure read-only sources", "Implement the project's own adapter"]
    }
  ],
  "evidence": [
    {
      "id": "evidence-scaffold",
      "kind": "validation",
      "reference": "kernel validate .",
      "status": "planned",
      "summary": "Replace with real validation and runtime evidence."
    }
  ]
}
`,
		"config/sources.example.json": `{
  "version": "0.1.0",
  "sources": [
    {
      "id": "enterprise-methodology",
      "kind": "methodology",
      "root": "${AI_KERNEL_METHODOLOGY_ROOT}",
      "manifest": "skills/SKILL_MANIFEST.json",
      "rules": ["AGENTS.md", "rules/AGENTS.md"],
      "readOnly": true,
      "owner": "Enterprise Dream System"
    },
    {
      "id": "ai-os-runtime",
      "kind": "runtime",
      "root": "${AI_KERNEL_AIOS_ROOT}",
      "rules": ["AGENTS.md"],
      "skillEntrypoints": ["agent-studio/SKILL.md"],
      "readOnly": true,
      "owner": "AI-OS"
    }
  ]
}
`,
		"kernel-host.json": `{
  "hostId": "replace.with.your.host",
  "version": "0.1.0",
  "capabilities": [
    {
      "command": "replace.status.read",
      "version": "0.1.0",
      "riskLevel": "L0",
      "requiredRoles": ["developer"],
      "confirmationRequired": false,
      "evidenceLevel": "L1"
    }
  ]
}
`,
		"kernel-workflow.json": `{
  "workflowId": "replace.preflight",
  "version": "0.1.0",
  "steps": [
    {
      "stepId": "read-status",
      "command": "replace.status.read",
      "payload": {}
    }
  ]
}
`,
		"README.md": "# Kernel Adopter\n\n" +
			"这是一个独立项目的 AI Development Kernel 基础骨架。\n\n" +
			"它不复制外部方法论、AI-OS 或任何领域项目的业务真相。请先在本项目实现自己的领域服务或适配器，再将已验证能力声明到 `kernel-host.json`。\n\n" +
			"## First Steps\n\n" +
			"1. 将 `config/sources.example.json` 复制为 `config/sources.local.json`，填入本机只读来源路径。\n" +
			"2. 修改 `project-map.json`，填写项目目标、领域真相与第一项能力。\n" +
			"3. 修改 `kernel-host.json` 和 `kernel-workflow.json`，只声明已经存在且可验证的能力。\n" +
			"4. 执行：\n\n" +
			"```powershell\nkernel validate .\nkernel inspect-assets .\\config\\sources.local.json\nkernel resolve-context .\\config\\sources.local.json --task \"Describe the next project task\"\n```\n",
	}
	if err := os.MkdirAll(target, 0o755); err != nil {
		return err
	}
	for name, content := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(target, name)), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(target, name), []byte(content), 0o644); err != nil {
			return err
		}
	}
	fmt.Printf("Created independent Kernel host skeleton: %s\n", target)
	return nil
}

func validateProject(args []string) error {
	if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
		return errors.New("validate requires exactly one project directory")
	}
	target, err := filepath.Abs(args[0])
	if err != nil {
		return err
	}
	if err := validateProjectDirectory(target); err != nil {
		return err
	}
	fmt.Printf("Kernel adopter validation passed: %s\n", target)
	return nil
}

func validateProjectDirectory(target string) error {
	projectMapPath := filepath.Join(target, "project-map.json")
	var projectMap projectmodel.Map
	hasProjectMap := false
	if _, err := os.Stat(projectMapPath); err == nil {
		projectMap, err = projectmodel.Load(projectMapPath)
		if err != nil {
			return fmt.Errorf("project-map.json: %w", err)
		}
		hasProjectMap = true
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	sourceRegistryPath := filepath.Join(target, "config", "sources.example.json")
	if _, err := os.Stat(sourceRegistryPath); err == nil {
		if _, err := assets.LoadRegistry(sourceRegistryPath); err != nil {
			return fmt.Errorf("config/sources.example.json: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	hostManifestPath, err := projectFile(target, "kernel-host.json", "host-manifest.json")
	if err != nil {
		return err
	}
	hostManifest, err := host.LoadFile(hostManifestPath)
	if err != nil {
		return err
	}
	if hasProjectMap {
		if err := validateProjectHostCommands(projectMap, hostManifest); err != nil {
			return err
		}
	}
	workflowPath, err := projectFile(target, "kernel-workflow.json", "workflow.json")
	if err != nil {
		return err
	}
	workflow, err := loadObject(workflowPath)
	if err != nil {
		return err
	}
	commands := make(map[string]struct{}, len(hostManifest.Capabilities))
	for _, capability := range hostManifest.Capabilities {
		commands[capability.Command] = struct{}{}
	}
	if err := requireString(workflow, "workflowId", "version"); err != nil {
		return fmt.Errorf("kernel-workflow.json: %w", err)
	}
	steps, ok := workflow["steps"].([]any)
	if !ok || len(steps) == 0 {
		return errors.New("kernel-workflow.json: steps must contain at least one item")
	}
	for _, item := range steps {
		step, ok := item.(map[string]any)
		if !ok {
			return errors.New("kernel-workflow.json: step must be an object")
		}
		if err := requireString(step, "stepId", "command"); err != nil {
			return fmt.Errorf("kernel-workflow.json step: %w", err)
		}
		if _, found := commands[step["command"].(string)]; !found {
			return fmt.Errorf("kernel-workflow.json: command %q is not declared by kernel-host.json", step["command"])
		}
	}
	return nil
}

func validateProjectHostCommands(project projectmodel.Map, manifest host.Manifest) error {
	declared := make(map[string]struct{}, len(manifest.Capabilities))
	for _, capability := range manifest.Capabilities {
		declared[capability.Command] = struct{}{}
	}
	for _, capability := range project.Capabilities {
		if capability.HostCommand == "" {
			continue
		}
		if _, found := declared[capability.HostCommand]; !found {
			return fmt.Errorf(
				"project-map.json: capability %q hostCommand %q is not declared by the Host manifest",
				capability.ID,
				capability.HostCommand,
			)
		}
	}
	return nil
}

func verifyAdoption(args []string) error {
	if len(args) < 1 || strings.TrimSpace(args[0]) == "" {
		return errors.New("verify-adoption requires a project directory")
	}
	projectDirectory := args[0]
	gatewayURL := ""
	outputPath := ""
	for index := 1; index < len(args); index++ {
		switch args[index] {
		case "--gateway":
			if index+1 >= len(args) || strings.TrimSpace(args[index+1]) == "" {
				return errors.New("--gateway requires a Kernel URL")
			}
			gatewayURL = args[index+1]
			index++
		case "--output":
			if index+1 >= len(args) || strings.TrimSpace(args[index+1]) == "" {
				return errors.New("--output requires a report path")
			}
			outputPath = args[index+1]
			index++
		default:
			return fmt.Errorf("unknown verify-adoption argument %q", args[index])
		}
	}
	report, err := inspectAdoption(projectDirectory, gatewayURL)
	if err != nil {
		return err
	}
	if outputPath != "" {
		if err := writeJSONFile(outputPath, report); err != nil {
			return err
		}
	}
	if err := printJSON(report); err != nil {
		return err
	}
	if !report.Passed {
		return errors.New("adoption verification failed")
	}
	return nil
}

func prepareTask(args []string) error {
	if len(args) < 3 || strings.TrimSpace(args[0]) == "" {
		return errors.New("prepare-task requires a project directory and --task <task-id>")
	}
	directory := args[0]
	taskID := ""
	skillIDs := []string(nil)
	gatewayURL := ""
	outputPath := ""
	for index := 1; index < len(args); index++ {
		switch args[index] {
		case "--task":
			if index+1 >= len(args) || strings.TrimSpace(args[index+1]) == "" {
				return errors.New("--task requires a Project Map task id")
			}
			taskID = args[index+1]
			index++
		case "--skills":
			if index+1 >= len(args) {
				return errors.New("--skills requires comma-separated skill IDs")
			}
			skillIDs = strings.Split(args[index+1], ",")
			index++
		case "--gateway":
			if index+1 >= len(args) || strings.TrimSpace(args[index+1]) == "" {
				return errors.New("--gateway requires a Kernel URL")
			}
			gatewayURL = args[index+1]
			index++
		case "--output":
			if index+1 >= len(args) || strings.TrimSpace(args[index+1]) == "" {
				return errors.New("--output requires a package path")
			}
			outputPath = args[index+1]
			index++
		default:
			return fmt.Errorf("unknown prepare-task argument %q", args[index])
		}
	}
	if taskID == "" {
		return errors.New("--task requires a Project Map task id")
	}
	result, err := buildTaskPackage(directory, taskID, skillIDs, gatewayURL)
	if err != nil {
		return err
	}
	if outputPath != "" {
		if err := writeJSONFile(outputPath, result); err != nil {
			return err
		}
	}
	return printJSON(result)
}

func buildTaskPackage(directory string, taskID string, skillIDs []string, gatewayURL string) (taskPackage, error) {
	target, err := filepath.Abs(directory)
	if err != nil {
		return taskPackage{}, err
	}
	if err := validateProjectDirectory(target); err != nil {
		return taskPackage{}, err
	}
	project, err := projectmodel.Load(filepath.Join(target, "project-map.json"))
	if err != nil {
		return taskPackage{}, err
	}
	task, found := projectTask(project.Tasks, taskID)
	if !found {
		return taskPackage{}, fmt.Errorf("Project Map task %q was not found", taskID)
	}
	manifest, err := manifestForProject(target)
	if err != nil {
		return taskPackage{}, err
	}
	result := taskPackage{
		Version:          "0.3.0",
		ProjectDirectory: target,
		PreparedAt:       time.Now().UTC(),
		Project:          summarizeProject(project),
		Task:             task,
		Truths:           taskTruths(project.Truths, task.TruthRefs),
		Capabilities:     taskCapabilities(project.Capabilities, task.CapabilityRefs),
		Git:              projectmodel.InspectGit(project.RepositoryRoot),
		Context: assets.Context{
			Task:           task.Title,
			Sources:        []assets.SourceStatus{},
			SelectedSkills: []assets.Skill{},
			Rules:          []assets.File{},
		},
	}
	registryPath := sourceRegistryPath(target)
	if registryPath == "" {
		return addTaskRuntime(result, manifest, gatewayURL)
	}
	result.Sources = inspectAdoptionSources(target)
	context, err := assets.Resolve(registryPath, assets.ContextRequest{
		Task:     task.Title,
		SkillIDs: skillIDs,
	})
	if err != nil {
		return taskPackage{}, err
	}
	result.Context = context
	return addTaskRuntime(result, manifest, gatewayURL)
}

func manifestForProject(directory string) (host.Manifest, error) {
	path, err := projectFile(directory, "kernel-host.json", "host-manifest.json")
	if err != nil {
		return host.Manifest{}, err
	}
	return host.LoadFile(path)
}

func addTaskRuntime(result taskPackage, manifest host.Manifest, gatewayURL string) (taskPackage, error) {
	if strings.TrimSpace(gatewayURL) == "" {
		return result, nil
	}
	result.Runtime = inspectTaskRuntime(gatewayURL, manifest, taskHostCommands(result.Capabilities))
	return result, nil
}

func summarizeProject(project projectmodel.Map) taskProjectSummary {
	return taskProjectSummary{
		Version:   project.Version,
		ProjectID: project.ProjectID,
		Name:      project.Name,
		Summary:   project.Summary,
		UpdatedAt: project.UpdatedAt,
	}
}

func taskHostCommands(capabilities []projectmodel.Capability) []string {
	seen := make(map[string]struct{}, len(capabilities))
	result := make([]string, 0, len(capabilities))
	for _, capability := range capabilities {
		if capability.HostCommand == "" {
			continue
		}
		if _, found := seen[capability.HostCommand]; found {
			continue
		}
		seen[capability.HostCommand] = struct{}{}
		result = append(result, capability.HostCommand)
	}
	return result
}

func inspectTaskRuntime(gatewayURL string, manifest host.Manifest, commands []string) *taskRuntime {
	runtime := &taskRuntime{
		Gateway:   strings.TrimSpace(gatewayURL),
		CheckedAt: time.Now().UTC(),
		Host: taskRuntimeHost{
			HostID:       manifest.HostID,
			Required:     len(commands) > 0,
			Capabilities: declaredRuntimeCapabilities(manifest, commands),
		},
		Blockers: []string{},
	}
	client, err := kernelClient(runtime.Gateway)
	if err != nil {
		runtime.Blockers = append(runtime.Blockers, err.Error())
		return runtime
	}
	if err := client.Health(context.Background()); err != nil {
		runtime.Blockers = append(runtime.Blockers, "Kernel health check failed: "+err.Error())
		return runtime
	}
	runtime.Healthy = true
	if runtime.Host.Required {
		hosts, err := client.Hosts(context.Background())
		if err != nil {
			runtime.Blockers = append(runtime.Blockers, "Kernel Host directory is unavailable: "+err.Error())
		} else if loaded, found := findHost(hosts, manifest.HostID); !found {
			runtime.Blockers = append(runtime.Blockers, fmt.Sprintf("Host %q is not loaded by the Kernel.", manifest.HostID))
		} else {
			runtime.Host.Loaded = true
			runtime.Host.Capabilities = taskRuntimeCapabilities(manifest, loaded, commands)
			for _, capability := range runtime.Host.Capabilities {
				if !capability.Active || !capability.PolicyAligned {
					runtime.Blockers = append(runtime.Blockers,
						fmt.Sprintf("Host capability %q is inactive or policy-misaligned.", capability.Command),
					)
				}
			}
		}
	}
	chain, err := client.AuditChain(context.Background())
	if err != nil {
		runtime.Blockers = append(runtime.Blockers, "Kernel audit chain is unavailable: "+err.Error())
	} else {
		runtime.AuditChain = &chain
		if !chain.Enabled {
			runtime.Blockers = append(runtime.Blockers, "Kernel audit chain is disabled.")
		} else if !chain.Valid {
			runtime.Blockers = append(runtime.Blockers, "Kernel audit chain is invalid: "+chain.Failure)
		}
	}
	runtime.Ready = runtime.Healthy &&
		(!runtime.Host.Required || runtime.Host.Loaded) &&
		len(runtime.Blockers) == 0
	return runtime
}

func declaredRuntimeCapabilities(manifest host.Manifest, commands []string) []taskRuntimeCapability {
	selected := make(map[string]struct{}, len(commands))
	for _, command := range commands {
		selected[command] = struct{}{}
	}
	result := make([]taskRuntimeCapability, 0, len(commands))
	for _, capability := range manifest.Capabilities {
		if _, found := selected[capability.Command]; !found {
			continue
		}
		result = append(result, taskRuntimeCapability{
			Command:       capability.Command,
			RiskLevel:     capability.RiskLevel,
			RequiredRoles: append([]string(nil), capability.RequiredRoles...),
		})
	}
	return result
}

func taskRuntimeCapabilities(manifest host.Manifest, runtimeHost sdk.Host, commands []string) []taskRuntimeCapability {
	statuses := make(map[string]sdk.HostCapability, len(runtimeHost.Capabilities))
	for _, capability := range runtimeHost.Capabilities {
		statuses[capability.Command] = capability
	}
	result := declaredRuntimeCapabilities(manifest, commands)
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

func projectTask(tasks []projectmodel.Task, taskID string) (projectmodel.Task, bool) {
	for _, task := range tasks {
		if task.ID == taskID {
			return task, true
		}
	}
	return projectmodel.Task{}, false
}

func taskTruths(all []projectmodel.Truth, references []string) []projectmodel.Truth {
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

func taskCapabilities(all []projectmodel.Capability, references []string) []projectmodel.Capability {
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

func inspectAdoption(directory string, gatewayURL string) (adoptionReport, error) {
	target, err := filepath.Abs(directory)
	if err != nil {
		return adoptionReport{}, err
	}
	report := adoptionReport{
		Version:          "0.1.0",
		ProjectDirectory: target,
		CheckedAt:        time.Now().UTC(),
		Gateway:          strings.TrimSpace(gatewayURL),
		Checks:           []adoptionCheck{},
	}
	if err := validateProjectDirectory(target); err != nil {
		report.Checks = append(report.Checks, adoptionCheck{
			ID: "project-structure", Required: true, Passed: false, Summary: err.Error(),
		})
		return finalizeAdoptionReport(report), nil
	}
	projectMap, err := projectmodel.Load(filepath.Join(target, "project-map.json"))
	if err != nil {
		return adoptionReport{}, err
	}
	hostPath, err := projectFile(target, "kernel-host.json", "host-manifest.json")
	if err != nil {
		return adoptionReport{}, err
	}
	manifest, err := host.LoadFile(hostPath)
	if err != nil {
		return adoptionReport{}, err
	}
	report.Project = projectMap
	report.Host = manifest
	report.Git = projectmodel.InspectGit(projectMap.RepositoryRoot)
	report.Checks = append(report.Checks,
		adoptionCheck{
			ID: "project-structure", Required: true, Passed: true,
			Summary: "Project Map, Host manifest, Workflow, and source registry structure are valid.",
		},
		adoptionCheck{
			ID: "project-git", Required: false, Passed: report.Git.Available,
			Summary: gitSummary(report.Git),
		},
	)

	report.Sources = inspectAdoptionSources(target)
	report.Checks = append(report.Checks, adoptionCheck{
		ID:       "external-sources",
		Required: false,
		Passed:   report.Sources.RegistryPath != "",
		Summary:  sourceSummary(report.Sources),
	})
	if report.Gateway == "" {
		return finalizeAdoptionReport(report), nil
	}
	client, err := kernelClient(report.Gateway)
	if err != nil {
		return adoptionReport{}, err
	}
	if err := client.Health(context.Background()); err != nil {
		report.Checks = append(report.Checks, adoptionCheck{
			ID: "gateway-health", Required: true, Passed: false, Summary: err.Error(),
		})
		return finalizeAdoptionReport(report), nil
	}
	report.Checks = append(report.Checks, adoptionCheck{
		ID: "gateway-health", Required: true, Passed: true, Summary: "Kernel gateway health check passed.",
	})
	hosts, err := client.Hosts(context.Background())
	if err != nil {
		report.Checks = append(report.Checks, adoptionCheck{
			ID: "host-runtime", Required: true, Passed: false, Summary: err.Error(),
		})
		return finalizeAdoptionReport(report), nil
	}
	runtimeHost, found := findHost(hosts, manifest.HostID)
	if !found {
		report.Checks = append(report.Checks, adoptionCheck{
			ID: "host-runtime", Required: true, Passed: false,
			Summary: fmt.Sprintf("Host %q is not loaded by the Kernel.", manifest.HostID),
		})
	} else {
		inactive := inactiveCapabilities(runtimeHost, manifest)
		report.Checks = append(report.Checks, adoptionCheck{
			ID: "host-runtime", Required: true, Passed: len(inactive) == 0,
			Summary: hostRuntimeSummary(manifest.HostID, inactive),
		})
	}
	chain, err := client.AuditChain(context.Background())
	if err != nil {
		report.Checks = append(report.Checks, adoptionCheck{
			ID: "audit-chain", Required: true, Passed: false, Summary: err.Error(),
		})
	} else {
		report.Checks = append(report.Checks, adoptionCheck{
			ID: "audit-chain", Required: true, Passed: chain.Enabled && chain.Valid,
			Summary: auditSummary(chain),
		})
	}
	return finalizeAdoptionReport(report), nil
}

func finalizeAdoptionReport(report adoptionReport) adoptionReport {
	report.Passed = true
	for _, check := range report.Checks {
		if check.Required && !check.Passed {
			report.Passed = false
			break
		}
	}
	return report
}

func inspectAdoptionSources(directory string) adoptionSourceSummary {
	path := sourceRegistryPath(directory)
	if path == "" {
		return adoptionSourceSummary{}
	}
	catalog, err := assets.Inspect(path)
	if err != nil {
		return adoptionSourceSummary{RegistryPath: path}
	}
	summary := adoptionSourceSummary{RegistryPath: path, Configured: true}
	for _, source := range catalog.Sources {
		if source.Available {
			summary.Available++
		} else {
			summary.Unavailable++
		}
	}
	return summary
}

func sourceRegistryPath(directory string) string {
	for _, path := range []string{
		filepath.Join(directory, "config", "sources.local.json"),
		filepath.Join(directory, "config", "sources.example.json"),
	} {
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return ""
}

func findHost(hosts []sdk.Host, hostID string) (sdk.Host, bool) {
	for _, item := range hosts {
		if item.HostID == hostID {
			return item, true
		}
	}
	return sdk.Host{}, false
}

func inactiveCapabilities(runtimeHost sdk.Host, manifest host.Manifest) []string {
	runtime := make(map[string]sdk.HostCapability, len(runtimeHost.Capabilities))
	for _, capability := range runtimeHost.Capabilities {
		runtime[capability.Command] = capability
	}
	var result []string
	for _, capability := range manifest.Capabilities {
		status, found := runtime[capability.Command]
		if !found || !status.Active || !status.PolicyAligned {
			result = append(result, capability.Command)
		}
	}
	return result
}

func gitSummary(status projectmodel.GitStatus) string {
	if !status.Available {
		return "Git status is unavailable: " + status.Failure
	}
	if status.Dirty {
		return fmt.Sprintf("Git is available at %s with %d uncommitted change(s).", status.Commit, len(status.Changes))
	}
	return fmt.Sprintf("Git is available at %s on %s with a clean worktree.", status.Commit, status.Branch)
}

func sourceSummary(summary adoptionSourceSummary) string {
	if summary.RegistryPath == "" {
		return "No source registry is configured; external sources remain optional."
	}
	return fmt.Sprintf(
		"Source registry: %s (%d available, %d unavailable).",
		summary.RegistryPath, summary.Available, summary.Unavailable,
	)
}

func hostRuntimeSummary(hostID string, inactive []string) string {
	if len(inactive) == 0 {
		return fmt.Sprintf("Host %q is loaded and every declared capability is active and policy-aligned.", hostID)
	}
	return fmt.Sprintf(
		"Host %q has inactive or policy-misaligned capabilities: %s.",
		hostID, strings.Join(inactive, ", "),
	)
}

func auditSummary(chain sdk.AuditChain) string {
	if !chain.Enabled {
		return "Kernel audit chain is disabled."
	}
	if !chain.Valid {
		return "Kernel audit chain is invalid: " + chain.Failure
	}
	return fmt.Sprintf("Kernel audit chain is valid with %d record(s).", chain.Records)
}

func writeJSONFile(path string, value any) error {
	resolved, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(resolved), 0o755); err != nil {
		return err
	}
	return os.WriteFile(resolved, append(encoded, '\n'), 0o644)
}

func projectFile(directory string, preferred string, alternate string) (string, error) {
	for _, name := range []string{preferred, alternate} {
		path := filepath.Join(directory, name)
		if _, err := os.Stat(path); err == nil {
			return path, nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
	}
	return "", fmt.Errorf("required project file is missing: %s or %s", preferred, alternate)
}

func validateHost(args []string) error {
	if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
		return errors.New("validate-host requires exactly one manifest file")
	}
	manifest, err := host.LoadFile(args[0])
	if err != nil {
		return err
	}
	fmt.Printf("Host manifest validation passed: %s (%d capabilities)\n", manifest.HostID, len(manifest.Capabilities))
	return nil
}

func checkHost(args []string) error {
	if len(args) != 2 || strings.TrimSpace(args[0]) == "" || strings.TrimSpace(args[1]) == "" {
		return errors.New("check-host requires a gateway URL and host id")
	}
	client, err := kernelClient(args[0])
	if err != nil {
		return err
	}
	if err := client.Health(context.Background()); err != nil {
		return fmt.Errorf("kernel health check: %w", err)
	}
	hosts, err := client.Hosts(context.Background())
	if err != nil {
		return err
	}
	for _, item := range hosts {
		if item.HostID != args[1] {
			continue
		}
		activeCount := 0
		alignedCount := 0
		for _, capability := range item.Capabilities {
			if capability.Active {
				activeCount++
			}
			if capability.PolicyAligned {
				alignedCount++
			}
		}
		fmt.Printf(
			"Host runtime check passed: %s (%d declared, %d active, %d policy-aligned)\n",
			item.HostID,
			len(item.Capabilities),
			activeCount,
			alignedCount,
		)
		return nil
	}
	return fmt.Errorf("host %q is not loaded by the Kernel", args[1])
}

func checkAudit(args []string) error {
	if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
		return errors.New("check-audit requires a gateway URL")
	}
	client, err := kernelClient(args[0])
	if err != nil {
		return err
	}
	if err := client.Health(context.Background()); err != nil {
		return fmt.Errorf("kernel health check: %w", err)
	}
	chain, err := client.AuditChain(context.Background())
	if err != nil {
		return err
	}
	if !chain.Enabled || !chain.Valid {
		return fmt.Errorf("audit chain is not valid: %s", chain.Failure)
	}
	fmt.Printf(
		"Audit chain check passed: %d chained records, %d legacy records\n",
		chain.Records,
		chain.LegacyRecords,
	)
	return nil
}

func kernelClient(baseURL string) (*sdk.Client, error) {
	token := strings.TrimSpace(os.Getenv("AI_KERNEL_BEARER_TOKEN"))
	if token == "" {
		return sdk.New(baseURL)
	}
	return sdk.New(baseURL, sdk.WithBearerToken(token))
}

func doctor() error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	fmt.Printf("Kernel CLI version: %s\n", version)
	fmt.Printf("Kernel CLI executable: %s\n", executable)
	fmt.Println("External projects: not required")
	return nil
}

func loadObject(path string) (map[string]any, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var result map[string]any
	if err := json.Unmarshal(content, &result); err != nil {
		return nil, err
	}
	return result, nil
}

func requireString(value map[string]any, keys ...string) error {
	for _, key := range keys {
		item, ok := value[key].(string)
		if !ok || strings.TrimSpace(item) == "" {
			return fmt.Errorf("%s is required", key)
		}
	}
	return nil
}
