package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	sdk "github.com/ai-development-kernel/ai-development-kernel/sdk/go"
	"github.com/ai-development-kernel/ai-development-kernel/taskcontext"
)

type server struct {
	root   string
	kernel kernelClient
}

type kernelClient interface {
	Governance(context.Context) (sdk.GovernanceStatus, error)
	AssetSources(context.Context) (sdk.AssetCatalog, error)
	TaskContext(context.Context, sdk.TaskContextRequest) (taskcontext.Package, error)
	ExecuteCommand(context.Context, sdk.CommandRequest) (sdk.CommandResponse, error)
}

func main() {
	root, err := demoRoot()
	if err != nil {
		log.Fatal(err)
	}
	kernelURL := strings.TrimSpace(os.Getenv("AI_KERNEL_URL"))
	if kernelURL == "" {
		kernelURL = "http://127.0.0.1:8088"
	}
	client, err := sdk.New(kernelURL)
	if err != nil {
		log.Fatal(err)
	}
	app := &server{root: root, kernel: client}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/status", app.status)
	mux.HandleFunc("GET /api/kernel-summary", app.kernelSummary)
	mux.HandleFunc("GET /api/task-summary", app.taskSummary)
	mux.HandleFunc("POST /api/verify", app.verify)
	mux.Handle("GET /", http.FileServer(http.Dir(filepath.Join(root, "frontend"))))
	listen := strings.TrimSpace(os.Getenv("DELIVERY_BOARD_ADDR"))
	if listen == "" {
		listen = "127.0.0.1:8090"
	}
	log.Printf("Delivery Board demo listening on http://%s", listen)
	log.Fatal((&http.Server{Addr: listen, Handler: mux, ReadHeaderTimeout: 5 * time.Second}).ListenAndServe())
}

func demoRoot() (string, error) {
	if configured := strings.TrimSpace(os.Getenv("DELIVERY_BOARD_ROOT")); configured != "" {
		return filepath.Abs(configured)
	}
	return filepath.Abs(filepath.Join("examples", "delivery-board"))
}

// demoTaskID 返回看板展示的任务 id：优先 DELIVERY_BOARD_TASK_ID，
// 否则读取 Project Map 中声明的第一个任务。
func demoTaskID(root string) string {
	if id := strings.TrimSpace(os.Getenv("DELIVERY_BOARD_TASK_ID")); id != "" {
		return id
	}
	content, err := os.ReadFile(filepath.Join(root, "project-map.json"))
	if err != nil {
		return ""
	}
	var projectMap struct {
		Tasks []struct {
			ID string `json:"id"`
		} `json:"tasks"`
	}
	if err := json.Unmarshal(content, &projectMap); err != nil {
		return ""
	}
	for _, task := range projectMap.Tasks {
		if id := strings.TrimSpace(task.ID); id != "" {
			return id
		}
	}
	return ""
}

func emptyTaskSummary(reason string) map[string]any {
	return map[string]any{
		"empty":        true,
		"reason":       reason,
		"task":         nil,
		"truths":       []map[string]string{},
		"capabilities": []map[string]string{},
		"sources":      map[string]any{"configured": 0, "available": 0, "unavailable": 0},
		"runtime":      map[string]any{"ready": false},
	}
}

func (s *server) status(writer http.ResponseWriter, _ *http.Request) {
	content, err := os.ReadFile(filepath.Join(s.root, "kernel-status.json"))
	if err != nil {
		writeError(writer, http.StatusServiceUnavailable, "PROJECT_STATUS_UNAVAILABLE", err)
		return
	}
	var payload map[string]any
	if err := json.Unmarshal(content, &payload); err != nil {
		writeError(writer, http.StatusInternalServerError, "PROJECT_STATUS_INVALID", err)
		return
	}
	writeJSON(writer, http.StatusOK, payload)
}

func (s *server) kernelSummary(writer http.ResponseWriter, request *http.Request) {
	governance, err := s.kernel.Governance(request.Context())
	if err != nil {
		writeError(writer, http.StatusBadGateway, "KERNEL_UNAVAILABLE", err)
		return
	}
	assets, err := s.kernel.AssetSources(request.Context())
	if err != nil {
		writeError(writer, http.StatusBadGateway, "KERNEL_ASSETS_UNAVAILABLE", err)
		return
	}
	sources := make([]map[string]any, 0, len(assets.Sources))
	for _, source := range assets.Sources {
		sources = append(sources, map[string]any{
			"id": source.ID, "owner": source.Owner, "available": source.Available,
			"commit": source.Fingerprint.Commit, "skills": len(source.Skills),
		})
	}
	writeJSON(writer, http.StatusOK, map[string]any{
		"contractVersion": governance.ContractVersion,
		"audit":           governance.AuditChain,
		"hosts":           governance.Hosts,
		"sources":         sources,
	})
}

func (s *server) taskSummary(writer http.ResponseWriter, request *http.Request) {
	taskID := demoTaskID(s.root)
	if taskID == "" {
		// 项目未声明任务且未配置 task id：明确空态，而非 502
		writeJSON(writer, http.StatusOK, emptyTaskSummary("未在 Project Map 中声明任务，且未设置 DELIVERY_BOARD_TASK_ID"))
		return
	}
	contextPackage, err := s.kernel.TaskContext(request.Context(), sdk.TaskContextRequest{TaskID: taskID})
	if err != nil {
		var apiErr *sdk.APIError
		if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusBadRequest {
			// 任务不在 Kernel Project Map 中：给出明确空态，而非 /api/task-summary 502
			writeJSON(writer, http.StatusOK, emptyTaskSummary(fmt.Sprintf("任务 %q 不在 Kernel Project Map 中", taskID)))
			return
		}
		writeError(writer, http.StatusBadGateway, "KERNEL_TASK_CONTEXT_UNAVAILABLE", err)
		return
	}
	truths := make([]map[string]string, 0, len(contextPackage.Truths))
	for _, truth := range contextPackage.Truths {
		truths = append(truths, map[string]string{
			"id": truth.ID, "name": truth.Name, "owner": truth.Owner, "kind": truth.Kind,
		})
	}
	capabilities := make([]map[string]string, 0, len(contextPackage.Capabilities))
	for _, capability := range contextPackage.Capabilities {
		capabilities = append(capabilities, map[string]string{
			"id": capability.ID, "name": capability.Name, "risk": capability.Risk,
		})
	}
	runtimeReady := false
	if contextPackage.Runtime != nil {
		runtimeReady = contextPackage.Runtime.Ready
	}
	writeJSON(writer, http.StatusOK, map[string]any{
		"task": map[string]any{
			"id": contextPackage.Task.ID, "title": contextPackage.Task.Title,
			"status": contextPackage.Task.Status, "scope": contextPackage.Task.Scope,
			"acceptance": contextPackage.Task.Acceptance,
		},
		"truths": truths, "capabilities": capabilities,
		"sources": map[string]any{
			"configured":  contextPackage.Sources.Configured,
			"available":   contextPackage.Sources.Available,
			"unavailable": contextPackage.Sources.Unavailable,
		},
		"runtime": map[string]any{"ready": runtimeReady},
	})
}

func (s *server) verify(writer http.ResponseWriter, request *http.Request) {
	if _, err := s.kernel.Governance(request.Context()); err != nil {
		writeError(writer, http.StatusBadGateway, "KERNEL_UNAVAILABLE", err)
		return
	}
	result, err := s.kernel.ExecuteCommand(request.Context(), sdk.CommandRequest{
		Command:        "example.workspace.status.read",
		IdempotencyKey: "delivery-board-" + randomID(),
		Actor:          sdk.Actor{Subject: "delivery-board.demo", TenantID: "local", Roles: []string{"developer"}},
		Payload:        map[string]any{},
		TraceID:        "delivery-board-" + randomID(),
	})
	if err != nil {
		writeError(writer, http.StatusBadGateway, "KERNEL_VERIFICATION_FAILED", err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"evidence": result.Evidence, "result": result.Result})
}

func randomID() string {
	bytes := make([]byte, 8)
	if _, err := rand.Read(bytes); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(bytes)
}

func writeError(writer http.ResponseWriter, status int, code string, err error) {
	message := "unknown error"
	if err != nil {
		message = err.Error()
	}
	writeJSON(writer, status, map[string]any{"code": code, "message": message})
}

func writeJSON(writer http.ResponseWriter, status int, payload any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}
