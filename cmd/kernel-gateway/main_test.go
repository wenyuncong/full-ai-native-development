package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	gerpjava "github.com/ai-development-kernel/ai-development-kernel/bridges/gerp-java"
	"github.com/ai-development-kernel/ai-development-kernel/kernel/gateway"
)

func TestGatewayHTTPExecutionAndAudit(t *testing.T) {
	t.Setenv("AI_KERNEL_AUDIT_PATH", filepath.Join(t.TempDir(), "audit.jsonl"))
	server, err := newServer()
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	body := []byte(`{
		"command":"demo.echo",
		"idempotencyKey":"http-check-0001",
		"actor":{"subject":"developer@example.com","tenantId":"demo","roles":["developer"]},
		"payload":{"message":"http verified"}
	}`)
	request := httptest.NewRequest(http.MethodPost, "/v1/commands/execute", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()

	server.Handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("execute status = %d, body = %s", response.Code, response.Body.String())
	}
	var execution struct {
		Evidence struct {
			ExecutionID string `json:"executionId"`
		} `json:"evidence"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &execution); err != nil {
		t.Fatalf("decode execution response: %v", err)
	}
	if execution.Evidence.ExecutionID == "" {
		t.Fatal("execution response did not contain an execution id")
	}

	auditRequest := httptest.NewRequest(http.MethodGet, "/v1/audit/"+execution.Evidence.ExecutionID, nil)
	auditResponse := httptest.NewRecorder()
	server.Handler.ServeHTTP(auditResponse, auditRequest)
	if auditResponse.Code != http.StatusOK {
		t.Fatalf("audit status = %d, body = %s", auditResponse.Code, auditResponse.Body.String())
	}

	listRequest := httptest.NewRequest(http.MethodGet, "/v1/audit?limit=5", nil)
	listResponse := httptest.NewRecorder()
	server.Handler.ServeHTTP(listResponse, listRequest)
	if listResponse.Code != http.StatusOK || !bytes.Contains(listResponse.Body.Bytes(), []byte(execution.Evidence.ExecutionID)) {
		t.Fatalf("audit list status = %d, body = %s", listResponse.Code, listResponse.Body.String())
	}

	chainRequest := httptest.NewRequest(http.MethodGet, "/v1/audit/chain", nil)
	chainResponse := httptest.NewRecorder()
	server.Handler.ServeHTTP(chainResponse, chainRequest)
	if chainResponse.Code != http.StatusOK ||
		!bytes.Contains(chainResponse.Body.Bytes(), []byte(`"valid":true`)) ||
		!bytes.Contains(chainResponse.Body.Bytes(), []byte(`"records":1`)) {
		t.Fatalf("audit chain status = %d, body = %s", chainResponse.Code, chainResponse.Body.String())
	}
}

func TestGatewayExecutesLinearWorkflowThroughCommandGovernance(t *testing.T) {
	t.Setenv("AI_KERNEL_AUDIT_PATH", filepath.Join(t.TempDir(), "audit.jsonl"))
	server, err := newServer()
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	body := []byte(`{
		"workflow": {
			"workflowId":"demo.echo.workflow",
			"version":"0.1.0",
			"steps":[
				{"stepId":"first","command":"demo.echo","payload":{"message":"first"}},
				{"stepId":"second","command":"demo.echo","payload":{"message":"second"}}
			]
		},
		"actor":{"subject":"developer@example.com","tenantId":"demo","roles":["developer"]},
		"idempotencyKey":"workflow-http-0001"
	}`)
	response := httptest.NewRecorder()
	server.Handler.ServeHTTP(response, httptest.NewRequest(
		http.MethodPost,
		"/v1/workflows/execute",
		bytes.NewReader(body),
	))
	if response.Code != http.StatusOK {
		t.Fatalf("workflow status = %d, body = %s", response.Code, response.Body.String())
	}
	if !bytes.Contains(response.Body.Bytes(), []byte(`"workflowId":"demo.echo.workflow"`)) ||
		!bytes.Contains(response.Body.Bytes(), []byte(`"stepId":"first"`)) ||
		!bytes.Contains(response.Body.Bytes(), []byte(`"stepId":"second"`)) {
		t.Fatalf("workflow response = %s", response.Body.String())
	}

	replayResponse := httptest.NewRecorder()
	server.Handler.ServeHTTP(replayResponse, httptest.NewRequest(
		http.MethodPost,
		"/v1/workflows/execute",
		bytes.NewReader(body),
	))
	if replayResponse.Code != http.StatusOK ||
		!bytes.Contains(replayResponse.Body.Bytes(), []byte(`"replayed":true`)) {
		t.Fatalf("workflow replay = %d, body = %s", replayResponse.Code, replayResponse.Body.String())
	}
}

func TestGatewayRejectsInvalidWorkflow(t *testing.T) {
	t.Setenv("AI_KERNEL_AUDIT_PATH", filepath.Join(t.TempDir(), "audit.jsonl"))
	server, err := newServer()
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	body := []byte(`{
		"workflow":{"workflowId":"bad","version":"0.1.0","steps":[]},
		"actor":{"subject":"developer@example.com","tenantId":"demo","roles":["developer"]},
		"idempotencyKey":"workflow-http-0002"
	}`)
	request := httptest.NewRequest(http.MethodPost, "/v1/workflows/execute", bytes.NewReader(body))
	response := httptest.NewRecorder()
	server.Handler.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest ||
		!bytes.Contains(response.Body.Bytes(), []byte(`"code":"INVALID_WORKFLOW"`)) {
		t.Fatalf("workflow status = %d, body = %s", response.Code, response.Body.String())
	}
}

func TestGatewayRejectsWorkflowStepWithoutRequiredConfirmation(t *testing.T) {
	t.Setenv("AI_KERNEL_AUDIT_PATH", filepath.Join(t.TempDir(), "audit.jsonl"))
	server, err := newServer()
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	body := []byte(`{
		"workflow":{
			"workflowId":"demo.confirmed.workflow",
			"version":"0.1.0",
			"steps":[{"stepId":"echo","command":"demo.echo","payload":{},"confirmationRequired":true}]
		},
		"actor":{"subject":"developer@example.com","tenantId":"demo","roles":["developer"]},
		"idempotencyKey":"workflow-http-0003"
	}`)
	request := httptest.NewRequest(http.MethodPost, "/v1/workflows/execute", bytes.NewReader(body))
	response := httptest.NewRecorder()
	server.Handler.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden ||
		!bytes.Contains(response.Body.Bytes(), []byte(`"code":"COMMAND_BLOCKED"`)) {
		t.Fatalf("workflow status = %d, body = %s", response.Code, response.Body.String())
	}
}

func TestGatewayServesConsoleAndCapabilities(t *testing.T) {
	t.Setenv("AI_KERNEL_AUDIT_PATH", filepath.Join(t.TempDir(), "audit.jsonl"))
	t.Setenv("AI_KERNEL_PROJECT_MAP", filepath.Join("..", "..", "examples", "project-studio", "project-map.json"))
	server, err := newServer()
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	consoleRequest := httptest.NewRequest(http.MethodGet, "/console/", nil)
	consoleResponse := httptest.NewRecorder()
	server.Handler.ServeHTTP(consoleResponse, consoleRequest)
	if consoleResponse.Code != http.StatusOK || !bytes.Contains(consoleResponse.Body.Bytes(), []byte("项目开发 Studio")) {
		t.Fatalf("console status = %d, body = %s", consoleResponse.Code, consoleResponse.Body.String())
	}
	capabilityRequest := httptest.NewRequest(http.MethodGet, "/v1/capabilities", nil)
	capabilityResponse := httptest.NewRecorder()
	server.Handler.ServeHTTP(capabilityResponse, capabilityRequest)
	if capabilityResponse.Code != http.StatusOK || !bytes.Contains(capabilityResponse.Body.Bytes(), []byte("demo.echo")) {
		t.Fatalf("capability status = %d, body = %s", capabilityResponse.Code, capabilityResponse.Body.String())
	}
	statusRequest := httptest.NewRequest(http.MethodGet, "/v1/governance/status", nil)
	statusResponse := httptest.NewRecorder()
	server.Handler.ServeHTTP(statusResponse, statusRequest)
	if statusResponse.Code != http.StatusOK || !bytes.Contains(statusResponse.Body.Bytes(), []byte(`"contractVersion":"0.3.0"`)) {
		t.Fatalf("governance status = %d, body = %s", statusResponse.Code, statusResponse.Body.String())
	}
	if !bytes.Contains(statusResponse.Body.Bytes(), []byte(`"bridges"`)) {
		t.Fatalf("governance status does not include bridge diagnostics: %s", statusResponse.Body.String())
	}
	if !bytes.Contains(statusResponse.Body.Bytes(), []byte(`"auditChain"`)) {
		t.Fatalf("governance status does not include audit chain: %s", statusResponse.Body.String())
	}
	projectMapResponse := httptest.NewRecorder()
	server.Handler.ServeHTTP(projectMapResponse, httptest.NewRequest(http.MethodGet, "/v1/project-map", nil))
	if projectMapResponse.Code != http.StatusOK ||
		!bytes.Contains(projectMapResponse.Body.Bytes(), []byte(`"projectId":"ai-development-kernel-demo"`)) {
		t.Fatalf("project map = %d, body = %s", projectMapResponse.Code, projectMapResponse.Body.String())
	}
	contextResponse := httptest.NewRecorder()
	server.Handler.ServeHTTP(contextResponse, httptest.NewRequest(http.MethodGet, "/v1/project-map/context", nil))
	if contextResponse.Code != http.StatusOK ||
		!bytes.Contains(contextResponse.Body.Bytes(), []byte(`"requiredOrder"`)) {
		t.Fatalf("project map context = %d, body = %s", contextResponse.Code, contextResponse.Body.String())
	}
}

func TestGatewayLoadsAssetRegistryAndResolvesContext(t *testing.T) {
	t.Setenv("AI_KERNEL_AUDIT_PATH", filepath.Join(t.TempDir(), "audit.jsonl"))
	registryPath := filepath.Join(t.TempDir(), "sources.json")
	if err := os.WriteFile(registryPath, []byte(`{
  "version":"0.1.0",
  "sources":[{"id":"missing","kind":"methodology","root":"missing","readOnly":true}]
}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AI_KERNEL_ASSET_REGISTRY", registryPath)
	server, err := newServer()
	if err != nil {
		t.Fatal(err)
	}
	sources := httptest.NewRecorder()
	server.Handler.ServeHTTP(sources, httptest.NewRequest(http.MethodGet, "/v1/assets/sources", nil))
	if sources.Code != http.StatusOK || !bytes.Contains(sources.Body.Bytes(), []byte(`"available":false`)) {
		t.Fatalf("sources = %d, body = %s", sources.Code, sources.Body.String())
	}
	contextResponse := httptest.NewRecorder()
	server.Handler.ServeHTTP(contextResponse, httptest.NewRequest(
		http.MethodPost,
		"/v1/assets/context",
		bytes.NewBufferString(`{"task":"runtime verification"}`),
	))
	if contextResponse.Code != http.StatusOK ||
		!bytes.Contains(contextResponse.Body.Bytes(), []byte(`"task":"runtime verification"`)) {
		t.Fatalf("context = %d, body = %s", contextResponse.Code, contextResponse.Body.String())
	}
}

func TestGatewayBuildsAuthenticatedBoundedTaskContext(t *testing.T) {
	root := t.TempDir()
	projectMapPath := filepath.Join(root, "project-map.json")
	projectMap := `{
  "version":"0.1.0","projectId":"task-context-demo","name":"Task Context Demo","summary":"Bounded gateway context.",
  "repositoryRoot":".",
  "goals":[{"id":"goal","title":"goal","acceptance":["works"],"status":"active"}],
  "truths":[
    {"id":"truth-current","name":"Current truth","owner":"Demo","location":"current","kind":"domain"},
    {"id":"truth-hidden","name":"Hidden truth","owner":"Demo","location":"hidden","kind":"domain"}
  ],
  "capabilities":[
    {"id":"cap-current","name":"Current command","owner":"Demo Host","entry":"demo.echo","hostCommand":"demo.echo","risk":"L0","status":"active"},
    {"id":"cap-hidden","name":"Hidden command","owner":"Demo Host","entry":"hidden.command","risk":"L0","status":"active"}
  ],
  "tasks":[
    {"id":"task-current","title":"Current task","status":"active","scope":["current"],"truthRefs":["truth-current"],"capabilityRefs":["cap-current"],"acceptance":["works"]},
    {"id":"task-hidden","title":"Hidden task","status":"active","scope":["hidden"],"truthRefs":["truth-hidden"],"capabilityRefs":["cap-hidden"],"acceptance":["hidden"]}
  ],
  "evidence":[{"id":"evidence","kind":"test","reference":"test","status":"passed","summary":"passed"}]
}`
	if err := os.WriteFile(projectMapPath, []byte(projectMap), 0o600); err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(root, "host-manifest.json")
	manifest := `{
  "hostId":"task-context.demo","version":"0.1.0",
  "capabilities":[{"command":"demo.echo","version":"0.1.0","riskLevel":"L0","requiredRoles":["developer"]}]
}`
	if err := os.WriteFile(manifestPath, []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	registryPath := filepath.Join(root, "sources.json")
	if err := os.WriteFile(registryPath, []byte(`{
  "version":"0.1.0","sources":[{"id":"missing","kind":"methodology","root":"missing","readOnly":true}]
}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AI_KERNEL_AUDIT_PATH", filepath.Join(root, "audit.jsonl"))
	t.Setenv("AI_KERNEL_PROJECT_MAP", projectMapPath)
	t.Setenv("AI_KERNEL_HOST_MANIFESTS", manifestPath)
	t.Setenv("AI_KERNEL_ASSET_REGISTRY", registryPath)
	t.Setenv("AI_KERNEL_AUTH_MODE", "static-bearer")
	t.Setenv("AI_KERNEL_AUTH_TOKEN", "task-context-token")
	t.Setenv("AI_KERNEL_AUTH_SUBJECT", "developer@example.com")
	t.Setenv("AI_KERNEL_AUTH_TENANT_ID", "demo")
	t.Setenv("AI_KERNEL_AUTH_ROLES", "developer")
	server, err := newServer()
	if err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodPost, "/v1/tasks/context", bytes.NewBufferString(`{"taskId":"task-current"}`))
	request.Header.Set("Authorization", "Bearer task-context-token")
	response := httptest.NewRecorder()
	server.Handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("task context = %d, body = %s", response.Code, response.Body.String())
	}
	for _, expected := range [][]byte{[]byte(`"task-current"`), []byte(`"truth-current"`), []byte(`"demo.echo"`), []byte(`"ready":true`)} {
		if !bytes.Contains(response.Body.Bytes(), expected) {
			t.Fatalf("task context does not include %s: %s", expected, response.Body.String())
		}
	}
	for _, hidden := range [][]byte{[]byte(`task-hidden`), []byte(`truth-hidden`), []byte(`cap-hidden`)} {
		if bytes.Contains(response.Body.Bytes(), hidden) {
			t.Fatalf("task context leaked %s: %s", hidden, response.Body.String())
		}
	}

	invalid := httptest.NewRecorder()
	invalidRequest := httptest.NewRequest(http.MethodPost, "/v1/tasks/context", bytes.NewBufferString(`{"taskId":"missing"}`))
	invalidRequest.Header.Set("Authorization", "Bearer task-context-token")
	server.Handler.ServeHTTP(invalid, invalidRequest)
	if invalid.Code != http.StatusBadRequest || !bytes.Contains(invalid.Body.Bytes(), []byte(`"code":"INVALID_TASK_CONTEXT"`)) {
		t.Fatalf("invalid task context = %d, body = %s", invalid.Code, invalid.Body.String())
	}

	tooManySkills := httptest.NewRecorder()
	tooManySkillsRequest := httptest.NewRequest(
		http.MethodPost,
		"/v1/tasks/context",
		bytes.NewBufferString(`{"taskId":"task-current","skillIds":["a","b","c","d","e","f"]}`),
	)
	tooManySkillsRequest.Header.Set("Authorization", "Bearer task-context-token")
	server.Handler.ServeHTTP(tooManySkills, tooManySkillsRequest)
	if tooManySkills.Code != http.StatusBadRequest ||
		!bytes.Contains(tooManySkills.Body.Bytes(), []byte(`"code":"INVALID_TASK_CONTEXT"`)) {
		t.Fatalf("too many skills = %d, body = %s", tooManySkills.Code, tooManySkills.Body.String())
	}
}

func TestGatewayLoadsExplicitHostManifestWithoutActivatingUndeclaredAdapter(t *testing.T) {
	t.Setenv("AI_KERNEL_AUDIT_PATH", filepath.Join(t.TempDir(), "audit.jsonl"))
	manifestPath := filepath.Join(t.TempDir(), "kernel-host.json")
	manifest := `{
  "hostId":"example.saas",
  "version":"0.1.0",
  "capabilities":[{
    "command":"example.workspace.status.read",
    "version":"0.1.0",
    "riskLevel":"L0",
    "requiredRoles":["developer"]
  }]
}`
	if err := os.WriteFile(manifestPath, []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AI_KERNEL_HOST_MANIFESTS", manifestPath)
	server, err := newServer()
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	request := httptest.NewRequest(http.MethodGet, "/v1/hosts", nil)
	response := httptest.NewRecorder()
	server.Handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK ||
		!bytes.Contains(response.Body.Bytes(), []byte(`"hostId":"example.saas"`)) ||
		!bytes.Contains(response.Body.Bytes(), []byte(`"active":false`)) {
		t.Fatalf("hosts status = %d, body = %s", response.Code, response.Body.String())
	}
}

func TestGatewayExecutesStandaloneSaaSReadOnlyAdapter(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "kernel-status.json"), []byte(`{"service":"ready"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AI_KERNEL_AUDIT_PATH", filepath.Join(t.TempDir(), "audit.jsonl"))
	t.Setenv("AI_KERNEL_STANDALONE_SAAS_ROOT", root)
	server, err := newServer()
	if err != nil {
		t.Fatal(err)
	}
	body := []byte(`{
		"command":"example.workspace.status.read",
		"idempotencyKey":"standalone-saas-0001",
		"actor":{"subject":"developer@example.com","tenantId":"demo","roles":["developer"]},
		"payload":{}
	}`)
	response := httptest.NewRecorder()
	server.Handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/v1/commands/execute", bytes.NewReader(body)))
	if response.Code != http.StatusOK || !bytes.Contains(response.Body.Bytes(), []byte(`"standalone-saas.workspace-status"`)) {
		t.Fatalf("status = %d body = %s", response.Code, response.Body.String())
	}
}

func TestGatewayRejectsInvalidExplicitHostManifest(t *testing.T) {
	t.Setenv("AI_KERNEL_AUDIT_PATH", filepath.Join(t.TempDir(), "audit.jsonl"))
	manifestPath := filepath.Join(t.TempDir(), "kernel-host.json")
	if err := os.WriteFile(manifestPath, []byte(`{"hostId":"bad"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AI_KERNEL_HOST_MANIFESTS", manifestPath)
	if _, err := newServer(); err == nil {
		t.Fatal("expected invalid manifest startup error")
	}
}

func TestGatewayRejectsActiveHostCapabilityPolicyMismatch(t *testing.T) {
	t.Setenv("AI_KERNEL_AUDIT_PATH", filepath.Join(t.TempDir(), "audit.jsonl"))
	manifestPath := filepath.Join(t.TempDir(), "kernel-host.json")
	manifest := `{
  "hostId":"example.demo",
  "version":"0.1.0",
  "capabilities":[{
    "command":"demo.echo",
    "version":"0.1.0",
    "riskLevel":"L0",
    "requiredRoles":["operator"],
    "confirmationRequired":true
  }]
}`
	if err := os.WriteFile(manifestPath, []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AI_KERNEL_HOST_MANIFESTS", manifestPath)
	if _, err := newServer(); err == nil {
		t.Fatal("expected active host policy mismatch")
	}
}

func TestGatewayAcceptsActiveHostCapabilityWithMatchingPolicy(t *testing.T) {
	t.Setenv("AI_KERNEL_AUDIT_PATH", filepath.Join(t.TempDir(), "audit.jsonl"))
	manifestPath := filepath.Join(t.TempDir(), "kernel-host.json")
	manifest := `{
  "hostId":"example.demo",
  "version":"0.1.0",
  "capabilities":[{
    "command":"demo.echo",
    "version":"0.1.0",
    "riskLevel":"L0",
    "requiredRoles":["developer"],
    "confirmationRequired":false
  }]
}`
	if err := os.WriteFile(manifestPath, []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AI_KERNEL_HOST_MANIFESTS", manifestPath)
	server, err := newServer()
	if err != nil {
		t.Fatalf("expected matching host capability to start: %v", err)
	}
	request := httptest.NewRequest(http.MethodGet, "/v1/hosts", nil)
	response := httptest.NewRecorder()
	server.Handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK ||
		!bytes.Contains(response.Body.Bytes(), []byte(`"active":true`)) ||
		!bytes.Contains(response.Body.Bytes(), []byte(`"policyAligned":true`)) {
		t.Fatalf("host status = %d, body = %s", response.Code, response.Body.String())
	}
}

func TestGatewayMCPUsesActivePolicyAlignedHostCatalog(t *testing.T) {
	root := t.TempDir()
	manifestPath := filepath.Join(root, "kernel-host.json")
	manifest := `{
  "hostId":"example.demo",
  "version":"0.1.0",
  "capabilities":[{
    "command":"demo.echo",
    "version":"0.1.0",
    "riskLevel":"L0",
    "requiredRoles":["developer"],
    "confirmationRequired":false
  },{
    "command":"missing.command",
    "version":"0.1.0",
    "riskLevel":"L0",
    "requiredRoles":["developer"]
  }]
}`
	if err := os.WriteFile(manifestPath, []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AI_KERNEL_AUDIT_PATH", filepath.Join(root, "audit.jsonl"))
	t.Setenv("AI_KERNEL_HOST_MANIFESTS", manifestPath)
	server, err := newServer()
	if err != nil {
		t.Fatalf("new server: %v", err)
	}

	list := httptest.NewRecorder()
	server.Handler.ServeHTTP(list, httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewBufferString(`{
		"jsonrpc":"2.0","id":1,"method":"tools/list"
	}`)))
	if list.Code != http.StatusOK ||
		!bytes.Contains(list.Body.Bytes(), []byte(`command.demo.echo`)) ||
		bytes.Contains(list.Body.Bytes(), []byte(`workflow.execute`)) ||
		bytes.Contains(list.Body.Bytes(), []byte(`missing.command`)) {
		t.Fatalf("host MCP tools = %d %s", list.Code, list.Body.String())
	}

	call := httptest.NewRecorder()
	server.Handler.ServeHTTP(call, httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewBufferString(`{
		"jsonrpc":"2.0","id":2,"method":"tools/call",
		"params":{"name":"command.demo.echo","arguments":{
			"command":"demo.echo","idempotencyKey":"mcp-host-0001",
			"actor":{"subject":"developer@example.com","tenantId":"demo","roles":["developer"]},
			"payload":{"message":"host"}}}
	}`)))
	if call.Code != http.StatusOK || !bytes.Contains(call.Body.Bytes(), []byte(`executionId`)) {
		t.Fatalf("host MCP call = %d %s", call.Code, call.Body.String())
	}

	hiddenCall := httptest.NewRecorder()
	server.Handler.ServeHTTP(hiddenCall, httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewBufferString(`{
		"jsonrpc":"2.0","id":3,"method":"tools/call",
		"params":{"name":"command.example.workspace.status.read","arguments":{
			"command":"example.workspace.status.read","idempotencyKey":"mcp-host-0002",
			"actor":{"subject":"developer@example.com","tenantId":"demo","roles":["developer"]},
			"payload":{}}}
	}`)))
	if hiddenCall.Code != http.StatusOK ||
		!bytes.Contains(hiddenCall.Body.Bytes(), []byte(`"code":-32602`)) ||
		!bytes.Contains(hiddenCall.Body.Bytes(), []byte(`unknown governed tool`)) {
		t.Fatalf("hidden MCP call = %d %s", hiddenCall.Code, hiddenCall.Body.String())
	}
}

func TestGERPAccessProfileTargetRequiresBothEnvironmentValues(t *testing.T) {
	t.Setenv("AI_KERNEL_GERP_BASE_URL", "https://gerp.example.test")
	t.Setenv("AI_KERNEL_GERP_DELEGATED_BEARER_TOKEN", "")
	_, enabled, err := gerpAccessProfileTargetFromEnvironment()
	if err == nil || enabled {
		t.Fatalf("expected incomplete configuration error, enabled=%t err=%v", enabled, err)
	}
}

func TestGERPAccessProfileTargetBuildsOnlyWhenExplicitlyConfigured(t *testing.T) {
	t.Setenv("AI_KERNEL_GERP_BASE_URL", "https://gerp.example.test")
	t.Setenv("AI_KERNEL_GERP_DELEGATED_BEARER_TOKEN", "Bearer delegated-token")
	target, enabled, err := gerpAccessProfileTargetFromEnvironment()
	if err != nil || !enabled || target == nil {
		t.Fatalf("expected enabled target, enabled=%t target=%T err=%v", enabled, target, err)
	}
}

func TestGERPAccessProfileTargetIsDisabledByDefault(t *testing.T) {
	originalBaseURL, hadBaseURL := os.LookupEnv("AI_KERNEL_GERP_BASE_URL")
	originalToken, hadToken := os.LookupEnv("AI_KERNEL_GERP_DELEGATED_BEARER_TOKEN")
	t.Cleanup(func() {
		if hadBaseURL {
			_ = os.Setenv("AI_KERNEL_GERP_BASE_URL", originalBaseURL)
		} else {
			_ = os.Unsetenv("AI_KERNEL_GERP_BASE_URL")
		}
		if hadToken {
			_ = os.Setenv("AI_KERNEL_GERP_DELEGATED_BEARER_TOKEN", originalToken)
		} else {
			_ = os.Unsetenv("AI_KERNEL_GERP_DELEGATED_BEARER_TOKEN")
		}
	})
	_ = os.Unsetenv("AI_KERNEL_GERP_BASE_URL")
	_ = os.Unsetenv("AI_KERNEL_GERP_DELEGATED_BEARER_TOKEN")

	target, enabled, err := gerpAccessProfileTargetFromEnvironment()
	if err != nil || enabled || target != nil {
		t.Fatalf("expected disabled target, enabled=%t target=%T err=%v", enabled, target, err)
	}
}

var _ gateway.Target = (*gerpjava.AccessProfileTarget)(nil)

func TestCommandTimeoutUsesDefaultForInvalidEnvironmentValue(t *testing.T) {
	t.Setenv("AI_KERNEL_COMMAND_TIMEOUT_SECONDS", "invalid")
	if got := commandTimeoutFromEnvironment(); got != 15*time.Second {
		t.Fatalf("timeout = %s", got)
	}
}

func TestCommandTimeoutUsesConfiguredValue(t *testing.T) {
	t.Setenv("AI_KERNEL_COMMAND_TIMEOUT_SECONDS", "7")
	if got := commandTimeoutFromEnvironment(); got != 7*time.Second {
		t.Fatalf("timeout = %s", got)
	}
}

func TestGatewayMapsUnavailableTargetToRetryableResponse(t *testing.T) {
	t.Setenv("AI_KERNEL_AIOS_BASE_URL", "http://127.0.0.1:1")
	t.Setenv("AI_KERNEL_AUDIT_PATH", filepath.Join(t.TempDir(), "audit.jsonl"))
	server, err := newServer()
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	body := []byte(`{
		"command":"aios.runtime.ready.read",
		"idempotencyKey":"unavailable-target-0001",
		"actor":{"subject":"operator@example.com","tenantId":"demo","roles":["aios_reader"]},
		"payload":{}
	}`)
	request := httptest.NewRequest(http.MethodPost, "/v1/commands/execute", bytes.NewReader(body))
	response := httptest.NewRecorder()
	server.Handler.ServeHTTP(response, request)
	if response.Code != http.StatusGatewayTimeout {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
	if !bytes.Contains(response.Body.Bytes(), []byte(`"code":"TARGET_UNAVAILABLE"`)) ||
		!bytes.Contains(response.Body.Bytes(), []byte(`"retryable":true`)) {
		t.Fatalf("unexpected error response: %s", response.Body.String())
	}
}

func TestAIOSSafeActionTargetRequiresBaseURLAndBridgeToken(t *testing.T) {
	t.Setenv("AI_KERNEL_AIOS_BASE_URL", "https://aios.example.test")
	t.Setenv("AI_KERNEL_AIOS_BRIDGE_TOKEN", "")
	_, enabled, err := aiosSafeActionTargetFromEnvironment()
	if err == nil || enabled {
		t.Fatalf("expected incomplete safe-action configuration error, enabled=%t err=%v", enabled, err)
	}
}

func TestGatewayExecutesAIOSSafeActionWithConfiguredBridge(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/api/v1/kernel/agent-safe-actions" {
			t.Fatalf("path = %s", request.URL.Path)
		}
		if request.Header.Get("X-AI-Kernel-Bridge-Token") != "bridge-secret" {
			t.Fatalf("bridge token header missing")
		}
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{
		  "success":true,
		  "operation_id":"aios_safe_gateway",
		  "action":"runtime.summary",
		  "replayed":false,
		  "result":{"runtime_registry":{"status":"ready"}},
		  "evidence":{
		    "evidence_id":"aios_safe_ev_gateway",
		    "reference":"aios://kernel-safe-action/aios_safe_gateway",
		    "request_hash":"request-hash",
		    "result_hash":"result-hash",
		    "recorded_at":"2026-07-30T00:00:00Z"
		  },
		  "truth_source":"aios.kernel_safe_action"
		}`))
	}))
	defer upstream.Close()
	t.Setenv("AI_KERNEL_AIOS_BASE_URL", upstream.URL)
	t.Setenv("AI_KERNEL_AIOS_BRIDGE_TOKEN", "bridge-secret")
	t.Setenv("AI_KERNEL_AUDIT_PATH", filepath.Join(t.TempDir(), "audit.jsonl"))
	server, err := newServer()
	if err != nil {
		t.Fatal(err)
	}
	body := []byte(`{
		"command":"aios.agent.run.safe",
		"idempotencyKey":"aios-safe-gateway-0001",
		"actor":{"subject":"operator@example.com","tenantId":"tenant-a","roles":["aios_operator"]},
		"payload":{"action":"runtime.summary"}
	}`)
	response := httptest.NewRecorder()
	server.Handler.ServeHTTP(response, httptest.NewRequest(
		http.MethodPost,
		"/v1/commands/execute",
		bytes.NewReader(body),
	))
	if response.Code != http.StatusOK ||
		!bytes.Contains(response.Body.Bytes(), []byte(`"targetReference":"aios://kernel-safe-action/aios_safe_gateway"`)) {
		t.Fatalf("safe action status = %d body = %s", response.Code, response.Body.String())
	}
}

func TestGatewayMCPListsAndExecutesGovernedTool(t *testing.T) {
	t.Setenv("AI_KERNEL_AUDIT_PATH", filepath.Join(t.TempDir(), "audit.jsonl"))
	server, err := newServer()
	if err != nil {
		t.Fatal(err)
	}
	list := httptest.NewRecorder()
	server.Handler.ServeHTTP(list, httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewBufferString(`{
		"jsonrpc":"2.0","id":1,"method":"tools/list"
	}`)))
	if list.Code != http.StatusOK || !bytes.Contains(list.Body.Bytes(), []byte(`command.demo.echo`)) {
		t.Fatalf("mcp tools = %d %s", list.Code, list.Body.String())
	}
	call := httptest.NewRecorder()
	server.Handler.ServeHTTP(call, httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewBufferString(`{
		"jsonrpc":"2.0","id":2,"method":"tools/call",
		"params":{"name":"command.demo.echo","arguments":{
			"command":"demo.echo","idempotencyKey":"mcp-demo-0001",
			"actor":{"subject":"developer@example.com","tenantId":"demo","roles":["developer"]},
			"payload":{"message":"mcp"}}}
	}`)))
	if call.Code != http.StatusOK || !bytes.Contains(call.Body.Bytes(), []byte(`executionId`)) {
		t.Fatalf("mcp call = %d %s", call.Code, call.Body.String())
	}
}

func TestGatewayStaticBearerUsesAuthenticatedIdentityAndRateLimit(t *testing.T) {
	t.Setenv("AI_KERNEL_AUDIT_PATH", filepath.Join(t.TempDir(), "audit.jsonl"))
	t.Setenv("AI_KERNEL_AUTH_MODE", "static-bearer")
	t.Setenv("AI_KERNEL_AUTH_TOKEN", "test-token")
	t.Setenv("AI_KERNEL_AUTH_SUBJECT", "verified@example.com")
	t.Setenv("AI_KERNEL_AUTH_TENANT_ID", "tenant-one")
	t.Setenv("AI_KERNEL_AUTH_ROLES", "developer")
	policyPath := filepath.Join(t.TempDir(), "policy.json")
	if err := os.WriteFile(policyPath, []byte(`{
		"commands":{"demo.echo":{"requiredRoles":["developer"],"rateLimit":1,"rateWindowSeconds":60}}
	}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AI_KERNEL_POLICY_FILE", policyPath)
	server, err := newServer()
	if err != nil {
		t.Fatal(err)
	}
	body := []byte(`{
		"command":"demo.echo","idempotencyKey":"auth-rate-0001",
		"actor":{"subject":"spoof@example.com","tenantId":"demo","roles":["developer"]},
		"payload":{}
	}`)
	request := httptest.NewRequest(http.MethodPost, "/v1/commands/execute", bytes.NewReader(body))
	request.Header.Set("Authorization", "Bearer test-token")
	response := httptest.NewRecorder()
	server.Handler.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden || !bytes.Contains(response.Body.Bytes(), []byte(`AUTHENTICATION_REJECTED`)) {
		t.Fatalf("identity mismatch = %d %s", response.Code, response.Body.String())
	}

	body = []byte(`{"command":"demo.echo","idempotencyKey":"auth-rate-0002","payload":{}}`)
	request = httptest.NewRequest(http.MethodPost, "/v1/commands/execute", bytes.NewReader(body))
	request.Header.Set("Authorization", "Bearer test-token")
	response = httptest.NewRecorder()
	server.Handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("verified command = %d %s", response.Code, response.Body.String())
	}
	body = []byte(`{"command":"demo.echo","idempotencyKey":"auth-rate-0003","payload":{}}`)
	request = httptest.NewRequest(http.MethodPost, "/v1/commands/execute", bytes.NewReader(body))
	request.Header.Set("Authorization", "Bearer test-token")
	response = httptest.NewRecorder()
	server.Handler.ServeHTTP(response, request)
	if response.Code != http.StatusTooManyRequests || !bytes.Contains(response.Body.Bytes(), []byte(`RATE_LIMITED`)) {
		t.Fatalf("rate limit = %d %s", response.Code, response.Body.String())
	}
}

func TestGatewayStaticBearerProtectsGovernanceReadEndpoints(t *testing.T) {
	t.Setenv("AI_KERNEL_AUDIT_PATH", filepath.Join(t.TempDir(), "audit.jsonl"))
	t.Setenv("AI_KERNEL_AUTH_MODE", "static-bearer")
	t.Setenv("AI_KERNEL_AUTH_TOKEN", "read-token")
	t.Setenv("AI_KERNEL_AUTH_SUBJECT", "reader@example.com")
	t.Setenv("AI_KERNEL_AUTH_TENANT_ID", "tenant-one")
	t.Setenv("AI_KERNEL_AUTH_ROLES", "developer")
	server, err := newServer()
	if err != nil {
		t.Fatal(err)
	}
	unauthorized := httptest.NewRecorder()
	server.Handler.ServeHTTP(unauthorized, httptest.NewRequest(http.MethodGet, "/v1/governance/status", nil))
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("governance without token = %d %s", unauthorized.Code, unauthorized.Body.String())
	}
	authorized := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/v1/governance/status", nil)
	request.Header.Set("Authorization", "Bearer read-token")
	server.Handler.ServeHTTP(authorized, request)
	if authorized.Code != http.StatusOK || !bytes.Contains(authorized.Body.Bytes(), []byte(`"identityVerified":true`)) {
		t.Fatalf("governance with token = %d %s", authorized.Code, authorized.Body.String())
	}
}
