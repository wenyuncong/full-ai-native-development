package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	sdk "github.com/ai-development-kernel/ai-development-kernel/sdk/go"
)

type server struct {
	root   string
	kernel *sdk.Client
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
