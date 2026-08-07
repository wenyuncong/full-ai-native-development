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

	"github.com/ai-development-kernel/ai-development-kernel/assets"
	"github.com/ai-development-kernel/ai-development-kernel/audit"
	"github.com/ai-development-kernel/ai-development-kernel/auth"
	aiospython "github.com/ai-development-kernel/ai-development-kernel/bridges/ai-os-python"
	gerpjava "github.com/ai-development-kernel/ai-development-kernel/bridges/gerp-java"
	oademo "github.com/ai-development-kernel/ai-development-kernel/bridges/oa-demo"
	standalonesaas "github.com/ai-development-kernel/ai-development-kernel/bridges/standalone-saas"
	"github.com/ai-development-kernel/ai-development-kernel/console"
	"github.com/ai-development-kernel/ai-development-kernel/kernel/gateway"
	"github.com/ai-development-kernel/ai-development-kernel/kernel/host"
	"github.com/ai-development-kernel/ai-development-kernel/kernel/workflow"
	"github.com/ai-development-kernel/ai-development-kernel/policy"
	"github.com/ai-development-kernel/ai-development-kernel/projectmodel"
	"github.com/ai-development-kernel/ai-development-kernel/ratelimit"
	"github.com/ai-development-kernel/ai-development-kernel/taskcontext"
	"github.com/ai-development-kernel/ai-development-kernel/webhook"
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
		{
			ID:           "ai-os-safe-action",
			Enabled:      false,
			Reason:       "AI-OS base URL or bridge token is not configured",
			Capabilities: []string{aiospython.AgentRunSafeCommand},
		},
		{
			ID:           "oa-demo",
			Enabled:      false,
			Reason:       "OA demo base URL is not configured",
			Capabilities: []string{oademo.LeaveRequestReadCommand, oademo.LeaveRequestCreateCommand, oademo.LeaveRequestDecisionCommand},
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
	if target, enabled, err := aiosSafeActionTargetFromEnvironment(); err != nil {
		log.Printf("AI-OS safe-action bridge disabled: %v", err)
		bridges[2].Reason = err.Error()
	} else if enabled {
		targets[aiospython.AgentRunSafeCommand] = target
		requirements[aiospython.AgentRunSafeCommand] = policy.Requirement{
			RequiredRoles: []string{"aios_operator"},
		}
		bridges[2].Enabled = true
		bridges[2].Reason = "AI-OS base URL and bridge token are configured"
		log.Printf("AI-OS safe-action bridge enabled")
	}
	if target, enabled, err := standaloneSaaSTargetFromEnvironment(); err != nil {
		return nil, err
	} else if enabled {
		targets[standalonesaas.WorkspaceStatusReadCommand] = target
		requirements[standalonesaas.WorkspaceStatusReadCommand] = policy.Requirement{
			RequiredRoles: []string{"developer"},
		}
		log.Printf("Standalone SaaS workspace status adapter enabled")
	}
	if oaTargets, enabled, err := oaDemoTargetsFromEnvironment(); err != nil {
		log.Printf("OA demo bridge disabled: %v", err)
		bridges[3].Reason = err.Error()
	} else if enabled {
		for command, target := range oaTargets {
			targets[command] = target
		}
		requirements[oademo.LeaveRequestReadCommand] = policy.Requirement{RequiredRoles: []string{"employee"}}
		requirements[oademo.LeaveRequestCreateCommand] = policy.Requirement{RequiredRoles: []string{"employee"}, ConfirmationNeeded: true}
		requirements[oademo.LeaveRequestDecisionCommand] = policy.Requirement{RequiredRoles: []string{"approver"}, ConfirmationNeeded: true}
		bridges[3].Enabled = true
		bridges[3].Reason = "OA demo base URL is configured"
		log.Printf("OA demo bridge enabled")
	}
	requirements, err = policyRequirementsFromEnvironment(requirements, targets)
	if err != nil {
		return nil, err
	}
	if err := validateActiveHostCapabilities(hostRegistry, targets, requirements); err != nil {
		return nil, err
	}
	store, err := audit.NewPersistentStoreWithOptions(auditPathFromEnvironment(), audit.Options{
		HMACSecret: strings.TrimSpace(os.Getenv("AI_KERNEL_AUDIT_HMAC_SECRET")),
		AnchorPath: auditAnchorPathFromEnvironment(),
	})
	if err != nil {
		return nil, err
	}
	authenticator, err := auth.NewFromEnvironment()
	if err != nil {
		return nil, err
	}
	service := gateway.NewService(
		policy.NewEngine(requirements),
		store,
		targets,
	)
	service.SetRateLimiter(ratelimit.New())
	if dispatcher, enabled, err := webhookFromEnvironment(); err != nil {
		return nil, err
	} else if enabled {
		service.SetObserver(dispatcher.Dispatch)
	}
	workflowExecutor := workflow.NewExecutor(service)
	hosts := hostStatuses(hostRegistry, targets, requirements)
	projectMapPath := projectMapPathFromEnvironment()
	assetRegistryPath := assetRegistryPathFromEnvironment()
	taskContextCatalog, taskContextCatalogErr := assetCatalog(assetRegistryPath)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(writer http.ResponseWriter, _ *http.Request) {
		writeJSON(writer, http.StatusOK, map[string]string{"status": "ok"})
	})
	protected := func(handler http.HandlerFunc) http.HandlerFunc {
		return auth.Require(authenticator, handler, writeAuthenticationError)
	}
	mux.HandleFunc("GET /v1/capabilities", protected(func(writer http.ResponseWriter, _ *http.Request) {
		writeJSON(writer, http.StatusOK, map[string]any{"items": service.Capabilities()})
	}))
	mux.HandleFunc("GET /v1/hosts", protected(func(writer http.ResponseWriter, _ *http.Request) {
		writeJSON(writer, http.StatusOK, map[string]any{"items": hosts})
	}))
	mux.HandleFunc("GET /v1/audit/chain", protected(func(writer http.ResponseWriter, _ *http.Request) {
		writeJSON(writer, http.StatusOK, store.ChainStatus())
	}))
	mux.HandleFunc("GET /v1/governance/status", protected(func(writer http.ResponseWriter, _ *http.Request) {
		writeJSON(writer, http.StatusOK, map[string]any{
			"contractVersion":  "0.3.0",
			"auditStore":       auditPathFromEnvironment(),
			"auditChain":       store.ChainStatus(),
			"capabilities":     service.Capabilities(),
			"hosts":            hosts,
			"bridges":          bridges,
			"commandTimeoutMs": commandTimeoutFromEnvironment().Milliseconds(),
			"authentication":   authenticator.Status(),
			"policyFile":       strings.TrimSpace(os.Getenv("AI_KERNEL_POLICY_FILE")),
			"assetRegistry":    assetRegistryPath,
			"idempotency": map[string]any{
				"mode":        "persistent-local-jsonl",
				"distributed": false,
			},
		})
	}))
	mux.HandleFunc("GET /v1/project-map", protected(func(writer http.ResponseWriter, _ *http.Request) {
		snapshot, err := projectmodel.SnapshotFor(projectMapPath)
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse(
				"PROJECT_MAP_UNAVAILABLE", err.Error(), false, "project_model",
			))
			return
		}
		writeJSON(writer, http.StatusOK, snapshot)
	}))
	mux.HandleFunc("GET /v1/project-map/context", protected(func(writer http.ResponseWriter, _ *http.Request) {
		snapshot, err := projectmodel.SnapshotFor(projectMapPath)
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse(
				"PROJECT_MAP_UNAVAILABLE", err.Error(), false, "project_model",
			))
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{
			"project": snapshot.Map,
			"git":     snapshot.Git,
			"executionContract": map[string]any{
				"requiredOrder": []string{"scope", "truth", "capability", "change", "verification", "git_evidence"},
				"rules": []string{
					"Do not create a second business truth.",
					"Keep changes inside declared task scope.",
					"Verify the declared acceptance before claiming completion.",
					"Record the exact Git and runtime evidence.",
				},
			},
		})
	}))
	mux.HandleFunc("GET /v1/assets/sources", protected(func(writer http.ResponseWriter, _ *http.Request) {
		catalog, err := assetCatalog(assetRegistryPath)
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse(
				"ASSET_REGISTRY_UNAVAILABLE", err.Error(), false, "configuration",
			))
			return
		}
		writeJSON(writer, http.StatusOK, catalog.Metadata())
	}))
	mux.HandleFunc("POST /v1/assets/context", protected(func(writer http.ResponseWriter, request *http.Request) {
		defer request.Body.Close()
		var input assets.ContextRequest
		decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&input); err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse(
				"INVALID_ASSET_CONTEXT", "invalid asset context request", false, "validation",
			))
			return
		}
		catalog, err := assetCatalog(assetRegistryPath)
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse(
				"ASSET_REGISTRY_UNAVAILABLE", err.Error(), false, "configuration",
			))
			return
		}
		writeJSON(writer, http.StatusOK, assets.ResolveCatalog(catalog, input))
	}))
	mux.HandleFunc("POST /v1/tasks/context", protected(func(writer http.ResponseWriter, request *http.Request) {
		defer request.Body.Close()
		var input taskcontext.Request
		decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&input); err != nil || input.Validate() != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse(
				"INVALID_TASK_CONTEXT", "taskId is required and request fields must be valid", false, "validation",
			))
			return
		}
		if taskContextCatalogErr != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse(
				"ASSET_REGISTRY_UNAVAILABLE", taskContextCatalogErr.Error(), false, "configuration",
			))
			return
		}
		result, err := taskcontext.BuildWithCatalog(projectMapPath, assetRegistryPath, taskContextCatalog, input)
		if errors.Is(err, taskcontext.ErrTaskNotFound) {
			writeJSON(writer, http.StatusBadRequest, errorResponse(
				"INVALID_TASK_CONTEXT", err.Error(), false, "validation",
			))
			return
		}
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse(
				"TASK_CONTEXT_UNAVAILABLE", err.Error(), false, "configuration",
			))
			return
		}
		commands := taskcontext.HostCommands(result.Capabilities)
		manifest, err := taskContextManifest(hostRegistry, commands)
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse(
				"INVALID_TASK_CONTEXT", err.Error(), false, "validation",
			))
			return
		}
		chain := store.ChainStatus()
		runtime := taskcontext.BuildRuntime(manifest, commands, taskcontext.RuntimeInput{
			Gateway:   gatewayURLFor(request),
			CheckedAt: time.Now().UTC(),
			Healthy:   true,
			Hosts:     taskContextHostStatuses(hosts),
			AuditChain: &taskcontext.AuditChain{
				Enabled:       chain.Enabled,
				Valid:         chain.Valid,
				Records:       chain.Records,
				LegacyRecords: chain.LegacyRecords,
				LatestHash:    chain.LatestHash,
				Failure:       chain.Failure,
			},
		})
		result.Runtime = &runtime
		writeJSON(writer, http.StatusOK, result)
	}))
	mux.HandleFunc("POST /v1/commands/execute", protected(func(writer http.ResponseWriter, request *http.Request) {
		defer request.Body.Close()
		var envelope gateway.Envelope
		decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&envelope); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]string{"error": "invalid command envelope"})
			return
		}
		if err := authenticateEnvelope(request, authenticator, &envelope); err != nil {
			writeAuthenticationError(writer, err)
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
	}))
	mux.HandleFunc("POST /v1/workflows/execute", protected(func(writer http.ResponseWriter, request *http.Request) {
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
		if err := authenticateWorkflow(request, authenticator, &workflowRequest); err != nil {
			writeAuthenticationError(writer, err)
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
	}))
	mux.HandleFunc("POST /mcp", protected(func(writer http.ResponseWriter, request *http.Request) {
		handleMCP(writer, request, service, workflowExecutor, authenticator, hosts)
	}))
	mux.HandleFunc("GET /v1/audit/", protected(func(writer http.ResponseWriter, request *http.Request) {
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
	}))
	mux.HandleFunc("GET /v1/audit", protected(func(writer http.ResponseWriter, request *http.Request) {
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
	}))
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

func policyRequirementsFromEnvironment(
	defaults map[string]policy.Requirement,
	targets map[string]gateway.Target,
) (map[string]policy.Requirement, error) {
	path := strings.TrimSpace(os.Getenv("AI_KERNEL_POLICY_FILE"))
	if path == "" {
		return defaults, nil
	}
	loaded, err := policy.LoadFile(path)
	if err != nil {
		return nil, fmt.Errorf("load policy file: %w", err)
	}
	for command := range loaded {
		if _, found := targets[command]; !found {
			return nil, fmt.Errorf("policy file declares inactive command %q", command)
		}
	}
	for command := range targets {
		if _, found := loaded[command]; !found {
			return nil, fmt.Errorf("policy file omits active command %q", command)
		}
	}
	return loaded, nil
}

func webhookFromEnvironment() (*webhook.Dispatcher, bool, error) {
	endpoint := strings.TrimSpace(os.Getenv("AI_KERNEL_WEBHOOK_URL"))
	secret := strings.TrimSpace(os.Getenv("AI_KERNEL_WEBHOOK_HMAC_SECRET"))
	if endpoint == "" && secret == "" {
		return nil, false, nil
	}
	if endpoint == "" || secret == "" {
		return nil, false, errors.New("AI_KERNEL_WEBHOOK_URL and AI_KERNEL_WEBHOOK_HMAC_SECRET must both be set")
	}
	dispatcher, err := webhook.New(endpoint, secret)
	if err != nil {
		return nil, false, err
	}
	return dispatcher, true, nil
}

func authenticateEnvelope(request *http.Request, authenticator auth.Authenticator, envelope *gateway.Envelope) error {
	actor, err := authenticator.Authenticate(request)
	if err != nil {
		return err
	}
	if !authenticator.Status().IdentityVerified {
		return nil
	}
	if envelope.Actor.Subject != "" &&
		(envelope.Actor.Subject != actor.Subject || envelope.Actor.TenantID != actor.TenantID) {
		return errors.New("request actor does not match authenticated identity")
	}
	envelope.Actor = actor
	return nil
}

func authenticateWorkflow(request *http.Request, authenticator auth.Authenticator, workflowRequest *workflow.Request) error {
	actor, err := authenticator.Authenticate(request)
	if err != nil {
		return err
	}
	if !authenticator.Status().IdentityVerified {
		return nil
	}
	if workflowRequest.Actor.Subject != "" &&
		(workflowRequest.Actor.Subject != actor.Subject || workflowRequest.Actor.TenantID != actor.TenantID) {
		return errors.New("request actor does not match authenticated identity")
	}
	workflowRequest.Actor = actor
	return nil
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

func aiosSafeActionTargetFromEnvironment() (gateway.Target, bool, error) {
	baseURL := strings.TrimSpace(os.Getenv("AI_KERNEL_AIOS_BASE_URL"))
	bridgeToken := strings.TrimSpace(os.Getenv("AI_KERNEL_AIOS_BRIDGE_TOKEN"))
	if baseURL == "" && bridgeToken == "" {
		return nil, false, nil
	}
	if baseURL == "" || bridgeToken == "" {
		return nil, false, errors.New(
			"AI_KERNEL_AIOS_BASE_URL and AI_KERNEL_AIOS_BRIDGE_TOKEN must both be set for aios.agent.run.safe",
		)
	}
	target, err := aiospython.NewAgentSafeActionTarget(aiospython.AgentSafeActionTargetConfig{
		BaseURL:     baseURL,
		BridgeToken: bridgeToken,
	})
	if err != nil {
		return nil, false, err
	}
	return target, true, nil
}

func standaloneSaaSTargetFromEnvironment() (gateway.Target, bool, error) {
	root := strings.TrimSpace(os.Getenv("AI_KERNEL_STANDALONE_SAAS_ROOT"))
	if root == "" {
		return nil, false, nil
	}
	target, err := standalonesaas.NewWorkspaceStatusTarget(root)
	if err != nil {
		return nil, false, err
	}
	return target, true, nil
}

func oaDemoTargetsFromEnvironment() (map[string]gateway.Target, bool, error) {
	baseURL := strings.TrimSpace(os.Getenv("AI_KERNEL_OA_DEMO_BASE_URL"))
	if baseURL == "" {
		return nil, false, nil
	}
	result := make(map[string]gateway.Target, 3)
	for _, command := range []string{
		oademo.LeaveRequestReadCommand,
		oademo.LeaveRequestCreateCommand,
		oademo.LeaveRequestDecisionCommand,
	} {
		target, err := oademo.NewTarget(oademo.TargetConfig{BaseURL: baseURL}, command)
		if err != nil {
			return nil, false, err
		}
		result[command] = target
	}
	return result, true, nil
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

func auditAnchorPathFromEnvironment() string {
	path := strings.TrimSpace(os.Getenv("AI_KERNEL_AUDIT_ANCHOR_PATH"))
	if path != "" {
		return path
	}
	return filepath.Join("data", "audit-anchors.jsonl")
}

func projectMapPathFromEnvironment() string {
	path := strings.TrimSpace(os.Getenv("AI_KERNEL_PROJECT_MAP"))
	if path != "" {
		return path
	}
	return filepath.Join("examples", "project-studio", "project-map.json")
}

func assetRegistryPathFromEnvironment() string {
	path := strings.TrimSpace(os.Getenv("AI_KERNEL_ASSET_REGISTRY"))
	if path != "" {
		return path
	}
	return filepath.Join("examples", "assets", "sources.example.json")
}

func assetCatalog(path string) (assets.Catalog, error) {
	return assets.Inspect(path)
}

func taskContextManifest(registry *host.Registry, commands []string) (host.Manifest, error) {
	if len(commands) == 0 {
		return host.Manifest{}, nil
	}
	var hostID string
	for _, command := range commands {
		owner, found := registry.CapabilityOwner(command)
		if !found {
			return host.Manifest{}, fmt.Errorf("task command %q is not declared by an active Host manifest", command)
		}
		if hostID != "" && hostID != owner {
			return host.Manifest{}, errors.New("task commands belong to multiple Hosts; split the task before requesting a runtime context")
		}
		hostID = owner
	}
	for _, manifest := range registry.Manifests() {
		if manifest.HostID == hostID {
			return manifest, nil
		}
	}
	return host.Manifest{}, fmt.Errorf("Host %q is not available", hostID)
}

func taskContextHostStatuses(hosts []hostStatus) []taskcontext.HostStatus {
	result := make([]taskcontext.HostStatus, 0, len(hosts))
	for _, item := range hosts {
		status := taskcontext.HostStatus{HostID: item.HostID}
		for _, capability := range item.Capabilities {
			status.Capabilities = append(status.Capabilities, taskcontext.HostCapabilityStatus{
				Command:       capability.Command,
				Active:        capability.Active,
				Owner:         capability.Owner,
				RiskLevel:     capability.RiskLevel,
				PolicyAligned: capability.PolicyAligned,
			})
		}
		result = append(result, status)
	}
	return result
}

func gatewayURLFor(request *http.Request) string {
	scheme := "http"
	if forwarded := strings.TrimSpace(request.Header.Get("X-Forwarded-Proto")); forwarded != "" {
		scheme = strings.Split(forwarded, ",")[0]
	}
	if request.TLS != nil {
		scheme = "https"
	}
	return scheme + "://" + request.Host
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
	} else if errors.Is(err, gateway.ErrRateLimited) {
		status = http.StatusTooManyRequests
		code = "RATE_LIMITED"
		blockerKind = "rate_limit"
		retryable = true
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

func writeAuthenticationError(writer http.ResponseWriter, err error) {
	status := http.StatusForbidden
	code := "AUTHENTICATION_REJECTED"
	if errors.Is(err, auth.ErrUnauthorized) {
		status = http.StatusUnauthorized
		code = "AUTHENTICATION_REQUIRED"
	}
	writeJSON(writer, status, errorResponse(code, err.Error(), false, "identity"))
}

func writeJSON(writer http.ResponseWriter, status int, body any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(body)
}
