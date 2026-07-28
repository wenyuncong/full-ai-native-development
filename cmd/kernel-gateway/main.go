package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/audit"
	aiospython "github.com/ai-development-kernel/ai-development-kernel/bridges/ai-os-python"
	gerpjava "github.com/ai-development-kernel/ai-development-kernel/bridges/gerp-java"
	"github.com/ai-development-kernel/ai-development-kernel/console"
	"github.com/ai-development-kernel/ai-development-kernel/kernel/gateway"
	"github.com/ai-development-kernel/ai-development-kernel/kernel/host"
	"github.com/ai-development-kernel/ai-development-kernel/kernel/workflow"
	"github.com/ai-development-kernel/ai-development-kernel/policy"
)

type echoTarget struct{}

type bridgeStatus struct {
	ID           string   `json:"id"`
	Enabled      bool     `json:"enabled"`
	Reason       string   `json:"reason"`
	Capabilities []string `json:"capabilities"`
}

type hostCapabilityStatus struct {
	Command       string `json:"command"`
	Active        bool   `json:"active"`
	Owner         string `json:"owner"`
	RiskLevel     string `json:"riskLevel"`
	PolicyAligned bool   `json:"policyAligned"`
}

type hostStatus struct {
	HostID       string                 `json:"hostId"`
	Version      string                 `json:"version"`
	Capabilities []hostCapabilityStatus `json:"capabilities"`
}

func (echoTarget) Execute(_ context.Context, envelope gateway.Envelope) (gateway.TargetResult, error) {
	return gateway.TargetResult{
		Reference: "demo://echo/" + envelope.IdempotencyKey,
		Output: map[string]any{
			"message": envelope.Payload["message"],
			"traceId": envelope.TraceID,
		},
	}, nil
}

func main() {
	server, err := newServer()
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("AI Development Kernel gateway listening on http://127.0.0.1%s", server.Addr)
	log.Fatal(server.ListenAndServe())
}

func newServer() (*http.Server, error) {
	hostRegistry, err := hostRegistryFromEnvironment()
	if err != nil {
		return nil, err
	}
	targets := map[string]gateway.Target{"demo.echo": echoTarget{}}
	requirements := map[string]policy.Requirement{
		"demo.echo": {RequiredRoles: []string{"developer"}},
	}
	bridges := []bridgeStatus{
		{
			ID:           "gerp-java",
			Enabled:      false,
			Reason:       "delegated GERP authorization is not configured",
			Capabilities: []string{gerpjava.AccessProfileReadCommand, gerpjava.DocumentCapabilitiesReadCommand},
		},
		{
			ID:           "ai-os-python",
			Enabled:      false,
			Reason:       "AI-OS base URL is not configured",
			Capabilities: []string{aiospython.RuntimeReadyReadCommand, aiospython.ChatCapabilitiesReadCommand},
		},
	}
	if target, enabled, err := gerpAccessProfileTargetFromEnvironment(); err != nil {
		log.Printf("GERP access profile bridge disabled: %v", err)
		bridges[0].Reason = err.Error()
	} else if enabled {
		targets[gerpjava.AccessProfileReadCommand] = target
		documentTarget, err := gerpjava.NewDocumentCapabilitiesTarget(gerpjava.AccessProfileTargetConfig{
			BaseURL: target.(*gerpjava.AccessProfileTarget).BaseURL(),
			AuthorizationProvider: gerpjava.StaticAuthorizationProvider{
				Value: strings.TrimSpace(os.Getenv("AI_KERNEL_GERP_DELEGATED_BEARER_TOKEN")),
			},
		})
		if err != nil {
			return nil, err
		}
		requirements[gerpjava.AccessProfileReadCommand] = policy.Requirement{
			RequiredRoles: []string{"gerp_reader"},
		}
		targets[gerpjava.DocumentCapabilitiesReadCommand] = documentTarget
		requirements[gerpjava.DocumentCapabilitiesReadCommand] = policy.Requirement{
			RequiredRoles: []string{"gerp_reader"},
		}
		bridges[0].Enabled = true
		bridges[0].Reason = "delegated GERP authorization is configured"
		log.Printf("GERP access profile bridge enabled")
	}
	if target, enabled, err := aiosRuntimeReadyTargetFromEnvironment(); err != nil {
		log.Printf("AI-OS runtime readiness bridge disabled: %v", err)
		bridges[1].Reason = err.Error()
	} else if enabled {
		targets[aiospython.RuntimeReadyReadCommand] = target
		capabilityTarget, err := aiospython.NewChatCapabilitiesTarget(
			aiospython.RuntimeReadyTargetConfig{BaseURL: strings.TrimSpace(os.Getenv("AI_KERNEL_AIOS_BASE_URL"))},
		)
		if err != nil {
			return nil, err
		}
		requirements[aiospython.RuntimeReadyReadCommand] = policy.Requirement{
			RequiredRoles: []string{"aios_reader"},
		}
		targets[aiospython.ChatCapabilitiesReadCommand] = capabilityTarget
		requirements[aiospython.ChatCapabilitiesReadCommand] = policy.Requirement{
			RequiredRoles: []string{"aios_reader"},
		}
		bridges[1].Enabled = true
		bridges[1].Reason = "AI-OS base URL is configured"
		log.Printf("AI-OS runtime readiness bridge enabled")
	}
	if err := validateActiveHostCapabilities(hostRegistry, targets, requirements); err != nil {
		return nil, err
	}
	store, err := audit.NewPersistentStore(auditPathFromEnvironment())
	if err != nil {
		return nil, err
	}
	service := gateway.NewService(
		policy.NewEngine(requirements),
		store,
		targets,
	)
	workflowExecutor := workflow.NewExecutor(service)
	hosts := hostStatuses(hostRegistry, targets, requirements)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(writer http.ResponseWriter, _ *http.Request) {
		writeJSON(writer, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /v1/capabilities", func(writer http.ResponseWriter, _ *http.Request) {
		writeJSON(writer, http.StatusOK, map[string]any{"items": service.Capabilities()})
	})
	mux.HandleFunc("GET /v1/hosts", func(writer http.ResponseWriter, _ *http.Request) {
		writeJSON(writer, http.StatusOK, map[string]any{"items": hosts})
	})
	mux.HandleFunc("GET /v1/audit/chain", func(writer http.ResponseWriter, _ *http.Request) {
		writeJSON(writer, http.StatusOK, store.ChainStatus())
	})
	mux.HandleFunc("GET /v1/governance/status", func(writer http.ResponseWriter, _ *http.Request) {
		writeJSON(writer, http.StatusOK, map[string]any{
			"contractVersion":  "0.1.0",
			"auditStore":       auditPathFromEnvironment(),
			"auditChain":       store.ChainStatus(),
			"capabilities":     service.Capabilities(),
			"hosts":            hosts,
			"bridges":          bridges,
			"commandTimeoutMs": commandTimeoutFromEnvironment().Milliseconds(),
		})
	})
	mux.HandleFunc("POST /v1/commands/execute", func(writer http.ResponseWriter, request *http.Request) {
		defer request.Body.Close()
		var envelope gateway.Envelope
		decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&envelope); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]string{"error": "invalid command envelope"})
			return
		}
		commandContext, cancel := context.WithTimeout(request.Context(), commandTimeoutFromEnvironment())
		defer cancel()
		record, replayed, err := service.Execute(commandContext, envelope)
		if err != nil {
			writeGatewayError(writer, err)
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{
			"replayed": replayed,
			"evidence": record.Evidence,
			"result":   record.Result,
		})
	})
	mux.HandleFunc("POST /v1/workflows/execute", func(writer http.ResponseWriter, request *http.Request) {
		defer request.Body.Close()
		var workflowRequest workflow.Request
		decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&workflowRequest); err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse(
				"INVALID_WORKFLOW",
				"invalid workflow execution request",
				false,
				"validation",
			))
			return
		}
		commandContext, cancel := context.WithTimeout(request.Context(), commandTimeoutFromEnvironment())
		defer cancel()
		result, err := workflowExecutor.Execute(commandContext, workflowRequest)
		if err != nil {
			if errors.Is(err, workflow.ErrInvalidDefinition) ||
				strings.Contains(err.Error(), "workflow idempotency key") {
				writeJSON(writer, http.StatusBadRequest, errorResponse(
					"INVALID_WORKFLOW",
					err.Error(),
					false,
					"validation",
				))
				return
			}
			writeGatewayError(writer, err)
			return
		}
		writeJSON(writer, http.StatusOK, result)
	})
	mux.HandleFunc("GET /v1/audit/", func(writer http.ResponseWriter, request *http.Request) {
		executionID := strings.TrimPrefix(request.URL.Path, "/v1/audit/")
		record, err := service.FindAudit(executionID)
		if errors.Is(err, audit.ErrNotFound) {
			writeJSON(writer, http.StatusNotFound, errorResponse(
				"AUDIT_NOT_FOUND",
				"execution not found",
				false,
				"target",
			))
			return
		}
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse(
				"INTERNAL_ERROR",
				err.Error(),
				false,
				"internal",
			))
			return
		}
		writeJSON(writer, http.StatusOK, record)
	})
	mux.HandleFunc("GET /v1/audit", func(writer http.ResponseWriter, request *http.Request) {
		limit := 20
		if rawLimit := request.URL.Query().Get("limit"); rawLimit != "" {
			parsedLimit, err := strconv.Atoi(rawLimit)
			if err != nil || parsedLimit < 1 || parsedLimit > 100 {
				writeJSON(writer, http.StatusBadRequest, errorResponse(
					"INVALID_LIMIT",
					"limit must be an integer between 1 and 100",
					false,
					"validation",
				))
				return
			}
			limit = parsedLimit
		}
		writeJSON(writer, http.StatusOK, map[string]any{"items": service.ListAudit(limit)})
	})
	mux.Handle("GET /console/", http.StripPrefix("/console/", http.FileServer(http.FS(console.Files()))))
	mux.HandleFunc("GET /", func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/" {
			http.NotFound(writer, request)
			return
		}
		http.Redirect(writer, request, "/console/", http.StatusFound)
	})

	return &http.Server{
		Addr:              ":8088",
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}, nil
}

func gerpAccessProfileTargetFromEnvironment() (gateway.Target, bool, error) {
	baseURL := strings.TrimSpace(os.Getenv("AI_KERNEL_GERP_BASE_URL"))
	bearerToken := strings.TrimSpace(os.Getenv("AI_KERNEL_GERP_DELEGATED_BEARER_TOKEN"))
	if baseURL == "" && bearerToken == "" {
		return nil, false, nil
	}
	if baseURL == "" || bearerToken == "" {
		return nil, false, errors.New(
			"AI_KERNEL_GERP_BASE_URL and AI_KERNEL_GERP_DELEGATED_BEARER_TOKEN must both be set",
		)
	}
	target, err := gerpjava.NewAccessProfileTarget(gerpjava.AccessProfileTargetConfig{
		BaseURL: baseURL,
		AuthorizationProvider: gerpjava.StaticAuthorizationProvider{
			Value: bearerToken,
		},
	})
	if err != nil {
		return nil, false, err
	}
	return target, true, nil
}

func aiosRuntimeReadyTargetFromEnvironment() (gateway.Target, bool, error) {
	baseURL := strings.TrimSpace(os.Getenv("AI_KERNEL_AIOS_BASE_URL"))
	if baseURL == "" {
		return nil, false, nil
	}
	target, err := aiospython.NewRuntimeReadyTarget(aiospython.RuntimeReadyTargetConfig{BaseURL: baseURL})
	if err != nil {
		return nil, false, err
	}
	return target, true, nil
}

func hostRegistryFromEnvironment() (*host.Registry, error) {
	rawPaths := strings.TrimSpace(os.Getenv("AI_KERNEL_HOST_MANIFESTS"))
	if rawPaths == "" {
		return host.NewRegistry()
	}
	paths := strings.Split(rawPaths, string(os.PathListSeparator))
	registry, err := host.LoadFiles(paths)
	if err != nil {
		return nil, fmt.Errorf("load explicit host manifests: %w", err)
	}
	return registry, nil
}

func hostStatuses(
	registry *host.Registry,
	targets map[string]gateway.Target,
	requirements map[string]policy.Requirement,
) []hostStatus {
	manifests := registry.Manifests()
	result := make([]hostStatus, 0, len(manifests))
	for _, manifest := range manifests {
		status := hostStatus{
			HostID:       manifest.HostID,
			Version:      manifest.Version,
			Capabilities: make([]hostCapabilityStatus, 0, len(manifest.Capabilities)),
		}
		for _, capability := range manifest.Capabilities {
			_, active := targets[capability.Command]
			requirement, policyFound := requirements[capability.Command]
			status.Capabilities = append(status.Capabilities, hostCapabilityStatus{
				Command:   capability.Command,
				Active:    active,
				Owner:     manifest.HostID,
				RiskLevel: capability.RiskLevel,
				PolicyAligned: active && policyFound &&
					capability.ConfirmationRequired == requirement.ConfirmationNeeded &&
					sameRoles(capability.RequiredRoles, requirement.RequiredRoles),
			})
		}
		result = append(result, status)
	}
	return result
}

func validateActiveHostCapabilities(
	registry *host.Registry,
	targets map[string]gateway.Target,
	requirements map[string]policy.Requirement,
) error {
	for command := range targets {
		declared, owner, found := registry.Declared(command)
		if !found {
			continue
		}
		requirement, found := requirements[command]
		if !found {
			return fmt.Errorf("active host capability %q from %s has no policy requirement", command, owner)
		}
		if declared.ConfirmationRequired != requirement.ConfirmationNeeded ||
			!sameRoles(declared.RequiredRoles, requirement.RequiredRoles) {
			return fmt.Errorf(
				"active host capability %q from %s does not match runtime policy",
				command,
				owner,
			)
		}
	}
	return nil
}

func sameRoles(left []string, right []string) bool {
	leftCopy := append([]string(nil), left...)
	rightCopy := append([]string(nil), right...)
	slices.Sort(leftCopy)
	slices.Sort(rightCopy)
	return slices.Equal(leftCopy, rightCopy)
}

func auditPathFromEnvironment() string {
	path := strings.TrimSpace(os.Getenv("AI_KERNEL_AUDIT_PATH"))
	if path != "" {
		return path
	}
	return filepath.Join("data", "audit.jsonl")
}

func commandTimeoutFromEnvironment() time.Duration {
	const defaultTimeout = 15 * time.Second
	const maximumTimeout = 60 * time.Second
	rawSeconds := strings.TrimSpace(os.Getenv("AI_KERNEL_COMMAND_TIMEOUT_SECONDS"))
	if rawSeconds == "" {
		return defaultTimeout
	}
	seconds, err := strconv.Atoi(rawSeconds)
	if err != nil || seconds < 1 || seconds > int(maximumTimeout.Seconds()) {
		return defaultTimeout
	}
	return time.Duration(seconds) * time.Second
}

func errorResponse(code, message string, retryable bool, blockerKind string) map[string]any {
	return map[string]any{
		"code":      code,
		"message":   message,
		"retryable": retryable,
		"blocker": map[string]string{
			"kind":   blockerKind,
			"reason": message,
		},
	}
}

func writeGatewayError(writer http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	code := "INTERNAL_ERROR"
	blockerKind := "internal"
	retryable := false
	if errors.Is(err, gateway.ErrInvalidEnvelope) ||
		errors.Is(err, gateway.ErrInvalidIdempotencyKey) {
		status = http.StatusBadRequest
		code = "INVALID_ENVELOPE"
		blockerKind = "validation"
	} else if errors.Is(err, gateway.ErrDenied) ||
		errors.Is(err, gateway.ErrConfirmation) ||
		errors.Is(err, gateway.ErrNoTarget) {
		status = http.StatusForbidden
		code = "COMMAND_BLOCKED"
		blockerKind = "policy"
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, gateway.ErrTargetUnavailable) {
		status = http.StatusGatewayTimeout
		code = "TARGET_UNAVAILABLE"
		blockerKind = "target"
		retryable = true
	} else if errors.Is(err, gateway.ErrUpstreamRejected) {
		status = http.StatusBadGateway
		code = "UPSTREAM_REJECTED"
		blockerKind = "target"
	}
	writeJSON(writer, status, errorResponse(code, err.Error(), retryable, blockerKind))
}

func writeJSON(writer http.ResponseWriter, status int, body any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(body)
}
