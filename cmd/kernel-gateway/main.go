package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/assets"
	"github.com/ai-development-kernel/ai-development-kernel/audit"
	"github.com/ai-development-kernel/ai-development-kernel/auth"
	aiospython "github.com/ai-development-kernel/ai-development-kernel/bridges/ai-os-python"
	aiosworkspace "github.com/ai-development-kernel/ai-development-kernel/bridges/aios-workspace"
	doubaoark "github.com/ai-development-kernel/ai-development-kernel/bridges/doubao-ark"
	gerpjava "github.com/ai-development-kernel/ai-development-kernel/bridges/gerp-java"
	oademo "github.com/ai-development-kernel/ai-development-kernel/bridges/oa-demo"
	workbuddy "github.com/ai-development-kernel/ai-development-kernel/bridges/workbuddy"
	"github.com/ai-development-kernel/ai-development-kernel/console"
	consolespa "github.com/ai-development-kernel/ai-development-kernel/console-spa"
	"github.com/ai-development-kernel/ai-development-kernel/kernel/gateway"
	"github.com/ai-development-kernel/ai-development-kernel/kernel/host"
	"github.com/ai-development-kernel/ai-development-kernel/kernel/workflow"
	"github.com/ai-development-kernel/ai-development-kernel/methodpack"
	"github.com/ai-development-kernel/ai-development-kernel/mission"
	"github.com/ai-development-kernel/ai-development-kernel/planner"
	"github.com/ai-development-kernel/ai-development-kernel/policy"
	"github.com/ai-development-kernel/ai-development-kernel/projectmodel"
	"github.com/ai-development-kernel/ai-development-kernel/ratelimit"
	"github.com/ai-development-kernel/ai-development-kernel/review"
	"github.com/ai-development-kernel/ai-development-kernel/scheduler"
	"github.com/ai-development-kernel/ai-development-kernel/taskcontext"
	"github.com/ai-development-kernel/ai-development-kernel/taskgraph"
	"github.com/ai-development-kernel/ai-development-kernel/taskpack"
	"github.com/ai-development-kernel/ai-development-kernel/taskrun"
	"github.com/ai-development-kernel/ai-development-kernel/telemetry"
	"github.com/ai-development-kernel/ai-development-kernel/usermgmt"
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

type createMissionRequest struct {
	MissionID  string   `json:"missionId"`
	ProjectID  string   `json:"projectId"`
	Title      string   `json:"title"`
	Goal       string   `json:"goal"`
	PolicyRef  string   `json:"policyRef"`
	TaskID     string   `json:"taskId"`
	SkillIDs   []string `json:"skillIds"`
	Acceptance []string `json:"acceptance"`
}

type linkConversationRequest struct {
	ConversationLinkID string `json:"conversationLinkId"`
	Channel            string `json:"channel"`
	ConversationID     string `json:"conversationId"`
	ActorRef           string `json:"actorRef"`
}

type createTaskRunRequest struct {
	TaskRunID        string `json:"taskRunId"`
	MissionID        string `json:"missionId"`
	TaskGraphID      string `json:"taskGraphId"`
	TaskID           string `json:"taskId"`
	Attempt          int    `json:"attempt"`
	WorkerRef        string `json:"workerRef"`
	HostRef          string `json:"hostRef"`
	InputSnapshotRef string `json:"inputSnapshotRef"`
}

type checkpointRequest struct {
	CheckpointID     string   `json:"checkpointId"`
	Sequence         int      `json:"sequence"`
	Status           string   `json:"status"`
	InputSnapshotRef string   `json:"inputSnapshotRef"`
	StateRef         string   `json:"stateRef"`
	ArtifactRefs     []string `json:"artifactRefs"`
}

type approvalRequest struct {
	ApprovalID string    `json:"approvalId"`
	RiskReason string    `json:"riskReason"`
	ExpiresAt  time.Time `json:"expiresAt"`
}

type approvalDecisionRequest struct {
	Status              string `json:"status"`
	ApproverRef         string `json:"approverRef"`
	DecisionEvidenceRef string `json:"decisionEvidenceRef"`
}

type finishTaskRunRequest struct {
	Status string `json:"status"`
}

type effectReceiptRequest struct {
	EffectReceiptID      string `json:"effectReceiptId"`
	IdempotencyKey       string `json:"idempotencyKey"`
	Capability           string `json:"capability"`
	TargetReference      string `json:"targetReference"`
	Status               string `json:"status"`
	ResultHash           string `json:"resultHash"`
	ReconciliationTaskID string `json:"reconciliationTaskId"`
}

type reconcileEffectRequest struct {
	Status                    string `json:"status"`
	ReconcilerRef             string `json:"reconcilerRef"`
	ReconciliationEvidenceRef string `json:"reconciliationEvidenceRef"`
}

type compensationRequestInput struct {
	CompensationRequestID string `json:"compensationRequestId"`
	CompensationTaskRunID string `json:"compensationTaskRunId"`
	Reason                string `json:"reason"`
	RequestedBy           string `json:"requestedBy"`
	RequestEvidenceRef    string `json:"requestEvidenceRef"`
}

type compensationAcknowledgementRequest struct {
	WorkerRef                   string `json:"workerRef"`
	CompensationEffectReceiptID string `json:"compensationEffectReceiptId"`
	AcknowledgementEvidenceRef  string `json:"acknowledgementEvidenceRef"`
}

type acquireLeaseRequest struct {
	LeaseID   string                `json:"leaseId"`
	Resource  taskrun.LeaseResource `json:"resource"`
	Mode      string                `json:"mode"`
	ExpiresAt time.Time             `json:"expiresAt"`
}

type renewLeaseRequest struct {
	HolderRef string    `json:"holderRef"`
	ExpiresAt time.Time `json:"expiresAt"`
}

type releaseLeaseRequest struct {
	HolderRef string `json:"holderRef"`
}

type schedulerClaimRequest struct {
	MissionID        string `json:"missionId"`
	TaskGraphID      string `json:"taskGraphId"`
	TaskRunID        string `json:"taskRunId"`
	WorkerRef        string `json:"workerRef"`
	HostRef          string `json:"hostRef"`
	LeaseID          string `json:"leaseId"`
	LeaseTTLSeconds  int    `json:"leaseTtlSeconds"`
	InputSnapshotRef string `json:"inputSnapshotRef"`
}

type heartbeatRequest struct {
	WorkerRef       string `json:"workerRef"`
	LeaseID         string `json:"leaseId"`
	LeaseTTLSeconds int    `json:"leaseTtlSeconds"`
}

type schedulerFinishRequest struct {
	WorkerRef string `json:"workerRef"`
	Status    string `json:"status"`
}

type scheduleConfirmationRequest struct {
	Confirmed bool `json:"confirmed"`
}

type reviewDecisionRequest struct {
	ReviewDecisionID string        `json:"reviewDecisionId"`
	TargetTaskRunID  string        `json:"targetTaskRunId"`
	Status           string        `json:"status"`
	ReviewerRef      string        `json:"reviewerRef"`
	Reason           string        `json:"reason"`
	EvidenceBundle   review.Bundle `json:"evidenceBundle"`
}

type closureRecordRequest struct {
	ClosureRecordID  string `json:"closureRecordId"`
	ReviewDecisionID string `json:"reviewDecisionId"`
	IntegratorRef    string `json:"integratorRef"`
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

// reviewConfirmationGate adapts the review store's challenge gate to the
// gateway's ConfirmationGate interface.
type reviewConfirmationGate struct {
	store *review.Store
}

func (g reviewConfirmationGate) Approved(challengeID string) (bool, error) {
	return g.store.GateApproved(challengeID, time.Now().UTC())
}

func main() {
	checkCWD()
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
	if saasTargets, saasReqs, enabled, err := commercialStandaloneTargetsFromEnvironment(); err != nil {
		return nil, err
	} else if enabled {
		for command, target := range saasTargets {
			targets[command] = target
		}
		for command, req := range saasReqs {
			requirements[command] = req
		}
		log.Printf("Standalone SaaS bridge enabled (5 commands: workspace-status, tenant-info, subscription, quota, usage)")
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

	// --- Built-in default Agent adapters (WP0-1) ---
	// The three domestic agents are first-class built-in capabilities, not
	// optional plugins. Credentials come only from the process environment;
	// the on-disk config skeletons never contain secrets. Each adapter
	// degrades gracefully without credentials (read commands stay available,
	// governed submit/write commands disable), and startup never fails.
	builtIn := []bridgeStatus{
		{ID: "doubao-ark", Enabled: false, Reason: "not configured",
			Capabilities: []string{doubaoark.CapabilitiesReadCommand, doubaoark.ChatSubmitCommand}},
		{ID: "workbuddy", Enabled: false, Reason: "not configured",
			Capabilities: []string{workbuddy.SkillsReadCommand, workbuddy.SessionSubmitCommand, workbuddy.SessionsObserveCommand}},
		{ID: "ai-os-builtin", Enabled: false, Reason: "not configured",
			Capabilities: []string{aiospython.RuntimeReadyReadCommand, aiospython.ChatCapabilitiesReadCommand, aiospython.AgentRunSafeCommand}},
		{ID: "aios-workspace", Enabled: false, Reason: "not configured",
			Capabilities: []string{
				aiosworkspace.ProjectsListCommand, aiosworkspace.ProjectFilesListCommand, aiosworkspace.ConversationsListCommand,
				aiosworkspace.ProjectCreateCommand, aiosworkspace.ConversationCreateCommand,
				aiosworkspace.ProjectDeleteCommand, aiosworkspace.ConversationDeleteCommand,
			}},
	}
	mergeBuiltIn := func(adapterTargets map[string]gateway.Target, index int, reason string) {
		for command, target := range adapterTargets {
			if _, exists := targets[command]; !exists {
				targets[command] = target
			}
		}
		if reason == "" {
			builtIn[index].Enabled = true
			builtIn[index].Reason = "built-in adapter configured"
		} else {
			builtIn[index].Reason = reason
		}
	}
	setRequirement := func(command string, requirement policy.Requirement) {
		if _, exists := requirements[command]; !exists {
			requirements[command] = requirement
		}
	}

	doubaoTargets, doubaoReason, doubaoErr := doubaoark.RegisterTargets(doubaoark.AdapterConfig{
		BaseURL:      "https://ark.cn-beijing.volces.com/api/v3",
		APIKey:       strings.TrimSpace(os.Getenv("AI_KERNEL_DOUBAO_ARK_API_KEY")),
		DefaultModel: "doubao-seed-2-1-pro-260915",
	})
	if doubaoErr != nil {
		return nil, doubaoErr
	}
	mergeBuiltIn(doubaoTargets, 0, doubaoReason)

	workbuddyTargets, workbuddyReason, workbuddyErr := workbuddy.RegisterTargets(workbuddy.AdapterConfig{
		BaseURL:      strings.TrimSpace(os.Getenv("AI_KERNEL_WORKBUDDY_BASE_URL")),
		EnterpriseID: strings.TrimSpace(os.Getenv("AI_KERNEL_WORKBUDDY_ENTERPRISE_ID")),
		APIKey:       strings.TrimSpace(os.Getenv("AI_KERNEL_WORKBUDDY_API_KEY")),
	})
	if workbuddyErr != nil {
		return nil, workbuddyErr
	}
	mergeBuiltIn(workbuddyTargets, 1, workbuddyReason)

	aiosBuiltInTargets, aiosBuiltInReason, aiosBuiltInErr := aiospython.RegisterTargets(aiospython.AdapterConfig{
		BaseURL:     strings.TrimSpace(os.Getenv("AI_KERNEL_AIOS_BASE_URL")),
		BridgeToken: strings.TrimSpace(os.Getenv("AI_KERNEL_AIOS_BRIDGE_TOKEN")),
	})
	if aiosBuiltInErr != nil {
		return nil, aiosBuiltInErr
	}
	mergeBuiltIn(aiosBuiltInTargets, 2, aiosBuiltInReason)

	workspaceTargets, workspaceReason, workspaceErr := aiosworkspace.RegisterTargets(aiosworkspace.AdapterConfig{
		BaseURL: strings.TrimSpace(os.Getenv("AI_KERNEL_AIOS_BASE_URL")),
	})
	if workspaceErr != nil {
		return nil, workspaceErr
	}
	mergeBuiltIn(workspaceTargets, 3, workspaceReason)

	// Default policy requirements for the built-in adapters. The governed
	// AI-OS safe-action write path requires an external human confirmation.
	setRequirement(doubaoark.CapabilitiesReadCommand, policy.Requirement{RequiredRoles: []string{"developer"}})
	setRequirement(doubaoark.ChatSubmitCommand, policy.Requirement{RequiredRoles: []string{"developer"}})
	setRequirement(workbuddy.SkillsReadCommand, policy.Requirement{RequiredRoles: []string{"developer"}})
	setRequirement(workbuddy.SessionSubmitCommand, policy.Requirement{RequiredRoles: []string{"developer"}})
	setRequirement(workbuddy.SessionsObserveCommand, policy.Requirement{RequiredRoles: []string{"developer"}})
	setRequirement(aiospython.RuntimeReadyReadCommand, policy.Requirement{RequiredRoles: []string{"aios_reader"}})
	setRequirement(aiospython.ChatCapabilitiesReadCommand, policy.Requirement{RequiredRoles: []string{"aios_reader"}})
	setRequirement(aiospython.AgentRunSafeCommand, policy.Requirement{
		RequiredRoles: []string{"aios_operator"}, ConfirmationNeeded: true,
	})
	// AI-OS workspace CRUD: reads are L0 and open to the reader role; every
	// mutation and deletion is gated by the external human confirmation.
	setRequirement(aiosworkspace.ProjectsListCommand, policy.Requirement{RequiredRoles: []string{"aios_reader"}})
	setRequirement(aiosworkspace.ProjectFilesListCommand, policy.Requirement{RequiredRoles: []string{"aios_reader"}})
	setRequirement(aiosworkspace.ConversationsListCommand, policy.Requirement{RequiredRoles: []string{"aios_reader"}})
	setRequirement(aiosworkspace.ProjectCreateCommand, policy.Requirement{
		RequiredRoles: []string{"aios_operator"}, ConfirmationNeeded: true,
	})
	setRequirement(aiosworkspace.ConversationCreateCommand, policy.Requirement{
		RequiredRoles: []string{"aios_operator"}, ConfirmationNeeded: true,
	})
	setRequirement(aiosworkspace.ProjectDeleteCommand, policy.Requirement{
		RequiredRoles: []string{"aios_operator"}, ConfirmationNeeded: true,
	})
	setRequirement(aiosworkspace.ConversationDeleteCommand, policy.Requirement{
		RequiredRoles: []string{"aios_operator"}, ConfirmationNeeded: true,
	})
	bridges = append(bridges, builtIn...)

	requirements, err = policyRequirementsFromEnvironment(requirements, targets)
	if err != nil {
		return nil, err
	}
	if err := validateActiveHostCapabilities(hostRegistry, targets, requirements); err != nil {
		return nil, err
	}
	store, err := newAuditStoreFromEnvironment()
	if err != nil {
		return nil, err
	}
	var userService *usermgmt.Service
	var commercial *commercialContext
	var platformBootstrapped bool
	authMode := strings.ToLower(strings.TrimSpace(os.Getenv("AI_KERNEL_AUTH_MODE")))
	var authenticator auth.Authenticator
	if authMode == "local" {
		userStorePath := strings.TrimSpace(os.Getenv("AI_KERNEL_USER_STORE_PATH"))
		if userStorePath == "" {
			userStorePath = resolveKernelPath("data/users.json")
		}
		userStore, uerr := usermgmt.NewStore(userStorePath)
		if uerr != nil {
			return nil, uerr
		}
		userService = usermgmt.NewService(userStore)
		tenantID := strings.TrimSpace(os.Getenv("AI_KERNEL_AUTH_TENANT_ID"))
		if tenantID == "" {
			tenantID = "local"
		}
		authenticator = auth.NewLocalAuthenticator(userService, tenantID)
		log.Printf("Local user management auth enabled (store: %s)", userStorePath)
	} else {
		// commercialInitFromEnvironment handles both "saas" mode (saas build
		// wires the real service; OSS build returns an error) and every
		// other mode (returns nil authenticator, then fall through).
		commercialCtx, authn, bootstrapped, cerr := commercialInitFromEnvironment(authMode)
		if cerr != nil {
			return nil, cerr
		}
		if commercialCtx != nil {
			commercial = commercialCtx
			authenticator = authn
			platformBootstrapped = bootstrapped
		} else {
			authenticator, err = auth.NewFromEnvironment()
			if err != nil {
				return nil, err
			}
		}
	}
	service := gateway.NewService(
		policy.NewEngine(requirements),
		store,
		targets,
	)
	service.SetRateLimiter(ratelimit.New())
	idempotencyStore, idempotencyTTL, err := idempotencyStoreFromEnvironment()
	if err != nil {
		return nil, err
	}
	if idempotencyStore != nil {
		service.SetIdempotencyStore(idempotencyStore, idempotencyTTL)
	}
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
	missionStore, err := newMissionStoreFromEnvironment()
	if err != nil {
		return nil, fmt.Errorf("load mission store: %w", err)
	}
	taskGraphStore, err := newTaskGraphStoreFromEnvironment()
	if err != nil {
		return nil, fmt.Errorf("load task graph store: %w", err)
	}
	taskRunStore, err := newTaskRunStoreFromEnvironment()
	if err != nil {
		return nil, fmt.Errorf("load TaskRun store: %w", err)
	}
	schedulerStore, err := newSchedulerStoreFromEnvironment()
	if err != nil {
		return nil, fmt.Errorf("load scheduler store: %w", err)
	}
	if nodeID := schedulerNodeIDFromEnvironment(); nodeID != "" {
		if _, err := schedulerStore.ConfigureCoordinator(nodeID, schedulerCoordinatorTTLFromEnvironment(), time.Now().UTC()); err != nil {
			return nil, fmt.Errorf("acquire scheduler coordinator ownership: %w", err)
		}
	}
	methodPackStore, err := methodpack.NewPersistentStore(methodPackPathFromEnvironment())
	if err != nil {
		return nil, fmt.Errorf("load MethodPack store: %w", err)
	}
	reviewStore, err := newReviewStoreFromEnvironment()
	if err != nil {
		return nil, fmt.Errorf("load review store: %w", err)
	}
	taskPackStore, err := taskpack.NewPersistentStore(taskPackPathFromEnvironment())
	if err != nil {
		return nil, fmt.Errorf("load TaskPack store: %w", err)
	}

	// Enforce the external review protocol on the gateway execution path:
	// a confirmation-required command can only execute when its challenge is
	// a real, approved, unexpired decision held by the review store.
	service.SetConfirmationGate(reviewConfirmationGate{store: reviewStore})

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(writer http.ResponseWriter, _ *http.Request) {
		writeJSON(writer, http.StatusOK, map[string]string{"status": "ok"})
	})
	// Public: declares which in-app authentication modes this gateway actually
	// mounts, so the login page never posts to an unmounted route (HTTP 405).
	mux.HandleFunc("GET /v1/auth/capabilities", func(writer http.ResponseWriter, _ *http.Request) {
		supportedModes := []string{}
		defaultMode := ""
		switch authMode {
		case "local":
			supportedModes = []string{"local"}
			defaultMode = "local"
		case "saas":
			supportedModes = []string{"saas"}
			defaultMode = "saas"
		}
		writeJSON(writer, http.StatusOK, map[string]any{
			"authMode":    authMode,
			"modes":       supportedModes,
			"defaultMode": defaultMode,
		})
	})
	protected := func(handler http.HandlerFunc) http.HandlerFunc {
		return auth.Require(authenticator, handler, writeAuthenticationError)
	}
	protectedActor := func(handler func(http.ResponseWriter, *http.Request, policy.Actor)) http.HandlerFunc {
		return func(writer http.ResponseWriter, request *http.Request) {
			actor, err := authenticator.Authenticate(request)
			if err != nil {
				writeAuthenticationError(writer, err)
				return
			}
			handler(writer, request, actor)
		}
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
		ownership := schedulerStore.Ownership(time.Now().UTC())
		writeJSON(writer, http.StatusOK, map[string]any{
			"contractVersion":  "0.8.0",
			"auditStore":       auditPathFromEnvironment(),
			"auditStateMode":   store.StatePersistenceMode(),
			"auditChain":       store.ChainStatus(),
			"capabilities":     service.Capabilities(),
			"hosts":            hosts,
			"bridges":          bridges,
			"commandTimeoutMs": commandTimeoutFromEnvironment().Milliseconds(),
			"authentication":   authenticator.Status(),
			"policyFile":       strings.TrimSpace(os.Getenv("AI_KERNEL_POLICY_FILE")),
			"assetRegistry":    assetRegistryPath,
			"idempotency": map[string]any{
				"mode":        service.IdempotencyMode(),
				"distributed": service.IdempotencyMode() != "audit-local",
			},
			"scheduler": map[string]any{
				"persistence":          "local-json",
				"distributed":          false,
				"coordinatorLeaseMode": schedulerStore.CoordinatorMode(),
				"missionStateMode":     missionStore.StatePersistenceMode(),
				"schedulerStateMode":   schedulerStore.StatePersistenceMode(),
				"taskGraphStateMode":   taskGraphStore.StatePersistenceMode(),
				"taskRunStateMode":     taskRunStore.StatePersistenceMode(),
				"reviewStateMode":      reviewStore.StatePersistenceMode(),
				"sharedTaskState":      schedulerStore.StatePersistenceMode() != "local-json" && taskRunStore.StatePersistenceMode() != "local-json",
				"ownershipFencing": map[string]any{
					"enabled":   schedulerNodeIDFromEnvironment() != "",
					"nodeId":    ownership.NodeID,
					"epoch":     ownership.Epoch,
					"expiresAt": ownership.ExpiresAt,
				},
			},
		})
	}))
	// Standalone-saas bridge status. In saas auth mode the contract-aligned
	// /v1/saas/status (session + mode) is registered by registerSaaSAPI, so
	// this bridge-only route is only mounted when the gateway is NOT running
	// in saas mode (avoids duplicate pattern registration).
	if commercial == nil {
		mux.HandleFunc("GET /v1/saas/status", protected(func(writer http.ResponseWriter, _ *http.Request) {
			saasRoot := strings.TrimSpace(os.Getenv("AI_KERNEL_STANDALONE_SAAS_ROOT"))
			saasEnabled := commercialEnabled() && saasRoot != ""
			saasCommands := commercialStatusCommands()
			if saasCommands == nil {
				saasCommands = []string{}
			}
			writeJSON(writer, http.StatusOK, map[string]any{
				"enabled":  saasEnabled,
				"root":     saasRoot,
				"commands": saasCommands,
				"mode":     "standalone-saas (instance-per-tenant, ADR-002 Form A)",
			})
		}))
	}

	// ======================================================================
	// User Management API (local auth mode only)
	// ======================================================================
	if userService != nil {
		// Public: register (first user becomes admin)
		mux.HandleFunc("POST /v1/auth/register", func(writer http.ResponseWriter, request *http.Request) {
			var input struct {
				Username string `json:"username"`
				Password string `json:"password"`
				Role     string `json:"role"`
			}
			if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
				writeJSON(writer, http.StatusBadRequest, errorResponse("INVALID_REQUEST", err.Error(), false, "validation"))
				return
			}
			user, err := userService.Register(input.Username, input.Password, input.Role)
			if err != nil {
				writeJSON(writer, http.StatusBadRequest, errorResponse("REGISTER_FAILED", err.Error(), false, "validation"))
				return
			}
			writeJSON(writer, http.StatusCreated, map[string]any{"user": user.PublicUser()})
		})

		// Public: login. Supports password login ({username,password}) and the
		// SPA local soft-auth contract ({subject} only, read-only governance).
		mux.HandleFunc("POST /v1/auth/login", func(writer http.ResponseWriter, request *http.Request) {
			var input struct {
				Username string `json:"username"`
				Password string `json:"password"`
				Subject  string `json:"subject"`
			}
			if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
				writeJSON(writer, http.StatusBadRequest, errorResponse("INVALID_REQUEST", err.Error(), false, "validation"))
				return
			}
			var session *usermgmt.Session
			var err error
			if subject := strings.TrimSpace(input.Subject); subject != "" {
				session, err = userService.SoftLogin(subject)
			} else {
				session, err = userService.Login(input.Username, input.Password)
			}
			if err != nil {
				writeJSON(writer, http.StatusUnauthorized, errorResponse("LOGIN_FAILED", err.Error(), false, "auth"))
				return
			}
			writeJSON(writer, http.StatusOK, map[string]any{
				"token":   session.Token,
				"subject": session.Username,
				"user":    map[string]any{"id": session.UserID, "username": session.Username, "role": session.Role},
				"roles":   []string{session.Role},
				"expires": session.ExpiresAt,
			})
		})

		// Logout (soft): accepts the token either in the Authorization header or
		// in the JSON body (the SPA local-mode client sends {token} without a
		// header). Idempotent.
		mux.HandleFunc("POST /v1/auth/logout", func(writer http.ResponseWriter, request *http.Request) {
			token := extractBearerToken(request)
			if token == "" {
				var body struct {
					Token string `json:"token"`
				}
				_ = json.NewDecoder(request.Body).Decode(&body)
				token = strings.TrimSpace(body.Token)
			}
			if token != "" {
				userService.Logout(token)
			}
			writeJSON(writer, http.StatusOK, map[string]any{"ok": true})
		})

		// Authenticated: change password
		mux.HandleFunc("POST /v1/auth/change-password", protected(func(writer http.ResponseWriter, request *http.Request) {
			session := userService.AuthenticateToken(extractBearerToken(request))
			if session == nil {
				writeJSON(writer, http.StatusUnauthorized, errorResponse("UNAUTHORIZED", "invalid session", false, "auth"))
				return
			}
			var input struct {
				OldPassword string `json:"oldPassword"`
				NewPassword string `json:"newPassword"`
			}
			if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
				writeJSON(writer, http.StatusBadRequest, errorResponse("INVALID_REQUEST", err.Error(), false, "validation"))
				return
			}
			if err := userService.ChangePassword(session.UserID, input.OldPassword, input.NewPassword); err != nil {
				writeJSON(writer, http.StatusBadRequest, errorResponse("CHANGE_PASSWORD_FAILED", err.Error(), false, "validation"))
				return
			}
			writeJSON(writer, http.StatusOK, map[string]any{"ok": true, "message": "password changed, please login again"})
		}))

		// Admin: list users
		mux.HandleFunc("GET /v1/users", adminOnly(userService, func(writer http.ResponseWriter, _ *http.Request) {
			writeJSON(writer, http.StatusOK, map[string]any{"items": userService.ListUsers()})
		}))

		// Admin: create user
		mux.HandleFunc("POST /v1/users", adminOnly(userService, func(writer http.ResponseWriter, request *http.Request) {
			var input struct {
				Username string `json:"username"`
				Password string `json:"password"`
				Role     string `json:"role"`
			}
			if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
				writeJSON(writer, http.StatusBadRequest, errorResponse("INVALID_REQUEST", err.Error(), false, "validation"))
				return
			}
			user, err := userService.Register(input.Username, input.Password, input.Role)
			if err != nil {
				writeJSON(writer, http.StatusBadRequest, errorResponse("CREATE_USER_FAILED", err.Error(), false, "validation"))
				return
			}
			writeJSON(writer, http.StatusCreated, map[string]any{"user": user.PublicUser()})
		}))

		// Admin: update role
		mux.HandleFunc("PUT /v1/users/{id}/role", adminOnly(userService, func(writer http.ResponseWriter, request *http.Request) {
			userID := request.PathValue("id")
			var input struct {
				Role string `json:"role"`
			}
			if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
				writeJSON(writer, http.StatusBadRequest, errorResponse("INVALID_REQUEST", err.Error(), false, "validation"))
				return
			}
			if err := userService.SetRole(userID, input.Role); err != nil {
				writeJSON(writer, http.StatusBadRequest, errorResponse("SET_ROLE_FAILED", err.Error(), false, "validation"))
				return
			}
			writeJSON(writer, http.StatusOK, map[string]any{"ok": true})
		}))

		// Admin: enable/disable user
		mux.HandleFunc("PUT /v1/users/{id}/active", adminOnly(userService, func(writer http.ResponseWriter, request *http.Request) {
			userID := request.PathValue("id")
			var input struct {
				Active bool `json:"active"`
			}
			if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
				writeJSON(writer, http.StatusBadRequest, errorResponse("INVALID_REQUEST", err.Error(), false, "validation"))
				return
			}
			if err := userService.SetActive(userID, input.Active); err != nil {
				writeJSON(writer, http.StatusBadRequest, errorResponse("SET_ACTIVE_FAILED", err.Error(), false, "validation"))
				return
			}
			writeJSON(writer, http.StatusOK, map[string]any{"ok": true})
		}))

		// Admin: reset password
		mux.HandleFunc("POST /v1/users/{id}/reset-password", adminOnly(userService, func(writer http.ResponseWriter, request *http.Request) {
			userID := request.PathValue("id")
			var input struct {
				NewPassword string `json:"newPassword"`
			}
			if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
				writeJSON(writer, http.StatusBadRequest, errorResponse("INVALID_REQUEST", err.Error(), false, "validation"))
				return
			}
			if err := userService.AdminResetPassword(userID, input.NewPassword); err != nil {
				writeJSON(writer, http.StatusBadRequest, errorResponse("RESET_PASSWORD_FAILED", err.Error(), false, "validation"))
				return
			}
			writeJSON(writer, http.StatusOK, map[string]any{"ok": true, "message": "password reset, user must login again"})
		}))

		// Admin: delete user
		mux.HandleFunc("DELETE /v1/users/{id}", adminOnly(userService, func(writer http.ResponseWriter, request *http.Request) {
			userID := request.PathValue("id")
			session := userService.AuthenticateToken(extractBearerToken(request))
			currentUserID := ""
			if session != nil {
				currentUserID = session.UserID
			}
			if err := userService.DeleteUser(userID, currentUserID); err != nil {
				writeJSON(writer, http.StatusBadRequest, errorResponse("DELETE_USER_FAILED", err.Error(), false, "validation"))
				return
			}
			writeJSON(writer, http.StatusOK, map[string]any{"ok": true})
		}))
	}

	// ======================================================================
	// SaaS Commercial API (saas auth mode only) — handlers in saas_api.go
	// ======================================================================
	if commercial != nil {
		commercialRegisterRoutes(mux, commercial, platformBootstrapped)
	}

	mux.HandleFunc("GET /v1/code-context-pack", protected(func(writer http.ResponseWriter, request *http.Request) {
		projection, err := buildCodeContextPackProjection(
			projectMapPath, taskContextCatalog, taskContextCatalogErr,
			missionStore, taskGraphStore, taskRunStore, reviewStore,
			strings.TrimSpace(request.URL.Query().Get("missionId")),
			time.Now().UTC(),
		)
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse("CODE_CONTEXT_PACK_UNAVAILABLE", err.Error(), false, "context"))
			return
		}
		writeJSON(writer, http.StatusOK, projection)
	}))
	mux.HandleFunc("GET /v1/missions", protected(func(writer http.ResponseWriter, _ *http.Request) {
		writeJSON(writer, http.StatusOK, map[string]any{"items": missionStore.List()})
	}))
	mux.HandleFunc("POST /v1/missions", protected(func(writer http.ResponseWriter, request *http.Request) {
		defer request.Body.Close()
		var input createMissionRequest
		decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&input); err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("INVALID_MISSION", "invalid Mission request", false, "validation"))
			return
		}
		taskPackage, err := taskcontext.BuildWithCatalog(projectMapPath, assetRegistryPath, taskContextCatalog, taskcontext.Request{
			TaskID: input.TaskID, SkillIDs: input.SkillIDs,
		})
		if errors.Is(err, taskcontext.ErrTaskNotFound) {
			writeJSON(writer, http.StatusBadRequest, errorResponse("UNKNOWN_METHOD_PACK_TASK", err.Error(), false, "validation"))
			return
		}
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("INVALID_METHOD_PACK_REQUEST", err.Error(), false, "validation"))
			return
		}
		pack, err := methodpack.Resolve(taskPackage, "enterprise-methodology")
		if err != nil {
			writeJSON(writer, http.StatusServiceUnavailable, errorResponse("METHOD_PACK_UNAVAILABLE", err.Error(), true, "source"))
			return
		}
		pack, err = methodPackStore.Save(pack)
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse("METHOD_PACK_PERSISTENCE_FAILED", err.Error(), false, "internal"))
			return
		}
		value, err := missionStore.Create(mission.Mission{
			MissionID: input.MissionID, ProjectID: input.ProjectID, Title: input.Title,
			Goal: input.Goal, Status: mission.StatusDraft, PolicyRef: input.PolicyRef,
			MethodPackRef: pack.MethodPackRef, Acceptance: input.Acceptance,
		})
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("INVALID_MISSION", err.Error(), false, "validation"))
			return
		}
		writeJSON(writer, http.StatusCreated, value)
	}))
	mux.HandleFunc("POST /v1/task-entry", protected(func(writer http.ResponseWriter, request *http.Request) {
		defer request.Body.Close()
		var input taskEntryRequest
		if err := decodeJSONRequest(writer, request, &input); err != nil {
			return
		}
		input, err := validateTaskEntry(input)
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("INVALID_TASK_ENTRY", err.Error(), false, "validation"))
			return
		}
		now := time.Now().UTC()
		entryID := makeTaskEntryID(input, now)
		missionID := makeTaskEntryMissionID(input, entryID)
		value, err := missionStore.Find(missionID)
		status := "appended"
		if errors.Is(err, mission.ErrMissionNotFound) {
			taskPackage, buildErr := taskcontext.BuildWithCatalog(
				projectMapPath, assetRegistryPath, taskContextCatalog,
				taskcontext.Request{TaskID: taskEntryTaskID()},
			)
			if errors.Is(buildErr, taskcontext.ErrTaskNotFound) {
				writeJSON(writer, http.StatusBadRequest, errorResponse("UNKNOWN_METHOD_PACK_TASK", buildErr.Error(), false, "validation"))
				return
			}
			if buildErr != nil {
				writeJSON(writer, http.StatusBadRequest, errorResponse("INVALID_METHOD_PACK_REQUEST", buildErr.Error(), false, "validation"))
				return
			}
			pack, resolveErr := methodpack.Resolve(taskPackage, "enterprise-methodology")
			if resolveErr != nil {
				writeJSON(writer, http.StatusServiceUnavailable, errorResponse("METHOD_PACK_UNAVAILABLE", resolveErr.Error(), true, "source"))
				return
			}
			pack, resolveErr = methodPackStore.Save(pack)
			if resolveErr != nil {
				writeJSON(writer, http.StatusInternalServerError, errorResponse("METHOD_PACK_PERSISTENCE_FAILED", resolveErr.Error(), false, "internal"))
				return
			}
			value, err = missionStore.Create(mission.Mission{
				MissionID: missionID, ProjectID: taskEntryProjectID(input),
				Title: taskEntryMissionTitle(input.Text), Goal: input.Text,
				Status: mission.StatusDraft, PolicyRef: "developer-repair-v1",
				MethodPackRef: pack.MethodPackRef,
				Acceptance:    []string{taskEntryDefaultAcceptance},
				CreatedAt:     now,
			})
			status = "created"
		}
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("TASK_ENTRY_REJECTED", err.Error(), false, "validation"))
			return
		}
		if input.ConversationID != "" {
			value, err = missionStore.LinkConversation(mission.ConversationLink{
				ConversationLinkID: "task-entry-" + entryID,
				MissionID:          missionID,
				Channel:            "desktop",
				ConversationID:     input.ConversationID,
				ActorRef:           input.ActorRef,
				CreatedAt:          now,
			})
			if err != nil {
				writeJSON(writer, http.StatusBadRequest, errorResponse("TASK_ENTRY_CONVERSATION_LINK_REJECTED", err.Error(), false, "validation"))
				return
			}
		}
		if err := missionStore.RecordTaskEntry(missionID, mission.TaskEntryRequest{
			EntryID:        entryID,
			Text:           input.Text,
			ConversationID: input.ConversationID,
			ActorRef:       input.ActorRef,
			ProjectContext: input.ProjectContext,
		}, now); err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("TASK_ENTRY_REJECTED", err.Error(), false, "validation"))
			return
		}
		value, err = missionStore.Find(missionID)
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse("MISSION_UNAVAILABLE", err.Error(), false, "internal"))
			return
		}
		writeJSON(writer, http.StatusAccepted, taskEntryResponse{
			Status:          status,
			Mission:         value,
			EntryID:         entryID,
			RequiresPlanner: true,
			Message:         "任务请求已进入受控队列，等待 Planner 生成 TaskGraph。",
		})
	}))
	mux.HandleFunc("GET /v1/method-packs/{methodPackRef}", protected(func(writer http.ResponseWriter, request *http.Request) {
		pack, err := methodPackStore.Find(request.PathValue("methodPackRef"))
		if errors.Is(err, methodpack.ErrPackNotFound) {
			writeJSON(writer, http.StatusNotFound, errorResponse("METHOD_PACK_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse("METHOD_PACK_UNAVAILABLE", err.Error(), false, "internal"))
			return
		}
		writeJSON(writer, http.StatusOK, pack)
	}))
	mux.HandleFunc("GET /v1/missions/{missionID}", protected(func(writer http.ResponseWriter, request *http.Request) {
		value, err := missionStore.Find(request.PathValue("missionID"))
		if errors.Is(err, mission.ErrMissionNotFound) {
			writeJSON(writer, http.StatusNotFound, errorResponse("MISSION_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse("MISSION_UNAVAILABLE", err.Error(), false, "internal"))
			return
		}
		writeJSON(writer, http.StatusOK, value)
	}))
	mux.HandleFunc("GET /v1/missions/{missionID}/events", protected(func(writer http.ResponseWriter, request *http.Request) {
		events, err := missionStore.EventsAfter(
			request.PathValue("missionID"), missionEventCursor(request))
		if errors.Is(err, mission.ErrMissionNotFound) {
			writeJSON(writer, http.StatusNotFound, errorResponse("MISSION_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse("MISSION_EVENTS_UNAVAILABLE", err.Error(), false, "internal"))
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"items": events})
	}))
	mux.HandleFunc("GET /v1/missions/{missionID}/events/stream", protected(func(writer http.ResponseWriter, request *http.Request) {
		missionID := request.PathValue("missionID")
		stream, cancel, err := missionStore.Subscribe(missionID)
		if errors.Is(err, mission.ErrMissionNotFound) {
			writeJSON(writer, http.StatusNotFound, errorResponse("MISSION_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse("MISSION_EVENTS_UNAVAILABLE", err.Error(), false, "internal"))
			return
		}
		defer cancel()
		events, err := missionStore.EventsAfter(missionID, missionEventCursor(request))
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse("MISSION_EVENTS_UNAVAILABLE", err.Error(), false, "internal"))
			return
		}
		writer.Header().Set("Content-Type", "text/event-stream")
		writer.Header().Set("Cache-Control", "no-cache")
		writer.Header().Set("Connection", "keep-alive")
		flusher, ok := writer.(http.Flusher)
		if !ok {
			writeJSON(writer, http.StatusInternalServerError, errorResponse("STREAM_UNAVAILABLE", "response streaming is unavailable", true, "transport"))
			return
		}
		for _, event := range events {
			writeSSEEvent(writer, event)
		}
		flusher.Flush()
		for {
			select {
			case <-request.Context().Done():
				return
			case event := <-stream:
				writeSSEEvent(writer, event)
				flusher.Flush()
			}
		}
	}))
	mux.HandleFunc("GET /v1/missions/{missionID}/resume-projection", protected(func(writer http.ResponseWriter, request *http.Request) {
		missionID := request.PathValue("missionID")
		value, err := missionStore.Find(missionID)
		if errors.Is(err, mission.ErrMissionNotFound) {
			writeJSON(writer, http.StatusNotFound, errorResponse("MISSION_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse("MISSION_UNAVAILABLE", err.Error(), false, "internal"))
			return
		}
		now := time.Now().UTC()
		projectSnapshot, err := projectmodel.SnapshotFor(projectMapPath)
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse("PROJECT_MAP_UNAVAILABLE", err.Error(), false, "project_model"))
			return
		}
		bundles, decisions, closures := reviewStore.ListByMission(missionID)
		events, err := missionStore.Events(missionID)
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse("MISSION_EVENTS_UNAVAILABLE", err.Error(), false, "internal"))
			return
		}
		projection := buildMissionResumeProjection(
			projectSnapshot, value, events, taskGraphStore.List(missionID), missionStore.List(),
			bundles, decisions, closures, taskRunStore, now,
		)
		writeJSON(writer, http.StatusOK, projection)
	}))
	mux.HandleFunc("GET /v1/missions/{missionID}/code-context-pack", protected(func(writer http.ResponseWriter, request *http.Request) {
		missionID := request.PathValue("missionID")
		if _, err := missionStore.Find(missionID); errors.Is(err, mission.ErrMissionNotFound) {
			writeJSON(writer, http.StatusNotFound, errorResponse("MISSION_NOT_FOUND", err.Error(), false, "target"))
			return
		} else if err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse("MISSION_UNAVAILABLE", err.Error(), false, "internal"))
			return
		}
		projection, err := buildCodeContextPackProjection(
			projectMapPath, taskContextCatalog, taskContextCatalogErr,
			missionStore, taskGraphStore, taskRunStore, reviewStore,
			missionID,
			time.Now().UTC(),
		)
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse("CODE_CONTEXT_PACK_UNAVAILABLE", err.Error(), false, "context"))
			return
		}
		writeJSON(writer, http.StatusOK, projection)
	}))
	mux.HandleFunc("GET /v1/missions/{missionID}/taskgraphs", protected(func(writer http.ResponseWriter, request *http.Request) {
		graphs := taskGraphStore.List(request.PathValue("missionID"))
		writeJSON(writer, http.StatusOK, map[string]any{"items": graphs})
	}))
	mux.HandleFunc("POST /v1/missions/{missionID}/task-entry-graph", protected(func(writer http.ResponseWriter, request *http.Request) {
		missionID := request.PathValue("missionID")
		value, err := missionStore.Find(missionID)
		if errors.Is(err, mission.ErrMissionNotFound) {
			writeJSON(writer, http.StatusNotFound, errorResponse("MISSION_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse("MISSION_UNAVAILABLE", err.Error(), false, "internal"))
			return
		}
		events, err := missionStore.Events(missionID)
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse("MISSION_EVENTS_UNAVAILABLE", err.Error(), false, "internal"))
			return
		}
		plan, err := planner.BuildTaskEntryGraph(value, events, time.Now().UTC())
		if errors.Is(err, planner.ErrTaskEntryNotFound) {
			writeJSON(writer, http.StatusConflict, errorResponse("TASK_ENTRY_NOT_FOUND", err.Error(), false, "validation"))
			return
		}
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("TASK_ENTRY_GRAPH_REJECTED", err.Error(), false, "validation"))
			return
		}
		if err := taskGraphStore.Save(plan.Graph); err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("INVALID_TASKGRAPH", err.Error(), false, "validation"))
			return
		}
		linked, err := missionStore.LinkPersistedTaskGraph(
			missionID, plan.Graph.TaskGraphID, taskGraphStore.MissionOwns, time.Now().UTC(),
		)
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse("TASKGRAPH_LINK_UNAVAILABLE", err.Error(), false, "internal"))
			return
		}
		writeJSON(writer, http.StatusCreated, map[string]any{
			"mission":   linked,
			"taskGraph": plan.Graph,
			"entry":     plan.Entry,
		})
	}))
	mux.HandleFunc("PUT /v1/taskgraphs/{taskGraphID}", protected(func(writer http.ResponseWriter, request *http.Request) {
		defer request.Body.Close()
		var graph taskgraph.Graph
		decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&graph); err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("INVALID_TASKGRAPH", "invalid TaskGraph request", false, "validation"))
			return
		}
		if graph.TaskGraphID != request.PathValue("taskGraphID") {
			writeJSON(writer, http.StatusBadRequest, errorResponse("INVALID_TASKGRAPH", "taskGraphId does not match request path", false, "validation"))
			return
		}
		if _, err := missionStore.Find(graph.MissionID); err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("UNKNOWN_MISSION", err.Error(), false, "validation"))
			return
		}
		missionValue, _ := missionStore.Find(graph.MissionID)
		if graph.MethodPackRef != missionValue.MethodPackRef {
			writeJSON(writer, http.StatusBadRequest, errorResponse(
				"METHOD_PACK_MISMATCH",
				"TaskGraph must use the Mission's resolved MethodPack reference",
				false,
				"validation",
			))
			return
		}
		if err := taskGraphStore.Save(graph); err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("INVALID_TASKGRAPH", err.Error(), false, "validation"))
			return
		}
		value, err := missionStore.LinkPersistedTaskGraph(graph.MissionID, graph.TaskGraphID, taskGraphStore.MissionOwns, time.Now().UTC())
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse("TASKGRAPH_LINK_UNAVAILABLE", err.Error(), false, "internal"))
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"mission": value, "taskGraph": graph})
	}))
	mux.HandleFunc("POST /v1/missions/{missionID}/conversation-links", protected(func(writer http.ResponseWriter, request *http.Request) {
		defer request.Body.Close()
		var input linkConversationRequest
		decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&input); err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("INVALID_CONVERSATION_LINK", "invalid conversation link request", false, "validation"))
			return
		}
		value, err := missionStore.LinkConversation(mission.ConversationLink{
			ConversationLinkID: input.ConversationLinkID, MissionID: request.PathValue("missionID"),
			Channel: input.Channel, ConversationID: input.ConversationID, ActorRef: input.ActorRef,
		})
		if errors.Is(err, mission.ErrMissionNotFound) {
			writeJSON(writer, http.StatusNotFound, errorResponse("MISSION_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("INVALID_CONVERSATION_LINK", err.Error(), false, "validation"))
			return
		}
		writeJSON(writer, http.StatusOK, value)
	}))
	mux.HandleFunc("POST /v1/missions/{missionID}/taskgraphs/{taskGraphID}", protected(func(writer http.ResponseWriter, request *http.Request) {
		graphID := request.PathValue("taskGraphID")
		value, err := missionStore.LinkPersistedTaskGraph(
			request.PathValue("missionID"), graphID, taskGraphStore.MissionOwns, time.Now().UTC(),
		)
		if errors.Is(err, mission.ErrMissionNotFound) {
			writeJSON(writer, http.StatusNotFound, errorResponse("MISSION_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("INVALID_TASKGRAPH_LINK", err.Error(), false, "validation"))
			return
		}
		writeJSON(writer, http.StatusOK, value)
	}))
	mux.HandleFunc("GET /v1/missions/{missionID}/task-runs", protected(func(writer http.ResponseWriter, request *http.Request) {
		if _, err := missionStore.Find(request.PathValue("missionID")); err != nil {
			writeJSON(writer, http.StatusNotFound, errorResponse("MISSION_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"items": taskRunStore.List(request.PathValue("missionID"))})
	}))
	mux.HandleFunc("GET /v1/missions/{missionID}/scheduled-tasks", protected(func(writer http.ResponseWriter, request *http.Request) {
		if _, err := missionStore.Find(request.PathValue("missionID")); err != nil {
			writeJSON(writer, http.StatusNotFound, errorResponse("MISSION_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		if err := reconcileExpiredTaskRuns(
			missionStore, taskGraphStore, schedulerStore, taskRunStore, time.Now().UTC()); err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse("SCHEDULER_UNAVAILABLE", err.Error(), false, "internal"))
			return
		}
		items, err := schedulerStore.List(request.PathValue("missionID"), time.Now().UTC())
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse("SCHEDULER_UNAVAILABLE", err.Error(), false, "internal"))
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"items": items})
	}))
	mux.HandleFunc("GET /v1/missions/{missionID}/review-records", protected(func(writer http.ResponseWriter, request *http.Request) {
		missionID := request.PathValue("missionID")
		if _, err := missionStore.Find(missionID); err != nil {
			writeJSON(writer, http.StatusNotFound, errorResponse("MISSION_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		bundles, decisions, closures := reviewStore.ListByMission(missionID)
		bundles = append(bundles, checkpointEvidenceBundles(taskRunStore, missionID)...)
		writeJSON(writer, http.StatusOK, map[string]any{
			"evidenceBundles": bundles,
			"reviewDecisions": decisions,
			"closureRecords":  closures,
		})
	}))
	mux.HandleFunc("GET /v1/taskgraphs/{taskGraphID}/planner-snapshot", protected(func(writer http.ResponseWriter, request *http.Request) {
		graph, err := taskGraphStore.Find(request.PathValue("taskGraphID"))
		if errors.Is(err, taskgraph.ErrGraphNotFound) {
			writeJSON(writer, http.StatusNotFound, errorResponse("TASKGRAPH_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse("TASKGRAPH_UNAVAILABLE", err.Error(), false, "internal"))
			return
		}
		missionValue, err := missionStore.Find(graph.MissionID)
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("UNKNOWN_MISSION", err.Error(), false, "validation"))
			return
		}
		pack, err := methodPackStore.Find(graph.MethodPackRef)
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("METHOD_PACK_UNAVAILABLE", err.Error(), false, "validation"))
			return
		}
		scheduled, err := schedulerStore.List(graph.MissionID, time.Now().UTC())
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse("SCHEDULER_UNAVAILABLE", err.Error(), false, "internal"))
			return
		}
		events, err := missionStore.Events(graph.MissionID)
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse("MISSION_EVENTS_UNAVAILABLE", err.Error(), false, "internal"))
			return
		}
		writeJSON(writer, http.StatusOK, planner.BuildWithTaskEntryProjectContext(
			missionValue, graph, pack, scheduled, taskRunStore.List(graph.MissionID),
			latestTaskEntryProjectContext(events), time.Now().UTC(),
		))
	}))
	mux.HandleFunc("GET /v1/taskgraphs/{taskGraphID}/execution-timeline", protected(func(writer http.ResponseWriter, request *http.Request) {
		graph, err := taskGraphStore.Find(request.PathValue("taskGraphID"))
		if errors.Is(err, taskgraph.ErrGraphNotFound) {
			writeJSON(writer, http.StatusNotFound, errorResponse("TASKGRAPH_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse("TASKGRAPH_UNAVAILABLE", err.Error(), false, "internal"))
			return
		}
		scheduled, err := schedulerStore.List(graph.MissionID, time.Now().UTC())
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse("SCHEDULER_UNAVAILABLE", err.Error(), false, "internal"))
			return
		}
		writeJSON(writer, http.StatusOK, planner.BuildExecutionTimeline(
			graph, scheduled, taskRunStore.List(graph.MissionID), time.Now().UTC(),
		))
	}))
	mux.HandleFunc("GET /v1/taskgraphs/{taskGraphID}/next-runnable-execution", protected(func(writer http.ResponseWriter, request *http.Request) {
		graph, err := taskGraphStore.Find(request.PathValue("taskGraphID"))
		if errors.Is(err, taskgraph.ErrGraphNotFound) {
			writeJSON(writer, http.StatusNotFound, errorResponse("TASKGRAPH_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse("TASKGRAPH_UNAVAILABLE", err.Error(), false, "internal"))
			return
		}
		now := time.Now().UTC()
		if err := reconcileExpiredTaskRuns(
			missionStore, taskGraphStore, schedulerStore, taskRunStore, now); err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse("SCHEDULER_UNAVAILABLE", err.Error(), false, "internal"))
			return
		}
		scheduled, err := schedulerStore.List(graph.MissionID, now)
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse("SCHEDULER_UNAVAILABLE", err.Error(), false, "internal"))
			return
		}
		projection, err := buildNextRunnableExecutionProjection(
			graph, scheduled, taskRunStore, reviewStore, now,
		)
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse("NEXT_RUNNABLE_UNAVAILABLE", err.Error(), false, "internal"))
			return
		}
		writeJSON(writer, http.StatusOK, projection)
	}))
	mux.HandleFunc("GET /v1/taskgraphs/{taskGraphID}/review-closure-actions", protected(func(writer http.ResponseWriter, request *http.Request) {
		graph, err := taskGraphStore.Find(request.PathValue("taskGraphID"))
		if errors.Is(err, taskgraph.ErrGraphNotFound) {
			writeJSON(writer, http.StatusNotFound, errorResponse("TASKGRAPH_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse("TASKGRAPH_UNAVAILABLE", err.Error(), false, "internal"))
			return
		}
		now := time.Now().UTC()
		if err := reconcileExpiredTaskRuns(
			missionStore, taskGraphStore, schedulerStore, taskRunStore, now); err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse("SCHEDULER_UNAVAILABLE", err.Error(), false, "internal"))
			return
		}
		projection := buildReviewClosureActionsProjection(graph, taskRunStore, reviewStore, now)
		writeJSON(writer, http.StatusOK, projection)
	}))
	mux.HandleFunc("POST /v1/taskgraphs/{taskGraphID}/schedule-confirm", protected(func(writer http.ResponseWriter, request *http.Request) {
		defer request.Body.Close()
		var input scheduleConfirmationRequest
		if err := decodeJSONRequest(writer, request, &input); err != nil {
			return
		}
		if !input.Confirmed {
			writeJSON(writer, http.StatusBadRequest, errorResponse("SCHEDULE_CONFIRMATION_REQUIRED", "explicit schedule confirmation is required", false, "confirmation"))
			return
		}
		graph, err := taskGraphStore.Find(request.PathValue("taskGraphID"))
		if errors.Is(err, taskgraph.ErrGraphNotFound) {
			writeJSON(writer, http.StatusNotFound, errorResponse("TASKGRAPH_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse("TASKGRAPH_UNAVAILABLE", err.Error(), false, "internal"))
			return
		}
		missionValue, err := missionStore.Find(graph.MissionID)
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("UNKNOWN_MISSION", err.Error(), false, "validation"))
			return
		}
		pack, err := methodPackStore.Find(graph.MethodPackRef)
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("METHOD_PACK_UNAVAILABLE", err.Error(), false, "validation"))
			return
		}
		scheduled, err := schedulerStore.List(graph.MissionID, time.Now().UTC())
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse("SCHEDULER_UNAVAILABLE", err.Error(), false, "internal"))
			return
		}
		events, err := missionStore.Events(graph.MissionID)
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse("MISSION_EVENTS_UNAVAILABLE", err.Error(), false, "internal"))
			return
		}
		snapshot := planner.BuildWithTaskEntryProjectContext(
			missionValue, graph, pack, scheduled, taskRunStore.List(graph.MissionID),
			latestTaskEntryProjectContext(events), time.Now().UTC(),
		)
		if !snapshot.ScheduleAction.Available {
			writeJSON(writer, http.StatusConflict, errorResponse(
				"SCHEDULE_NOT_AVAILABLE", snapshot.ScheduleAction.Reason, true, "scheduler",
			))
			return
		}
		candidates, err := schedulingCandidates(graph, true)
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("WRITE_SCHEDULING_POLICY_REJECTED", err.Error(), false, "validation"))
			return
		}
		items, err := schedulerStore.Enqueue(candidates, time.Now().UTC())
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("SCHEDULER_ENQUEUE_REJECTED", err.Error(), false, "validation"))
			return
		}
		writeJSON(writer, http.StatusCreated, map[string]any{"items": items})
	}))
	mux.HandleFunc("POST /v1/taskgraphs/{taskGraphID}/schedule", protected(func(writer http.ResponseWriter, request *http.Request) {
		graph, err := taskGraphStore.Find(request.PathValue("taskGraphID"))
		if err != nil {
			writeJSON(writer, http.StatusNotFound, errorResponse("TASKGRAPH_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		missionValue, err := missionStore.Find(graph.MissionID)
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("UNKNOWN_MISSION", err.Error(), false, "validation"))
			return
		}
		if graph.MethodPackRef != missionValue.MethodPackRef {
			writeJSON(writer, http.StatusBadRequest, errorResponse("METHOD_PACK_MISMATCH", "TaskGraph must use the Mission's resolved MethodPack reference", false, "validation"))
			return
		}
		candidates, err := schedulingCandidates(graph, false)
		if err != nil {
			writeJSON(writer, http.StatusConflict, errorResponse("WRITE_TASK_REQUIRES_SCHEDULE_CONFIRMATION", err.Error(), false, "confirmation"))
			return
		}
		items, err := schedulerStore.Enqueue(candidates, time.Now().UTC())
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("SCHEDULER_ENQUEUE_REJECTED", err.Error(), false, "validation"))
			return
		}
		writeJSON(writer, http.StatusCreated, map[string]any{"items": items})
	}))
	mux.HandleFunc("POST /v1/taskgraphs/{taskGraphID}/tasks/{taskID}/pause", protected(func(writer http.ResponseWriter, request *http.Request) {
		graph, err := taskGraphStore.Find(request.PathValue("taskGraphID"))
		if err != nil {
			writeJSON(writer, http.StatusNotFound, errorResponse("TASKGRAPH_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		if _, found := graphTask(graph, request.PathValue("taskID")); !found {
			writeJSON(writer, http.StatusNotFound, errorResponse("TASK_NOT_FOUND", "TaskGraph task was not found", false, "target"))
			return
		}
		value, err := schedulerStore.Pause(graph.MissionID, graph.TaskGraphID, request.PathValue("taskID"), time.Now().UTC())
		if errors.Is(err, scheduler.ErrNotFound) {
			writeJSON(writer, http.StatusNotFound, errorResponse("SCHEDULED_TASK_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		if err != nil {
			writeJSON(writer, http.StatusConflict, errorResponse("SCHEDULED_TASK_PAUSE_REJECTED", err.Error(), false, "scheduler"))
			return
		}
		writeJSON(writer, http.StatusOK, value)
	}))
	mux.HandleFunc("POST /v1/taskgraphs/{taskGraphID}/tasks/{taskID}/resume", protected(func(writer http.ResponseWriter, request *http.Request) {
		graph, err := taskGraphStore.Find(request.PathValue("taskGraphID"))
		if err != nil {
			writeJSON(writer, http.StatusNotFound, errorResponse("TASKGRAPH_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		if _, found := graphTask(graph, request.PathValue("taskID")); !found {
			writeJSON(writer, http.StatusNotFound, errorResponse("TASK_NOT_FOUND", "TaskGraph task was not found", false, "target"))
			return
		}
		value, err := schedulerStore.Resume(graph.MissionID, graph.TaskGraphID, request.PathValue("taskID"), time.Now().UTC())
		if errors.Is(err, scheduler.ErrNotFound) {
			writeJSON(writer, http.StatusNotFound, errorResponse("SCHEDULED_TASK_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		if err != nil {
			writeJSON(writer, http.StatusConflict, errorResponse("SCHEDULED_TASK_RESUME_REJECTED", err.Error(), false, "scheduler"))
			return
		}
		writeJSON(writer, http.StatusOK, value)
	}))
	mux.HandleFunc("POST /v1/scheduler/claims", protected(func(writer http.ResponseWriter, request *http.Request) {
		defer request.Body.Close()
		var input schedulerClaimRequest
		if err := decodeJSONRequest(writer, request, &input); err != nil {
			return
		}
		now := time.Now().UTC()
		if err := reconcileExpiredTaskRuns(
			missionStore, taskGraphStore, schedulerStore, taskRunStore, now); err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse("SCHEDULER_UNAVAILABLE", err.Error(), false, "internal"))
			return
		}
		claimed, err := schedulerStore.Claim(
			input.MissionID, input.TaskGraphID, input.WorkerRef, input.LeaseID, input.TaskRunID,
			time.Duration(input.LeaseTTLSeconds)*time.Second, now,
		)
		if errors.Is(err, scheduler.ErrNoReadyTask) {
			writeJSON(writer, http.StatusConflict, errorResponse("NO_READY_READONLY_TASK", err.Error(), true, "scheduler"))
			return
		}
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("TASK_CLAIM_REJECTED", err.Error(), false, "validation"))
			return
		}
		run, err := taskRunStore.Create(taskrun.Run{
			TaskRunID: input.TaskRunID, MissionID: claimed.MissionID, TaskGraphID: claimed.TaskGraphID,
			TaskID: claimed.TaskID, Attempt: claimed.Attempt, Status: taskrun.StatusLeased,
			WorkerRef: input.WorkerRef, HostRef: input.HostRef, LeaseID: input.LeaseID,
			InputSnapshotRef: input.InputSnapshotRef,
		})
		if err != nil {
			_, _ = schedulerStore.ReleaseClaim(input.TaskRunID, now)
			writeJSON(writer, http.StatusBadRequest, errorResponse("TASKRUN_CREATE_REJECTED", err.Error(), false, "validation"))
			return
		}
		if err := recordTaskRunExecutionUpdate(
			missionStore, taskGraphStore, run, "claimed"); err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse(
				"MISSION_EVENT_UNAVAILABLE", err.Error(), true, "event"))
			return
		}
		writeJSON(writer, http.StatusCreated, map[string]any{"scheduledTask": claimed, "taskRun": run})
	}))
	mux.HandleFunc("POST /v1/task-runs", protected(func(writer http.ResponseWriter, request *http.Request) {
		defer request.Body.Close()
		var input createTaskRunRequest
		if err := decodeJSONRequest(writer, request, &input); err != nil {
			return
		}
		if _, err := missionStore.Find(input.MissionID); err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("UNKNOWN_MISSION", err.Error(), false, "validation"))
			return
		}
		graph, err := taskGraphStore.Find(input.TaskGraphID)
		if err != nil || graph.MissionID != input.MissionID {
			writeJSON(writer, http.StatusBadRequest, errorResponse("UNKNOWN_TASKGRAPH", "TaskGraph does not belong to Mission", false, "validation"))
			return
		}
		task, found := graphTask(graph, input.TaskID)
		if !found {
			writeJSON(writer, http.StatusBadRequest, errorResponse("UNKNOWN_TASK", "TaskGraph task was not found", false, "validation"))
			return
		}
		if task.ReadOnly {
			writeJSON(writer, http.StatusConflict, errorResponse(
				"READONLY_TASK_REQUIRES_SCHEDULER",
				"Declared read-only TaskGraph tasks must be claimed through the Kernel scheduler",
				false,
				"scheduler",
			))
			return
		}
		for _, dependency := range task.DependsOn {
			if !taskRunStore.HasSucceeded(input.MissionID, input.TaskGraphID, dependency) {
				writeJSON(writer, http.StatusConflict, errorResponse("TASK_DEPENDENCY_INCOMPLETE", "Task dependencies are not complete", true, "dependency"))
				return
			}
		}
		if taskRunStore.HasUnreconciledEffects(input.MissionID, input.TaskGraphID, input.TaskID) {
			writeJSON(writer, http.StatusConflict, errorResponse(
				"TASK_EFFECT_RECONCILIATION_REQUIRED",
				"A previous TaskRun has an external effect with an unknown outcome; reconcile it before retrying",
				false,
				"reconciliation",
			))
			return
		}
		value, err := taskRunStore.Create(taskrun.Run{
			TaskRunID: input.TaskRunID, MissionID: input.MissionID, TaskGraphID: input.TaskGraphID,
			TaskID: input.TaskID, Attempt: input.Attempt, WorkerRef: input.WorkerRef,
			HostRef: input.HostRef, InputSnapshotRef: input.InputSnapshotRef,
		})
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("INVALID_TASKRUN", err.Error(), false, "validation"))
			return
		}
		if err := recordTaskRunExecutionUpdate(
			missionStore, taskGraphStore, value, "created"); err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse(
				"MISSION_EVENT_UNAVAILABLE", err.Error(), true, "event"))
			return
		}
		writeJSON(writer, http.StatusCreated, value)
	}))
	mux.HandleFunc("GET /v1/task-runs/{taskRunID}", protected(func(writer http.ResponseWriter, request *http.Request) {
		value, err := taskRunStore.Find(request.PathValue("taskRunID"))
		if errors.Is(err, taskrun.ErrNotFound) {
			writeJSON(writer, http.StatusNotFound, errorResponse("TASKRUN_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		writeJSON(writer, http.StatusOK, value)
	}))
	mux.HandleFunc("GET /v1/task-runs/{taskRunID}/execution-context", protected(func(writer http.ResponseWriter, request *http.Request) {
		run, task, found := taskRunTask(taskRunStore, taskGraphStore, request.PathValue("taskRunID"))
		if !found {
			writeJSON(writer, http.StatusNotFound, errorResponse(
				"TASKRUN_EXECUTION_CONTEXT_NOT_FOUND",
				"TaskRun, TaskGraph, or declared task was not found",
				false,
				"target",
			))
			return
		}
		leases, err := taskRunStore.Leases(run.TaskRunID, time.Now().UTC())
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse("LEASES_UNAVAILABLE", err.Error(), false, "internal"))
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{
			"taskRun":              run,
			"task":                 task,
			"approvals":            taskRunStore.Approvals(run.TaskRunID),
			"leases":               leases,
			"confirmationRequired": task.ConfirmationRequired,
		})
	}))
	mux.HandleFunc("POST /v1/task-runs/{taskRunID}/start", protected(func(writer http.ResponseWriter, request *http.Request) {
		run, err := taskRunStore.Find(request.PathValue("taskRunID"))
		if errors.Is(err, taskrun.ErrNotFound) {
			writeJSON(writer, http.StatusNotFound, errorResponse("TASKRUN_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		graph, err := taskGraphStore.Find(run.TaskGraphID)
		task, found := graphTask(graph, run.TaskID)
		if err != nil || !found {
			writeJSON(writer, http.StatusBadRequest, errorResponse("TASKRUN_GRAPH_INVALID", "TaskRun graph or task was not found", false, "validation"))
			return
		}
		now := time.Now().UTC()
		if err := taskRunStore.CanStart(run.TaskRunID, task.ConfirmationRequired, now); err != nil {
			if errors.Is(err, taskrun.ErrApprovalRequired) {
				writeJSON(writer, http.StatusConflict, errorResponse("APPROVAL_REQUIRED", err.Error(), false, "approval"))
				return
			}
			writeJSON(writer, http.StatusBadRequest, errorResponse("TASKRUN_TRANSITION_REJECTED", err.Error(), false, "validation"))
			return
		}
		if !task.ReadOnly &&
			!hasDeclaredResourceLeases(taskRunStore, run.TaskRunID, task.Resources, now) {
			writeJSON(writer, http.StatusConflict, errorResponse(
				"WRITE_TASK_RESOURCE_LEASE_REQUIRED",
				"Write TaskRun requires active leases for every declared TaskGraph resource",
				true,
				"resource",
			))
			return
		}
		if run.LeaseID != "" {
			if _, err := schedulerStore.Start(run.TaskRunID, run.WorkerRef, run.LeaseID, now); err != nil {
				writeJSON(writer, http.StatusConflict, errorResponse("TASKRUN_CLAIM_INVALID", err.Error(), true, "scheduler"))
				return
			}
		}
		value, err := taskRunStore.Start(run.TaskRunID, task.ConfirmationRequired, now)
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("TASKRUN_TRANSITION_REJECTED", err.Error(), false, "validation"))
			return
		}
		if err := recordTaskRunExecutionUpdate(
			missionStore, taskGraphStore, value, "started"); err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse(
				"MISSION_EVENT_UNAVAILABLE", err.Error(), true, "event"))
			return
		}
		writeJSON(writer, http.StatusOK, value)
	}))
	mux.HandleFunc("POST /v1/task-runs/{taskRunID}/heartbeat", protected(func(writer http.ResponseWriter, request *http.Request) {
		defer request.Body.Close()
		var input heartbeatRequest
		if err := decodeJSONRequest(writer, request, &input); err != nil {
			return
		}
		now := time.Now().UTC()
		if _, err := schedulerStore.Heartbeat(
			request.PathValue("taskRunID"), input.WorkerRef, input.LeaseID,
			time.Duration(input.LeaseTTLSeconds)*time.Second, now,
		); err != nil {
			writeJSON(writer, http.StatusConflict, errorResponse("TASKRUN_HEARTBEAT_REJECTED", err.Error(), true, "scheduler"))
			return
		}
		value, err := taskRunStore.Heartbeat(request.PathValue("taskRunID"), input.WorkerRef, input.LeaseID, now)
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("TASKRUN_HEARTBEAT_REJECTED", err.Error(), false, "validation"))
			return
		}
		writeJSON(writer, http.StatusOK, value)
	}))
	mux.HandleFunc("POST /v1/task-runs/{taskRunID}/checkpoints", protected(func(writer http.ResponseWriter, request *http.Request) {
		defer request.Body.Close()
		var input checkpointRequest
		if err := decodeJSONRequest(writer, request, &input); err != nil {
			return
		}
		run, err := taskRunStore.Find(request.PathValue("taskRunID"))
		if errors.Is(err, taskrun.ErrNotFound) {
			writeJSON(writer, http.StatusNotFound, errorResponse("TASKRUN_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		now := time.Now().UTC()
		if input.Status == "paused" && !run.PauseRequested() {
			writeJSON(writer, http.StatusConflict, errorResponse(
				"TASKRUN_PAUSE_ACKNOWLEDGEMENT_REJECTED",
				"Paused checkpoint requires a durable pause request",
				false,
				"control",
			))
			return
		}
		if input.Status == "cancelled" && run.Status != taskrun.StatusCancelled && !run.CancelRequested() {
			writeJSON(writer, http.StatusConflict, errorResponse(
				"TASKRUN_CANCELLATION_ACKNOWLEDGEMENT_REJECTED",
				"Cancelled checkpoint requires a durable cancellation request",
				false,
				"control",
			))
			return
		}
		if input.Status == "paused" && run.LeaseID != "" {
			if _, err := schedulerStore.PauseClaim(run.TaskRunID, run.WorkerRef, run.LeaseID, now); err != nil {
				writeJSON(writer, http.StatusConflict, errorResponse("TASKRUN_PAUSE_ACKNOWLEDGEMENT_REJECTED", err.Error(), true, "scheduler"))
				return
			}
		}
		if input.Status == "cancelled" && run.LeaseID != "" {
			if _, err := schedulerStore.Cancel(run.TaskRunID, now); err != nil {
				writeJSON(writer, http.StatusConflict, errorResponse("TASKRUN_CANCELLATION_ACKNOWLEDGEMENT_REJECTED", err.Error(), true, "scheduler"))
				return
			}
		}
		value, err := taskRunStore.Checkpoint(taskrun.Checkpoint{
			CheckpointID: input.CheckpointID, TaskRunID: request.PathValue("taskRunID"), Sequence: input.Sequence,
			Status: input.Status, InputSnapshotRef: input.InputSnapshotRef, StateRef: input.StateRef,
			ArtifactRefs: input.ArtifactRefs, RecordedAt: now,
		})
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("INVALID_CHECKPOINT", err.Error(), false, "validation"))
			return
		}
		updatedRun, err := taskRunStore.Find(value.TaskRunID)
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse(
				"TASKRUN_UNAVAILABLE", err.Error(), true, "internal"))
			return
		}
		if err := recordTaskRunExecutionUpdate(
			missionStore, taskGraphStore, updatedRun, "checkpointed"); err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse(
				"MISSION_EVENT_UNAVAILABLE", err.Error(), true, "event"))
			return
		}
		writeJSON(writer, http.StatusCreated, value)
	}))
	mux.HandleFunc("GET /v1/task-runs/{taskRunID}/checkpoints", protected(func(writer http.ResponseWriter, request *http.Request) {
		if _, err := taskRunStore.Find(request.PathValue("taskRunID")); err != nil {
			writeJSON(writer, http.StatusNotFound, errorResponse("TASKRUN_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"items": taskRunStore.Checkpoints(request.PathValue("taskRunID"))})
	}))
	mux.HandleFunc("POST /v1/task-runs/{taskRunID}/approvals", protected(func(writer http.ResponseWriter, request *http.Request) {
		defer request.Body.Close()
		var input approvalRequest
		if err := decodeJSONRequest(writer, request, &input); err != nil {
			return
		}
		run, err := taskRunStore.Find(request.PathValue("taskRunID"))
		if err != nil {
			writeJSON(writer, http.StatusNotFound, errorResponse("TASKRUN_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		value, err := taskRunStore.RequestApproval(taskrun.Approval{
			ApprovalID: input.ApprovalID, MissionID: run.MissionID, TaskRunID: run.TaskRunID,
			RiskReason: input.RiskReason, ExpiresAt: input.ExpiresAt,
		})
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("INVALID_APPROVAL", err.Error(), false, "validation"))
			return
		}
		writeJSON(writer, http.StatusCreated, value)
	}))
	mux.HandleFunc("POST /v1/approvals/{approvalID}/decisions", protected(func(writer http.ResponseWriter, request *http.Request) {
		defer request.Body.Close()
		var input approvalDecisionRequest
		if err := decodeJSONRequest(writer, request, &input); err != nil {
			return
		}
		value, err := taskRunStore.DecideApproval(request.PathValue("approvalID"), input.Status, input.ApproverRef, input.DecisionEvidenceRef, time.Now().UTC())
		if errors.Is(err, taskrun.ErrNotFound) {
			writeJSON(writer, http.StatusNotFound, errorResponse("APPROVAL_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("INVALID_APPROVAL_DECISION", err.Error(), false, "validation"))
			return
		}
		run, err := taskRunStore.Find(value.TaskRunID)
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse(
				"TASKRUN_UNAVAILABLE", err.Error(), true, "internal"))
			return
		}
		if err := recordTaskRunExecutionUpdate(
			missionStore, taskGraphStore, run, "approval_"+value.Status); err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse(
				"MISSION_EVENT_UNAVAILABLE", err.Error(), true, "event"))
			return
		}
		writeJSON(writer, http.StatusOK, value)
	}))
	mux.HandleFunc("POST /v1/task-runs/{taskRunID}/review-decisions", protected(func(writer http.ResponseWriter, request *http.Request) {
		defer request.Body.Close()
		var input reviewDecisionRequest
		if err := decodeJSONRequest(writer, request, &input); err != nil {
			return
		}
		now := time.Now().UTC()
		reviewRun, err := taskRunStore.Find(request.PathValue("taskRunID"))
		if errors.Is(err, taskrun.ErrNotFound) {
			writeJSON(writer, http.StatusNotFound, errorResponse("TASKRUN_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		targetRun, err := taskRunStore.Find(input.TargetTaskRunID)
		if errors.Is(err, taskrun.ErrNotFound) {
			writeJSON(writer, http.StatusNotFound, errorResponse("REVIEW_TARGET_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		graph, err := taskGraphStore.Find(reviewRun.TaskGraphID)
		reviewTask, reviewFound := graphTask(graph, reviewRun.TaskID)
		targetTask, targetFound := graphTask(graph, targetRun.TaskID)
		if err != nil || !reviewFound || !targetFound ||
			reviewRun.MissionID != targetRun.MissionID || reviewRun.TaskGraphID != targetRun.TaskGraphID ||
			reviewRun.Status != taskrun.StatusSucceeded || targetRun.Status != taskrun.StatusSucceeded ||
			reviewRun.WorkerRef != input.ReviewerRef ||
			reviewTask.Role != "reviewer" || !slices.Contains(reviewTask.DependsOn, targetTask.TaskID) {
			writeJSON(writer, http.StatusConflict, errorResponse(
				"REVIEW_DECISION_CONTEXT_INVALID",
				"Reviewer and target TaskRuns must be succeeded, worker-owned, in one TaskGraph, and directly dependency-linked",
				false,
				"review",
			))
			return
		}
		bundle := input.EvidenceBundle
		bundle.MissionID, bundle.TaskRunID, bundle.RecordedAt = targetRun.MissionID, targetRun.TaskRunID, now
		if input.Status == "accepted" {
			if bundle.Status != "complete" || !evidenceRequirementsSatisfied(reviewTask.EvidenceRequirements, bundle) {
				writeJSON(writer, http.StatusConflict, errorResponse(
					"REVIEW_EVIDENCE_INCOMPLETE",
					"Accepted review requires a complete EvidenceBundle matching every declared required evidence item",
					false,
					"evidence",
				))
				return
			}
		} else if input.Status == "rejected" {
			bundle.Status = "rejected"
		}
		storedBundle, err := reviewStore.RecordBundle(bundle)
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("INVALID_EVIDENCE_BUNDLE", err.Error(), false, "validation"))
			return
		}
		decision, err := reviewStore.RecordDecision(review.Decision{
			ReviewDecisionID: input.ReviewDecisionID, ReviewTaskRunID: reviewRun.TaskRunID,
			TargetTaskRunID: targetRun.TaskRunID, Status: input.Status, ReviewerRef: input.ReviewerRef,
			Reason: input.Reason, EvidenceBundleID: storedBundle.EvidenceBundleID, RecordedAt: now,
		})
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("INVALID_REVIEW_DECISION", err.Error(), false, "validation"))
			return
		}
		if decision.Status == "rejected" {
			if _, err := schedulerStore.Requeue(targetRun.MissionID, targetRun.TaskGraphID, targetRun.TaskID, now); err != nil {
				writeJSON(writer, http.StatusConflict, errorResponse("REVIEW_REQUEUE_REJECTED", err.Error(), true, "scheduler"))
				return
			}
			if _, err := schedulerStore.Requeue(reviewRun.MissionID, reviewRun.TaskGraphID, reviewRun.TaskID, now); err != nil {
				writeJSON(writer, http.StatusConflict, errorResponse("REVIEW_REQUEUE_REJECTED", err.Error(), true, "scheduler"))
				return
			}
		}
		writeJSON(writer, http.StatusCreated, map[string]any{"decision": decision, "evidenceBundle": storedBundle})
	}))
	mux.HandleFunc("POST /v1/task-runs/{taskRunID}/closure-records", protected(func(writer http.ResponseWriter, request *http.Request) {
		defer request.Body.Close()
		var input closureRecordRequest
		if err := decodeJSONRequest(writer, request, &input); err != nil {
			return
		}
		integratorRun, err := taskRunStore.Find(request.PathValue("taskRunID"))
		if errors.Is(err, taskrun.ErrNotFound) {
			writeJSON(writer, http.StatusNotFound, errorResponse("TASKRUN_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		graph, err := taskGraphStore.Find(integratorRun.TaskGraphID)
		integratorTask, found := graphTask(graph, integratorRun.TaskID)
		decision, decisionErr := reviewStore.FindDecision(input.ReviewDecisionID)
		if err != nil || !found || decisionErr != nil || integratorRun.Status != taskrun.StatusSucceeded ||
			integratorRun.WorkerRef != input.IntegratorRef ||
			integratorTask.Role != "integrator" || decision.Status != "accepted" {
			writeJSON(writer, http.StatusConflict, errorResponse(
				"CLOSURE_CONTEXT_INVALID",
				"Closure requires a succeeded worker-owned integrator TaskRun and an accepted persisted review decision",
				false,
				"closure",
			))
			return
		}
		reviewRun, reviewErr := taskRunStore.Find(decision.ReviewTaskRunID)
		if reviewErr != nil || reviewRun.MissionID != integratorRun.MissionID ||
			reviewRun.TaskGraphID != integratorRun.TaskGraphID ||
			!slices.Contains(integratorTask.DependsOn, reviewRun.TaskID) {
			writeJSON(writer, http.StatusConflict, errorResponse(
				"CLOSURE_REVIEW_UNLINKED",
				"Integrator TaskRun must depend on the accepted reviewer TaskRun in the same TaskGraph",
				false,
				"closure",
			))
			return
		}
		record, err := reviewStore.RecordClosure(review.ClosureRecord{
			ClosureRecordID: input.ClosureRecordID, MissionID: integratorRun.MissionID,
			TaskGraphID: integratorRun.TaskGraphID, IntegratorTaskRunID: integratorRun.TaskRunID,
			ReviewDecisionID: decision.ReviewDecisionID, IntegratorRef: input.IntegratorRef,
			Status: "completed", RecordedAt: time.Now().UTC(),
		})
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("INVALID_CLOSURE_RECORD", err.Error(), false, "validation"))
			return
		}
		writeJSON(writer, http.StatusCreated, record)
	}))
	mux.HandleFunc("POST /v1/task-runs/{taskRunID}/finish", protected(func(writer http.ResponseWriter, request *http.Request) {
		defer request.Body.Close()
		var input schedulerFinishRequest
		if err := decodeJSONRequest(writer, request, &input); err != nil {
			return
		}
		now := time.Now().UTC()
		run, err := taskRunStore.Find(request.PathValue("taskRunID"))
		if err != nil {
			writeJSON(writer, http.StatusNotFound, errorResponse("TASKRUN_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		if run.LeaseID != "" {
			if input.WorkerRef == "" {
				writeJSON(writer, http.StatusBadRequest, errorResponse("TASKRUN_FINISH_REJECTED", "workerRef is required for scheduler-owned TaskRun", false, "validation"))
				return
			}
			if _, err := schedulerStore.Finish(run.TaskRunID, input.WorkerRef, scheduler.Status(input.Status), now); err != nil {
				writeJSON(writer, http.StatusConflict, errorResponse("TASKRUN_FINISH_REJECTED", err.Error(), true, "scheduler"))
				return
			}
		}
		var value taskrun.Run
		if taskrun.Status(input.Status) == taskrun.StatusLost {
			value, err = taskRunStore.MarkLost(run.TaskRunID, now)
		} else {
			value, err = taskRunStore.Finish(run.TaskRunID, taskrun.Status(input.Status), now)
		}
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("TASKRUN_TRANSITION_REJECTED", err.Error(), false, "validation"))
			return
		}
		writeJSON(writer, http.StatusOK, value)
	}))
	mux.HandleFunc("POST /v1/task-runs/{taskRunID}/pause", protected(func(writer http.ResponseWriter, request *http.Request) {
		now := time.Now().UTC()
		run, err := taskRunStore.Find(request.PathValue("taskRunID"))
		if err != nil {
			writeJSON(writer, http.StatusNotFound, errorResponse("TASKRUN_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		value, err := taskRunStore.RequestPause(run.TaskRunID, now)
		if err != nil {
			writeJSON(writer, http.StatusConflict, errorResponse("TASKRUN_PAUSE_REQUEST_REJECTED", err.Error(), false, "validation"))
			return
		}
		if err := recordTaskRunExecutionUpdate(
			missionStore, taskGraphStore, value, "pause_requested"); err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse(
				"MISSION_EVENT_UNAVAILABLE", err.Error(), true, "event"))
			return
		}
		writeJSON(writer, http.StatusAccepted, value)
	}))
	mux.HandleFunc("POST /v1/task-runs/{taskRunID}/cancel", protected(func(writer http.ResponseWriter, request *http.Request) {
		now := time.Now().UTC()
		run, err := taskRunStore.Find(request.PathValue("taskRunID"))
		if err != nil {
			writeJSON(writer, http.StatusNotFound, errorResponse("TASKRUN_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		if run.Status == taskrun.StatusExecuting || run.Status == taskrun.StatusCheckpointed {
			value, err := taskRunStore.RequestCancellation(run.TaskRunID, now)
			if err != nil {
				writeJSON(writer, http.StatusConflict, errorResponse("TASKRUN_CANCELLATION_REQUEST_REJECTED", err.Error(), false, "validation"))
				return
			}
			if err := recordTaskRunExecutionUpdate(
				missionStore, taskGraphStore, value, "cancel_requested"); err != nil {
				writeJSON(writer, http.StatusInternalServerError, errorResponse(
					"MISSION_EVENT_UNAVAILABLE", err.Error(), true, "event"))
				return
			}
			writeJSON(writer, http.StatusAccepted, value)
			return
		}
		if run.LeaseID != "" {
			if _, err := schedulerStore.Cancel(run.TaskRunID, now); err != nil {
				writeJSON(writer, http.StatusConflict, errorResponse("TASKRUN_CANCEL_REJECTED", err.Error(), true, "scheduler"))
				return
			}
		}
		value, err := taskRunStore.Finish(run.TaskRunID, taskrun.StatusCancelled, now)
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("TASKRUN_CANCEL_REJECTED", err.Error(), false, "validation"))
			return
		}
		if err := recordTaskRunExecutionUpdate(
			missionStore, taskGraphStore, value, "cancelled"); err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse(
				"MISSION_EVENT_UNAVAILABLE", err.Error(), true, "event"))
			return
		}
		writeJSON(writer, http.StatusOK, value)
	}))
	mux.HandleFunc("POST /v1/task-runs/{taskRunID}/effect-receipts", protected(func(writer http.ResponseWriter, request *http.Request) {
		defer request.Body.Close()
		var input effectReceiptRequest
		if err := decodeJSONRequest(writer, request, &input); err != nil {
			return
		}
		run, err := taskRunStore.Find(request.PathValue("taskRunID"))
		if errors.Is(err, taskrun.ErrNotFound) {
			writeJSON(writer, http.StatusNotFound, errorResponse("TASKRUN_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		graph, err := taskGraphStore.Find(run.TaskGraphID)
		task, found := graphTask(graph, run.TaskID)
		if err != nil || !found || !contains(task.Capabilities, input.Capability) {
			writeJSON(writer, http.StatusBadRequest, errorResponse("EFFECT_CAPABILITY_UNDECLARED", "Effect capability is not declared by the TaskGraph task", false, "validation"))
			return
		}
		if input.Status == "prepared" || input.Status == "unknown" {
			reconciliationTask, found := graphTask(graph, input.ReconciliationTaskID)
			if !found || reconciliationTask.TaskID == task.TaskID {
				writeJSON(writer, http.StatusBadRequest, errorResponse(
					"EFFECT_RECONCILIATION_TASK_UNDECLARED",
					"Prepared or unknown effects must reference a distinct TaskGraph reconciliation task",
					false,
					"validation",
				))
				return
			}
		}
		value, err := taskRunStore.RecordEffect(taskrun.EffectReceipt{
			EffectReceiptID: input.EffectReceiptID, TaskRunID: run.TaskRunID, IdempotencyKey: input.IdempotencyKey,
			Capability: input.Capability, TargetReference: input.TargetReference, Status: input.Status,
			ResultHash: input.ResultHash, ReconciliationTaskID: input.ReconciliationTaskID,
		})
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("INVALID_EFFECT_RECEIPT", err.Error(), false, "validation"))
			return
		}
		writeJSON(writer, http.StatusCreated, value)
	}))
	mux.HandleFunc("GET /v1/task-runs/{taskRunID}/effect-receipts", protected(func(writer http.ResponseWriter, request *http.Request) {
		if _, err := taskRunStore.Find(request.PathValue("taskRunID")); err != nil {
			writeJSON(writer, http.StatusNotFound, errorResponse("TASKRUN_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"items": taskRunStore.EffectReceipts(request.PathValue("taskRunID"))})
	}))
	mux.HandleFunc("POST /v1/effect-receipts/{effectReceiptID}/reconcile", protected(func(writer http.ResponseWriter, request *http.Request) {
		defer request.Body.Close()
		var input reconcileEffectRequest
		if err := decodeJSONRequest(writer, request, &input); err != nil {
			return
		}
		value, err := taskRunStore.ReconcileEffect(
			request.PathValue("effectReceiptID"), input.Status, input.ReconcilerRef,
			input.ReconciliationEvidenceRef, time.Now().UTC(),
		)
		if errors.Is(err, taskrun.ErrNotFound) {
			writeJSON(writer, http.StatusNotFound, errorResponse("EFFECT_RECEIPT_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		if err != nil {
			writeJSON(writer, http.StatusConflict, errorResponse("EFFECT_RECONCILIATION_REJECTED", err.Error(), false, "validation"))
			return
		}
		writeJSON(writer, http.StatusOK, value)
	}))
	mux.HandleFunc("POST /v1/effect-receipts/{effectReceiptID}/compensation-requests", protected(func(writer http.ResponseWriter, request *http.Request) {
		defer request.Body.Close()
		var input compensationRequestInput
		if err := decodeJSONRequest(writer, request, &input); err != nil {
			return
		}
		original, err := taskRunStore.FindEffect(request.PathValue("effectReceiptID"))
		if errors.Is(err, taskrun.ErrNotFound) {
			writeJSON(writer, http.StatusNotFound, errorResponse("EFFECT_RECEIPT_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		originalRun, originalTask, ok := taskRunTask(taskRunStore, taskGraphStore, original.TaskRunID)
		compensationRun, err := taskRunStore.Find(input.CompensationTaskRunID)
		if !ok || err != nil || originalRun.MissionID != compensationRun.MissionID ||
			originalRun.TaskGraphID != compensationRun.TaskGraphID || originalTask.Compensation == nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("COMPENSATION_TASK_UNDECLARED", "Compensation must use a declared TaskGraph task in the same Mission and graph", false, "validation"))
			return
		}
		compensationGraph, err := taskGraphStore.Find(compensationRun.TaskGraphID)
		compensationTask, found := graphTask(compensationGraph, compensationRun.TaskID)
		if err != nil || !found || compensationTask.ReadOnly ||
			originalTask.Compensation.TaskID != compensationTask.TaskID ||
			!contains(compensationTask.Capabilities, originalTask.Compensation.Capability) {
			writeJSON(writer, http.StatusBadRequest, errorResponse("COMPENSATION_CAPABILITY_UNDECLARED", "Compensation TaskRun does not match the declared write task and capability", false, "validation"))
			return
		}
		value, err := taskRunStore.RequestCompensation(taskrun.CompensationRequest{
			CompensationRequestID: input.CompensationRequestID, EffectReceiptID: original.EffectReceiptID,
			CompensationTaskRunID: compensationRun.TaskRunID, CompensationCapability: originalTask.Compensation.Capability,
			Reason: input.Reason, RequestedBy: input.RequestedBy, RequestEvidenceRef: input.RequestEvidenceRef,
		})
		if err != nil {
			writeJSON(writer, http.StatusConflict, errorResponse("COMPENSATION_REQUEST_REJECTED", err.Error(), false, "validation"))
			return
		}
		writeJSON(writer, http.StatusCreated, value)
	}))
	mux.HandleFunc("GET /v1/compensation-requests/{compensationRequestID}", protected(func(writer http.ResponseWriter, request *http.Request) {
		value, err := taskRunStore.FindCompensation(request.PathValue("compensationRequestID"))
		if errors.Is(err, taskrun.ErrNotFound) {
			writeJSON(writer, http.StatusNotFound, errorResponse("COMPENSATION_REQUEST_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		writeJSON(writer, http.StatusOK, value)
	}))
	mux.HandleFunc("POST /v1/compensation-requests/{compensationRequestID}/acknowledge", protected(func(writer http.ResponseWriter, request *http.Request) {
		defer request.Body.Close()
		var input compensationAcknowledgementRequest
		if err := decodeJSONRequest(writer, request, &input); err != nil {
			return
		}
		value, err := taskRunStore.AcknowledgeCompensation(
			request.PathValue("compensationRequestID"), input.WorkerRef,
			input.CompensationEffectReceiptID, input.AcknowledgementEvidenceRef, time.Now().UTC(),
		)
		if errors.Is(err, taskrun.ErrNotFound) {
			writeJSON(writer, http.StatusNotFound, errorResponse("COMPENSATION_REQUEST_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		if err != nil {
			writeJSON(writer, http.StatusConflict, errorResponse("COMPENSATION_ACKNOWLEDGEMENT_REJECTED", err.Error(), false, "validation"))
			return
		}
		writeJSON(writer, http.StatusOK, value)
	}))
	mux.HandleFunc("POST /v1/task-runs/{taskRunID}/leases", protected(func(writer http.ResponseWriter, request *http.Request) {
		defer request.Body.Close()
		var input acquireLeaseRequest
		if err := decodeJSONRequest(writer, request, &input); err != nil {
			return
		}
		run, task, ok := taskRunTask(taskRunStore, taskGraphStore, request.PathValue("taskRunID"))
		if !ok {
			writeJSON(writer, http.StatusBadRequest, errorResponse("TASKRUN_GRAPH_INVALID", "TaskRun graph or task was not found", false, "validation"))
			return
		}
		if !declaresResource(task, input.Resource.Kind, input.Mode) {
			writeJSON(writer, http.StatusBadRequest, errorResponse("LEASE_RESOURCE_UNDECLARED", "Lease resource is not declared by the TaskGraph task", false, "validation"))
			return
		}
		value, err := taskRunStore.AcquireLease(taskrun.Lease{
			LeaseID: input.LeaseID, TaskRunID: run.TaskRunID, Resource: input.Resource,
			HolderRef: run.WorkerRef, Mode: input.Mode, ExpiresAt: input.ExpiresAt,
		}, time.Now().UTC())
		if errors.Is(err, taskrun.ErrLeaseConflict) {
			writeJSON(writer, http.StatusConflict, errorResponse("LEASE_CONFLICT", err.Error(), true, "resource"))
			return
		}
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("INVALID_LEASE", err.Error(), false, "validation"))
			return
		}
		writeJSON(writer, http.StatusCreated, value)
	}))
	mux.HandleFunc("GET /v1/task-runs/{taskRunID}/leases", protected(func(writer http.ResponseWriter, request *http.Request) {
		if _, err := taskRunStore.Find(request.PathValue("taskRunID")); err != nil {
			writeJSON(writer, http.StatusNotFound, errorResponse("TASKRUN_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		leases, err := taskRunStore.Leases(request.PathValue("taskRunID"), time.Now().UTC())
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse("LEASES_UNAVAILABLE", err.Error(), false, "internal"))
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"items": leases})
	}))
	mux.HandleFunc("POST /v1/leases/{leaseID}/renew", protected(func(writer http.ResponseWriter, request *http.Request) {
		defer request.Body.Close()
		var input renewLeaseRequest
		if err := decodeJSONRequest(writer, request, &input); err != nil {
			return
		}
		value, err := taskRunStore.RenewLease(request.PathValue("leaseID"), input.HolderRef, input.ExpiresAt, time.Now().UTC())
		if errors.Is(err, taskrun.ErrNotFound) {
			writeJSON(writer, http.StatusNotFound, errorResponse("LEASE_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("LEASE_RENEWAL_REJECTED", err.Error(), false, "validation"))
			return
		}
		writeJSON(writer, http.StatusOK, value)
	}))
	mux.HandleFunc("POST /v1/leases/{leaseID}/release", protected(func(writer http.ResponseWriter, request *http.Request) {
		defer request.Body.Close()
		var input releaseLeaseRequest
		if err := decodeJSONRequest(writer, request, &input); err != nil {
			return
		}
		value, err := taskRunStore.ReleaseLease(request.PathValue("leaseID"), input.HolderRef, time.Now().UTC())
		if errors.Is(err, taskrun.ErrNotFound) {
			writeJSON(writer, http.StatusNotFound, errorResponse("LEASE_NOT_FOUND", err.Error(), false, "target"))
			return
		}
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("LEASE_RELEASE_REJECTED", err.Error(), false, "validation"))
			return
		}
		writeJSON(writer, http.StatusOK, value)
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
	// Optional SPA mount: AI_KERNEL_UI=spa serves the console-spa/dist embed at
	// both / and /console-spa/. The legacy console stays mounted and reachable
	// at /console/ in every mode; this switch only changes the root route.
	spaMode := strings.EqualFold(strings.TrimSpace(os.Getenv("AI_KERNEL_UI")), "spa")
	if spaMode {
		if spaFS, spaErr := consolespa.Files(); spaErr == nil {
			spaServer := http.FileServer(http.FS(spaFS))
			// SPA fallback: client-side routes (paths whose last segment has no
			// file extension) serve index.html so hard navigation/refresh works.
			spaHandler := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				last := path.Base(request.URL.Path)
				if last == "" || last == "." || !strings.Contains(last, ".") {
					http.ServeFileFS(writer, request, spaFS, "index.html")
					return
				}
				spaServer.ServeHTTP(writer, request)
			})
			mux.Handle("GET /console-spa/", http.StripPrefix("/console-spa/", spaHandler))
			mux.Handle("GET /", spaHandler)
			log.Printf("console-spa: AI_KERNEL_UI=spa, serving embedded SPA at / and /console-spa/ (legacy console remains at /console/)")
		} else {
			log.Printf("console-spa: AI_KERNEL_UI=spa requested but embed unavailable (%v); falling back to legacy console", spaErr)
			spaMode = false
		}
	}
	if !spaMode {
		mux.HandleFunc("GET /", func(writer http.ResponseWriter, request *http.Request) {
			if request.URL.Path != "/" {
				http.NotFound(writer, request)
				return
			}
			http.Redirect(writer, request, "/console/", http.StatusFound)
		})
	}

	// External review callback endpoint (WP0-2). The external conversation
	// endpoint signs the human decision with the shared HMAC secret; the
	// handler verifies signatures, enforces idempotency and persists the
	// ReviewDecision. Internal routes are /confirmations/{id}/decision and
	// /confirmations/{id}, mounted under /v1.
	callbackSecret := strings.TrimSpace(os.Getenv("AI_KERNEL_REVIEW_CALLBACK_SECRET"))
	if callbackSecret == "" {
		callbackSecret = "kernel-review-dev-secret"
		log.Printf("review callback: AI_KERNEL_REVIEW_CALLBACK_SECRET unset, using development secret; production must set it")
	}
	// Method-specific subtree registration avoids a conflict with the
	// catch-all "GET /" SPA route while still serving both the decision
	// (POST) and status (GET) routes owned by the callback handler.
	callbackHandler := http.StripPrefix("/v1", review.NewCallbackHandler(reviewStore, callbackSecret).Handler())
	mux.Handle("GET /v1/confirmations/", callbackHandler)
	mux.Handle("POST /v1/confirmations/", callbackHandler)
	registerReviewChallengeRoute(mux, reviewStore, callbackSecret, protected)

	registerTaskPackRoutes(mux, taskPackStore, projectMapPath, protectedActor, protected)

	telemetryInstance, err := telemetry.New(otelTelemetryEnabled())
	if err != nil {
		return nil, fmt.Errorf("init telemetry: %w", err)
	}
	handler := withCORS(mux)
	if telemetryInstance.Enabled() {
		handler = telemetryInstance.Middleware(handler)
	}

	return &http.Server{
		Addr:              gatewayListenAddr(),
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}, nil
}

// otelTelemetryEnabled returns whether the gateway should record
// OpenTelemetry metrics/tracing (G-2). Disabled by default to keep tests and
// local runs free of collector output; enabled with AI_KERNEL_OTEL_ENABLED=true.
func otelTelemetryEnabled() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("AI_KERNEL_OTEL_ENABLED")), "true")
}

// gatewayListenAddr returns the gateway listen address from
// AI_KERNEL_LISTEN_ADDR (e.g. ":9090" or "127.0.0.1:9090"), falling back to
// the historical default ":8088". Kept as a small helper so the listener
// remains configurable without a config file dependency.
func gatewayListenAddr() string {
	if addr := strings.TrimSpace(os.Getenv("AI_KERNEL_LISTEN_ADDR")); addr != "" {
		return addr
	}
	return ":8088"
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
	raw := strings.Split(rawPaths, string(os.PathListSeparator))
	paths := make([]string, 0, len(raw))
	for _, item := range raw {
		item = strings.TrimSpace(item)
		if item != "" {
			paths = append(paths, item)
		}
	}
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

// kernelRoot returns the directory containing the running gateway executable.
// All default relative data/example paths are resolved against this root so the
// gateway behaves identically regardless of the current working directory.
var (
	kernelRootOnce sync.Once
	kernelRootPath string
)

func kernelRoot() string {
	kernelRootOnce.Do(func() {
		exe, err := os.Executable()
		if err != nil {
			log.Printf("kernel: cannot locate gateway executable: %v; falling back to current directory", err)
			cwd, cwdErr := os.Getwd()
			if cwdErr != nil {
				kernelRootPath = "."
				return
			}
			kernelRootPath = cwd
			return
		}
		kernelRootPath = filepath.Dir(exe)
	})
	return kernelRootPath
}

// resolveKernelPath resolves a possibly relative path against the
// executable-located kernel root; absolute and empty paths are returned
// unchanged.
func resolveKernelPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" || filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(kernelRoot(), path)
}

// checkCWD warns when the gateway is started from a directory other than the
// executable-located kernel root and confirms that relative data/example paths
// are resolved against that root.
func checkCWD() {
	root := kernelRoot()
	cwd, err := os.Getwd()
	if err != nil {
		log.Printf("kernel: cannot read current working directory: %v", err)
		return
	}
	if filepath.Clean(cwd) != filepath.Clean(root) {
		log.Printf(
			"kernel: current working directory %q differs from executable-located kernel root %q; resolving relative data/examples paths against the kernel root",
			cwd, root,
		)
	}
}

func auditPathFromEnvironment() string {
	if path := strings.TrimSpace(os.Getenv("AI_KERNEL_AUDIT_PATH")); path != "" {
		return path
	}
	return resolveKernelPath(filepath.Join("data", "audit.jsonl"))
}

func auditAnchorPathFromEnvironment() string {
	if path := strings.TrimSpace(os.Getenv("AI_KERNEL_AUDIT_ANCHOR_PATH")); path != "" {
		return path
	}
	return resolveKernelPath(filepath.Join("data", "audit-anchors.jsonl"))
}

func newAuditStoreFromEnvironment() (*audit.Store, error) {
	stateMode := strings.TrimSpace(os.Getenv("AI_KERNEL_AUDIT_STATE_MODE"))
	if stateMode == "" {
		stateMode = "local-jsonl"
	}
	if stateMode != "local-jsonl" && stateMode != "redis-cas" {
		return nil, fmt.Errorf("unsupported AI_KERNEL_AUDIT_STATE_MODE %q", stateMode)
	}
	options := audit.Options{
		HMACSecret: strings.TrimSpace(os.Getenv("AI_KERNEL_AUDIT_HMAC_SECRET")),
		AnchorPath: auditAnchorPathFromEnvironment(),
	}
	if stateMode == "redis-cas" {
		address := strings.TrimSpace(os.Getenv("AI_KERNEL_SCHEDULER_REDIS_ADDRESS"))
		if address == "" {
			return nil, errors.New("AI_KERNEL_SCHEDULER_REDIS_ADDRESS is required for Redis audit state")
		}
		tlsText := strings.TrimSpace(os.Getenv("AI_KERNEL_SCHEDULER_REDIS_TLS"))
		tlsEnabled, err := strconv.ParseBool(tlsText)
		if tlsText != "" && err != nil {
			return nil, errors.New("AI_KERNEL_SCHEDULER_REDIS_TLS must be true or false")
		}
		client := scheduler.RedisCoordinator{
			Address:  address,
			Key:      strings.TrimSpace(os.Getenv("AI_KERNEL_SCHEDULER_REDIS_KEY")),
			Password: os.Getenv("AI_KERNEL_SCHEDULER_REDIS_PASSWORD"),
			TLS:      tlsEnabled,
		}
		options.Backend = audit.RedisStateBackend{Client: client, Key: strings.TrimSpace(os.Getenv("AI_KERNEL_AUDIT_REDIS_STATE_KEY"))}
	}
	return audit.NewPersistentStoreWithOptions(auditPathFromEnvironment(), options)
}

func projectMapPathFromEnvironment() string {
	if path := strings.TrimSpace(os.Getenv("AI_KERNEL_PROJECT_MAP")); path != "" {
		return path
	}
	return resolveKernelPath(filepath.Join("examples", "project-studio", "project-map.json"))
}

func assetRegistryPathFromEnvironment() string {
	if path := strings.TrimSpace(os.Getenv("AI_KERNEL_ASSET_REGISTRY")); path != "" {
		return path
	}
	return resolveKernelPath(filepath.Join("examples", "assets", "sources.example.json"))
}

func missionPathFromEnvironment() string {
	if path := strings.TrimSpace(os.Getenv("AI_KERNEL_MISSION_PATH")); path != "" {
		return path
	}
	return resolveKernelPath(filepath.Join("data", "missions"))
}

func taskGraphPathFromEnvironment() string {
	if path := strings.TrimSpace(os.Getenv("AI_KERNEL_TASKGRAPH_PATH")); path != "" {
		return path
	}
	return resolveKernelPath(filepath.Join("data", "taskgraphs"))
}

func taskRunPathFromEnvironment() string {
	if path := strings.TrimSpace(os.Getenv("AI_KERNEL_TASKRUN_PATH")); path != "" {
		return path
	}
	return resolveKernelPath(filepath.Join("data", "task-runs"))
}

func schedulerPathFromEnvironment() string {
	if path := strings.TrimSpace(os.Getenv("AI_KERNEL_SCHEDULER_PATH")); path != "" {
		return path
	}
	return resolveKernelPath(filepath.Join("data", "scheduler"))
}

func newSchedulerStoreFromEnvironment() (*scheduler.Store, error) {
	coordinatorMode := strings.TrimSpace(os.Getenv("AI_KERNEL_SCHEDULER_COORDINATOR_MODE"))
	stateMode := strings.TrimSpace(os.Getenv("AI_KERNEL_SCHEDULER_STATE_MODE"))
	if coordinatorMode == "" {
		coordinatorMode = "local-json"
	}
	if stateMode == "" {
		stateMode = "local-json"
	}
	if coordinatorMode != "local-json" && coordinatorMode != "redis-lease" {
		return nil, fmt.Errorf("unsupported AI_KERNEL_SCHEDULER_COORDINATOR_MODE %q", coordinatorMode)
	}
	if stateMode != "local-json" && stateMode != "redis-cas" {
		return nil, fmt.Errorf("unsupported AI_KERNEL_SCHEDULER_STATE_MODE %q", stateMode)
	}
	if coordinatorMode == "local-json" && stateMode == "local-json" {
		return scheduler.NewPersistentStore(schedulerPathFromEnvironment())
	}
	address := strings.TrimSpace(os.Getenv("AI_KERNEL_SCHEDULER_REDIS_ADDRESS"))
	if address == "" {
		return nil, errors.New("AI_KERNEL_SCHEDULER_REDIS_ADDRESS is required for Redis scheduler coordination or state")
	}
	tlsText := strings.TrimSpace(os.Getenv("AI_KERNEL_SCHEDULER_REDIS_TLS"))
	tlsEnabled, err := strconv.ParseBool(tlsText)
	if tlsText != "" && err != nil {
		return nil, errors.New("AI_KERNEL_SCHEDULER_REDIS_TLS must be true or false")
	}
	client := scheduler.RedisCoordinator{
		Address:  address,
		Key:      strings.TrimSpace(os.Getenv("AI_KERNEL_SCHEDULER_REDIS_KEY")),
		Password: os.Getenv("AI_KERNEL_SCHEDULER_REDIS_PASSWORD"),
		TLS:      tlsEnabled,
	}
	var coordinator scheduler.Coordinator
	if coordinatorMode == "redis-lease" {
		coordinator = client
	}
	var backend scheduler.StateBackend
	if stateMode == "redis-cas" {
		backend = scheduler.RedisStateBackend{Client: client, Key: strings.TrimSpace(os.Getenv("AI_KERNEL_SCHEDULER_REDIS_STATE_KEY"))}
	}
	return scheduler.NewPersistentStoreWithCoordinatorAndBackend(schedulerPathFromEnvironment(), coordinator, backend)
}

func newMissionStoreFromEnvironment() (*mission.Store, error) {
	stateMode := strings.TrimSpace(os.Getenv("AI_KERNEL_MISSION_STATE_MODE"))
	if stateMode == "" {
		stateMode = "local-json"
	}
	if stateMode != "local-json" && stateMode != "redis-cas" {
		return nil, fmt.Errorf("unsupported AI_KERNEL_MISSION_STATE_MODE %q", stateMode)
	}
	if stateMode == "local-json" {
		return mission.NewPersistentStore(missionPathFromEnvironment())
	}
	address := strings.TrimSpace(os.Getenv("AI_KERNEL_SCHEDULER_REDIS_ADDRESS"))
	if address == "" {
		return nil, errors.New("AI_KERNEL_SCHEDULER_REDIS_ADDRESS is required for Redis Mission state")
	}
	tlsText := strings.TrimSpace(os.Getenv("AI_KERNEL_SCHEDULER_REDIS_TLS"))
	tlsEnabled, err := strconv.ParseBool(tlsText)
	if tlsText != "" && err != nil {
		return nil, errors.New("AI_KERNEL_SCHEDULER_REDIS_TLS must be true or false")
	}
	client := scheduler.RedisCoordinator{
		Address:  address,
		Key:      strings.TrimSpace(os.Getenv("AI_KERNEL_SCHEDULER_REDIS_KEY")),
		Password: os.Getenv("AI_KERNEL_SCHEDULER_REDIS_PASSWORD"),
		TLS:      tlsEnabled,
	}
	backend := mission.RedisStateBackend{Client: client, Key: strings.TrimSpace(os.Getenv("AI_KERNEL_MISSION_REDIS_STATE_KEY"))}
	return mission.NewPersistentStoreWithBackend(missionPathFromEnvironment(), backend)
}

func newTaskGraphStoreFromEnvironment() (*taskgraph.Store, error) {
	stateMode := strings.TrimSpace(os.Getenv("AI_KERNEL_TASKGRAPH_STATE_MODE"))
	if stateMode == "" {
		stateMode = "local-json"
	}
	if stateMode != "local-json" && stateMode != "redis-cas" {
		return nil, fmt.Errorf("unsupported AI_KERNEL_TASKGRAPH_STATE_MODE %q", stateMode)
	}
	if stateMode == "local-json" {
		return taskgraph.NewPersistentStore(taskGraphPathFromEnvironment())
	}
	address := strings.TrimSpace(os.Getenv("AI_KERNEL_SCHEDULER_REDIS_ADDRESS"))
	if address == "" {
		return nil, errors.New("AI_KERNEL_SCHEDULER_REDIS_ADDRESS is required for Redis TaskGraph state")
	}
	tlsText := strings.TrimSpace(os.Getenv("AI_KERNEL_SCHEDULER_REDIS_TLS"))
	tlsEnabled, err := strconv.ParseBool(tlsText)
	if tlsText != "" && err != nil {
		return nil, errors.New("AI_KERNEL_SCHEDULER_REDIS_TLS must be true or false")
	}
	client := scheduler.RedisCoordinator{
		Address:  address,
		Key:      strings.TrimSpace(os.Getenv("AI_KERNEL_SCHEDULER_REDIS_KEY")),
		Password: os.Getenv("AI_KERNEL_SCHEDULER_REDIS_PASSWORD"),
		TLS:      tlsEnabled,
	}
	backend := taskgraph.RedisStateBackend{Client: client, Key: strings.TrimSpace(os.Getenv("AI_KERNEL_TASKGRAPH_REDIS_STATE_KEY"))}
	return taskgraph.NewPersistentStoreWithBackend(taskGraphPathFromEnvironment(), backend)
}

func newTaskRunStoreFromEnvironment() (*taskrun.Store, error) {
	stateMode := strings.TrimSpace(os.Getenv("AI_KERNEL_TASKRUN_STATE_MODE"))
	if stateMode == "" {
		stateMode = "local-json"
	}
	if stateMode != "local-json" && stateMode != "redis-cas" {
		return nil, fmt.Errorf("unsupported AI_KERNEL_TASKRUN_STATE_MODE %q", stateMode)
	}
	if stateMode == "local-json" {
		return taskrun.NewPersistentStore(taskRunPathFromEnvironment())
	}
	address := strings.TrimSpace(os.Getenv("AI_KERNEL_SCHEDULER_REDIS_ADDRESS"))
	if address == "" {
		return nil, errors.New("AI_KERNEL_SCHEDULER_REDIS_ADDRESS is required for Redis TaskRun state")
	}
	tlsText := strings.TrimSpace(os.Getenv("AI_KERNEL_SCHEDULER_REDIS_TLS"))
	tlsEnabled, err := strconv.ParseBool(tlsText)
	if tlsText != "" && err != nil {
		return nil, errors.New("AI_KERNEL_SCHEDULER_REDIS_TLS must be true or false")
	}
	client := scheduler.RedisCoordinator{
		Address:  address,
		Key:      strings.TrimSpace(os.Getenv("AI_KERNEL_SCHEDULER_REDIS_KEY")),
		Password: os.Getenv("AI_KERNEL_SCHEDULER_REDIS_PASSWORD"),
		TLS:      tlsEnabled,
	}
	backend := taskrun.RedisStateBackend{Client: client, Key: strings.TrimSpace(os.Getenv("AI_KERNEL_TASKRUN_REDIS_STATE_KEY"))}
	return taskrun.NewPersistentStoreWithBackend(taskRunPathFromEnvironment(), backend)
}

func newReviewStoreFromEnvironment() (*review.Store, error) {
	stateMode := strings.TrimSpace(os.Getenv("AI_KERNEL_REVIEW_STATE_MODE"))
	if stateMode == "" {
		stateMode = "local-json"
	}
	if stateMode != "local-json" && stateMode != "redis-cas" {
		return nil, fmt.Errorf("unsupported AI_KERNEL_REVIEW_STATE_MODE %q", stateMode)
	}
	if stateMode == "local-json" {
		return review.NewPersistentStore(reviewPathFromEnvironment())
	}
	address := strings.TrimSpace(os.Getenv("AI_KERNEL_SCHEDULER_REDIS_ADDRESS"))
	if address == "" {
		return nil, errors.New("AI_KERNEL_SCHEDULER_REDIS_ADDRESS is required for Redis review state")
	}
	tlsText := strings.TrimSpace(os.Getenv("AI_KERNEL_SCHEDULER_REDIS_TLS"))
	tlsEnabled, err := strconv.ParseBool(tlsText)
	if tlsText != "" && err != nil {
		return nil, errors.New("AI_KERNEL_SCHEDULER_REDIS_TLS must be true or false")
	}
	client := scheduler.RedisCoordinator{
		Address:  address,
		Key:      strings.TrimSpace(os.Getenv("AI_KERNEL_SCHEDULER_REDIS_KEY")),
		Password: os.Getenv("AI_KERNEL_SCHEDULER_REDIS_PASSWORD"),
		TLS:      tlsEnabled,
	}
	backend := review.RedisStateBackend{Client: client, Key: strings.TrimSpace(os.Getenv("AI_KERNEL_REVIEW_REDIS_STATE_KEY"))}
	return review.NewPersistentStoreWithBackend(reviewPathFromEnvironment(), backend)
}

func idempotencyStoreFromEnvironment() (gateway.IdempotencyStore, time.Duration, error) {
	mode := strings.TrimSpace(os.Getenv("AI_KERNEL_IDEMPOTENCY_MODE"))
	if mode == "" {
		mode = "audit-local"
	}
	if mode != "audit-local" && mode != "redis-claim" {
		return nil, 0, fmt.Errorf("unsupported AI_KERNEL_IDEMPOTENCY_MODE %q", mode)
	}
	ttl := idempotencyTTLFromEnvironment()
	if mode == "audit-local" {
		return nil, ttl, nil
	}
	address := strings.TrimSpace(os.Getenv("AI_KERNEL_SCHEDULER_REDIS_ADDRESS"))
	if address == "" {
		return nil, 0, errors.New("AI_KERNEL_SCHEDULER_REDIS_ADDRESS is required for Redis idempotency")
	}
	tlsText := strings.TrimSpace(os.Getenv("AI_KERNEL_SCHEDULER_REDIS_TLS"))
	tlsEnabled, err := strconv.ParseBool(tlsText)
	if tlsText != "" && err != nil {
		return nil, 0, errors.New("AI_KERNEL_SCHEDULER_REDIS_TLS must be true or false")
	}
	client := scheduler.RedisCoordinator{
		Address:  address,
		Key:      strings.TrimSpace(os.Getenv("AI_KERNEL_SCHEDULER_REDIS_KEY")),
		Password: os.Getenv("AI_KERNEL_SCHEDULER_REDIS_PASSWORD"),
		TLS:      tlsEnabled,
	}
	return gateway.RedisIdempotencyStore{Client: client, Key: strings.TrimSpace(os.Getenv("AI_KERNEL_IDEMPOTENCY_REDIS_KEY"))}, ttl, nil
}

func idempotencyTTLFromEnvironment() time.Duration {
	seconds, err := strconv.Atoi(strings.TrimSpace(os.Getenv("AI_KERNEL_IDEMPOTENCY_PENDING_TTL_SECONDS")))
	if err != nil || seconds <= 0 {
		seconds = 300
	}
	return time.Duration(seconds) * time.Second
}

func schedulerNodeIDFromEnvironment() string {
	return strings.TrimSpace(os.Getenv("AI_KERNEL_SCHEDULER_NODE_ID"))
}

func schedulerCoordinatorTTLFromEnvironment() time.Duration {
	seconds, err := strconv.Atoi(strings.TrimSpace(os.Getenv("AI_KERNEL_SCHEDULER_COORDINATOR_TTL_SECONDS")))
	if err != nil || seconds <= 0 {
		seconds = 15
	}
	return time.Duration(seconds) * time.Second
}

func reconcileExpiredTaskRuns(
	missionStore *mission.Store,
	taskGraphStore *taskgraph.Store,
	schedulerStore *scheduler.Store,
	taskRunStore *taskrun.Store,
	at time.Time,
) error {
	expired, err := schedulerStore.RecoverExpired(at)
	if err != nil {
		return err
	}
	for _, scheduled := range expired {
		if scheduled.TaskRunID == "" {
			continue
		}
		run, err := taskRunStore.MarkLost(scheduled.TaskRunID, at)
		if errors.Is(err, taskrun.ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		if err := recordTaskRunExecutionUpdate(
			missionStore, taskGraphStore, run, "lease_expired"); err != nil {
			return err
		}
	}
	return nil
}

func recordTaskRunExecutionUpdate(
	missionStore *mission.Store,
	taskGraphStore *taskgraph.Store,
	run taskrun.Run,
	lifecycle string,
) error {
	graph, err := taskGraphStore.Find(run.TaskGraphID)
	if err != nil {
		return err
	}
	task, found := graphTask(graph, run.TaskID)
	if !found || graph.MissionID != run.MissionID {
		return errors.New("TaskRun does not match a declared Mission TaskGraph task")
	}
	return missionStore.RecordExecutionUpdate(run.MissionID, mission.ExecutionUpdate{
		TaskGraphID: run.TaskGraphID,
		TaskID:      run.TaskID,
		Role:        task.Role,
		ReadOnly:    task.ReadOnly,
		Status:      string(run.Status),
		Lifecycle:   lifecycle,
		Attempt:     run.Attempt,
	}, run.UpdatedAt)
}

func missionEventCursor(request *http.Request) uint64 {
	value := strings.TrimSpace(request.URL.Query().Get("after"))
	if value == "" {
		value = strings.TrimSpace(request.Header.Get("Last-Event-ID"))
	}
	cursor, err := strconv.ParseUint(value, 10, 64)
	if err != nil {
		return 0
	}
	return cursor
}

func graphTask(graph taskgraph.Graph, taskID string) (taskgraph.Task, bool) {
	for _, task := range graph.Tasks {
		if task.TaskID == taskID {
			return task, true
		}
	}
	return taskgraph.Task{}, false
}

func evidenceRequirementsSatisfied(requirements []taskgraph.EvidenceRequirement, bundle review.Bundle) bool {
	for _, requirement := range requirements {
		if !requirement.Required {
			continue
		}
		matched := false
		for _, item := range bundle.Items {
			if item.EvidenceID == requirement.EvidenceID &&
				item.Kind == requirement.Kind &&
				strings.TrimSpace(item.Reference) != "" {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

func schedulingCandidates(graph taskgraph.Graph, allowWrites bool) ([]scheduler.Candidate, error) {
	candidates := make([]scheduler.Candidate, 0, len(graph.Tasks))
	for _, task := range graph.Tasks {
		writeEligible := !task.ReadOnly
		if writeEligible {
			if !allowWrites {
				return nil, fmt.Errorf("TaskGraph task %q is write-capable and requires schedule-confirm", task.TaskID)
			}
			if !task.ConfirmationRequired || len(task.Capabilities) == 0 || len(task.Resources) == 0 {
				return nil, fmt.Errorf(
					"write TaskGraph task %q requires confirmationRequired, capabilities, and resources",
					task.TaskID,
				)
			}
		}
		candidates = append(candidates, scheduler.Candidate{
			MissionID: graph.MissionID, TaskGraphID: graph.TaskGraphID, TaskID: task.TaskID,
			DependsOn: task.DependsOn, ReadOnly: task.ReadOnly, WriteEligible: writeEligible,
			TimeoutSeconds: task.TimeoutSeconds,
		})
	}
	return candidates, nil
}

func hasDeclaredResourceLeases(
	store *taskrun.Store,
	taskRunID string,
	resources []taskgraph.Resource,
	at time.Time,
) bool {
	if len(resources) == 0 {
		return true
	}
	leases, err := store.Leases(taskRunID, at)
	if err != nil {
		return false
	}
	for _, resource := range resources {
		matched := false
		for _, lease := range leases {
			if lease.Status == "active" && lease.Resource.Kind == resource.Kind && lease.Mode == resource.Mode {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func taskRunTask(runs *taskrun.Store, graphs *taskgraph.Store, taskRunID string) (taskrun.Run, taskgraph.Task, bool) {
	run, err := runs.Find(taskRunID)
	if err != nil {
		return taskrun.Run{}, taskgraph.Task{}, false
	}
	graph, err := graphs.Find(run.TaskGraphID)
	if err != nil {
		return taskrun.Run{}, taskgraph.Task{}, false
	}
	task, found := graphTask(graph, run.TaskID)
	return run, task, found
}

func declaresResource(task taskgraph.Task, kind, mode string) bool {
	for _, resource := range task.Resources {
		if resource.Kind == kind && resource.Mode == mode {
			return true
		}
	}
	return false
}

func decodeJSONRequest(writer http.ResponseWriter, request *http.Request, target any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeJSON(writer, http.StatusBadRequest, errorResponse("INVALID_REQUEST", "invalid JSON request", false, "validation"))
		return err
	}
	return nil
}

func taskPackPathFromEnvironment() string {
	if path := strings.TrimSpace(os.Getenv("AI_KERNEL_TASKPACK_PATH")); path != "" {
		return path
	}
	return resolveKernelPath(filepath.Join("data", "taskpacks"))
}

func methodPackPathFromEnvironment() string {
	if path := strings.TrimSpace(os.Getenv("AI_KERNEL_METHOD_PACK_PATH")); path != "" {
		return path
	}
	return resolveKernelPath(filepath.Join("data", "method-packs"))
}

func reviewPathFromEnvironment() string {
	if path := strings.TrimSpace(os.Getenv("AI_KERNEL_REVIEW_PATH")); path != "" {
		return path
	}
	return resolveKernelPath(filepath.Join("data", "reviews"))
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
	} else if errors.Is(err, gateway.ErrIdempotencyInProgress) {
		status = http.StatusConflict
		code = "IDEMPOTENCY_IN_PROGRESS"
		blockerKind = "idempotency"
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

func writeSSEEvent(writer http.ResponseWriter, event mission.Event) {
	encoded, err := json.Marshal(event)
	if err != nil {
		return
	}
	eventName := "mission"
	if event.Type == mission.EventExecutionUpdated {
		eventName = "execution"
	}
	_, _ = fmt.Fprintf(writer, "id: %d\nevent: %s\ndata: %s\n\n", event.Sequence, eventName, encoded)
}

func checkpointEvidenceBundles(store *taskrun.Store, missionID string) []review.Bundle {
	runs := store.List(missionID)
	bundles := make([]review.Bundle, 0, len(runs))
	for _, run := range runs {
		for _, checkpoint := range store.Checkpoints(run.TaskRunID) {
			if len(checkpoint.ArtifactRefs) == 0 {
				continue
			}
			items := make([]review.EvidenceItem, 0, len(checkpoint.ArtifactRefs))
			for index, reference := range checkpoint.ArtifactRefs {
				reference = strings.TrimSpace(reference)
				if reference == "" {
					continue
				}
				items = append(items, checkpointEvidenceItem(checkpoint.Sequence, index+1, reference))
			}
			if len(items) == 0 {
				continue
			}
			bundles = append(bundles, review.Bundle{
				EvidenceBundleID: "checkpoint-" + checkpoint.CheckpointID,
				MissionID:        run.MissionID,
				TaskRunID:        run.TaskRunID,
				Status:           "complete",
				Items:            items,
				ReviewRef:        "checkpoint://" + checkpoint.CheckpointID,
				RecordedAt:       checkpoint.RecordedAt,
			})
		}
	}
	return bundles
}

func checkpointEvidenceItem(sequence, index int, reference string) review.EvidenceItem {
	kind := "artifact"
	evidenceID := fmt.Sprintf("checkpoint-artifact-%d-%d", sequence, index)
	if strings.HasPrefix(reference, "artifact://aios-native-test-output/") {
		evidenceID = fmt.Sprintf("native-test-output-%d-%d", sequence, index)
	} else if strings.HasPrefix(reference, "artifact://aios-native-test/") {
		evidenceID = fmt.Sprintf("focused-test-output-%d-%d", sequence, index)
		kind = "test"
	} else if strings.HasPrefix(reference, "artifact://aios-native-patch/") {
		evidenceID = fmt.Sprintf("worktree-diff-%d-%d", sequence, index)
	}
	return review.EvidenceItem{
		EvidenceID: evidenceID,
		Kind:       kind,
		Reference:  reference,
		Required:   false,
	}
}

func withCORS(next http.Handler) http.Handler {
	allowed := allowedOriginsFromEnvironment()
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		origin := strings.TrimSpace(request.Header.Get("Origin"))
		if origin != "" && allowed[origin] {
			writer.Header().Set("Access-Control-Allow-Origin", origin)
			writer.Header().Set("Vary", "Origin")
			writer.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
			writer.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, OPTIONS")
		}
		if request.Method == http.MethodOptions {
			if origin == "" || !allowed[origin] {
				http.Error(writer, "origin is not allowed", http.StatusForbidden)
				return
			}
			writer.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(writer, request)
	})
}

func allowedOriginsFromEnvironment() map[string]bool {
	raw := strings.TrimSpace(os.Getenv("AI_KERNEL_ALLOWED_ORIGINS"))
	if raw == "" {
		raw = "http://127.0.0.1:5173,http://localhost:5173,http://127.0.0.1:3000,http://localhost:3000,https://aios-harness.local"
	}
	result := make(map[string]bool)
	for _, origin := range strings.Split(raw, ",") {
		if normalized := strings.TrimSpace(origin); normalized != "" {
			result[normalized] = true
		}
	}
	return result
}

// extractBearerToken extracts the Bearer token from the Authorization header.
func extractBearerToken(request *http.Request) string {
	const prefix = "Bearer "
	value := strings.TrimSpace(request.Header.Get("Authorization"))
	if !strings.HasPrefix(value, prefix) {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(value, prefix))
}

// adminOnly wraps a handler to require admin role.
func adminOnly(userService *usermgmt.Service, next http.HandlerFunc) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		session := userService.AuthenticateToken(extractBearerToken(request))
		if session == nil {
			writeJSON(writer, http.StatusUnauthorized, errorResponse("UNAUTHORIZED", "authentication required", false, "auth"))
			return
		}
		if session.Role != usermgmt.RoleAdmin {
			writeJSON(writer, http.StatusForbidden, errorResponse("FORBIDDEN", "admin role required", false, "auth"))
			return
		}
		next(writer, request)
	}
}
