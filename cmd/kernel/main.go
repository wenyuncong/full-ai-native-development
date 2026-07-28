package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ai-development-kernel/ai-development-kernel/assets"
	"github.com/ai-development-kernel/ai-development-kernel/audit"
	"github.com/ai-development-kernel/ai-development-kernel/kernel/host"
	"github.com/ai-development-kernel/ai-development-kernel/projectmodel"
	"github.com/ai-development-kernel/ai-development-kernel/sdk/go"
)

const version = "0.2.0"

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
  kernel init <directory>       Create an independent Host and Workflow skeleton.
  kernel validate <directory>   Validate the generated Host and Workflow JSON.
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
		"README.md": `# Kernel Host

This project is an independent AI Development Kernel adopter.

Run:

` + "```powershell\nkernel validate .\n```\n",
	}
	if err := os.MkdirAll(target, 0o755); err != nil {
		return err
	}
	for name, content := range files {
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
	hostManifestPath, err := projectFile(target, "kernel-host.json", "host-manifest.json")
	if err != nil {
		return err
	}
	hostManifest, err := host.LoadFile(hostManifestPath)
	if err != nil {
		return err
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
	fmt.Printf("Kernel project validation passed: %s\n", target)
	return nil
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
