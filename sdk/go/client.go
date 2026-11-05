// Package sdk provides a small Go client for the public AI Development Kernel API.
package sdk

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/taskcontext"
)

var ErrInvalidBaseURL = errors.New("kernel base URL must be an absolute HTTP URL")

type Client struct {
	baseURL     string
	httpClient  *http.Client
	bearerToken string
}

type Option func(*Client)

func WithHTTPClient(client *http.Client) Option {
	return func(result *Client) {
		if client != nil {
			result.httpClient = client
		}
	}
}

func WithBearerToken(token string) Option {
	return func(result *Client) {
		result.bearerToken = strings.TrimSpace(token)
	}
}

func New(baseURL string, options ...Option) (*Client, error) {
	parsed, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" ||
		(parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil, ErrInvalidBaseURL
	}
	result := &Client{
		baseURL: strings.TrimRight(parsed.String(), "/"),
		httpClient: &http.Client{
			Timeout: 15 * time.Second,
		},
	}
	for _, option := range options {
		option(result)
	}
	return result, nil
}

type Actor struct {
	Subject  string   `json:"subject"`
	TenantID string   `json:"tenantId"`
	Roles    []string `json:"roles"`
}

type Confirmation struct {
	ChallengeID string    `json:"challengeId"`
	ApprovedAt  time.Time `json:"approvedAt"`
}

type CommandRequest struct {
	Command        string         `json:"command"`
	IdempotencyKey string         `json:"idempotencyKey"`
	Actor          Actor          `json:"actor"`
	Payload        map[string]any `json:"payload"`
	Confirmation   *Confirmation  `json:"confirmation,omitempty"`
	TraceID        string         `json:"traceId,omitempty"`
}

type WorkflowStep struct {
	StepID               string         `json:"stepId"`
	Command              string         `json:"command"`
	Payload              map[string]any `json:"payload,omitempty"`
	ConfirmationRequired bool           `json:"confirmationRequired,omitempty"`
	DependsOn            []string       `json:"dependsOn,omitempty"`
	When                 string         `json:"when,omitempty"`
	Compensation         *Compensation  `json:"compensation,omitempty"`
}

type Compensation struct {
	Command              string         `json:"command"`
	Payload              map[string]any `json:"payload,omitempty"`
	ConfirmationRequired bool           `json:"confirmationRequired,omitempty"`
}

type WorkflowDefinition struct {
	WorkflowID string         `json:"workflowId"`
	Version    string         `json:"version"`
	Steps      []WorkflowStep `json:"steps"`
}

type WorkflowRequest struct {
	Workflow       WorkflowDefinition       `json:"workflow"`
	Actor          Actor                    `json:"actor"`
	IdempotencyKey string                   `json:"idempotencyKey"`
	Confirmations  map[string]*Confirmation `json:"confirmations,omitempty"`
}

type Evidence struct {
	ExecutionID           string    `json:"executionId"`
	Command               string    `json:"command"`
	RequestHash           string    `json:"requestHash"`
	ConfirmationReference string    `json:"confirmationReference,omitempty"`
	TargetReference       string    `json:"targetReference"`
	ResultHash            string    `json:"resultHash"`
	RecordedAt            time.Time `json:"recordedAt"`
}

type CommandResponse struct {
	Replayed bool     `json:"replayed"`
	Evidence Evidence `json:"evidence"`
	Result   any      `json:"result"`
}

type WorkflowStepResponse struct {
	StepID   string      `json:"stepId"`
	Command  string      `json:"command"`
	Record   AuditRecord `json:"record"`
	Replayed bool        `json:"replayed"`
	Status   string      `json:"status"`
	Reason   string      `json:"reason,omitempty"`
}

type WorkflowResponse struct {
	WorkflowID string                 `json:"workflowId"`
	Steps      []WorkflowStepResponse `json:"steps"`
}

type AuditRecord struct {
	Evidence Evidence `json:"evidence"`
	Result   any      `json:"result"`
}

type Capability struct {
	Command              string   `json:"command"`
	RequiredRoles        []string `json:"requiredRoles"`
	ConfirmationRequired bool     `json:"confirmationRequired"`
}

type HostCapability struct {
	Command       string `json:"command"`
	Active        bool   `json:"active"`
	Owner         string `json:"owner"`
	RiskLevel     string `json:"riskLevel"`
	PolicyAligned bool   `json:"policyAligned"`
}

type Host struct {
	HostID       string           `json:"hostId"`
	Version      string           `json:"version"`
	Capabilities []HostCapability `json:"capabilities"`
}

type GovernanceStatus struct {
	ContractVersion  string       `json:"contractVersion"`
	CommandTimeoutMs int64        `json:"commandTimeoutMs"`
	Capabilities     []Capability `json:"capabilities"`
	Hosts            []Host       `json:"hosts"`
	AuditChain       AuditChain   `json:"auditChain"`
}

type AssetFingerprint struct {
	Available bool   `json:"available"`
	Commit    string `json:"commit,omitempty"`
	Branch    string `json:"branch,omitempty"`
	Failure   string `json:"failure,omitempty"`
}

type AssetSkill struct {
	ID string `json:"id"`
}

type AssetSource struct {
	ID          string           `json:"id"`
	Kind        string           `json:"kind"`
	Owner       string           `json:"owner,omitempty"`
	ReadOnly    bool             `json:"readOnly"`
	Available   bool             `json:"available"`
	Fingerprint AssetFingerprint `json:"fingerprint"`
	Failure     string           `json:"failure,omitempty"`
	Skills      []AssetSkill     `json:"skills"`
}

type AssetCatalog struct {
	Version string        `json:"version"`
	Sources []AssetSource `json:"sources"`
}

type TaskContextRequest struct {
	TaskID   string   `json:"taskId"`
	SkillIDs []string `json:"skillIds,omitempty"`
}

type AuditChain struct {
	Enabled       bool   `json:"enabled"`
	Valid         bool   `json:"valid"`
	Records       int64  `json:"records"`
	LegacyRecords int64  `json:"legacyRecords"`
	LatestHash    string `json:"latestHash,omitempty"`
	Failure       string `json:"failure,omitempty"`
}

type APIError struct {
	StatusCode int
	Code       string
	Message    string
	Retryable  bool
}

func (e *APIError) Error() string {
	if e.Code == "" {
		return fmt.Sprintf("kernel API returned HTTP %d", e.StatusCode)
	}
	return fmt.Sprintf("kernel API %s: %s", e.Code, e.Message)
}

func (c *Client) Health(ctx context.Context) error {
	var result struct {
		Status string `json:"status"`
	}
	if err := c.get(ctx, "/healthz", &result); err != nil {
		return err
	}
	if result.Status != "ok" {
		return fmt.Errorf("kernel health status is %q", result.Status)
	}
	return nil
}

func (c *Client) Capabilities(ctx context.Context) ([]Capability, error) {
	var result struct {
		Items []Capability `json:"items"`
	}
	if err := c.get(ctx, "/v1/capabilities", &result); err != nil {
		return nil, err
	}
	return result.Items, nil
}

func (c *Client) Hosts(ctx context.Context) ([]Host, error) {
	var result struct {
		Items []Host `json:"items"`
	}
	if err := c.get(ctx, "/v1/hosts", &result); err != nil {
		return nil, err
	}
	return result.Items, nil
}

func (c *Client) Governance(ctx context.Context) (GovernanceStatus, error) {
	var result GovernanceStatus
	if err := c.get(ctx, "/v1/governance/status", &result); err != nil {
		return GovernanceStatus{}, err
	}
	return result, nil
}

func (c *Client) AuditChain(ctx context.Context) (AuditChain, error) {
	var result AuditChain
	if err := c.get(ctx, "/v1/audit/chain", &result); err != nil {
		return AuditChain{}, err
	}
	return result, nil
}

func (c *Client) AssetSources(ctx context.Context) (AssetCatalog, error) {
	var result AssetCatalog
	if err := c.get(ctx, "/v1/assets/sources", &result); err != nil {
		return AssetCatalog{}, err
	}
	return result, nil
}

func (c *Client) TaskContext(ctx context.Context, request TaskContextRequest) (taskcontext.Package, error) {
	var result taskcontext.Package
	if err := c.post(ctx, "/v1/tasks/context", request, &result); err != nil {
		return taskcontext.Package{}, err
	}
	return result, nil
}

func (c *Client) ExecuteCommand(ctx context.Context, request CommandRequest) (CommandResponse, error) {
	var result CommandResponse
	if err := c.post(ctx, "/v1/commands/execute", request, &result); err != nil {
		return CommandResponse{}, err
	}
	return result, nil
}

func (c *Client) ExecuteWorkflow(ctx context.Context, request WorkflowRequest) (WorkflowResponse, error) {
	var result WorkflowResponse
	if err := c.post(ctx, "/v1/workflows/execute", request, &result); err != nil {
		return WorkflowResponse{}, err
	}
	return result, nil
}

func (c *Client) Audit(ctx context.Context, executionID string) (AuditRecord, error) {
	var result AuditRecord
	if err := c.get(ctx, "/v1/audit/"+url.PathEscape(executionID), &result); err != nil {
		return AuditRecord{}, err
	}
	return result, nil
}

func (c *Client) get(ctx context.Context, path string, output any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return err
	}
	return c.do(request, output)
}

func (c *Client) post(ctx context.Context, path string, input any, output any) error {
	body, err := json.Marshal(input)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	return c.do(request, output)
}

func (c *Client) do(request *http.Request, output any) error {
	if c.bearerToken != "" {
		request.Header.Set("Authorization", "Bearer "+c.bearerToken)
	}
	response, err := c.httpClient.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return err
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		var apiError APIError
		_ = json.Unmarshal(body, &apiError)
		apiError.StatusCode = response.StatusCode
		if apiError.Message == "" {
			apiError.Message = strings.TrimSpace(string(body))
		}
		return &apiError
	}
	if err := json.Unmarshal(body, output); err != nil {
		return fmt.Errorf("decode kernel API response: %w", err)
	}
	return nil
}
