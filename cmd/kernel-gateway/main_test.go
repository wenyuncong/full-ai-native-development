package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	gerpjava "github.com/ai-development-kernel/ai-development-kernel/bridges/gerp-java"
	"github.com/ai-development-kernel/ai-development-kernel/kernel/gateway"
	"github.com/ai-development-kernel/ai-development-kernel/review"
	"github.com/ai-development-kernel/ai-development-kernel/taskgraph"
)

// setMethodologyRoot pins the methodology source root for a test unless the
// environment already provides AI_KERNEL_METHODOLOGY_ROOT. It builds a
// deterministic, self-contained git fixture inside t.TempDir() so the test
// suite runs cleanly on a fresh machine without G:\企业级梦境系统 or any
// external env pre-set. The fixture mirrors examples/methodpack-fixture and
// is committed (git init + add + commit) so methodpack sees a valid git
// source.
func setMethodologyRoot(t *testing.T) {
	t.Helper()
	if strings.TrimSpace(os.Getenv("AI_KERNEL_METHODOLOGY_ROOT")) != "" {
		return
	}
	root := t.TempDir()
	write := func(rel string, body string) {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", rel, err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}
	write("AGENTS.md", "# Fixture methodology source\n\nDeterministic test fixture; do not edit.\n")
	write("rules/AGENTS.md", "# Fixture rules\n\nLocal-only rules for the test methodology source.\n")
	write("skills/SKILL_MANIFEST.json", `{
  "version": "0.1.0",
  "officialSkills": [
    {
      "name": "kernel-fixture-skill",
      "layer": "L0",
      "path": "skills/kernel-fixture-skill/SKILL.md",
      "source": "kernel-fixture",
      "maturity": "stable",
      "description": "Fixture skill for self-contained tests"
    }
  ]
}`)
	write("skills/kernel-fixture-skill/SKILL.md", "# kernel-fixture-skill\n\nFixture skill body.\n")

	// git init + commit so methodpack treats the root as a valid git source.
	run := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	run("init")
	run("config", "user.email", "test@localhost")
	run("config", "user.name", "test")
	run("add", "-A")
	run("commit", "-m", "fixture: self-contained methodology source")

	t.Setenv("AI_KERNEL_METHODOLOGY_ROOT", root)
}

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

func TestEvidenceRequirementsSatisfiedRequiresMatchingKindAndReference(t *testing.T) {
	requirements := []taskgraph.EvidenceRequirement{
		{EvidenceID: "worktree-diff", Kind: "artifact", Required: true},
		{EvidenceID: "focused-test-output", Kind: "test", Required: true},
	}
	bundle := review.Bundle{Items: []review.EvidenceItem{
		{EvidenceID: "worktree-diff", Kind: "artifact", Reference: "artifact://diff"},
		{EvidenceID: "focused-test-output", Kind: "test", Reference: "artifact://test"},
	}}
	if !evidenceRequirementsSatisfied(requirements, bundle) {
		t.Fatal("expected matching required evidence to satisfy review")
	}
	bundle.Items[1].Kind = "artifact"
	if evidenceRequirementsSatisfied(requirements, bundle) {
		t.Fatal("expected mismatched evidence kind to fail review")
	}
}

func TestGatewayTaskEntryCreatesAndAppendsGovernedMissionRequest(t *testing.T) {
	root := t.TempDir()
	t.Setenv("AI_KERNEL_AUDIT_PATH", filepath.Join(root, "audit.jsonl"))
	t.Setenv("AI_KERNEL_MISSION_PATH", filepath.Join(root, "missions"))
	t.Setenv("AI_KERNEL_TASKGRAPH_PATH", filepath.Join(root, "taskgraphs"))
	t.Setenv("AI_KERNEL_TASKRUN_PATH", filepath.Join(root, "task-runs"))
	t.Setenv("AI_KERNEL_SCHEDULER_PATH", filepath.Join(root, "scheduler"))
	t.Setenv("AI_KERNEL_REVIEW_PATH", filepath.Join(root, "review"))
	t.Setenv("AI_KERNEL_PROJECT_MAP", filepath.Join("..", "..", "examples", "project-studio", "project-map.json"))
	t.Setenv("AI_KERNEL_ASSET_REGISTRY", filepath.Join("..", "..", "examples", "assets", "sources.example.json"))
	setMethodologyRoot(t)
	t.Setenv("AI_KERNEL_DEFAULT_PROJECT_ID", "ai-os")

	server, err := newServer()
	if err != nil {
		t.Fatal(err)
	}
	create := httptest.NewRecorder()
	server.Handler.ServeHTTP(create, httptest.NewRequest(
		http.MethodPost,
		"/v1/task-entry",
		bytes.NewBufferString(`{"text":"修复 Harness 输入闭环","conversationId":"desktop-conv-1","actorRef":"desktop-user","projectContext":{"source":"aios-native-host","status":"ready","workspaceLabel":"agent-studio","readOnly":true,"ruleFiles":1,"skillManifests":1,"skills":2,"markdownFiles":74,"planFiles":17,"ruleTitles":["# AGENTS.md"],"skillTitles":["# Command Skill"],"workspaceRoot":"G:/secret/path"}}`),
	))
	if create.Code != http.StatusAccepted || !bytes.Contains(create.Body.Bytes(), []byte(`"status":"created"`)) {
		t.Fatalf("create task entry = %d, body = %s", create.Code, create.Body.String())
	}
	var created taskEntryResponse
	if err := json.Unmarshal(create.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Mission.MissionID == "" || !created.RequiresPlanner ||
		created.Mission.ProjectID != "ai-os" || len(created.Mission.ConversationLinks) != 1 {
		t.Fatalf("unexpected task entry response: %+v", created)
	}
	appendEntry := httptest.NewRecorder()
	server.Handler.ServeHTTP(appendEntry, httptest.NewRequest(
		http.MethodPost,
		"/v1/task-entry",
		bytes.NewBufferString(fmt.Sprintf(`{"missionId":%q,"text":"继续补桌面证据"}`, created.Mission.MissionID)),
	))
	if appendEntry.Code != http.StatusAccepted || !bytes.Contains(appendEntry.Body.Bytes(), []byte(`"status":"appended"`)) {
		t.Fatalf("append task entry = %d, body = %s", appendEntry.Code, appendEntry.Body.String())
	}
	restarted, err := newServer()
	if err != nil {
		t.Fatal(err)
	}
	events := httptest.NewRecorder()
	restarted.Handler.ServeHTTP(events, httptest.NewRequest(
		http.MethodGet, "/v1/missions/"+created.Mission.MissionID+"/events", nil,
	))
	if events.Code != http.StatusOK ||
		!bytes.Contains(events.Body.Bytes(), []byte(`"type":"task_entry.requested"`)) ||
		!bytes.Contains(events.Body.Bytes(), []byte("继续补桌面证据")) ||
		!bytes.Contains(events.Body.Bytes(), []byte(`"projectContext"`)) ||
		!bytes.Contains(events.Body.Bytes(), []byte(`"ruleFiles":1`)) ||
		!bytes.Contains(events.Body.Bytes(), []byte(`"# Command Skill"`)) ||
		bytes.Contains(events.Body.Bytes(), []byte(`workspaceRoot`)) {
		t.Fatalf("persisted task entry events = %d, body = %s", events.Code, events.Body.String())
	}
}

func TestGatewayMissionResumeProjectionRestoresKernelTruth(t *testing.T) {
	root := t.TempDir()
	t.Setenv("AI_KERNEL_AUDIT_PATH", filepath.Join(root, "audit.jsonl"))
	t.Setenv("AI_KERNEL_MISSION_PATH", filepath.Join(root, "missions"))
	t.Setenv("AI_KERNEL_TASKGRAPH_PATH", filepath.Join(root, "taskgraphs"))
	t.Setenv("AI_KERNEL_TASKRUN_PATH", filepath.Join(root, "task-runs"))
	t.Setenv("AI_KERNEL_SCHEDULER_PATH", filepath.Join(root, "scheduler"))
	t.Setenv("AI_KERNEL_REVIEW_PATH", filepath.Join(root, "review"))
	t.Setenv("AI_KERNEL_PROJECT_MAP", filepath.Join("..", "..", "examples", "project-studio", "project-map.json"))
	t.Setenv("AI_KERNEL_ASSET_REGISTRY", filepath.Join("..", "..", "examples", "assets", "sources.example.json"))
	setMethodologyRoot(t)

	server, err := newServer()
	if err != nil {
		t.Fatal(err)
	}
	call := func(method, path, body string) *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		server.Handler.ServeHTTP(response, httptest.NewRequest(method, path, bytes.NewBufferString(body)))
		return response
	}
	create := call(http.MethodPost, "/v1/task-entry", `{
		"text":"恢复 P0 Harness 状态",
		"conversationId":"desktop-resume-1",
		"actorRef":"desktop-user",
		"projectContext":{"source":"aios-native-host","workspaceLabel":"agent-studio","readOnly":true,"ruleFiles":1,"workspaceRoot":"G:/hidden"}
	}`)
	if create.Code != http.StatusAccepted {
		t.Fatalf("create task entry = %d, body = %s", create.Code, create.Body.String())
	}
	var created taskEntryResponse
	if err := json.Unmarshal(create.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	build := call(http.MethodPost, "/v1/missions/"+created.Mission.MissionID+"/task-entry-graph", "")
	if build.Code != http.StatusCreated {
		t.Fatalf("build graph = %d, body = %s", build.Code, build.Body.String())
	}
	var built struct {
		TaskGraph taskgraph.Graph `json:"taskGraph"`
	}
	if err := json.Unmarshal(build.Body.Bytes(), &built); err != nil {
		t.Fatal(err)
	}
	restarted, err := newServer()
	if err != nil {
		t.Fatal(err)
	}
	resume := httptest.NewRecorder()
	restarted.Handler.ServeHTTP(resume, httptest.NewRequest(
		http.MethodGet,
		"/v1/missions/"+created.Mission.MissionID+"/resume-projection",
		nil,
	))
	if resume.Code != http.StatusOK ||
		!bytes.Contains(resume.Body.Bytes(), []byte(`"version":"mission-resume-projection.v1"`)) ||
		!bytes.Contains(resume.Body.Bytes(), []byte(`"conversationId":"desktop-resume-1"`)) ||
		!bytes.Contains(resume.Body.Bytes(), []byte(`"taskEntryCount":1`)) ||
		!bytes.Contains(resume.Body.Bytes(), []byte(built.TaskGraph.TaskGraphID)) ||
		!bytes.Contains(resume.Body.Bytes(), []byte(`"reviewAction"`)) ||
		!bytes.Contains(resume.Body.Bytes(), []byte(`"closureAction"`)) ||
		bytes.Contains(resume.Body.Bytes(), []byte(`workspaceRoot`)) {
		t.Fatalf("resume projection = %d, body = %s", resume.Code, resume.Body.String())
	}
}

func TestGatewayCodeContextPackUsesKernelTruthAndSafeSummaries(t *testing.T) {
	root := t.TempDir()
	t.Setenv("AI_KERNEL_AUDIT_PATH", filepath.Join(root, "audit.jsonl"))
	t.Setenv("AI_KERNEL_MISSION_PATH", filepath.Join(root, "missions"))
	t.Setenv("AI_KERNEL_TASKGRAPH_PATH", filepath.Join(root, "taskgraphs"))
	t.Setenv("AI_KERNEL_TASKRUN_PATH", filepath.Join(root, "task-runs"))
	t.Setenv("AI_KERNEL_SCHEDULER_PATH", filepath.Join(root, "scheduler"))
	t.Setenv("AI_KERNEL_REVIEW_PATH", filepath.Join(root, "review"))
	t.Setenv("AI_KERNEL_PROJECT_MAP", filepath.Join("..", "..", "examples", "project-studio", "project-map.json"))
	t.Setenv("AI_KERNEL_ASSET_REGISTRY", filepath.Join("..", "..", "examples", "assets", "sources.example.json"))
	setMethodologyRoot(t)

	server, err := newServer()
	if err != nil {
		t.Fatal(err)
	}
	call := func(method, path, body string) *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		server.Handler.ServeHTTP(response, httptest.NewRequest(method, path, bytes.NewBufferString(body)))
		return response
	}
	create := call(http.MethodPost, "/v1/task-entry", `{
		"text":"生成仓库上下文包",
		"conversationId":"desktop-context-pack",
		"actorRef":"desktop-user",
		"projectContext":{"source":"aios-native-host","workspaceLabel":"agent-studio","readOnly":true,"ruleFiles":2,"skills":4,"workspaceRoot":"G:/hidden","apiKey":"secret"}
	}`)
	if create.Code != http.StatusAccepted {
		t.Fatalf("create task entry = %d, body = %s", create.Code, create.Body.String())
	}
	var created taskEntryResponse
	if err := json.Unmarshal(create.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	build := call(http.MethodPost, "/v1/missions/"+created.Mission.MissionID+"/task-entry-graph", "")
	if build.Code != http.StatusCreated {
		t.Fatalf("build graph = %d, body = %s", build.Code, build.Body.String())
	}
	var built struct {
		TaskGraph taskgraph.Graph `json:"taskGraph"`
	}
	if err := json.Unmarshal(build.Body.Bytes(), &built); err != nil {
		t.Fatal(err)
	}
	projectPack := call(http.MethodGet, "/v1/code-context-pack", "")
	if projectPack.Code != http.StatusOK ||
		!bytes.Contains(projectPack.Body.Bytes(), []byte(`"version":"code-context-pack.v1"`)) ||
		!bytes.Contains(projectPack.Body.Bytes(), []byte(`"rootLabel"`)) ||
		!bytes.Contains(projectPack.Body.Bytes(), []byte(`"candidateChangeFiles"`)) ||
		!bytes.Contains(projectPack.Body.Bytes(), []byte(`"profiles"`)) ||
		!bytes.Contains(projectPack.Body.Bytes(), []byte(`"source":"project-map.evidence"`)) ||
		bytes.Contains(projectPack.Body.Bytes(), []byte(`workspaceRoot`)) ||
		bytes.Contains(bytes.ToLower(projectPack.Body.Bytes()), []byte(`apikey`)) {
		t.Fatalf("project context pack = %d, body = %s", projectPack.Code, projectPack.Body.String())
	}
	restarted, err := newServer()
	if err != nil {
		t.Fatal(err)
	}
	missionPack := httptest.NewRecorder()
	restarted.Handler.ServeHTTP(missionPack, httptest.NewRequest(
		http.MethodGet,
		"/v1/missions/"+created.Mission.MissionID+"/code-context-pack",
		nil,
	))
	if missionPack.Code != http.StatusOK ||
		!bytes.Contains(missionPack.Body.Bytes(), []byte(`"missionId":"`+created.Mission.MissionID+`"`)) ||
		!bytes.Contains(missionPack.Body.Bytes(), []byte(built.TaskGraph.TaskGraphID)) ||
		!bytes.Contains(missionPack.Body.Bytes(), []byte(`"conversationCount":1`)) ||
		!bytes.Contains(missionPack.Body.Bytes(), []byte(`"taskEntryCount":1`)) ||
		!bytes.Contains(missionPack.Body.Bytes(), []byte(`"reviewAction"`)) ||
		!bytes.Contains(missionPack.Body.Bytes(), []byte(`"closureAction"`)) ||
		bytes.Contains(missionPack.Body.Bytes(), []byte(`workspaceRoot`)) ||
		bytes.Contains(bytes.ToLower(missionPack.Body.Bytes()), []byte(`secret`)) {
		t.Fatalf("mission context pack = %d, body = %s", missionPack.Code, missionPack.Body.String())
	}
}

func TestGatewayBuildsRecoverableTaskGraphFromTaskEntry(t *testing.T) {
	root := t.TempDir()
	t.Setenv("AI_KERNEL_AUDIT_PATH", filepath.Join(root, "audit.jsonl"))
	t.Setenv("AI_KERNEL_MISSION_PATH", filepath.Join(root, "missions"))
	t.Setenv("AI_KERNEL_TASKGRAPH_PATH", filepath.Join(root, "taskgraphs"))
	t.Setenv("AI_KERNEL_TASKRUN_PATH", filepath.Join(root, "task-runs"))
	t.Setenv("AI_KERNEL_SCHEDULER_PATH", filepath.Join(root, "scheduler"))
	t.Setenv("AI_KERNEL_REVIEW_PATH", filepath.Join(root, "review"))
	t.Setenv("AI_KERNEL_PROJECT_MAP", filepath.Join("..", "..", "examples", "project-studio", "project-map.json"))
	t.Setenv("AI_KERNEL_ASSET_REGISTRY", filepath.Join("..", "..", "examples", "assets", "sources.example.json"))
	setMethodologyRoot(t)

	server, err := newServer()
	if err != nil {
		t.Fatal(err)
	}
	create := httptest.NewRecorder()
	server.Handler.ServeHTTP(create, httptest.NewRequest(
		http.MethodPost,
		"/v1/task-entry",
		bytes.NewBufferString(`{"text":"生成受控 TaskGraph","conversationId":"desktop-conv-graph","projectContext":{"source":"aios-native-host","readOnly":true,"ruleFiles":1,"skillManifests":1,"skills":2,"markdownFiles":74,"planFiles":17,"ruleTitles":["# AGENTS.md"],"skillTitles":["# Command Skill"],"workspaceRoot":"G:/secret/path"}}`),
	))
	if create.Code != http.StatusAccepted {
		t.Fatalf("create task entry = %d, body = %s", create.Code, create.Body.String())
	}
	var entryResponse taskEntryResponse
	if err := json.Unmarshal(create.Body.Bytes(), &entryResponse); err != nil {
		t.Fatal(err)
	}
	build := httptest.NewRecorder()
	server.Handler.ServeHTTP(build, httptest.NewRequest(
		http.MethodPost,
		"/v1/missions/"+entryResponse.Mission.MissionID+"/task-entry-graph",
		nil,
	))
	if build.Code != http.StatusCreated ||
		!bytes.Contains(build.Body.Bytes(), []byte(`"taskId":"apply-structured-patch"`)) ||
		!bytes.Contains(build.Body.Bytes(), []byte(`"confirmationRequired":true`)) ||
		!bytes.Contains(build.Body.Bytes(), []byte(`"taskId":"review-evidence"`)) {
		t.Fatalf("build task-entry graph = %d, body = %s", build.Code, build.Body.String())
	}
	var built struct {
		TaskGraph taskgraph.Graph `json:"taskGraph"`
	}
	if err := json.Unmarshal(build.Body.Bytes(), &built); err != nil || built.TaskGraph.TaskGraphID == "" {
		t.Fatalf("decode built graph = %v, body = %s", err, build.Body.String())
	}
	snapshot := httptest.NewRecorder()
	server.Handler.ServeHTTP(snapshot, httptest.NewRequest(
		http.MethodGet,
		"/v1/taskgraphs/"+built.TaskGraph.TaskGraphID+"/planner-snapshot",
		nil,
	))
	if snapshot.Code != http.StatusOK ||
		!bytes.Contains(snapshot.Body.Bytes(), []byte(`"stage":"ready_for_confirmation"`)) ||
		!bytes.Contains(snapshot.Body.Bytes(), []byte(`"command":"kernel.taskgraph.schedule.confirm"`)) ||
		!bytes.Contains(snapshot.Body.Bytes(), []byte(`"taskEntryProjectContext"`)) ||
		!bytes.Contains(snapshot.Body.Bytes(), []byte(`"ruleFiles":1`)) ||
		!bytes.Contains(snapshot.Body.Bytes(), []byte(`"# Command Skill"`)) ||
		bytes.Contains(snapshot.Body.Bytes(), []byte(`workspaceRoot`)) {
		t.Fatalf("task-entry planner snapshot = %d, body = %s", snapshot.Code, snapshot.Body.String())
	}
	restarted, err := newServer()
	if err != nil {
		t.Fatal(err)
	}
	reloaded := httptest.NewRecorder()
	restarted.Handler.ServeHTTP(reloaded, httptest.NewRequest(
		http.MethodGet,
		"/v1/missions/"+entryResponse.Mission.MissionID+"/taskgraphs",
		nil,
	))
	if reloaded.Code != http.StatusOK ||
		!bytes.Contains(reloaded.Body.Bytes(), []byte(built.TaskGraph.TaskGraphID)) {
		t.Fatalf("reloaded task-entry graph = %d, body = %s", reloaded.Code, reloaded.Body.String())
	}
}

func TestGatewayPersistsEvidenceBoundReviewAndIntegrationClosure(t *testing.T) {
	root := t.TempDir()
	t.Setenv("AI_KERNEL_AUDIT_PATH", filepath.Join(root, "audit.jsonl"))
	t.Setenv("AI_KERNEL_MISSION_PATH", filepath.Join(root, "missions"))
	t.Setenv("AI_KERNEL_TASKGRAPH_PATH", filepath.Join(root, "taskgraphs"))
	t.Setenv("AI_KERNEL_TASKRUN_PATH", filepath.Join(root, "task-runs"))
	t.Setenv("AI_KERNEL_SCHEDULER_PATH", filepath.Join(root, "scheduler"))
	t.Setenv("AI_KERNEL_REVIEW_PATH", filepath.Join(root, "review"))
	t.Setenv("AI_KERNEL_PROJECT_MAP", filepath.Join("..", "..", "examples", "project-studio", "project-map.json"))
	t.Setenv("AI_KERNEL_ASSET_REGISTRY", filepath.Join("..", "..", "examples", "assets", "sources.example.json"))
	setMethodologyRoot(t)

	server, err := newServer()
	if err != nil {
		t.Fatal(err)
	}
	create := httptest.NewRecorder()
	server.Handler.ServeHTTP(create, httptest.NewRequest(http.MethodPost, "/v1/missions", bytes.NewBufferString(`{
		"missionId":"review-mission","projectId":"ai-os","title":"Evidence bound review",
		"policyRef":"developer-repair-v1","taskId":"task-studio","acceptance":["review closure"]
	}`)))
	if create.Code != http.StatusCreated {
		t.Fatalf("create Mission = %d, body = %s", create.Code, create.Body.String())
	}
	var missionValue struct {
		MethodPackRef string `json:"methodPackRef"`
	}
	if err := json.Unmarshal(create.Body.Bytes(), &missionValue); err != nil {
		t.Fatal(err)
	}
	graph := fmt.Sprintf(`{
		"taskGraphId":"review-graph","missionId":"review-mission","version":1,"status":"active",
		"methodPackRef":%q,"createdAt":"2026-08-10T00:00:00Z",
		"tasks":[
			{"taskId":"work","role":"worker","status":"planned","dependsOn":[],"readOnly":false,"acceptance":["work completed"]},
			{"taskId":"review","role":"reviewer","status":"planned","dependsOn":["work"],"readOnly":false,
			 "evidenceRequirements":[{"evidenceId":"focused-test-output","kind":"test","required":true}],
			 "acceptance":["review completed"]},
			{"taskId":"integrate","role":"integrator","status":"planned","dependsOn":["review"],"readOnly":false,"acceptance":["integrated"]}
		]
	}`, missionValue.MethodPackRef)
	save := httptest.NewRecorder()
	server.Handler.ServeHTTP(save, httptest.NewRequest(http.MethodPut, "/v1/taskgraphs/review-graph", bytes.NewBufferString(graph)))
	if save.Code != http.StatusOK {
		t.Fatalf("save graph = %d, body = %s", save.Code, save.Body.String())
	}
	run := func(runID, taskID, worker string) {
		createRun := httptest.NewRecorder()
		server.Handler.ServeHTTP(createRun, httptest.NewRequest(http.MethodPost, "/v1/task-runs", bytes.NewBufferString(fmt.Sprintf(
			`{"taskRunId":%q,"missionId":"review-mission","taskGraphId":"review-graph","taskId":%q,"attempt":1,"workerRef":%q,"inputSnapshotRef":"snapshot://review"}`,
			runID, taskID, worker,
		))))
		if createRun.Code != http.StatusCreated {
			t.Fatalf("create %s TaskRun = %d, body = %s", taskID, createRun.Code, createRun.Body.String())
		}
		start := httptest.NewRecorder()
		server.Handler.ServeHTTP(start, httptest.NewRequest(http.MethodPost, "/v1/task-runs/"+runID+"/start", nil))
		if start.Code != http.StatusOK {
			t.Fatalf("start %s TaskRun = %d, body = %s", taskID, start.Code, start.Body.String())
		}
		finish := httptest.NewRecorder()
		server.Handler.ServeHTTP(finish, httptest.NewRequest(http.MethodPost, "/v1/task-runs/"+runID+"/finish",
			bytes.NewBufferString(fmt.Sprintf(`{"workerRef":%q,"status":"succeeded"}`, worker))))
		if finish.Code != http.StatusOK {
			t.Fatalf("finish %s TaskRun = %d, body = %s", taskID, finish.Code, finish.Body.String())
		}
	}
	run("run-work", "work", "worker-1")
	run("run-review", "review", "reviewer-1")

	incomplete := httptest.NewRecorder()
	server.Handler.ServeHTTP(incomplete, httptest.NewRequest(
		http.MethodPost, "/v1/task-runs/run-review/review-decisions",
		bytes.NewBufferString(`{
			"reviewDecisionId":"review-decision-incomplete","targetTaskRunId":"run-work","status":"accepted","reviewerRef":"reviewer-1",
			"evidenceBundle":{"evidenceBundleId":"bundle-incomplete","status":"complete","items":[{"evidenceId":"wrong","kind":"test","reference":"evidence://wrong"}]}
		}`),
	))
	if incomplete.Code != http.StatusConflict || !bytes.Contains(incomplete.Body.Bytes(), []byte(`"code":"REVIEW_EVIDENCE_INCOMPLETE"`)) {
		t.Fatalf("incomplete accepted review = %d, body = %s", incomplete.Code, incomplete.Body.String())
	}
	accepted := httptest.NewRecorder()
	server.Handler.ServeHTTP(accepted, httptest.NewRequest(
		http.MethodPost, "/v1/task-runs/run-review/review-decisions",
		bytes.NewBufferString(`{
			"reviewDecisionId":"review-decision-1","targetTaskRunId":"run-work","status":"accepted","reviewerRef":"reviewer-1",
			"evidenceBundle":{"evidenceBundleId":"bundle-1","status":"complete","items":[{"evidenceId":"focused-test-output","kind":"test","reference":"evidence://focused-test"}]}
		}`),
	))
	if accepted.Code != http.StatusCreated || !bytes.Contains(accepted.Body.Bytes(), []byte(`"status":"accepted"`)) {
		t.Fatalf("accepted review = %d, body = %s", accepted.Code, accepted.Body.String())
	}
	run("run-integrate", "integrate", "integrator-1")
	close := httptest.NewRecorder()
	server.Handler.ServeHTTP(close, httptest.NewRequest(
		http.MethodPost, "/v1/task-runs/run-integrate/closure-records",
		bytes.NewBufferString(`{"closureRecordId":"closure-1","reviewDecisionId":"review-decision-1","integratorRef":"integrator-1"}`),
	))
	if close.Code != http.StatusCreated || !bytes.Contains(close.Body.Bytes(), []byte(`"status":"completed"`)) {
		t.Fatalf("create closure = %d, body = %s", close.Code, close.Body.String())
	}
	restarted, err := newServer()
	if err != nil {
		t.Fatal(err)
	}
	duplicate := httptest.NewRecorder()
	restarted.Handler.ServeHTTP(duplicate, httptest.NewRequest(
		http.MethodPost, "/v1/task-runs/run-integrate/closure-records",
		bytes.NewBufferString(`{"closureRecordId":"closure-2","reviewDecisionId":"review-decision-1","integratorRef":"integrator-1"}`),
	))
	if duplicate.Code != http.StatusCreated {
		t.Fatalf("persisted review decision did not support closure after restart = %d, body = %s", duplicate.Code, duplicate.Body.String())
	}
}

func TestGatewayProjectsNextRunnableNonReadonlyExecutionGates(t *testing.T) {
	root := t.TempDir()
	t.Setenv("AI_KERNEL_AUDIT_PATH", filepath.Join(root, "audit.jsonl"))
	t.Setenv("AI_KERNEL_MISSION_PATH", filepath.Join(root, "missions"))
	t.Setenv("AI_KERNEL_TASKGRAPH_PATH", filepath.Join(root, "taskgraphs"))
	t.Setenv("AI_KERNEL_TASKRUN_PATH", filepath.Join(root, "task-runs"))
	t.Setenv("AI_KERNEL_SCHEDULER_PATH", filepath.Join(root, "scheduler"))
	t.Setenv("AI_KERNEL_REVIEW_PATH", filepath.Join(root, "review"))
	t.Setenv("AI_KERNEL_PROJECT_MAP", filepath.Join("..", "..", "examples", "project-studio", "project-map.json"))
	t.Setenv("AI_KERNEL_ASSET_REGISTRY", filepath.Join("..", "..", "examples", "assets", "sources.example.json"))
	setMethodologyRoot(t)

	server, err := newServer()
	if err != nil {
		t.Fatal(err)
	}
	create := httptest.NewRecorder()
	server.Handler.ServeHTTP(create, httptest.NewRequest(http.MethodPost, "/v1/missions", bytes.NewBufferString(`{
		"missionId":"next-mission","projectId":"ai-os","title":"Next gated execution",
		"policyRef":"developer-repair-v1","taskId":"task-studio","acceptance":["closure"]
	}`)))
	if create.Code != http.StatusCreated {
		t.Fatalf("create Mission = %d, body = %s", create.Code, create.Body.String())
	}
	var missionValue struct {
		MethodPackRef string `json:"methodPackRef"`
	}
	if err := json.Unmarshal(create.Body.Bytes(), &missionValue); err != nil {
		t.Fatal(err)
	}
	graph := fmt.Sprintf(`{
		"taskGraphId":"next-graph","missionId":"next-mission","version":1,"status":"active",
		"methodPackRef":%q,"createdAt":"2026-08-12T00:00:00Z",
		"tasks":[
			{"taskId":"write","role":"worker","status":"planned","dependsOn":[],"readOnly":false,
			 "confirmationRequired":true,"resources":[{"kind":"workspace","mode":"exclusive"}],
			 "capabilities":["host.example.write"],
			 "evidenceRequirements":[{"evidenceId":"worktree-diff","kind":"artifact","required":true}],
			 "acceptance":["patch evidence"]}
		]
	}`, missionValue.MethodPackRef)
	save := httptest.NewRecorder()
	server.Handler.ServeHTTP(save, httptest.NewRequest(http.MethodPut, "/v1/taskgraphs/next-graph", bytes.NewBufferString(graph)))
	if save.Code != http.StatusOK {
		t.Fatalf("save graph = %d, body = %s", save.Code, save.Body.String())
	}
	schedule := httptest.NewRecorder()
	server.Handler.ServeHTTP(schedule, httptest.NewRequest(
		http.MethodPost, "/v1/taskgraphs/next-graph/schedule-confirm", bytes.NewBufferString(`{"confirmed":true}`),
	))
	if schedule.Code != http.StatusCreated {
		t.Fatalf("schedule graph = %d, body = %s", schedule.Code, schedule.Body.String())
	}
	next := httptest.NewRecorder()
	server.Handler.ServeHTTP(next, httptest.NewRequest(http.MethodGet, "/v1/taskgraphs/next-graph/next-runnable-execution", nil))
	if next.Code != http.StatusOK ||
		!bytes.Contains(next.Body.Bytes(), []byte(`"taskId":"write"`)) ||
		!bytes.Contains(next.Body.Bytes(), []byte(`"command":"kernel.taskrun.create"`)) ||
		bytes.Contains(next.Body.Bytes(), []byte(`"taskRunId"`)) {
		t.Fatalf("next before TaskRun = %d, body = %s", next.Code, next.Body.String())
	}
	run := httptest.NewRecorder()
	server.Handler.ServeHTTP(run, httptest.NewRequest(http.MethodPost, "/v1/task-runs", bytes.NewBufferString(`{
		"taskRunId":"run-write","missionId":"next-mission","taskGraphId":"next-graph",
		"taskId":"write","attempt":1,"workerRef":"writer-1","inputSnapshotRef":"snapshot://write"
	}`)))
	if run.Code != http.StatusCreated {
		t.Fatalf("create TaskRun = %d, body = %s", run.Code, run.Body.String())
	}
	next = httptest.NewRecorder()
	server.Handler.ServeHTTP(next, httptest.NewRequest(http.MethodGet, "/v1/taskgraphs/next-graph/next-runnable-execution", nil))
	if next.Code != http.StatusOK ||
		!bytes.Contains(next.Body.Bytes(), []byte(`"approvalStatus":"missing"`)) ||
		!bytes.Contains(next.Body.Bytes(), []byte(`"leaseStatus":"missing"`)) ||
		!bytes.Contains(next.Body.Bytes(), []byte(`"evidenceStatus":"pending"`)) ||
		!bytes.Contains(next.Body.Bytes(), []byte(`"command":"kernel.taskrun.approval.request"`)) {
		t.Fatalf("next before gates = %d, body = %s", next.Code, next.Body.String())
	}
	approval := httptest.NewRecorder()
	server.Handler.ServeHTTP(approval, httptest.NewRequest(
		http.MethodPost, "/v1/task-runs/run-write/approvals",
		bytes.NewBufferString(`{"approvalId":"approval-write","riskReason":"write requires confirmation","expiresAt":"2099-01-01T00:00:00Z"}`),
	))
	if approval.Code != http.StatusCreated {
		t.Fatalf("request approval = %d, body = %s", approval.Code, approval.Body.String())
	}
	decision := httptest.NewRecorder()
	server.Handler.ServeHTTP(decision, httptest.NewRequest(
		http.MethodPost, "/v1/approvals/approval-write/decisions",
		bytes.NewBufferString(`{"status":"approved","approverRef":"approver-1","decisionEvidenceRef":"evidence://approval-write"}`),
	))
	if decision.Code != http.StatusOK {
		t.Fatalf("approve = %d, body = %s", decision.Code, decision.Body.String())
	}
	lease := httptest.NewRecorder()
	server.Handler.ServeHTTP(lease, httptest.NewRequest(
		http.MethodPost, "/v1/task-runs/run-write/leases",
		bytes.NewBufferString(`{
			"leaseId":"lease-write","resource":{"kind":"workspace","reference":"repo-next"},
			"mode":"exclusive","expiresAt":"2099-01-01T00:00:00Z"
		}`),
	))
	if lease.Code != http.StatusCreated {
		t.Fatalf("lease = %d, body = %s", lease.Code, lease.Body.String())
	}
	next = httptest.NewRecorder()
	server.Handler.ServeHTTP(next, httptest.NewRequest(http.MethodGet, "/v1/taskgraphs/next-graph/next-runnable-execution", nil))
	if next.Code != http.StatusOK ||
		!bytes.Contains(next.Body.Bytes(), []byte(`"approvalStatus":"approved"`)) ||
		!bytes.Contains(next.Body.Bytes(), []byte(`"leaseStatus":"active"`)) ||
		!bytes.Contains(next.Body.Bytes(), []byte(`"evidenceStatus":"pending"`)) ||
		!bytes.Contains(next.Body.Bytes(), []byte(`"canStart":true`)) ||
		!bytes.Contains(next.Body.Bytes(), []byte(`"command":"kernel.taskrun.start"`)) {
		t.Fatalf("next ready before evidence = %d, body = %s", next.Code, next.Body.String())
	}
	start := httptest.NewRecorder()
	server.Handler.ServeHTTP(start, httptest.NewRequest(http.MethodPost, "/v1/task-runs/run-write/start", nil))
	if start.Code != http.StatusOK {
		t.Fatalf("start write = %d, body = %s", start.Code, start.Body.String())
	}
	checkpoint := httptest.NewRecorder()
	server.Handler.ServeHTTP(checkpoint, httptest.NewRequest(
		http.MethodPost, "/v1/task-runs/run-write/checkpoints",
		bytes.NewBufferString(`{
			"checkpointId":"checkpoint-write","sequence":1,"status":"safe",
			"inputSnapshotRef":"snapshot://write","stateRef":"state://write",
			"artifactRefs":["artifact://aios-native-patch/run-write.diff?sha256=0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"]
		}`),
	))
	if checkpoint.Code != http.StatusCreated {
		t.Fatalf("checkpoint = %d, body = %s", checkpoint.Code, checkpoint.Body.String())
	}
	records := httptest.NewRecorder()
	server.Handler.ServeHTTP(records, httptest.NewRequest(http.MethodGet, "/v1/missions/next-mission/review-records", nil))
	if records.Code != http.StatusOK ||
		!bytes.Contains(records.Body.Bytes(), []byte(`"evidenceId":"worktree-diff-1-1"`)) ||
		!bytes.Contains(records.Body.Bytes(), []byte(`artifact://aios-native-patch/run-write.diff`)) ||
		bytes.Contains(records.Body.Bytes(), []byte(`"reviewDecisionId"`)) {
		t.Fatalf("checkpoint review records = %d, body = %s", records.Code, records.Body.String())
	}
}

func TestGatewayProjectsReviewAndClosureRegisteredActions(t *testing.T) {
	root := t.TempDir()
	t.Setenv("AI_KERNEL_AUDIT_PATH", filepath.Join(root, "audit.jsonl"))
	t.Setenv("AI_KERNEL_MISSION_PATH", filepath.Join(root, "missions"))
	t.Setenv("AI_KERNEL_TASKGRAPH_PATH", filepath.Join(root, "taskgraphs"))
	t.Setenv("AI_KERNEL_TASKRUN_PATH", filepath.Join(root, "task-runs"))
	t.Setenv("AI_KERNEL_SCHEDULER_PATH", filepath.Join(root, "scheduler"))
	t.Setenv("AI_KERNEL_REVIEW_PATH", filepath.Join(root, "review"))
	t.Setenv("AI_KERNEL_PROJECT_MAP", filepath.Join("..", "..", "examples", "project-studio", "project-map.json"))
	t.Setenv("AI_KERNEL_ASSET_REGISTRY", filepath.Join("..", "..", "examples", "assets", "sources.example.json"))
	setMethodologyRoot(t)

	server, err := newServer()
	if err != nil {
		t.Fatal(err)
	}
	call := func(method, path, body string) *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		server.Handler.ServeHTTP(response, httptest.NewRequest(method, path, bytes.NewBufferString(body)))
		return response
	}
	missionResponse := call(http.MethodPost, "/v1/missions", `{
		"missionId":"actions-mission","projectId":"ai-os","title":"Review closure actions",
		"policyRef":"developer-repair-v1","taskId":"task-studio","acceptance":["review closure"]
	}`)
	if missionResponse.Code != http.StatusCreated {
		t.Fatalf("create Mission = %d, body = %s", missionResponse.Code, missionResponse.Body.String())
	}
	var missionValue struct {
		MethodPackRef string `json:"methodPackRef"`
	}
	if err := json.Unmarshal(missionResponse.Body.Bytes(), &missionValue); err != nil || missionValue.MethodPackRef == "" {
		t.Fatalf("decode Mission = %v, body = %s", err, missionResponse.Body.String())
	}
	graph := fmt.Sprintf(`{
		"taskGraphId":"actions-graph","missionId":"actions-mission","version":1,"status":"active",
		"methodPackRef":%q,"createdAt":"2026-08-13T00:00:00Z",
		"tasks":[
			{"taskId":"run-fixed-validation","role":"worker","status":"planned","dependsOn":[],"readOnly":true,
			 "evidenceRequirements":[{"evidenceId":"focused-test-output","kind":"test","required":true}],
			 "acceptance":["test evidence"]},
			{"taskId":"review-evidence","role":"reviewer","status":"planned","dependsOn":["run-fixed-validation"],"readOnly":true,
			 "evidenceRequirements":[
				{"evidenceId":"focused-test-output","kind":"test","required":true},
				{"evidenceId":"independent-review","kind":"review","required":true}
			 ],
			 "acceptance":["review decision"]},
			{"taskId":"integrate-closure","role":"integrator","status":"planned","dependsOn":["review-evidence"],"readOnly":true,
			 "acceptance":["closure record"]}
		]
	}`, missionValue.MethodPackRef)
	if response := call(http.MethodPut, "/v1/taskgraphs/actions-graph", graph); response.Code != http.StatusOK {
		t.Fatalf("save graph = %d, body = %s", response.Code, response.Body.String())
	}
	if response := call(http.MethodPost, "/v1/taskgraphs/actions-graph/schedule-confirm", `{"confirmed":true}`); response.Code != http.StatusCreated {
		t.Fatalf("schedule graph = %d, body = %s", response.Code, response.Body.String())
	}
	runTask := func(runID, taskID, worker string) {
		claim := call(http.MethodPost, "/v1/scheduler/claims", fmt.Sprintf(`{
			"missionId":"actions-mission","taskGraphId":"actions-graph","taskRunId":%q,
			"workerRef":%q,"leaseId":%q,"leaseTtlSeconds":60,"inputSnapshotRef":"snapshot://actions"
		}`, runID, worker, "lease-"+runID))
		if claim.Code != http.StatusCreated || !bytes.Contains(claim.Body.Bytes(), []byte(`"taskId":"`+taskID+`"`)) {
			t.Fatalf("claim %s = %d, body = %s", taskID, claim.Code, claim.Body.String())
		}
		if response := call(http.MethodPost, "/v1/task-runs/"+runID+"/start", ""); response.Code != http.StatusOK {
			t.Fatalf("start %s = %d, body = %s", taskID, response.Code, response.Body.String())
		}
	}
	runTask("validation-run", "run-fixed-validation", "validator-1")
	checkpoint := call(http.MethodPost, "/v1/task-runs/validation-run/checkpoints", `{
		"checkpointId":"validation-checkpoint","sequence":1,"status":"safe",
		"inputSnapshotRef":"snapshot://actions","stateRef":"state://validation",
		"artifactRefs":["artifact://aios-native-test/validation.log?sha256=0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"]
	}`)
	if checkpoint.Code != http.StatusCreated {
		t.Fatalf("validation checkpoint = %d, body = %s", checkpoint.Code, checkpoint.Body.String())
	}
	if response := call(http.MethodPost, "/v1/task-runs/validation-run/finish", `{"workerRef":"validator-1","status":"succeeded"}`); response.Code != http.StatusOK {
		t.Fatalf("finish validation = %d, body = %s", response.Code, response.Body.String())
	}
	runTask("review-run", "review-evidence", "reviewer-1")
	if response := call(http.MethodPost, "/v1/task-runs/review-run/finish", `{"workerRef":"reviewer-1","status":"succeeded"}`); response.Code != http.StatusOK {
		t.Fatalf("finish review = %d, body = %s", response.Code, response.Body.String())
	}
	actions := call(http.MethodGet, "/v1/taskgraphs/actions-graph/review-closure-actions", "")
	if actions.Code != http.StatusOK ||
		!bytes.Contains(actions.Body.Bytes(), []byte(`"reviewTaskRunId":"review-run"`)) ||
		!bytes.Contains(actions.Body.Bytes(), []byte(`"targetTaskRunId":"validation-run"`)) ||
		!bytes.Contains(actions.Body.Bytes(), []byte(`"evidenceStatus":"pending"`)) ||
		!bytes.Contains(actions.Body.Bytes(), []byte(`"evidenceId":"independent-review"`)) ||
		bytes.Contains(actions.Body.Bytes(), []byte(`"command":"kernel.review.decision.record"`)) {
		t.Fatalf("review action before independent evidence = %d, body = %s", actions.Code, actions.Body.String())
	}
	rejectedAutoDecision := call(http.MethodPost, "/v1/task-runs/review-run/review-decisions", `{
		"reviewDecisionId":"decision-without-review","targetTaskRunId":"validation-run","status":"accepted","reviewerRef":"reviewer-1",
		"evidenceBundle":{"evidenceBundleId":"bundle-without-review","status":"complete","items":[
			{"evidenceId":"focused-test-output","kind":"test","reference":"artifact://aios-native-test/validation.log"}
		]}
	}`)
	if rejectedAutoDecision.Code != http.StatusConflict ||
		!bytes.Contains(rejectedAutoDecision.Body.Bytes(), []byte(`"code":"REVIEW_EVIDENCE_INCOMPLETE"`)) {
		t.Fatalf("auto evidence must not accept review = %d, body = %s", rejectedAutoDecision.Code, rejectedAutoDecision.Body.String())
	}
	accepted := call(http.MethodPost, "/v1/task-runs/review-run/review-decisions", `{
		"reviewDecisionId":"decision-accepted","targetTaskRunId":"validation-run","status":"accepted","reviewerRef":"reviewer-1",
		"evidenceBundle":{"evidenceBundleId":"bundle-complete","status":"complete","items":[
			{"evidenceId":"focused-test-output","kind":"test","reference":"artifact://aios-native-test/validation.log"},
			{"evidenceId":"independent-review","kind":"review","reference":"review://desktop-approved"}
		]}
	}`)
	if accepted.Code != http.StatusCreated {
		t.Fatalf("accepted review = %d, body = %s", accepted.Code, accepted.Body.String())
	}
	runTask("integrate-run", "integrate-closure", "integrator-1")
	if response := call(http.MethodPost, "/v1/task-runs/integrate-run/finish", `{"workerRef":"integrator-1","status":"succeeded"}`); response.Code != http.StatusOK {
		t.Fatalf("finish integrate = %d, body = %s", response.Code, response.Body.String())
	}
	actions = call(http.MethodGet, "/v1/taskgraphs/actions-graph/review-closure-actions", "")
	if actions.Code != http.StatusOK ||
		!bytes.Contains(actions.Body.Bytes(), []byte(`"command":"kernel.integration.closure.record"`)) ||
		!bytes.Contains(actions.Body.Bytes(), []byte(`"reviewDecisionId":"decision-accepted"`)) ||
		!bytes.Contains(actions.Body.Bytes(), []byte(`"integratorRef":"integrator-1"`)) {
		t.Fatalf("closure action ready = %d, body = %s", actions.Code, actions.Body.String())
	}
	closure := call(http.MethodPost, "/v1/task-runs/integrate-run/closure-records", `{
		"closureRecordId":"closure-1","reviewDecisionId":"decision-accepted","integratorRef":"integrator-1"
	}`)
	if closure.Code != http.StatusCreated {
		t.Fatalf("closure = %d, body = %s", closure.Code, closure.Body.String())
	}
	actions = call(http.MethodGet, "/v1/taskgraphs/actions-graph/review-closure-actions", "")
	if actions.Code != http.StatusOK ||
		!bytes.Contains(actions.Body.Bytes(), []byte(`Closure record already exists`)) ||
		bytes.Contains(actions.Body.Bytes(), []byte(`"command":"kernel.integration.closure.record"`)) {
		t.Fatalf("closure action closed = %d, body = %s", actions.Code, actions.Body.String())
	}
}

func TestGatewayPersistsMissionAcrossServerRestart(t *testing.T) {
	root := t.TempDir()
	t.Setenv("AI_KERNEL_AUDIT_PATH", filepath.Join(root, "audit.jsonl"))
	t.Setenv("AI_KERNEL_MISSION_PATH", filepath.Join(root, "missions"))
	t.Setenv("AI_KERNEL_TASKGRAPH_PATH", filepath.Join(root, "taskgraphs"))
	t.Setenv("AI_KERNEL_TASKRUN_PATH", filepath.Join(root, "task-runs"))
	t.Setenv("AI_KERNEL_PROJECT_MAP", filepath.Join("..", "..", "examples", "project-studio", "project-map.json"))
	t.Setenv("AI_KERNEL_ASSET_REGISTRY", filepath.Join("..", "..", "examples", "assets", "sources.example.json"))
	setMethodologyRoot(t)
	server, err := newServer()
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	create := httptest.NewRecorder()
	server.Handler.ServeHTTP(create, httptest.NewRequest(
		http.MethodPost,
		"/v1/missions",
		bytes.NewBufferString(`{
			"missionId":"mission-1","projectId":"ai-os","title":"Repair regression",
			"policyRef":"developer-repair-v1","taskId":"task-studio","acceptance":["tests pass"]
		}`),
	))
	if create.Code != http.StatusCreated || !bytes.Contains(create.Body.Bytes(), []byte(`"missionId":"mission-1"`)) {
		t.Fatalf("create Mission = %d, body = %s", create.Code, create.Body.String())
	}
	link := httptest.NewRecorder()
	server.Handler.ServeHTTP(link, httptest.NewRequest(
		http.MethodPost,
		"/v1/missions/mission-1/conversation-links",
		bytes.NewBufferString(`{
			"conversationLinkId":"desktop-1","channel":"desktop","conversationId":"conversation-1"
		}`),
	))
	if link.Code != http.StatusOK || !bytes.Contains(link.Body.Bytes(), []byte(`"conversationId":"conversation-1"`)) {
		t.Fatalf("link conversation = %d, body = %s", link.Code, link.Body.String())
	}
	restarted, err := newServer()
	if err != nil {
		t.Fatalf("restart server: %v", err)
	}
	fetch := httptest.NewRecorder()
	restarted.Handler.ServeHTTP(fetch, httptest.NewRequest(http.MethodGet, "/v1/missions/mission-1", nil))
	if fetch.Code != http.StatusOK ||
		!bytes.Contains(fetch.Body.Bytes(), []byte(`"channel":"desktop"`)) ||
		!bytes.Contains(fetch.Body.Bytes(), []byte(`"version":2`)) {
		t.Fatalf("reloaded Mission = %d, body = %s", fetch.Code, fetch.Body.String())
	}
	events := httptest.NewRecorder()
	restarted.Handler.ServeHTTP(events, httptest.NewRequest(http.MethodGet, "/v1/missions/mission-1/events", nil))
	if events.Code != http.StatusOK || !bytes.Contains(events.Body.Bytes(), []byte(`"sequence":2`)) {
		t.Fatalf("Mission events = %d, body = %s", events.Code, events.Body.String())
	}
	cursor := httptest.NewRecorder()
	restarted.Handler.ServeHTTP(cursor, httptest.NewRequest(
		http.MethodGet, "/v1/missions/mission-1/events?after=1", nil,
	))
	if cursor.Code != http.StatusOK ||
		!bytes.Contains(cursor.Body.Bytes(), []byte(`"sequence":2`)) ||
		bytes.Contains(cursor.Body.Bytes(), []byte(`"sequence":1`)) {
		t.Fatalf("Mission cursor replay = %d, body = %s", cursor.Code, cursor.Body.String())
	}
}

func TestGatewayStoresTaskGraphOnlyForKnownMission(t *testing.T) {
	root := t.TempDir()
	t.Setenv("AI_KERNEL_AUDIT_PATH", filepath.Join(root, "audit.jsonl"))
	t.Setenv("AI_KERNEL_MISSION_PATH", filepath.Join(root, "missions"))
	t.Setenv("AI_KERNEL_TASKGRAPH_PATH", filepath.Join(root, "taskgraphs"))
	t.Setenv("AI_KERNEL_TASKRUN_PATH", filepath.Join(root, "task-runs"))
	t.Setenv("AI_KERNEL_PROJECT_MAP", filepath.Join("..", "..", "examples", "project-studio", "project-map.json"))
	t.Setenv("AI_KERNEL_ASSET_REGISTRY", filepath.Join("..", "..", "examples", "assets", "sources.example.json"))
	setMethodologyRoot(t)
	server, err := newServer()
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	create := httptest.NewRecorder()
	server.Handler.ServeHTTP(create, httptest.NewRequest(
		http.MethodPost,
		"/v1/missions",
		bytes.NewBufferString(`{
			"missionId":"mission-1","projectId":"ai-os","title":"Repair regression",
			"policyRef":"developer-repair-v1","taskId":"task-studio","acceptance":["tests pass"]
		}`),
	))
	if create.Code != http.StatusCreated {
		t.Fatalf("create Mission = %d, body = %s", create.Code, create.Body.String())
	}
	var createdMission struct {
		MethodPackRef string `json:"methodPackRef"`
	}
	if err := json.Unmarshal(create.Body.Bytes(), &createdMission); err != nil || createdMission.MethodPackRef == "" {
		t.Fatalf("decode Mission MethodPack = %v, body = %s", err, create.Body.String())
	}
	graph := `{
		"taskGraphId":"graph-1","missionId":"mission-1","version":1,"status":"draft",
		"methodPackRef":"` + createdMission.MethodPackRef + `",
		"createdAt":"2026-08-08T00:00:00Z",
		"tasks":[{"taskId":"inspect","role":"worker","status":"planned","dependsOn":[],"readOnly":false,"confirmationRequired":true,"resources":[{"kind":"workspace","mode":"exclusive"}],"capabilities":["host.example.write"],"acceptance":["evidence"]}]
	}`
	save := httptest.NewRecorder()
	server.Handler.ServeHTTP(save, httptest.NewRequest(
		http.MethodPut, "/v1/taskgraphs/graph-1", bytes.NewBufferString(graph),
	))
	if save.Code != http.StatusOK || !bytes.Contains(save.Body.Bytes(), []byte(`"taskGraphIds":["graph-1"]`)) {
		t.Fatalf("save TaskGraph = %d, body = %s", save.Code, save.Body.String())
	}
	list := httptest.NewRecorder()
	server.Handler.ServeHTTP(list, httptest.NewRequest(http.MethodGet, "/v1/missions/mission-1/taskgraphs", nil))
	if list.Code != http.StatusOK || !bytes.Contains(list.Body.Bytes(), []byte(`"taskGraphId":"graph-1"`)) {
		t.Fatalf("list TaskGraphs = %d, body = %s", list.Code, list.Body.String())
	}
	run := httptest.NewRecorder()
	server.Handler.ServeHTTP(run, httptest.NewRequest(
		http.MethodPost,
		"/v1/task-runs",
		bytes.NewBufferString(`{
			"taskRunId":"run-1","missionId":"mission-1","taskGraphId":"graph-1",
			"taskId":"inspect","attempt":1,"workerRef":"worker-1","inputSnapshotRef":"snapshot-1"
		}`),
	))
	if run.Code != http.StatusCreated {
		t.Fatalf("create TaskRun = %d, body = %s", run.Code, run.Body.String())
	}
	start := httptest.NewRecorder()
	server.Handler.ServeHTTP(start, httptest.NewRequest(http.MethodPost, "/v1/task-runs/run-1/start", nil))
	if start.Code != http.StatusConflict || !bytes.Contains(start.Body.Bytes(), []byte(`"code":"APPROVAL_REQUIRED"`)) {
		t.Fatalf("unapproved TaskRun start = %d, body = %s", start.Code, start.Body.String())
	}
	approval := httptest.NewRecorder()
	server.Handler.ServeHTTP(approval, httptest.NewRequest(
		http.MethodPost,
		"/v1/task-runs/run-1/approvals",
		bytes.NewBufferString(`{"approvalId":"approval-1","riskReason":"confirmation required","expiresAt":"2099-01-01T00:00:00Z"}`),
	))
	if approval.Code != http.StatusCreated {
		t.Fatalf("request approval = %d, body = %s", approval.Code, approval.Body.String())
	}
	decision := httptest.NewRecorder()
	server.Handler.ServeHTTP(decision, httptest.NewRequest(
		http.MethodPost,
		"/v1/approvals/approval-1/decisions",
		bytes.NewBufferString(`{"status":"approved","approverRef":"reviewer-1","decisionEvidenceRef":"evidence://approval-1"}`),
	))
	if decision.Code != http.StatusOK {
		t.Fatalf("approve TaskRun = %d, body = %s", decision.Code, decision.Body.String())
	}
	start = httptest.NewRecorder()
	server.Handler.ServeHTTP(start, httptest.NewRequest(http.MethodPost, "/v1/task-runs/run-1/start", nil))
	if start.Code != http.StatusConflict ||
		!bytes.Contains(start.Body.Bytes(), []byte(`"code":"WRITE_TASK_RESOURCE_LEASE_REQUIRED"`)) {
		t.Fatalf("unleased write TaskRun start = %d, body = %s", start.Code, start.Body.String())
	}
	startLease := httptest.NewRecorder()
	server.Handler.ServeHTTP(startLease, httptest.NewRequest(
		http.MethodPost,
		"/v1/task-runs/run-1/leases",
		bytes.NewBufferString(`{
			"leaseId":"lease-start","resource":{"kind":"workspace","reference":"repo-start"},
			"mode":"exclusive","expiresAt":"2099-01-01T00:00:00Z"
		}`),
	))
	if startLease.Code != http.StatusCreated {
		t.Fatalf("pre-start write lease = %d, body = %s", startLease.Code, startLease.Body.String())
	}
	start = httptest.NewRecorder()
	server.Handler.ServeHTTP(start, httptest.NewRequest(http.MethodPost, "/v1/task-runs/run-1/start", nil))
	if start.Code != http.StatusOK || !bytes.Contains(start.Body.Bytes(), []byte(`"status":"executing"`)) {
		t.Fatalf("approved TaskRun start = %d, body = %s", start.Code, start.Body.String())
	}
	executionContext := httptest.NewRecorder()
	server.Handler.ServeHTTP(executionContext, httptest.NewRequest(
		http.MethodGet, "/v1/task-runs/run-1/execution-context", nil,
	))
	if executionContext.Code != http.StatusOK ||
		!bytes.Contains(executionContext.Body.Bytes(), []byte(`"confirmationRequired":true`)) ||
		!bytes.Contains(executionContext.Body.Bytes(), []byte(`"capabilities":["host.example.write"]`)) ||
		!bytes.Contains(executionContext.Body.Bytes(), []byte(`"status":"approved"`)) {
		t.Fatalf("TaskRun execution context = %d, body = %s", executionContext.Code, executionContext.Body.String())
	}
	undeclaredEffect := httptest.NewRecorder()
	server.Handler.ServeHTTP(undeclaredEffect, httptest.NewRequest(
		http.MethodPost,
		"/v1/task-runs/run-1/effect-receipts",
		bytes.NewBufferString(`{
			"effectReceiptId":"effect-invalid","idempotencyKey":"effect-key-invalid",
			"capability":"host.undeclared.write","status":"accepted"
		}`),
	))
	if undeclaredEffect.Code != http.StatusBadRequest || !bytes.Contains(undeclaredEffect.Body.Bytes(), []byte(`"code":"EFFECT_CAPABILITY_UNDECLARED"`)) {
		t.Fatalf("undeclared effect receipt = %d, body = %s", undeclaredEffect.Code, undeclaredEffect.Body.String())
	}
	effect := httptest.NewRecorder()
	server.Handler.ServeHTTP(effect, httptest.NewRequest(
		http.MethodPost,
		"/v1/task-runs/run-1/effect-receipts",
		bytes.NewBufferString(`{
			"effectReceiptId":"effect-1","idempotencyKey":"effect-key-0001",
			"capability":"host.example.write","status":"accepted"
		}`),
	))
	if effect.Code != http.StatusCreated || !bytes.Contains(effect.Body.Bytes(), []byte(`"capability":"host.example.write"`)) {
		t.Fatalf("effect receipt = %d, body = %s", effect.Code, effect.Body.String())
	}
	compensate := httptest.NewRecorder()
	server.Handler.ServeHTTP(compensate, httptest.NewRequest(
		http.MethodPost,
		"/v1/effect-receipts/effect-1/reconcile",
		bytes.NewBufferString(`{
			"status":"compensated","reconcilerRef":"worker-1",
			"reconciliationEvidenceRef":"evidence://effect-1-compensation"
		}`),
	))
	if compensate.Code != http.StatusConflict ||
		!bytes.Contains(compensate.Body.Bytes(), []byte(`"code":"EFFECT_RECONCILIATION_REJECTED"`)) {
		t.Fatalf("direct effect compensation must be rejected = %d, body = %s", compensate.Code, compensate.Body.String())
	}
	reconcileAgain := httptest.NewRecorder()
	server.Handler.ServeHTTP(reconcileAgain, httptest.NewRequest(
		http.MethodPost,
		"/v1/effect-receipts/effect-1/reconcile",
		bytes.NewBufferString(`{
			"status":"accepted","reconcilerRef":"worker-1",
			"reconciliationEvidenceRef":"evidence://effect-1-reopen"
		}`),
	))
	if reconcileAgain.Code != http.StatusConflict ||
		!bytes.Contains(reconcileAgain.Body.Bytes(), []byte(`"code":"EFFECT_RECONCILIATION_REJECTED"`)) {
		t.Fatalf("invalid effect reconciliation = %d, body = %s", reconcileAgain.Code, reconcileAgain.Body.String())
	}
	undeclaredLease := httptest.NewRecorder()
	server.Handler.ServeHTTP(undeclaredLease, httptest.NewRequest(
		http.MethodPost,
		"/v1/task-runs/run-1/leases",
		bytes.NewBufferString(`{
			"leaseId":"lease-invalid","resource":{"kind":"database","reference":"tenant-a"},
			"mode":"exclusive","expiresAt":"2099-01-01T00:00:00Z"
		}`),
	))
	if undeclaredLease.Code != http.StatusBadRequest || !bytes.Contains(undeclaredLease.Body.Bytes(), []byte(`"code":"LEASE_RESOURCE_UNDECLARED"`)) {
		t.Fatalf("undeclared lease = %d, body = %s", undeclaredLease.Code, undeclaredLease.Body.String())
	}
	lease := httptest.NewRecorder()
	server.Handler.ServeHTTP(lease, httptest.NewRequest(
		http.MethodPost,
		"/v1/task-runs/run-1/leases",
		bytes.NewBufferString(`{
			"leaseId":"lease-1","resource":{"kind":"workspace","reference":"repo-a"},
			"mode":"exclusive","expiresAt":"2099-01-01T00:00:00Z"
		}`),
	))
	if lease.Code != http.StatusCreated || !bytes.Contains(lease.Body.Bytes(), []byte(`"leaseId":"lease-1"`)) {
		t.Fatalf("lease = %d, body = %s", lease.Code, lease.Body.String())
	}
	renew := httptest.NewRecorder()
	server.Handler.ServeHTTP(renew, httptest.NewRequest(
		http.MethodPost,
		"/v1/leases/lease-1/renew",
		bytes.NewBufferString(`{"holderRef":"worker-1","expiresAt":"2099-01-02T00:00:00Z"}`),
	))
	if renew.Code != http.StatusOK || !bytes.Contains(renew.Body.Bytes(), []byte(`"status":"active"`)) {
		t.Fatalf("renew lease = %d, body = %s", renew.Code, renew.Body.String())
	}
	checkpoint := httptest.NewRecorder()
	server.Handler.ServeHTTP(checkpoint, httptest.NewRequest(
		http.MethodPost,
		"/v1/task-runs/run-1/checkpoints",
		bytes.NewBufferString(`{
			"checkpointId":"checkpoint-1","sequence":1,"status":"safe",
			"inputSnapshotRef":"snapshot-1","stateRef":"state://checkpoint-1",
			"artifactRefs":["artifact://aios-native-test-output/run-1-process-output-1.log?sha256=0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"]
		}`),
	))
	if checkpoint.Code != http.StatusCreated {
		t.Fatalf("checkpoint TaskRun = %d, body = %s", checkpoint.Code, checkpoint.Body.String())
	}
	checkpointList := httptest.NewRecorder()
	server.Handler.ServeHTTP(checkpointList, httptest.NewRequest(http.MethodGet, "/v1/task-runs/run-1/checkpoints", nil))
	if checkpointList.Code != http.StatusOK || !bytes.Contains(checkpointList.Body.Bytes(), []byte(`"checkpointId":"checkpoint-1"`)) {
		t.Fatalf("list checkpoints = %d, body = %s", checkpointList.Code, checkpointList.Body.String())
	}
	reviewRecords := httptest.NewRecorder()
	server.Handler.ServeHTTP(reviewRecords, httptest.NewRequest(http.MethodGet, "/v1/missions/mission-1/review-records", nil))
	if reviewRecords.Code != http.StatusOK ||
		!bytes.Contains(reviewRecords.Body.Bytes(), []byte(`"evidenceBundles"`)) ||
		!bytes.Contains(reviewRecords.Body.Bytes(), []byte(`"evidenceId":"native-test-output-1-1"`)) ||
		!bytes.Contains(reviewRecords.Body.Bytes(), []byte(`artifact://aios-native-test-output/run-1-process-output-1.log`)) ||
		bytes.Contains(reviewRecords.Body.Bytes(), []byte(`"reviewDecisionId"`)) {
		t.Fatalf("checkpoint evidence projection = %d, body = %s", reviewRecords.Code, reviewRecords.Body.String())
	}
	restarted, err := newServer()
	if err != nil {
		t.Fatalf("restart Gateway = %v", err)
	}
	reloadedRun := httptest.NewRecorder()
	restarted.Handler.ServeHTTP(reloadedRun, httptest.NewRequest(http.MethodGet, "/v1/task-runs/run-1", nil))
	if reloadedRun.Code != http.StatusOK || !bytes.Contains(reloadedRun.Body.Bytes(), []byte(`"status":"checkpointed"`)) {
		t.Fatalf("reloaded TaskRun = %d, body = %s", reloadedRun.Code, reloadedRun.Body.String())
	}
	reloadedLeases := httptest.NewRecorder()
	restarted.Handler.ServeHTTP(reloadedLeases, httptest.NewRequest(http.MethodGet, "/v1/task-runs/run-1/leases", nil))
	if reloadedLeases.Code != http.StatusOK || !bytes.Contains(reloadedLeases.Body.Bytes(), []byte(`"leaseId":"lease-1"`)) {
		t.Fatalf("reloaded lease = %d, body = %s", reloadedLeases.Code, reloadedLeases.Body.String())
	}
	reloadedEffects := httptest.NewRecorder()
	restarted.Handler.ServeHTTP(reloadedEffects, httptest.NewRequest(http.MethodGet, "/v1/task-runs/run-1/effect-receipts", nil))
	if reloadedEffects.Code != http.StatusOK ||
		!bytes.Contains(reloadedEffects.Body.Bytes(), []byte(`"status":"accepted"`)) {
		t.Fatalf("reloaded effect reconciliation = %d, body = %s", reloadedEffects.Code, reloadedEffects.Body.String())
	}
}

func TestGatewayRequiresDeclaredWorkerOwnedCompensation(t *testing.T) {
	root := t.TempDir()
	t.Setenv("AI_KERNEL_AUDIT_PATH", filepath.Join(root, "audit.jsonl"))
	t.Setenv("AI_KERNEL_MISSION_PATH", filepath.Join(root, "missions"))
	t.Setenv("AI_KERNEL_TASKGRAPH_PATH", filepath.Join(root, "taskgraphs"))
	t.Setenv("AI_KERNEL_TASKRUN_PATH", filepath.Join(root, "task-runs"))
	t.Setenv("AI_KERNEL_SCHEDULER_PATH", filepath.Join(root, "scheduler"))
	t.Setenv("AI_KERNEL_PROJECT_MAP", filepath.Join("..", "..", "examples", "project-studio", "project-map.json"))
	t.Setenv("AI_KERNEL_ASSET_REGISTRY", filepath.Join("..", "..", "examples", "assets", "sources.example.json"))
	setMethodologyRoot(t)
	server, err := newServer()
	if err != nil {
		t.Fatal(err)
	}
	missionRecorder := httptest.NewRecorder()
	server.Handler.ServeHTTP(missionRecorder, httptest.NewRequest(
		http.MethodPost,
		"/v1/missions",
		bytes.NewBufferString(`{"missionId":"mission-compensation","projectId":"ai-os","title":"Compensate write","policyRef":"developer-repair-v1","taskId":"task-studio","acceptance":["evidence"]}`),
	))
	if missionRecorder.Code != http.StatusCreated {
		t.Fatalf("create mission = %d, body = %s", missionRecorder.Code, missionRecorder.Body.String())
	}
	var createdMission struct {
		MethodPackRef string `json:"methodPackRef"`
	}
	if err := json.Unmarshal(missionRecorder.Body.Bytes(), &createdMission); err != nil || createdMission.MethodPackRef == "" {
		t.Fatalf("decode mission method pack = %v, body = %s", err, missionRecorder.Body.String())
	}
	graph := `{
		"taskGraphId":"graph-compensation","missionId":"mission-compensation","version":1,"status":"active",
		"methodPackRef":"` + createdMission.MethodPackRef + `",
		"createdAt":"2026-08-10T00:00:00Z",
		"tasks":[
			{"taskId":"write","role":"worker","status":"planned","dependsOn":[],"readOnly":false,"confirmationRequired":true,"resources":[{"kind":"workspace","mode":"exclusive"}],"capabilities":["host.example.write"],"compensation":{"taskId":"reverse","capability":"host.example.reverse"},"acceptance":["write evidence"]},
			{"taskId":"reverse","role":"worker","status":"planned","dependsOn":[],"readOnly":false,"confirmationRequired":true,"resources":[{"kind":"workspace","mode":"exclusive"}],"capabilities":["host.example.reverse"],"acceptance":["reverse evidence"]}
		]
	}`
	save := httptest.NewRecorder()
	server.Handler.ServeHTTP(save, httptest.NewRequest(http.MethodPut, "/v1/taskgraphs/graph-compensation", bytes.NewBufferString(graph)))
	if save.Code != http.StatusOK {
		t.Fatalf("save graph = %d, body = %s", save.Code, save.Body.String())
	}
	for _, body := range []string{
		`{"taskRunId":"run-write","missionId":"mission-compensation","taskGraphId":"graph-compensation","taskId":"write","attempt":1,"workerRef":"worker-write","inputSnapshotRef":"snapshot-write"}`,
		`{"taskRunId":"run-reverse","missionId":"mission-compensation","taskGraphId":"graph-compensation","taskId":"reverse","attempt":1,"workerRef":"worker-reverse","inputSnapshotRef":"snapshot-reverse"}`,
	} {
		recorder := httptest.NewRecorder()
		server.Handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/v1/task-runs", bytes.NewBufferString(body)))
		if recorder.Code != http.StatusCreated {
			t.Fatalf("create TaskRun = %d, body = %s", recorder.Code, recorder.Body.String())
		}
	}
	for _, value := range []struct {
		runID    string
		approval string
		lease    string
		worker   string
		snapshot string
	}{
		{"run-write", "approval-write", "lease-write", "worker-write", "snapshot-write"},
		{"run-reverse", "approval-reverse", "lease-reverse", "worker-reverse", "snapshot-reverse"},
	} {
		recorder := httptest.NewRecorder()
		server.Handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/v1/task-runs/"+value.runID+"/start", nil))
		if recorder.Code != http.StatusConflict {
			t.Fatalf("write run must retain normal start gates = %d, body = %s", recorder.Code, recorder.Body.String())
		}
		recorder = httptest.NewRecorder()
		server.Handler.ServeHTTP(recorder, httptest.NewRequest(
			http.MethodPost, "/v1/task-runs/"+value.runID+"/approvals",
			bytes.NewBufferString(`{"approvalId":"`+value.approval+`","riskReason":"compensation write","expiresAt":"2099-01-01T00:00:00Z"}`),
		))
		if recorder.Code != http.StatusCreated {
			t.Fatalf("request approval = %d, body = %s", recorder.Code, recorder.Body.String())
		}
		recorder = httptest.NewRecorder()
		server.Handler.ServeHTTP(recorder, httptest.NewRequest(
			http.MethodPost, "/v1/approvals/"+value.approval+"/decisions",
			bytes.NewBufferString(`{"status":"approved","approverRef":"reviewer-1","decisionEvidenceRef":"evidence://`+value.approval+`"}`),
		))
		if recorder.Code != http.StatusOK {
			t.Fatalf("approve TaskRun = %d, body = %s", recorder.Code, recorder.Body.String())
		}
		recorder = httptest.NewRecorder()
		server.Handler.ServeHTTP(recorder, httptest.NewRequest(
			http.MethodPost, "/v1/task-runs/"+value.runID+"/leases",
			bytes.NewBufferString(`{"leaseId":"`+value.lease+`","resource":{"kind":"workspace","reference":"repo-`+value.runID+`"},"mode":"exclusive","expiresAt":"2099-01-01T00:00:00Z"}`),
		))
		if recorder.Code != http.StatusCreated {
			t.Fatalf("acquire write lease = %d, body = %s", recorder.Code, recorder.Body.String())
		}
		recorder = httptest.NewRecorder()
		server.Handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/v1/task-runs/"+value.runID+"/start", nil))
		if recorder.Code != http.StatusOK {
			t.Fatalf("start approved write TaskRun = %d, body = %s", recorder.Code, recorder.Body.String())
		}
	}
	originalEffect := httptest.NewRecorder()
	server.Handler.ServeHTTP(originalEffect, httptest.NewRequest(
		http.MethodPost, "/v1/task-runs/run-write/effect-receipts",
		bytes.NewBufferString(`{"effectReceiptId":"effect-write","idempotencyKey":"effect-key-write","capability":"host.example.write","status":"accepted"}`),
	))
	if originalEffect.Code != http.StatusCreated {
		t.Fatalf("record original effect = %d, body = %s", originalEffect.Code, originalEffect.Body.String())
	}
	undeclared := httptest.NewRecorder()
	server.Handler.ServeHTTP(undeclared, httptest.NewRequest(
		http.MethodPost, "/v1/effect-receipts/effect-write/compensation-requests",
		bytes.NewBufferString(`{"compensationRequestId":"compensation-invalid","compensationTaskRunId":"run-write","reason":"invalid target","requestedBy":"reviewer-1","requestEvidenceRef":"evidence://invalid"}`),
	))
	if undeclared.Code != http.StatusBadRequest || !bytes.Contains(undeclared.Body.Bytes(), []byte(`"code":"COMPENSATION_CAPABILITY_UNDECLARED"`)) {
		t.Fatalf("undeclared compensation target = %d, body = %s", undeclared.Code, undeclared.Body.String())
	}
	request := httptest.NewRecorder()
	server.Handler.ServeHTTP(request, httptest.NewRequest(
		http.MethodPost, "/v1/effect-receipts/effect-write/compensation-requests",
		bytes.NewBufferString(`{"compensationRequestId":"compensation-1","compensationTaskRunId":"run-reverse","reason":"reverse accepted write","requestedBy":"reviewer-1","requestEvidenceRef":"evidence://compensation-request"}`),
	))
	if request.Code != http.StatusCreated || !bytes.Contains(request.Body.Bytes(), []byte(`"status":"requested"`)) {
		t.Fatalf("request compensation = %d, body = %s", request.Code, request.Body.String())
	}
	earlyAck := httptest.NewRecorder()
	server.Handler.ServeHTTP(earlyAck, httptest.NewRequest(
		http.MethodPost, "/v1/compensation-requests/compensation-1/acknowledge",
		bytes.NewBufferString(`{"workerRef":"worker-reverse","compensationEffectReceiptId":"effect-reverse","acknowledgementEvidenceRef":"evidence://compensation-ack"}`),
	))
	if earlyAck.Code != http.StatusConflict {
		t.Fatalf("compensation must require external effect evidence = %d, body = %s", earlyAck.Code, earlyAck.Body.String())
	}
	reverseEffect := httptest.NewRecorder()
	server.Handler.ServeHTTP(reverseEffect, httptest.NewRequest(
		http.MethodPost, "/v1/task-runs/run-reverse/effect-receipts",
		bytes.NewBufferString(`{"effectReceiptId":"effect-reverse","idempotencyKey":"effect-key-reverse","capability":"host.example.reverse","status":"accepted"}`),
	))
	if reverseEffect.Code != http.StatusCreated {
		t.Fatalf("record compensation Worker effect = %d, body = %s", reverseEffect.Code, reverseEffect.Body.String())
	}
	acknowledge := httptest.NewRecorder()
	server.Handler.ServeHTTP(acknowledge, httptest.NewRequest(
		http.MethodPost, "/v1/compensation-requests/compensation-1/acknowledge",
		bytes.NewBufferString(`{"workerRef":"worker-reverse","compensationEffectReceiptId":"effect-reverse","acknowledgementEvidenceRef":"evidence://compensation-ack"}`),
	))
	if acknowledge.Code != http.StatusOK || !bytes.Contains(acknowledge.Body.Bytes(), []byte(`"status":"compensated"`)) {
		t.Fatalf("acknowledge compensation = %d, body = %s", acknowledge.Code, acknowledge.Body.String())
	}
	restarted, err := newServer()
	if err != nil {
		t.Fatal(err)
	}
	reloaded := httptest.NewRecorder()
	restarted.Handler.ServeHTTP(reloaded, httptest.NewRequest(http.MethodGet, "/v1/compensation-requests/compensation-1", nil))
	if reloaded.Code != http.StatusOK || !bytes.Contains(reloaded.Body.Bytes(), []byte(`"compensationEffectReceiptId":"effect-reverse"`)) {
		t.Fatalf("reloaded compensation request = %d, body = %s", reloaded.Code, reloaded.Body.String())
	}
}

func TestGatewayPublishesConfiguredSchedulerOwnershipFencing(t *testing.T) {
	root := t.TempDir()
	t.Setenv("AI_KERNEL_AUDIT_PATH", filepath.Join(root, "audit.jsonl"))
	t.Setenv("AI_KERNEL_MISSION_PATH", filepath.Join(root, "missions"))
	t.Setenv("AI_KERNEL_TASKGRAPH_PATH", filepath.Join(root, "taskgraphs"))
	t.Setenv("AI_KERNEL_TASKRUN_PATH", filepath.Join(root, "task-runs"))
	t.Setenv("AI_KERNEL_SCHEDULER_PATH", filepath.Join(root, "scheduler"))
	t.Setenv("AI_KERNEL_SCHEDULER_NODE_ID", "gateway-node-a")
	t.Setenv("AI_KERNEL_SCHEDULER_COORDINATOR_TTL_SECONDS", "30")
	t.Setenv("AI_KERNEL_PROJECT_MAP", filepath.Join("..", "..", "examples", "project-studio", "project-map.json"))
	t.Setenv("AI_KERNEL_ASSET_REGISTRY", filepath.Join("..", "..", "examples", "assets", "sources.example.json"))
	setMethodologyRoot(t)
	server, err := newServer()
	if err != nil {
		t.Fatal(err)
	}
	status := httptest.NewRecorder()
	server.Handler.ServeHTTP(status, httptest.NewRequest(http.MethodGet, "/v1/governance/status", nil))
	if status.Code != http.StatusOK ||
		!bytes.Contains(status.Body.Bytes(), []byte(`"coordinatorLeaseMode":"local-json"`)) ||
		!bytes.Contains(status.Body.Bytes(), []byte(`"auditStateMode":"local-jsonl"`)) ||
		!bytes.Contains(status.Body.Bytes(), []byte(`"idempotency":{"distributed":false,"mode":"audit-local"`)) ||
		!bytes.Contains(status.Body.Bytes(), []byte(`"missionStateMode":"local-json"`)) ||
		!bytes.Contains(status.Body.Bytes(), []byte(`"taskGraphStateMode":"local-json"`)) ||
		!bytes.Contains(status.Body.Bytes(), []byte(`"taskRunStateMode":"local-json"`)) ||
		!bytes.Contains(status.Body.Bytes(), []byte(`"reviewStateMode":"local-json"`)) ||
		!bytes.Contains(status.Body.Bytes(), []byte(`"sharedTaskState":false`)) ||
		!bytes.Contains(status.Body.Bytes(), []byte(`"ownershipFencing":{"enabled":true`)) ||
		!bytes.Contains(status.Body.Bytes(), []byte(`"nodeId":"gateway-node-a"`)) ||
		!bytes.Contains(status.Body.Bytes(), []byte(`"epoch":1`)) {
		t.Fatalf("scheduler ownership status = %d, body = %s", status.Code, status.Body.String())
	}
}

func TestSchedulerCoordinatorEnvironmentRequiresRedisAddressAndValidMode(t *testing.T) {
	t.Setenv("AI_KERNEL_SCHEDULER_COORDINATOR_MODE", "redis-lease")
	t.Setenv("AI_KERNEL_SCHEDULER_REDIS_ADDRESS", "")
	if _, err := newSchedulerStoreFromEnvironment(); err == nil {
		t.Fatal("redis coordination without address must fail")
	}
	t.Setenv("AI_KERNEL_SCHEDULER_COORDINATOR_MODE", "unknown")
	if _, err := newSchedulerStoreFromEnvironment(); err == nil {
		t.Fatal("unknown coordination mode must fail")
	}
	t.Setenv("AI_KERNEL_SCHEDULER_COORDINATOR_MODE", "redis-lease")
	t.Setenv("AI_KERNEL_SCHEDULER_REDIS_ADDRESS", "127.0.0.1:6379")
	t.Setenv("AI_KERNEL_SCHEDULER_REDIS_TLS", "not-a-boolean")
	if _, err := newSchedulerStoreFromEnvironment(); err == nil {
		t.Fatal("invalid Redis TLS setting must fail")
	}
	t.Setenv("AI_KERNEL_SCHEDULER_REDIS_TLS", "")
	t.Setenv("AI_KERNEL_SCHEDULER_STATE_MODE", "unknown")
	if _, err := newSchedulerStoreFromEnvironment(); err == nil {
		t.Fatal("unknown scheduler state mode must fail")
	}
}

func TestAuditStateEnvironmentRequiresRedisAddressAndValidMode(t *testing.T) {
	t.Setenv("AI_KERNEL_AUDIT_STATE_MODE", "unknown")
	if _, err := newAuditStoreFromEnvironment(); err == nil {
		t.Fatal("unknown audit state mode must fail")
	}
	t.Setenv("AI_KERNEL_AUDIT_STATE_MODE", "redis-cas")
	t.Setenv("AI_KERNEL_SCHEDULER_REDIS_ADDRESS", "")
	if _, err := newAuditStoreFromEnvironment(); err == nil {
		t.Fatal("Redis audit state without address must fail")
	}
	t.Setenv("AI_KERNEL_SCHEDULER_REDIS_ADDRESS", "127.0.0.1:6379")
	t.Setenv("AI_KERNEL_SCHEDULER_REDIS_TLS", "not-a-boolean")
	if _, err := newAuditStoreFromEnvironment(); err == nil {
		t.Fatal("invalid Redis TLS setting must fail")
	}
}

func TestMissionStateEnvironmentRequiresRedisAddressAndValidMode(t *testing.T) {
	t.Setenv("AI_KERNEL_MISSION_STATE_MODE", "unknown")
	if _, err := newMissionStoreFromEnvironment(); err == nil {
		t.Fatal("unknown Mission state mode must fail")
	}
	t.Setenv("AI_KERNEL_MISSION_STATE_MODE", "redis-cas")
	t.Setenv("AI_KERNEL_SCHEDULER_REDIS_ADDRESS", "")
	if _, err := newMissionStoreFromEnvironment(); err == nil {
		t.Fatal("Redis Mission state without address must fail")
	}
	t.Setenv("AI_KERNEL_SCHEDULER_REDIS_ADDRESS", "127.0.0.1:6379")
	t.Setenv("AI_KERNEL_SCHEDULER_REDIS_TLS", "not-a-boolean")
	if _, err := newMissionStoreFromEnvironment(); err == nil {
		t.Fatal("invalid Redis TLS setting must fail")
	}
}

func TestTaskRunStateEnvironmentRequiresRedisAddressAndValidMode(t *testing.T) {
	t.Setenv("AI_KERNEL_TASKRUN_STATE_MODE", "unknown")
	if _, err := newTaskRunStoreFromEnvironment(); err == nil {
		t.Fatal("unknown TaskRun state mode must fail")
	}
	t.Setenv("AI_KERNEL_TASKRUN_STATE_MODE", "redis-cas")
	t.Setenv("AI_KERNEL_SCHEDULER_REDIS_ADDRESS", "")
	if _, err := newTaskRunStoreFromEnvironment(); err == nil {
		t.Fatal("Redis TaskRun state without address must fail")
	}
	t.Setenv("AI_KERNEL_SCHEDULER_REDIS_ADDRESS", "127.0.0.1:6379")
	t.Setenv("AI_KERNEL_SCHEDULER_REDIS_TLS", "not-a-boolean")
	if _, err := newTaskRunStoreFromEnvironment(); err == nil {
		t.Fatal("invalid Redis TLS setting must fail")
	}
}

func TestTaskGraphStateEnvironmentRequiresRedisAddressAndValidMode(t *testing.T) {
	t.Setenv("AI_KERNEL_TASKGRAPH_STATE_MODE", "unknown")
	if _, err := newTaskGraphStoreFromEnvironment(); err == nil {
		t.Fatal("unknown TaskGraph state mode must fail")
	}
	t.Setenv("AI_KERNEL_TASKGRAPH_STATE_MODE", "redis-cas")
	t.Setenv("AI_KERNEL_SCHEDULER_REDIS_ADDRESS", "")
	if _, err := newTaskGraphStoreFromEnvironment(); err == nil {
		t.Fatal("Redis TaskGraph state without address must fail")
	}
	t.Setenv("AI_KERNEL_SCHEDULER_REDIS_ADDRESS", "127.0.0.1:6379")
	t.Setenv("AI_KERNEL_SCHEDULER_REDIS_TLS", "not-a-boolean")
	if _, err := newTaskGraphStoreFromEnvironment(); err == nil {
		t.Fatal("invalid Redis TLS setting must fail")
	}
}

func TestReviewStateEnvironmentRequiresRedisAddressAndValidMode(t *testing.T) {
	t.Setenv("AI_KERNEL_REVIEW_STATE_MODE", "unknown")
	if _, err := newReviewStoreFromEnvironment(); err == nil {
		t.Fatal("unknown review state mode must fail")
	}
	t.Setenv("AI_KERNEL_REVIEW_STATE_MODE", "redis-cas")
	t.Setenv("AI_KERNEL_SCHEDULER_REDIS_ADDRESS", "")
	if _, err := newReviewStoreFromEnvironment(); err == nil {
		t.Fatal("Redis review state without address must fail")
	}
	t.Setenv("AI_KERNEL_SCHEDULER_REDIS_ADDRESS", "127.0.0.1:6379")
	t.Setenv("AI_KERNEL_SCHEDULER_REDIS_TLS", "not-a-boolean")
	if _, err := newReviewStoreFromEnvironment(); err == nil {
		t.Fatal("invalid Redis TLS setting must fail")
	}
}

func TestIdempotencyEnvironmentRequiresRedisAddressAndValidMode(t *testing.T) {
	t.Setenv("AI_KERNEL_IDEMPOTENCY_MODE", "unknown")
	if _, _, err := idempotencyStoreFromEnvironment(); err == nil {
		t.Fatal("unknown idempotency mode must fail")
	}
	t.Setenv("AI_KERNEL_IDEMPOTENCY_MODE", "redis-claim")
	t.Setenv("AI_KERNEL_SCHEDULER_REDIS_ADDRESS", "")
	if _, _, err := idempotencyStoreFromEnvironment(); err == nil {
		t.Fatal("Redis idempotency without address must fail")
	}
	t.Setenv("AI_KERNEL_SCHEDULER_REDIS_ADDRESS", "127.0.0.1:6379")
	t.Setenv("AI_KERNEL_SCHEDULER_REDIS_TLS", "not-a-boolean")
	if _, _, err := idempotencyStoreFromEnvironment(); err == nil {
		t.Fatal("invalid Redis TLS setting must fail")
	}
}

func TestGatewayBlocksWriteRetryUntilLostEffectIsReconciled(t *testing.T) {
	root := t.TempDir()
	t.Setenv("AI_KERNEL_AUDIT_PATH", filepath.Join(root, "audit.jsonl"))
	t.Setenv("AI_KERNEL_MISSION_PATH", filepath.Join(root, "missions"))
	t.Setenv("AI_KERNEL_TASKGRAPH_PATH", filepath.Join(root, "taskgraphs"))
	t.Setenv("AI_KERNEL_TASKRUN_PATH", filepath.Join(root, "task-runs"))
	t.Setenv("AI_KERNEL_SCHEDULER_PATH", filepath.Join(root, "scheduler"))
	t.Setenv("AI_KERNEL_PROJECT_MAP", filepath.Join("..", "..", "examples", "project-studio", "project-map.json"))
	t.Setenv("AI_KERNEL_ASSET_REGISTRY", filepath.Join("..", "..", "examples", "assets", "sources.example.json"))
	setMethodologyRoot(t)
	server, err := newServer()
	if err != nil {
		t.Fatal(err)
	}
	create := httptest.NewRecorder()
	server.Handler.ServeHTTP(create, httptest.NewRequest(http.MethodPost, "/v1/missions", bytes.NewBufferString(`{
		"missionId":"lost-effect-mission","projectId":"ai-os","title":"Lost write recovery",
		"policyRef":"developer-repair-v1","taskId":"task-studio","acceptance":["no duplicate side effect"]
	}`)))
	if create.Code != http.StatusCreated {
		t.Fatalf("create Mission = %d, body = %s", create.Code, create.Body.String())
	}
	var missionValue struct {
		MethodPackRef string `json:"methodPackRef"`
	}
	if err := json.Unmarshal(create.Body.Bytes(), &missionValue); err != nil {
		t.Fatal(err)
	}
	graph := fmt.Sprintf(`{
		"taskGraphId":"lost-effect-graph","missionId":"lost-effect-mission","version":1,"status":"active",
		"methodPackRef":%q,"createdAt":"2026-08-09T00:00:00Z",
		"tasks":[
			{"taskId":"write","role":"worker","status":"planned","dependsOn":[],"readOnly":false,"capabilities":["host.example.write"],"acceptance":["write evidence"]},
			{"taskId":"reconcile-write","role":"reviewer","status":"planned","dependsOn":[],"readOnly":true,"acceptance":["reconciliation evidence"]}
		]
	}`, missionValue.MethodPackRef)
	save := httptest.NewRecorder()
	server.Handler.ServeHTTP(save, httptest.NewRequest(http.MethodPut, "/v1/taskgraphs/lost-effect-graph", bytes.NewBufferString(graph)))
	if save.Code != http.StatusOK {
		t.Fatalf("save graph = %d, body = %s", save.Code, save.Body.String())
	}
	createRun := func(runID string, attempt int) *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		server.Handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/v1/task-runs", bytes.NewBufferString(fmt.Sprintf(`{
			"taskRunId":%q,"missionId":"lost-effect-mission","taskGraphId":"lost-effect-graph",
			"taskId":"write","attempt":%d,"workerRef":"worker-write","inputSnapshotRef":"snapshot://write"
		}`, runID, attempt))))
		return response
	}
	first := createRun("lost-write-run-1", 1)
	if first.Code != http.StatusCreated {
		t.Fatalf("create first write TaskRun = %d, body = %s", first.Code, first.Body.String())
	}
	start := httptest.NewRecorder()
	server.Handler.ServeHTTP(start, httptest.NewRequest(http.MethodPost, "/v1/task-runs/lost-write-run-1/start", nil))
	if start.Code != http.StatusOK {
		t.Fatalf("start first write TaskRun = %d, body = %s", start.Code, start.Body.String())
	}
	invalidPrepared := httptest.NewRecorder()
	server.Handler.ServeHTTP(invalidPrepared, httptest.NewRequest(
		http.MethodPost, "/v1/task-runs/lost-write-run-1/effect-receipts",
		bytes.NewBufferString(`{"effectReceiptId":"effect-invalid","idempotencyKey":"effect-key-invalid","capability":"host.example.write","status":"prepared"}`),
	))
	if invalidPrepared.Code != http.StatusBadRequest ||
		!bytes.Contains(invalidPrepared.Body.Bytes(), []byte(`"code":"EFFECT_RECONCILIATION_TASK_UNDECLARED"`)) {
		t.Fatalf("prepared effect without reconciliation task = %d, body = %s", invalidPrepared.Code, invalidPrepared.Body.String())
	}
	prepared := httptest.NewRecorder()
	server.Handler.ServeHTTP(prepared, httptest.NewRequest(
		http.MethodPost, "/v1/task-runs/lost-write-run-1/effect-receipts",
		bytes.NewBufferString(`{"effectReceiptId":"effect-lost","idempotencyKey":"effect-key-lost","capability":"host.example.write","status":"prepared","reconciliationTaskId":"reconcile-write"}`),
	))
	if prepared.Code != http.StatusCreated {
		t.Fatalf("record prepared effect = %d, body = %s", prepared.Code, prepared.Body.String())
	}
	lost := httptest.NewRecorder()
	server.Handler.ServeHTTP(lost, httptest.NewRequest(
		http.MethodPost, "/v1/task-runs/lost-write-run-1/finish", bytes.NewBufferString(`{"status":"lost"}`),
	))
	if lost.Code != http.StatusOK || !bytes.Contains(lost.Body.Bytes(), []byte(`"status":"lost"`)) {
		t.Fatalf("mark TaskRun lost = %d, body = %s", lost.Code, lost.Body.String())
	}
	effects := httptest.NewRecorder()
	server.Handler.ServeHTTP(effects, httptest.NewRequest(http.MethodGet, "/v1/task-runs/lost-write-run-1/effect-receipts", nil))
	if effects.Code != http.StatusOK || !bytes.Contains(effects.Body.Bytes(), []byte(`"status":"unknown"`)) {
		t.Fatalf("lost effect receipt = %d, body = %s", effects.Code, effects.Body.String())
	}
	blocked := createRun("lost-write-run-2", 2)
	if blocked.Code != http.StatusConflict ||
		!bytes.Contains(blocked.Body.Bytes(), []byte(`"code":"TASK_EFFECT_RECONCILIATION_REQUIRED"`)) {
		t.Fatalf("unsafe retry = %d, body = %s", blocked.Code, blocked.Body.String())
	}
	reconcile := httptest.NewRecorder()
	server.Handler.ServeHTTP(reconcile, httptest.NewRequest(
		http.MethodPost, "/v1/effect-receipts/effect-lost/reconcile",
		bytes.NewBufferString(`{"status":"accepted","reconcilerRef":"reviewer-1","reconciliationEvidenceRef":"evidence://lost-write-reconciled"}`),
	))
	if reconcile.Code != http.StatusOK || !bytes.Contains(reconcile.Body.Bytes(), []byte(`"status":"accepted"`)) {
		t.Fatalf("reconcile lost effect = %d, body = %s", reconcile.Code, reconcile.Body.String())
	}
	retry := createRun("lost-write-run-2", 2)
	if retry.Code != http.StatusCreated {
		t.Fatalf("reconciled retry = %d, body = %s", retry.Code, retry.Body.String())
	}
}

func TestGatewaySchedulesParallelReadOnlyTasksWithClaimsHeartbeatAndCancellation(t *testing.T) {
	root := t.TempDir()
	t.Setenv("AI_KERNEL_AUDIT_PATH", filepath.Join(root, "audit.jsonl"))
	t.Setenv("AI_KERNEL_MISSION_PATH", filepath.Join(root, "missions"))
	t.Setenv("AI_KERNEL_TASKGRAPH_PATH", filepath.Join(root, "taskgraphs"))
	t.Setenv("AI_KERNEL_TASKRUN_PATH", filepath.Join(root, "task-runs"))
	t.Setenv("AI_KERNEL_SCHEDULER_PATH", filepath.Join(root, "scheduler"))
	t.Setenv("AI_KERNEL_PROJECT_MAP", filepath.Join("..", "..", "examples", "project-studio", "project-map.json"))
	t.Setenv("AI_KERNEL_ASSET_REGISTRY", filepath.Join("..", "..", "examples", "assets", "sources.example.json"))
	setMethodologyRoot(t)
	server, err := newServer()
	if err != nil {
		t.Fatal(err)
	}
	create := httptest.NewRecorder()
	server.Handler.ServeHTTP(create, httptest.NewRequest(http.MethodPost, "/v1/missions", bytes.NewBufferString(`{
		"missionId":"parallel-mission","projectId":"ai-os","title":"Parallel read-only work",
		"policyRef":"developer-repair-v1","taskId":"task-studio","acceptance":["parallel work"]
	}`)))
	if create.Code != http.StatusCreated {
		t.Fatalf("create Mission = %d, body = %s", create.Code, create.Body.String())
	}
	var missionValue struct {
		MethodPackRef string `json:"methodPackRef"`
	}
	if err := json.Unmarshal(create.Body.Bytes(), &missionValue); err != nil {
		t.Fatal(err)
	}
	graph := fmt.Sprintf(`{
		"taskGraphId":"parallel-graph","missionId":"parallel-mission","version":1,"status":"active",
		"methodPackRef":%q,"createdAt":"2026-08-08T00:00:00Z",
		"tasks":[
			{"taskId":"inspect","role":"worker","status":"queued","dependsOn":[],"readOnly":true,"timeoutSeconds":300,"acceptance":["inspect evidence"]},
			{"taskId":"research","role":"worker","status":"queued","dependsOn":[],"readOnly":true,"acceptance":["research evidence"]},
			{"taskId":"plan","role":"planner","status":"planned","dependsOn":["inspect","research"],"readOnly":true,"acceptance":["plan evidence"]}
		]
	}`, missionValue.MethodPackRef)
	save := httptest.NewRecorder()
	server.Handler.ServeHTTP(save, httptest.NewRequest(http.MethodPut, "/v1/taskgraphs/parallel-graph", bytes.NewBufferString(graph)))
	if save.Code != http.StatusOK {
		t.Fatalf("save graph = %d, body = %s", save.Code, save.Body.String())
	}
	snapshot := httptest.NewRecorder()
	server.Handler.ServeHTTP(snapshot, httptest.NewRequest(
		http.MethodGet, "/v1/taskgraphs/parallel-graph/planner-snapshot", nil,
	))
	if snapshot.Code != http.StatusOK ||
		!bytes.Contains(snapshot.Body.Bytes(), []byte(`"stage":"ready_for_confirmation"`)) ||
		!bytes.Contains(snapshot.Body.Bytes(), []byte(`"available":true`)) {
		t.Fatalf("ready planner snapshot = %d, body = %s", snapshot.Code, snapshot.Body.String())
	}
	rejectedConfirmation := httptest.NewRecorder()
	server.Handler.ServeHTTP(rejectedConfirmation, httptest.NewRequest(
		http.MethodPost, "/v1/taskgraphs/parallel-graph/schedule-confirm", bytes.NewBufferString(`{"confirmed":false}`),
	))
	if rejectedConfirmation.Code != http.StatusBadRequest ||
		!bytes.Contains(rejectedConfirmation.Body.Bytes(), []byte(`"code":"SCHEDULE_CONFIRMATION_REQUIRED"`)) {
		t.Fatalf("unconfirmed schedule = %d, body = %s", rejectedConfirmation.Code, rejectedConfirmation.Body.String())
	}
	schedule := httptest.NewRecorder()
	server.Handler.ServeHTTP(schedule, httptest.NewRequest(
		http.MethodPost, "/v1/taskgraphs/parallel-graph/schedule-confirm", bytes.NewBufferString(`{"confirmed":true}`),
	))
	if schedule.Code != http.StatusCreated || !bytes.Contains(schedule.Body.Bytes(), []byte(`"taskId":"inspect"`)) {
		t.Fatalf("schedule graph = %d, body = %s", schedule.Code, schedule.Body.String())
	}
	if !bytes.Contains(schedule.Body.Bytes(), []byte(`"timeoutSeconds":300`)) {
		t.Fatalf("scheduled timeout policy missing, body = %s", schedule.Body.String())
	}
	scheduledSnapshot := httptest.NewRecorder()
	server.Handler.ServeHTTP(scheduledSnapshot, httptest.NewRequest(
		http.MethodGet, "/v1/taskgraphs/parallel-graph/planner-snapshot", nil,
	))
	if scheduledSnapshot.Code != http.StatusOK ||
		!bytes.Contains(scheduledSnapshot.Body.Bytes(), []byte(`"stage":"executing"`)) ||
		!bytes.Contains(scheduledSnapshot.Body.Bytes(), []byte(`"available":false`)) {
		t.Fatalf("scheduled planner snapshot = %d, body = %s", scheduledSnapshot.Code, scheduledSnapshot.Body.String())
	}
	duplicateSchedule := httptest.NewRecorder()
	server.Handler.ServeHTTP(duplicateSchedule, httptest.NewRequest(
		http.MethodPost, "/v1/taskgraphs/parallel-graph/schedule-confirm", bytes.NewBufferString(`{"confirmed":true}`),
	))
	if duplicateSchedule.Code != http.StatusConflict ||
		!bytes.Contains(duplicateSchedule.Body.Bytes(), []byte(`"code":"SCHEDULE_NOT_AVAILABLE"`)) {
		t.Fatalf("duplicate schedule = %d, body = %s", duplicateSchedule.Code, duplicateSchedule.Body.String())
	}
	pause := httptest.NewRecorder()
	server.Handler.ServeHTTP(pause, httptest.NewRequest(
		http.MethodPost, "/v1/taskgraphs/parallel-graph/tasks/inspect/pause", nil,
	))
	if pause.Code != http.StatusOK || !bytes.Contains(pause.Body.Bytes(), []byte(`"status":"paused"`)) {
		t.Fatalf("pause scheduled task = %d, body = %s", pause.Code, pause.Body.String())
	}
	claim := func(runID, worker, lease string) *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		body := fmt.Sprintf(`{"missionId":"parallel-mission","taskGraphId":"parallel-graph","taskRunId":%q,"workerRef":%q,"leaseId":%q,"leaseTtlSeconds":60,"inputSnapshotRef":"snapshot://parallel"}`, runID, worker, lease)
		server.Handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/v1/scheduler/claims", bytes.NewBufferString(body)))
		return response
	}
	first := claim("run-research", "worker-b", "lease-b")
	if first.Code != http.StatusCreated || !bytes.Contains(first.Body.Bytes(), []byte(`"taskId":"research"`)) {
		t.Fatalf("claim while inspect paused = %d, body = %s", first.Code, first.Body.String())
	}
	pausedBlocked := claim("run-paused-early", "worker-a", "lease-a")
	if pausedBlocked.Code != http.StatusConflict ||
		!bytes.Contains(pausedBlocked.Body.Bytes(), []byte(`"code":"NO_READY_READONLY_TASK"`)) {
		t.Fatalf("paused task claim = %d, body = %s", pausedBlocked.Code, pausedBlocked.Body.String())
	}
	resume := httptest.NewRecorder()
	server.Handler.ServeHTTP(resume, httptest.NewRequest(
		http.MethodPost, "/v1/taskgraphs/parallel-graph/tasks/inspect/resume", nil,
	))
	if resume.Code != http.StatusOK || !bytes.Contains(resume.Body.Bytes(), []byte(`"status":"queued"`)) {
		t.Fatalf("resume scheduled task = %d, body = %s", resume.Code, resume.Body.String())
	}
	second := claim("run-inspect", "worker-a", "lease-a")
	if second.Code != http.StatusCreated || !bytes.Contains(second.Body.Bytes(), []byte(`"taskId":"inspect"`)) {
		t.Fatalf("claim resumed task = %d, body = %s", second.Code, second.Body.String())
	}
	blocked := claim("run-plan-early", "worker-c", "lease-c")
	if blocked.Code != http.StatusConflict || !bytes.Contains(blocked.Body.Bytes(), []byte(`"code":"NO_READY_READONLY_TASK"`)) {
		t.Fatalf("blocked dependency claim = %d, body = %s", blocked.Code, blocked.Body.String())
	}
	direct := httptest.NewRecorder()
	server.Handler.ServeHTTP(direct, httptest.NewRequest(http.MethodPost, "/v1/task-runs", bytes.NewBufferString(`{
		"taskRunId":"bypass","missionId":"parallel-mission","taskGraphId":"parallel-graph",
		"taskId":"inspect","attempt":1,"workerRef":"worker-bypass","inputSnapshotRef":"snapshot://bypass"
	}`)))
	if direct.Code != http.StatusConflict || !bytes.Contains(direct.Body.Bytes(), []byte(`"code":"READONLY_TASK_REQUIRES_SCHEDULER"`)) {
		t.Fatalf("direct read-only TaskRun = %d, body = %s", direct.Code, direct.Body.String())
	}
	for _, item := range []struct{ runID, worker, lease string }{
		{"run-inspect", "worker-a", "lease-a"},
		{"run-research", "worker-b", "lease-b"},
	} {
		heartbeat := httptest.NewRecorder()
		server.Handler.ServeHTTP(heartbeat, httptest.NewRequest(http.MethodPost, "/v1/task-runs/"+item.runID+"/heartbeat",
			bytes.NewBufferString(fmt.Sprintf(`{"workerRef":%q,"leaseId":%q,"leaseTtlSeconds":60}`, item.worker, item.lease))))
		if heartbeat.Code != http.StatusOK {
			t.Fatalf("heartbeat %s = %d, body = %s", item.runID, heartbeat.Code, heartbeat.Body.String())
		}
		start := httptest.NewRecorder()
		server.Handler.ServeHTTP(start, httptest.NewRequest(http.MethodPost, "/v1/task-runs/"+item.runID+"/start", nil))
		if start.Code != http.StatusOK {
			t.Fatalf("start %s = %d, body = %s", item.runID, start.Code, start.Body.String())
		}
		finish := httptest.NewRecorder()
		server.Handler.ServeHTTP(finish, httptest.NewRequest(http.MethodPost, "/v1/task-runs/"+item.runID+"/finish",
			bytes.NewBufferString(fmt.Sprintf(`{"workerRef":%q,"status":"succeeded"}`, item.worker))))
		if finish.Code != http.StatusOK {
			t.Fatalf("finish %s = %d, body = %s", item.runID, finish.Code, finish.Body.String())
		}
	}
	plan := claim("run-plan", "worker-c", "lease-c")
	if plan.Code != http.StatusCreated || !bytes.Contains(plan.Body.Bytes(), []byte(`"taskId":"plan"`)) {
		t.Fatalf("unblocked plan claim = %d, body = %s", plan.Code, plan.Body.String())
	}
	cancel := httptest.NewRecorder()
	server.Handler.ServeHTTP(cancel, httptest.NewRequest(http.MethodPost, "/v1/task-runs/run-plan/cancel", nil))
	if cancel.Code != http.StatusOK || !bytes.Contains(cancel.Body.Bytes(), []byte(`"status":"cancelled"`)) {
		t.Fatalf("cancel claimed task = %d, body = %s", cancel.Code, cancel.Body.String())
	}
	scheduled := httptest.NewRecorder()
	server.Handler.ServeHTTP(scheduled, httptest.NewRequest(http.MethodGet, "/v1/missions/parallel-mission/scheduled-tasks", nil))
	if scheduled.Code != http.StatusOK ||
		!bytes.Contains(scheduled.Body.Bytes(), []byte(`"status":"succeeded"`)) ||
		!bytes.Contains(scheduled.Body.Bytes(), []byte(`"status":"cancelled"`)) {
		t.Fatalf("scheduled state = %d, body = %s", scheduled.Code, scheduled.Body.String())
	}
	restarted, err := newServer()
	if err != nil {
		t.Fatalf("restart Gateway: %v", err)
	}
	reloaded := httptest.NewRecorder()
	restarted.Handler.ServeHTTP(reloaded, httptest.NewRequest(
		http.MethodGet, "/v1/missions/parallel-mission/scheduled-tasks", nil,
	))
	if reloaded.Code != http.StatusOK ||
		!bytes.Contains(reloaded.Body.Bytes(), []byte(`"taskRunId":"run-plan"`)) ||
		!bytes.Contains(reloaded.Body.Bytes(), []byte(`"status":"succeeded"`)) ||
		!bytes.Contains(reloaded.Body.Bytes(), []byte(`"status":"cancelled"`)) {
		t.Fatalf("reloaded scheduled tasks = %d, body = %s", reloaded.Code, reloaded.Body.String())
	}
}

func TestGatewayReviewDecisionRequeuesAndAcceptedDecisionClosesIntegration(t *testing.T) {
	root := t.TempDir()
	t.Setenv("AI_KERNEL_AUDIT_PATH", filepath.Join(root, "audit.jsonl"))
	t.Setenv("AI_KERNEL_MISSION_PATH", filepath.Join(root, "missions"))
	t.Setenv("AI_KERNEL_TASKGRAPH_PATH", filepath.Join(root, "taskgraphs"))
	t.Setenv("AI_KERNEL_TASKRUN_PATH", filepath.Join(root, "task-runs"))
	t.Setenv("AI_KERNEL_SCHEDULER_PATH", filepath.Join(root, "scheduler"))
	t.Setenv("AI_KERNEL_REVIEW_PATH", filepath.Join(root, "review"))
	t.Setenv("AI_KERNEL_PROJECT_MAP", filepath.Join("..", "..", "examples", "project-studio", "project-map.json"))
	t.Setenv("AI_KERNEL_ASSET_REGISTRY", filepath.Join("..", "..", "examples", "assets", "sources.example.json"))
	setMethodologyRoot(t)
	server, err := newServer()
	if err != nil {
		t.Fatal(err)
	}
	call := func(method, path, body string) *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		server.Handler.ServeHTTP(response, httptest.NewRequest(method, path, bytes.NewBufferString(body)))
		return response
	}
	missionResponse := call(http.MethodPost, "/v1/missions", `{
		"missionId":"review-mission","projectId":"ai-os","title":"Review closure",
		"policyRef":"developer-repair-v1","taskId":"task-studio","acceptance":["review closure"]
	}`)
	if missionResponse.Code != http.StatusCreated {
		t.Fatalf("create review Mission = %d, body = %s", missionResponse.Code, missionResponse.Body.String())
	}
	var missionValue struct {
		MethodPackRef string `json:"methodPackRef"`
	}
	if err := json.Unmarshal(missionResponse.Body.Bytes(), &missionValue); err != nil || missionValue.MethodPackRef == "" {
		t.Fatalf("decode review Mission = %v, body = %s", err, missionResponse.Body.String())
	}
	graph := fmt.Sprintf(`{
		"taskGraphId":"review-graph","missionId":"review-mission","version":1,"status":"active",
		"methodPackRef":%q,"createdAt":"2026-08-10T00:00:00Z",
		"tasks":[
			{"taskId":"implement","role":"worker","status":"queued","dependsOn":[],"readOnly":true,"acceptance":["patch evidence"]},
			{
				"taskId":"review","role":"reviewer","status":"queued","dependsOn":["implement"],"readOnly":true,
				"evidenceRequirements":[
					{"evidenceId":"worktree-diff","kind":"artifact","required":true},
					{"evidenceId":"focused-test-output","kind":"test","required":true},
					{"evidenceId":"independent-review","kind":"review","required":true}
				],
				"acceptance":["review decision"]
			},
			{"taskId":"integrate","role":"integrator","status":"queued","dependsOn":["review"],"readOnly":true,"acceptance":["closure record"]}
		]
	}`, missionValue.MethodPackRef)
	if response := call(http.MethodPut, "/v1/taskgraphs/review-graph", graph); response.Code != http.StatusOK {
		t.Fatalf("save review graph = %d, body = %s", response.Code, response.Body.String())
	}
	if response := call(http.MethodPost, "/v1/taskgraphs/review-graph/schedule-confirm", `{"confirmed":true}`); response.Code != http.StatusCreated {
		t.Fatalf("schedule review graph = %d, body = %s", response.Code, response.Body.String())
	}
	runTask := func(runID, expectedTask string) {
		claim := call(http.MethodPost, "/v1/scheduler/claims", fmt.Sprintf(`{
			"missionId":"review-mission","taskGraphId":"review-graph","taskRunId":%q,
			"workerRef":"review-worker","leaseId":%q,"leaseTtlSeconds":60,"inputSnapshotRef":"snapshot://review"
		}`, runID, "lease-"+runID))
		if claim.Code != http.StatusCreated || !bytes.Contains(claim.Body.Bytes(), []byte(`"taskId":"`+expectedTask+`"`)) {
			t.Fatalf("claim %s = %d, body = %s", expectedTask, claim.Code, claim.Body.String())
		}
		if response := call(http.MethodPost, "/v1/task-runs/"+runID+"/start", ""); response.Code != http.StatusOK {
			t.Fatalf("start %s = %d, body = %s", expectedTask, response.Code, response.Body.String())
		}
		if response := call(http.MethodPost, "/v1/task-runs/"+runID+"/finish", `{"workerRef":"review-worker","status":"succeeded"}`); response.Code != http.StatusOK {
			t.Fatalf("finish %s = %d, body = %s", expectedTask, response.Code, response.Body.String())
		}
	}
	runTask("implement-run-1", "implement")
	runTask("review-run-1", "review")

	incomplete := call(http.MethodPost, "/v1/task-runs/review-run-1/review-decisions", `{
		"reviewDecisionId":"decision-incomplete","targetTaskRunId":"implement-run-1","status":"accepted","reviewerRef":"review-worker",
		"evidenceBundle":{"evidenceBundleId":"bundle-incomplete","status":"complete","items":[
			{"evidenceId":"worktree-diff","kind":"artifact","reference":"artifact://diff"}
		]}
	}`)
	if incomplete.Code != http.StatusConflict || !bytes.Contains(incomplete.Body.Bytes(), []byte(`"code":"REVIEW_EVIDENCE_INCOMPLETE"`)) {
		t.Fatalf("incomplete accepted review = %d, body = %s", incomplete.Code, incomplete.Body.String())
	}
	rejected := call(http.MethodPost, "/v1/task-runs/review-run-1/review-decisions", `{
		"reviewDecisionId":"decision-rejected","targetTaskRunId":"implement-run-1","status":"rejected","reviewerRef":"review-worker","reason":"focused test failed",
		"evidenceBundle":{"evidenceBundleId":"bundle-rejected","status":"incomplete","items":[
			{"evidenceId":"focused-test-output","kind":"test","reference":"artifact://failed-test"}
		]}
	}`)
	if rejected.Code != http.StatusCreated || !bytes.Contains(rejected.Body.Bytes(), []byte(`"status":"rejected"`)) {
		t.Fatalf("rejected review = %d, body = %s", rejected.Code, rejected.Body.String())
	}
	scheduled := call(http.MethodGet, "/v1/missions/review-mission/scheduled-tasks", "")
	if scheduled.Code != http.StatusOK ||
		bytes.Count(scheduled.Body.Bytes(), []byte(`"status":"queued"`)) < 2 {
		t.Fatalf("rejected scheduled state = %d, body = %s", scheduled.Code, scheduled.Body.String())
	}

	runTask("implement-run-2", "implement")
	runTask("review-run-2", "review")
	accepted := call(http.MethodPost, "/v1/task-runs/review-run-2/review-decisions", `{
		"reviewDecisionId":"decision-accepted","targetTaskRunId":"implement-run-2","status":"accepted","reviewerRef":"review-worker",
		"evidenceBundle":{"evidenceBundleId":"bundle-complete","status":"complete","items":[
			{"evidenceId":"worktree-diff","kind":"artifact","reference":"artifact://diff"},
			{"evidenceId":"focused-test-output","kind":"test","reference":"artifact://test"},
			{"evidenceId":"independent-review","kind":"review","reference":"review://accepted"}
		]}
	}`)
	if accepted.Code != http.StatusCreated || !bytes.Contains(accepted.Body.Bytes(), []byte(`"status":"accepted"`)) {
		t.Fatalf("accepted review = %d, body = %s", accepted.Code, accepted.Body.String())
	}
	runTask("integrate-run-1", "integrate")
	closure := call(http.MethodPost, "/v1/task-runs/integrate-run-1/closure-records", `{
		"closureRecordId":"closure-1","reviewDecisionId":"decision-accepted","integratorRef":"review-worker"
	}`)
	if closure.Code != http.StatusCreated ||
		!bytes.Contains(closure.Body.Bytes(), []byte(`"status":"completed"`)) ||
		!bytes.Contains(closure.Body.Bytes(), []byte(`"reviewDecisionId":"decision-accepted"`)) {
		t.Fatalf("integration closure = %d, body = %s", closure.Code, closure.Body.String())
	}
	projection := call(http.MethodGet, "/v1/missions/review-mission/review-records", "")
	if projection.Code != http.StatusOK ||
		!bytes.Contains(projection.Body.Bytes(), []byte(`"reviewDecisionId":"decision-rejected"`)) ||
		!bytes.Contains(projection.Body.Bytes(), []byte(`"reviewDecisionId":"decision-accepted"`)) ||
		!bytes.Contains(projection.Body.Bytes(), []byte(`"closureRecordId":"closure-1"`)) {
		t.Fatalf("review projection = %d, body = %s", projection.Code, projection.Body.String())
	}
}

func TestGatewaySchedulesWriteTaskOnlyAfterConfirmationApprovalAndLease(t *testing.T) {
	root := t.TempDir()
	t.Setenv("AI_KERNEL_AUDIT_PATH", filepath.Join(root, "audit.jsonl"))
	t.Setenv("AI_KERNEL_MISSION_PATH", filepath.Join(root, "missions"))
	t.Setenv("AI_KERNEL_TASKGRAPH_PATH", filepath.Join(root, "taskgraphs"))
	t.Setenv("AI_KERNEL_TASKRUN_PATH", filepath.Join(root, "task-runs"))
	t.Setenv("AI_KERNEL_SCHEDULER_PATH", filepath.Join(root, "scheduler"))
	t.Setenv("AI_KERNEL_PROJECT_MAP", filepath.Join("..", "..", "examples", "project-studio", "project-map.json"))
	t.Setenv("AI_KERNEL_ASSET_REGISTRY", filepath.Join("..", "..", "examples", "assets", "sources.example.json"))
	setMethodologyRoot(t)

	server, err := newServer()
	if err != nil {
		t.Fatal(err)
	}
	createMission := httptest.NewRecorder()
	server.Handler.ServeHTTP(createMission, httptest.NewRequest(
		http.MethodPost,
		"/v1/missions",
		bytes.NewBufferString(`{
			"missionId":"write-schedule-mission","projectId":"ai-os","title":"Governed write work",
			"policyRef":"developer-repair-v1","taskId":"task-studio","acceptance":["write remains governed"]
		}`),
	))
	if createMission.Code != http.StatusCreated {
		t.Fatalf("create Mission = %d, body = %s", createMission.Code, createMission.Body.String())
	}
	var missionValue struct {
		MethodPackRef string `json:"methodPackRef"`
	}
	if err := json.Unmarshal(createMission.Body.Bytes(), &missionValue); err != nil || missionValue.MethodPackRef == "" {
		t.Fatalf("decode Mission MethodPack = %v, body = %s", err, createMission.Body.String())
	}
	graph := fmt.Sprintf(`{
		"taskGraphId":"write-schedule-graph","missionId":"write-schedule-mission","version":1,"status":"active",
		"methodPackRef":%q,"createdAt":"2026-08-09T00:00:00Z",
		"tasks":[
			{
				"taskId":"write","role":"worker","status":"planned","dependsOn":[],"readOnly":false,
				"confirmationRequired":true,"timeoutSeconds":300,
				"resources":[{"kind":"workspace","mode":"exclusive"}],
				"capabilities":["host.example.write"],"acceptance":["effect evidence"]
			}
		]
	}`, missionValue.MethodPackRef)
	save := httptest.NewRecorder()
	server.Handler.ServeHTTP(save, httptest.NewRequest(
		http.MethodPut, "/v1/taskgraphs/write-schedule-graph", bytes.NewBufferString(graph),
	))
	if save.Code != http.StatusOK {
		t.Fatalf("save write TaskGraph = %d, body = %s", save.Code, save.Body.String())
	}
	unconfirmedSchedule := httptest.NewRecorder()
	server.Handler.ServeHTTP(unconfirmedSchedule, httptest.NewRequest(
		http.MethodPost, "/v1/taskgraphs/write-schedule-graph/schedule", nil,
	))
	if unconfirmedSchedule.Code != http.StatusConflict ||
		!bytes.Contains(unconfirmedSchedule.Body.Bytes(), []byte(`"code":"WRITE_TASK_REQUIRES_SCHEDULE_CONFIRMATION"`)) {
		t.Fatalf("unconfirmed write schedule = %d, body = %s", unconfirmedSchedule.Code, unconfirmedSchedule.Body.String())
	}
	schedule := httptest.NewRecorder()
	server.Handler.ServeHTTP(schedule, httptest.NewRequest(
		http.MethodPost, "/v1/taskgraphs/write-schedule-graph/schedule-confirm",
		bytes.NewBufferString(`{"confirmed":true}`),
	))
	if schedule.Code != http.StatusCreated ||
		!bytes.Contains(schedule.Body.Bytes(), []byte(`"writeEligible":true`)) {
		t.Fatalf("confirmed write schedule = %d, body = %s", schedule.Code, schedule.Body.String())
	}
	claim := httptest.NewRecorder()
	server.Handler.ServeHTTP(claim, httptest.NewRequest(
		http.MethodPost,
		"/v1/scheduler/claims",
		bytes.NewBufferString(`{
			"missionId":"write-schedule-mission","taskGraphId":"write-schedule-graph",
			"taskRunId":"write-scheduled-run","workerRef":"write-worker","hostRef":"write-host",
			"leaseId":"write-scheduler-lease","leaseTtlSeconds":60,"inputSnapshotRef":"snapshot://write"
		}`),
	))
	if claim.Code != http.StatusCreated ||
		!bytes.Contains(claim.Body.Bytes(), []byte(`"writeEligible":true`)) ||
		!bytes.Contains(claim.Body.Bytes(), []byte(`"status":"leased"`)) {
		t.Fatalf("claim write task = %d, body = %s", claim.Code, claim.Body.String())
	}
	start := httptest.NewRecorder()
	server.Handler.ServeHTTP(start, httptest.NewRequest(http.MethodPost, "/v1/task-runs/write-scheduled-run/start", nil))
	if start.Code != http.StatusConflict || !bytes.Contains(start.Body.Bytes(), []byte(`"code":"APPROVAL_REQUIRED"`)) {
		t.Fatalf("unapproved write start = %d, body = %s", start.Code, start.Body.String())
	}
	approval := httptest.NewRecorder()
	server.Handler.ServeHTTP(approval, httptest.NewRequest(
		http.MethodPost,
		"/v1/task-runs/write-scheduled-run/approvals",
		bytes.NewBufferString(`{
			"approvalId":"write-scheduled-approval","riskReason":"declared write capability",
			"expiresAt":"2099-01-01T00:00:00Z"
		}`),
	))
	if approval.Code != http.StatusCreated {
		t.Fatalf("request write approval = %d, body = %s", approval.Code, approval.Body.String())
	}
	decision := httptest.NewRecorder()
	server.Handler.ServeHTTP(decision, httptest.NewRequest(
		http.MethodPost,
		"/v1/approvals/write-scheduled-approval/decisions",
		bytes.NewBufferString(`{
			"status":"approved","approverRef":"reviewer-1",
			"decisionEvidenceRef":"evidence://write-scheduled-approval"
		}`),
	))
	if decision.Code != http.StatusOK {
		t.Fatalf("approve write task = %d, body = %s", decision.Code, decision.Body.String())
	}
	start = httptest.NewRecorder()
	server.Handler.ServeHTTP(start, httptest.NewRequest(http.MethodPost, "/v1/task-runs/write-scheduled-run/start", nil))
	if start.Code != http.StatusConflict ||
		!bytes.Contains(start.Body.Bytes(), []byte(`"code":"WRITE_TASK_RESOURCE_LEASE_REQUIRED"`)) {
		t.Fatalf("unleased write start = %d, body = %s", start.Code, start.Body.String())
	}
	resourceLease := httptest.NewRecorder()
	server.Handler.ServeHTTP(resourceLease, httptest.NewRequest(
		http.MethodPost,
		"/v1/task-runs/write-scheduled-run/leases",
		bytes.NewBufferString(`{
			"leaseId":"write-resource-lease","resource":{"kind":"workspace","reference":"kernel-repo"},
			"mode":"exclusive","expiresAt":"2099-01-01T00:00:00Z"
		}`),
	))
	if resourceLease.Code != http.StatusCreated {
		t.Fatalf("acquire write resource lease = %d, body = %s", resourceLease.Code, resourceLease.Body.String())
	}
	start = httptest.NewRecorder()
	server.Handler.ServeHTTP(start, httptest.NewRequest(http.MethodPost, "/v1/task-runs/write-scheduled-run/start", nil))
	if start.Code != http.StatusOK || !bytes.Contains(start.Body.Bytes(), []byte(`"status":"executing"`)) {
		t.Fatalf("leased approved write start = %d, body = %s", start.Code, start.Body.String())
	}
	pause := httptest.NewRecorder()
	server.Handler.ServeHTTP(pause, httptest.NewRequest(
		http.MethodPost, "/v1/task-runs/write-scheduled-run/pause", nil,
	))
	if pause.Code != http.StatusAccepted || !bytes.Contains(pause.Body.Bytes(), []byte(`"pauseRequestedAt"`)) {
		t.Fatalf("request write pause = %d, body = %s", pause.Code, pause.Body.String())
	}
	executionContext := httptest.NewRecorder()
	server.Handler.ServeHTTP(executionContext, httptest.NewRequest(
		http.MethodGet, "/v1/task-runs/write-scheduled-run/execution-context", nil,
	))
	if executionContext.Code != http.StatusOK ||
		!bytes.Contains(executionContext.Body.Bytes(), []byte(`"pauseRequestedAt"`)) {
		t.Fatalf("paused execution context = %d, body = %s", executionContext.Code, executionContext.Body.String())
	}
	acknowledgePause := httptest.NewRecorder()
	server.Handler.ServeHTTP(acknowledgePause, httptest.NewRequest(
		http.MethodPost,
		"/v1/task-runs/write-scheduled-run/checkpoints",
		bytes.NewBufferString(`{
			"checkpointId":"write-pause-checkpoint","sequence":1,"status":"paused",
			"inputSnapshotRef":"snapshot://write","stateRef":"state://write-pause"
		}`),
	))
	if acknowledgePause.Code != http.StatusCreated ||
		!bytes.Contains(acknowledgePause.Body.Bytes(), []byte(`"status":"paused"`)) {
		t.Fatalf("acknowledge write pause = %d, body = %s", acknowledgePause.Code, acknowledgePause.Body.String())
	}
	scheduled := httptest.NewRecorder()
	server.Handler.ServeHTTP(scheduled, httptest.NewRequest(
		http.MethodGet, "/v1/missions/write-schedule-mission/scheduled-tasks", nil,
	))
	if scheduled.Code != http.StatusOK || !bytes.Contains(scheduled.Body.Bytes(), []byte(`"status":"paused"`)) {
		t.Fatalf("paused scheduler state = %d, body = %s", scheduled.Code, scheduled.Body.String())
	}
	cancel := httptest.NewRecorder()
	server.Handler.ServeHTTP(cancel, httptest.NewRequest(
		http.MethodPost, "/v1/task-runs/write-scheduled-run/cancel", nil,
	))
	if cancel.Code != http.StatusAccepted || !bytes.Contains(cancel.Body.Bytes(), []byte(`"cancelRequestedAt"`)) {
		t.Fatalf("request write cancellation = %d, body = %s", cancel.Code, cancel.Body.String())
	}
	cancelContext := httptest.NewRecorder()
	server.Handler.ServeHTTP(cancelContext, httptest.NewRequest(
		http.MethodGet, "/v1/task-runs/write-scheduled-run/execution-context", nil,
	))
	if cancelContext.Code != http.StatusOK ||
		!bytes.Contains(cancelContext.Body.Bytes(), []byte(`"cancelRequestedAt"`)) {
		t.Fatalf("cancellation execution context = %d, body = %s", cancelContext.Code, cancelContext.Body.String())
	}
	acknowledgeCancellation := httptest.NewRecorder()
	server.Handler.ServeHTTP(acknowledgeCancellation, httptest.NewRequest(
		http.MethodPost,
		"/v1/task-runs/write-scheduled-run/checkpoints",
		bytes.NewBufferString(`{
			"checkpointId":"write-cancel-checkpoint","sequence":2,"status":"cancelled",
			"inputSnapshotRef":"snapshot://write","stateRef":"state://write-cancel"
		}`),
	))
	if acknowledgeCancellation.Code != http.StatusCreated ||
		!bytes.Contains(acknowledgeCancellation.Body.Bytes(), []byte(`"status":"cancelled"`)) {
		t.Fatalf("acknowledge write cancellation = %d, body = %s", acknowledgeCancellation.Code, acknowledgeCancellation.Body.String())
	}
	cancelled := httptest.NewRecorder()
	server.Handler.ServeHTTP(cancelled, httptest.NewRequest(
		http.MethodGet, "/v1/task-runs/write-scheduled-run", nil,
	))
	if cancelled.Code != http.StatusOK ||
		!bytes.Contains(cancelled.Body.Bytes(), []byte(`"status":"cancelled"`)) ||
		!bytes.Contains(cancelled.Body.Bytes(), []byte(`"cancelAcknowledgedAt"`)) {
		t.Fatalf("cancelled TaskRun = %d, body = %s", cancelled.Code, cancelled.Body.String())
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
	if statusResponse.Code != http.StatusOK || !bytes.Contains(statusResponse.Body.Bytes(), []byte(`"contractVersion":"0.8.0"`)) {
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
	// The policy completeness gate requires every registered command. With no
	// bridge credentials the active set is demo.echo plus the seven always-
	// registered AI-OS workspace commands.
	if err := os.WriteFile(policyPath, []byte(`{
		"commands":{
			"demo.echo":{"requiredRoles":["developer"],"rateLimit":1,"rateWindowSeconds":60},
			"doubao.capabilities.read":{"requiredRoles":["developer"]},
			"aios.runtime.ready.read":{"requiredRoles":["aios_reader"]},
			"aios.chat-capabilities.read":{"requiredRoles":["aios_reader"]},
			"aios.workspace.projects.list":{"requiredRoles":["aios_reader"]},
			"aios.workspace.project.files.list":{"requiredRoles":["aios_reader"]},
			"aios.workspace.conversations.list":{"requiredRoles":["aios_reader"]},
			"aios.workspace.project.create":{"requiredRoles":["aios_operator"],"confirmationRequired":true},
			"aios.workspace.conversation.create":{"requiredRoles":["aios_operator"],"confirmationRequired":true},
			"aios.workspace.project.delete":{"requiredRoles":["aios_operator"],"confirmationRequired":true},
			"aios.workspace.conversation.delete":{"requiredRoles":["aios_operator"],"confirmationRequired":true}
		}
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
