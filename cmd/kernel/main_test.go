package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func runGit(directory string, args ...string) error {
	command := exec.Command("git", append([]string{"-C", directory}, args...)...)
	if output, err := command.CombinedOutput(); err != nil {
		return &gitTestError{args: args, output: string(output), err: err}
	}
	return nil
}

func gitOutput(directory string, args ...string) (string, error) {
	command := exec.Command("git", append([]string{"-C", directory}, args...)...)
	output, err := command.Output()
	return strings.TrimSpace(string(output)), err
}

type gitTestError struct {
	args   []string
	output string
	err    error
}

func (e *gitTestError) Error() string {
	return "git " + strings.Join(e.args, " ") + ": " + e.output + e.err.Error()
}

func TestInitThenValidateIndependentProject(t *testing.T) {
	target := filepath.Join(t.TempDir(), "sample-host")
	if err := initProject([]string{target}); err != nil {
		t.Fatalf("init: %v", err)
	}
	if err := validateProject([]string{target}); err != nil {
		t.Fatalf("validate: %v", err)
	}
	if _, err := os.Stat(filepath.Join(target, "kernel-host.json")); err != nil {
		t.Fatalf("host manifest: %v", err)
	}
	for _, path := range []string{
		"AGENTS.md",
		"project-map.json",
		"ai-native-project.json",
		filepath.Join("config", "sources.example.json"),
		".gitignore",
	} {
		if _, err := os.Stat(filepath.Join(target, path)); err != nil {
			t.Fatalf("scaffold file %s: %v", path, err)
		}
	}
}

func TestVerifyAINativeAcceptsInitializedProject(t *testing.T) {
	target := filepath.Join(t.TempDir(), "sample-host")
	if err := initProject([]string{target}); err != nil {
		t.Fatal(err)
	}
	if err := verifyAINative([]string{target}); err != nil {
		t.Fatalf("verify AI-native project: %v", err)
	}
}

func TestValidateAgentAdapterAcceptsAIOSReference(t *testing.T) {
	for _, path := range []string{
		filepath.Join("..", "..", "examples", "ai-os", "agent-adapter.json"),
		filepath.Join("..", "..", "examples", "third-party-agent", "agent-adapter.json"),
	} {
		if err := validateAgentAdapter([]string{path}); err != nil {
			t.Fatalf("validate Agent Adapter %s: %v", path, err)
		}
	}
}

func TestValidateRejectsInvalidAINativeProject(t *testing.T) {
	target := filepath.Join(t.TempDir(), "sample-host")
	if err := initProject([]string{target}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(target, "ai-native-project.json")
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	invalid := strings.Replace(
		string(content),
		`"supportedAgentModes": ["native", "third-party"]`,
		`"supportedAgentModes": ["native"]`,
		1,
	)
	if err := os.WriteFile(path, []byte(invalid), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateProject([]string{target}); err == nil {
		t.Fatal("expected invalid AI-native project failure")
	}
}

func TestValidateRejectsUndeclaredWorkflowCommand(t *testing.T) {
	target := filepath.Join(t.TempDir(), "sample-host")
	if err := initProject([]string{target}); err != nil {
		t.Fatalf("init: %v", err)
	}
	content := `{
  "workflowId": "replace.preflight",
  "version": "0.1.0",
  "steps": [{"stepId": "bad", "command": "undeclared.command"}]
}`
	if err := os.WriteFile(filepath.Join(target, "kernel-workflow.json"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateProject([]string{target}); err == nil {
		t.Fatal("expected validation failure")
	}
}

func TestAssessAndPlanMigrationDoNotMutateExistingProject(t *testing.T) {
	target := t.TempDir()
	if err := os.WriteFile(filepath.Join(target, "go.mod"), []byte("module sample\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(target, "evidence", "assessment.json")
	if err := assessProject([]string{target, "--output", output}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(output); err != nil {
		t.Fatal(err)
	}
	planOutput := filepath.Join(target, "evidence", "migration.json")
	if err := planMigration([]string{target, "--output", planOutput}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(planOutput); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(target, "project-map.json")); !os.IsNotExist(err) {
		t.Fatalf("assessment must not create a project map: %v", err)
	}
}

func TestValidateHostAcceptsInitializedManifest(t *testing.T) {
	target := filepath.Join(t.TempDir(), "sample-host")
	if err := initProject([]string{target}); err != nil {
		t.Fatalf("init: %v", err)
	}
	if err := validateHost([]string{filepath.Join(target, "kernel-host.json")}); err != nil {
		t.Fatalf("validate host: %v", err)
	}
}

func TestValidateAcceptsIndependentExampleFileNames(t *testing.T) {
	target := t.TempDir()
	hostContent := `{
  "hostId":"example.saas",
  "version":"0.1.0",
  "capabilities":[{
    "command":"example.status.read",
    "version":"0.1.0",
    "riskLevel":"L0",
    "requiredRoles":["developer"]
  }]
}`
	workflowContent := `{
  "workflowId":"example.preflight",
  "version":"0.1.0",
  "steps":[{"stepId":"status","command":"example.status.read","payload":{}}]
}`
	if err := os.WriteFile(filepath.Join(target, "host-manifest.json"), []byte(hostContent), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "workflow.json"), []byte(workflowContent), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateProject([]string{target}); err != nil {
		t.Fatalf("validate independent example names: %v", err)
	}
}

func TestValidateRejectsInvalidGeneratedProjectMap(t *testing.T) {
	target := filepath.Join(t.TempDir(), "sample-host")
	if err := initProject([]string{target}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "project-map.json"), []byte(`{"version":"0.1.0"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateProject([]string{target}); err == nil {
		t.Fatal("expected invalid Project Map failure")
	}
}

func TestValidateRejectsCapabilityHostCommandOutsideHostManifest(t *testing.T) {
	target := filepath.Join(t.TempDir(), "sample-host")
	if err := initProject([]string{target}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(target, "project-map.json")
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	invalid := strings.Replace(
		string(content),
		`"hostCommand": "replace.status.read"`,
		`"hostCommand": "missing.command"`,
		1,
	)
	if err := os.WriteFile(path, []byte(invalid), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateProject([]string{target}); err == nil {
		t.Fatal("expected undeclared host command failure")
	}
}

func TestVerifyAdoptionAcceptsInitializedProjectOffline(t *testing.T) {
	target := filepath.Join(t.TempDir(), "sample-host")
	if err := initProject([]string{target}); err != nil {
		t.Fatal(err)
	}
	report, err := inspectAdoption(target, "")
	if err != nil {
		t.Fatal(err)
	}
	if !report.Passed {
		t.Fatalf("report = %#v", report)
	}
	if len(report.Checks) != 3 {
		t.Fatalf("checks = %#v", report.Checks)
	}
}

func TestVerifyDeliveryAcceptsCompleteRecordedDelivery(t *testing.T) {
	target := filepath.Join(t.TempDir(), "sample-host")
	if err := initProject([]string{target}); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(target, "delivery"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(target, "evidence"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "evidence", "runtime.json"), []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := runGit(target, "init", "-b", "main"); err != nil {
		t.Fatal(err)
	}
	if err := runGit(target, "config", "user.name", "test"); err != nil {
		t.Fatal(err)
	}
	if err := runGit(target, "config", "user.email", "test@example.com"); err != nil {
		t.Fatal(err)
	}
	if err := runGit(target, "add", "."); err != nil {
		t.Fatal(err)
	}
	if err := runGit(target, "commit", "-m", "initial"); err != nil {
		t.Fatal(err)
	}
	commit, err := gitOutput(target, "rev-parse", "--short", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	record := `{"version":"0.1.0","deliveryId":"delivery-001","title":"Test delivery","changeType":"new_capability","targetLine":"main","state":"complete","scope":{"status":"complete","in":["test"],"out":[]},"specify":{"status":"complete","truthOwner":"test backend","acceptance":["test"],"gate":"L1","rollback":"revert"},"ship":{"status":"complete","commit":"` + commit + `","references":[]},"safeguard":{"status":"complete","evidence":["evidence/runtime.json"]},"sell":{"status":"complete","decision":"approved-local","target":"test","knownLimits":[]}}`
	if err := os.WriteFile(filepath.Join(target, "delivery", "5s-record.json"), []byte(record), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := runGit(target, "add", "delivery/5s-record.json"); err != nil {
		t.Fatal(err)
	}
	if err := runGit(target, "commit", "-m", "record delivery"); err != nil {
		t.Fatal(err)
	}
	report, err := inspectDelivery(target)
	if err != nil {
		t.Fatal(err)
	}
	if !report.Passed {
		t.Fatalf("report = %#v", report)
	}
}

func TestVerifyAdoptionRequiresActivePolicyAlignedRuntimeHost(t *testing.T) {
	target := filepath.Join(t.TempDir(), "sample-host")
	if err := initProject([]string{target}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		switch request.URL.Path {
		case "/healthz":
			_, _ = writer.Write([]byte(`{"status":"ok"}`))
		case "/v1/hosts":
			_, _ = writer.Write([]byte(`{"items":[{"hostId":"replace.with.your.host","version":"0.1.0","capabilities":[{"command":"replace.status.read","active":true,"owner":"replace.with.your.host","riskLevel":"L0","policyAligned":true}]}]}`))
		case "/v1/audit/chain":
			_, _ = writer.Write([]byte(`{"enabled":true,"valid":true,"records":2}`))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	report, err := inspectAdoption(target, server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if !report.Passed || len(report.Checks) != 6 {
		t.Fatalf("report = %#v", report)
	}
	output := filepath.Join(target, "evidence", "adoption.json")
	if err := writeJSONFile(output, report); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	var stored adoptionReport
	if err := json.Unmarshal(content, &stored); err != nil {
		t.Fatal(err)
	}
	if !stored.Passed || stored.Gateway != server.URL {
		t.Fatalf("stored = %#v", stored)
	}
}

func TestVerifyAdoptionRejectsInactiveRuntimeHost(t *testing.T) {
	target := filepath.Join(t.TempDir(), "sample-host")
	if err := initProject([]string{target}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		switch request.URL.Path {
		case "/healthz":
			_, _ = writer.Write([]byte(`{"status":"ok"}`))
		case "/v1/hosts":
			_, _ = writer.Write([]byte(`{"items":[{"hostId":"replace.with.your.host","version":"0.1.0","capabilities":[{"command":"replace.status.read","active":false,"owner":"replace.with.your.host","riskLevel":"L0","policyAligned":false}]}]}`))
		case "/v1/audit/chain":
			_, _ = writer.Write([]byte(`{"enabled":true,"valid":true,"records":0}`))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	report, err := inspectAdoption(target, server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if report.Passed {
		t.Fatalf("expected failed report: %#v", report)
	}
}

func TestBuildTaskPackageUsesDeclaredTaskAndReadOnlySourceContext(t *testing.T) {
	target := filepath.Join(t.TempDir(), "sample-host")
	if err := initProject([]string{target}); err != nil {
		t.Fatal(err)
	}
	sourceRoot := filepath.Join(t.TempDir(), "methodology")
	if err := os.MkdirAll(filepath.Join(sourceRoot, "skills", "core", "ai-task-decomposer"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceRoot, "AGENTS.md"), []byte("# Methodology rules"), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest := `{"officialSkills":[{"name":"ai-task-decomposer","layer":"core","path":"skills/core/ai-task-decomposer/SKILL.md","maturity":"verified","description":"task planning"}]}`
	if err := os.WriteFile(filepath.Join(sourceRoot, "skills", "SKILL_MANIFEST.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sourceRoot, "skills", "core", "ai-task-decomposer", "SKILL.md"), []byte("# Task skill"), 0o644); err != nil {
		t.Fatal(err)
	}
	registry := `{
  "version":"0.1.0",
  "sources":[{
    "id":"methodology",
    "kind":"methodology",
    "root":"` + filepath.ToSlash(sourceRoot) + `",
    "manifest":"skills/SKILL_MANIFEST.json",
    "rules":["AGENTS.md"],
    "readOnly":true
  }]
}`
	configDirectory := filepath.Join(target, "config")
	if err := os.WriteFile(filepath.Join(configDirectory, "sources.local.json"), []byte(registry), 0o644); err != nil {
		t.Fatal(err)
	}

	result, err := buildTaskPackage(target, "task-adopt-kernel", []string{"ai-task-decomposer"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if result.Task.ID != "task-adopt-kernel" || len(result.Truths) != 2 || len(result.Capabilities) != 1 {
		t.Fatalf("task package scope = %#v", result)
	}
	if result.Project.ProjectID != "replace-with-project-id" {
		t.Fatalf("project summary = %#v", result.Project)
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), `"goals"`) ||
		strings.Contains(string(encoded), `"evidence"`) ||
		strings.Contains(string(encoded), `"tasks"`) {
		t.Fatalf("task package leaked unrelated Project Map sections: %s", encoded)
	}
	if !result.Sources.Configured || result.Sources.Available != 1 ||
		len(result.Context.SelectedSkills) != 1 ||
		result.Context.SelectedSkills[0].Content != "# Task skill" {
		t.Fatalf("task package context = %#v", result)
	}
}

func TestBuildTaskPackageRejectsUnknownTask(t *testing.T) {
	target := filepath.Join(t.TempDir(), "sample-host")
	if err := initProject([]string{target}); err != nil {
		t.Fatal(err)
	}
	if _, err := buildTaskPackage(target, "missing-task", nil, ""); err == nil {
		t.Fatal("expected missing task failure")
	}
}

func TestBuildTaskPackageAddsReadyRuntimeSnapshot(t *testing.T) {
	target := filepath.Join(t.TempDir(), "sample-host")
	if err := initProject([]string{target}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		switch request.URL.Path {
		case "/healthz":
			_, _ = writer.Write([]byte(`{"status":"ok"}`))
		case "/v1/hosts":
			_, _ = writer.Write([]byte(`{"items":[{"hostId":"replace.with.your.host","version":"0.1.0","capabilities":[{"command":"replace.status.read","active":true,"owner":"replace.with.your.host","riskLevel":"L0","policyAligned":true}]}]}`))
		case "/v1/audit/chain":
			_, _ = writer.Write([]byte(`{"enabled":true,"valid":true,"records":3}`))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	result, err := buildTaskPackage(target, "task-adopt-kernel", nil, server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if result.Runtime == nil || !result.Runtime.Ready || !result.Runtime.Healthy ||
		!result.Runtime.Host.Loaded || len(result.Runtime.Blockers) != 0 {
		t.Fatalf("runtime = %#v", result.Runtime)
	}
	if len(result.Runtime.Host.Capabilities) != 1 ||
		!result.Runtime.Host.Capabilities[0].Active ||
		!result.Runtime.Host.Capabilities[0].PolicyAligned {
		t.Fatalf("runtime capabilities = %#v", result.Runtime.Host.Capabilities)
	}
}

func TestBuildTaskPackageRuntimeOnlyIncludesMappedHostCommand(t *testing.T) {
	target := filepath.Join(t.TempDir(), "sample-host")
	if err := initProject([]string{target}); err != nil {
		t.Fatal(err)
	}
	hostPath := filepath.Join(target, "kernel-host.json")
	hostContent, err := os.ReadFile(hostPath)
	if err != nil {
		t.Fatal(err)
	}
	expandedHost := strings.Replace(
		string(hostContent),
		`    }
  ]
}`,
		`    },
    {
      "command": "replace.other.read",
      "version": "0.1.0",
      "riskLevel": "L0",
      "requiredRoles": ["developer"],
      "confirmationRequired": false,
      "evidenceLevel": "L1"
    }
  ]
}`,
		1,
	)
	if err := os.WriteFile(hostPath, []byte(expandedHost), 0o644); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		switch request.URL.Path {
		case "/healthz":
			_, _ = writer.Write([]byte(`{"status":"ok"}`))
		case "/v1/hosts":
			_, _ = writer.Write([]byte(`{"items":[{"hostId":"replace.with.your.host","version":"0.1.0","capabilities":[{"command":"replace.status.read","active":true,"owner":"replace.with.your.host","riskLevel":"L0","policyAligned":true},{"command":"replace.other.read","active":true,"owner":"replace.with.your.host","riskLevel":"L0","policyAligned":true}]}]}`))
		case "/v1/audit/chain":
			_, _ = writer.Write([]byte(`{"enabled":true,"valid":true,"records":3}`))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	result, err := buildTaskPackage(target, "task-adopt-kernel", nil, server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if result.Runtime == nil || len(result.Runtime.Host.Capabilities) != 1 ||
		result.Runtime.Host.Capabilities[0].Command != "replace.status.read" {
		t.Fatalf("runtime capabilities = %#v", result.Runtime)
	}
}

func TestBuildTaskPackageWithoutHostCommandStillChecksAudit(t *testing.T) {
	target := filepath.Join(t.TempDir(), "sample-host")
	if err := initProject([]string{target}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(target, "project-map.json")
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	withoutHostCommand := strings.Replace(
		string(content),
		`      "hostCommand": "replace.status.read",`+"\n",
		"",
		1,
	)
	if err := os.WriteFile(path, []byte(withoutHostCommand), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(target, "ai-native-project.json")); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		switch request.URL.Path {
		case "/healthz":
			_, _ = writer.Write([]byte(`{"status":"ok"}`))
		case "/v1/audit/chain":
			_, _ = writer.Write([]byte(`{"enabled":true,"valid":false,"failure":"hash mismatch"}`))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	result, err := buildTaskPackage(target, "task-adopt-kernel", nil, server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if result.Runtime == nil || result.Runtime.Host.Required || result.Runtime.Ready ||
		len(result.Runtime.Blockers) != 1 || result.Runtime.AuditChain == nil {
		t.Fatalf("runtime = %#v", result.Runtime)
	}
}

func TestBuildTaskPackageReportsRuntimeBlockers(t *testing.T) {
	target := filepath.Join(t.TempDir(), "sample-host")
	if err := initProject([]string{target}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		switch request.URL.Path {
		case "/healthz":
			_, _ = writer.Write([]byte(`{"status":"ok"}`))
		case "/v1/hosts":
			_, _ = writer.Write([]byte(`{"items":[]}`))
		case "/v1/audit/chain":
			_, _ = writer.Write([]byte(`{"enabled":true,"valid":false,"failure":"hash mismatch"}`))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	result, err := buildTaskPackage(target, "task-adopt-kernel", nil, server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if result.Runtime == nil || result.Runtime.Ready || len(result.Runtime.Blockers) != 2 {
		t.Fatalf("runtime = %#v", result.Runtime)
	}
}

func TestCheckHostConfirmsLoadedHost(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		switch request.URL.Path {
		case "/healthz":
			_, _ = writer.Write([]byte(`{"status":"ok"}`))
		case "/v1/hosts":
			_, _ = writer.Write([]byte(`{"items":[{"hostId":"example.saas","version":"0.1.0","capabilities":[{"command":"example.read","active":true,"owner":"example.saas","riskLevel":"L0","policyAligned":true}]}]}`))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()
	if err := checkHost([]string{server.URL, "example.saas"}); err != nil {
		t.Fatalf("check host: %v", err)
	}
}

func TestCheckHostRejectsMissingHost(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		switch request.URL.Path {
		case "/healthz":
			_, _ = writer.Write([]byte(`{"status":"ok"}`))
		case "/v1/hosts":
			_, _ = writer.Write([]byte(`{"items":[]}`))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()
	if err := checkHost([]string{server.URL, "example.saas"}); err == nil {
		t.Fatal("expected missing host")
	}
}

func TestCheckAuditAcceptsValidChain(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		switch request.URL.Path {
		case "/healthz":
			_, _ = writer.Write([]byte(`{"status":"ok"}`))
		case "/v1/audit/chain":
			_, _ = writer.Write([]byte(`{"enabled":true,"valid":true,"records":2,"legacyRecords":1}`))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()
	if err := checkAudit([]string{server.URL}); err != nil {
		t.Fatalf("check audit: %v", err)
	}
}

func TestCheckAuditRejectsInvalidChain(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		switch request.URL.Path {
		case "/healthz":
			_, _ = writer.Write([]byte(`{"status":"ok"}`))
		case "/v1/audit/chain":
			_, _ = writer.Write([]byte(`{"enabled":true,"valid":false,"failure":"hash mismatch"}`))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()
	if err := checkAudit([]string{server.URL}); err == nil {
		t.Fatal("expected invalid chain")
	}
}
