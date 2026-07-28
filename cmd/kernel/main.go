package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const version = "0.1.0"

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
  kernel doctor                 Check local Kernel CLI prerequisites.
  kernel version                Print the CLI contract version.`)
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
	host, err := loadObject(filepath.Join(target, "kernel-host.json"))
	if err != nil {
		return err
	}
	workflow, err := loadObject(filepath.Join(target, "kernel-workflow.json"))
	if err != nil {
		return err
	}
	if err := requireString(host, "hostId", "version"); err != nil {
		return fmt.Errorf("kernel-host.json: %w", err)
	}
	capabilities, ok := host["capabilities"].([]any)
	if !ok || len(capabilities) == 0 {
		return errors.New("kernel-host.json: capabilities must contain at least one item")
	}
	commands := make(map[string]struct{}, len(capabilities))
	for _, item := range capabilities {
		capability, ok := item.(map[string]any)
		if !ok {
			return errors.New("kernel-host.json: capability must be an object")
		}
		if err := requireString(capability, "command", "version", "riskLevel"); err != nil {
			return fmt.Errorf("kernel-host.json capability: %w", err)
		}
		commands[capability["command"].(string)] = struct{}{}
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
