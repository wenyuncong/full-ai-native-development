package workflow

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/ai-development-kernel/ai-development-kernel/audit"
	"github.com/ai-development-kernel/ai-development-kernel/kernel/gateway"
	"github.com/ai-development-kernel/ai-development-kernel/policy"
)

var ErrInvalidDefinition = errors.New("workflow requires id, version, and steps")

// Definition is the runtime representation of contracts/core/workflow.schema.json.
// v0.2 workflows use a deterministic sequential DAG scheduler. Dependencies,
// conditions, and reverse compensation are supported; execution is not parallel
// and resume relies on each step's persistent idempotency key rather than a
// separate persisted workflow state machine.
type Definition struct {
	WorkflowID string `json:"workflowId"`
	Version    string `json:"version"`
	Steps      []Step `json:"steps"`
}

type Step struct {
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

type Request struct {
	Definition     Definition                       `json:"workflow"`
	Actor          policy.Actor                     `json:"actor"`
	IdempotencyKey string                           `json:"idempotencyKey"`
	Confirmations  map[string]*gateway.Confirmation `json:"confirmations,omitempty"`
}

type StepResult struct {
	StepID   string       `json:"stepId"`
	Command  string       `json:"command"`
	Record   audit.Record `json:"record"`
	Replayed bool         `json:"replayed"`
	Status   string       `json:"status"`
	Reason   string       `json:"reason,omitempty"`
}

type Result struct {
	WorkflowID string       `json:"workflowId"`
	Steps      []StepResult `json:"steps"`
}

type Executor struct {
	gateway *gateway.Service
}

func NewExecutor(service *gateway.Service) *Executor {
	return &Executor{gateway: service}
}

func (e *Executor) Execute(ctx context.Context, request Request) (Result, error) {
	if e == nil || e.gateway == nil {
		return Result{}, errors.New("workflow executor gateway is required")
	}
	if err := validateDefinition(request.Definition); err != nil {
		return Result{}, err
	}
	if strings.TrimSpace(request.IdempotencyKey) == "" {
		return Result{}, errors.New("workflow idempotency key is required")
	}
	for _, step := range request.Definition.Steps {
		key := stepIdempotencyKey(request.IdempotencyKey, step.StepID)
		if len(key) < 8 || len(key) > 128 {
			return Result{}, errors.New("workflow step idempotency key must contain between 8 and 128 characters")
		}
	}
	result := Result{
		WorkflowID: request.Definition.WorkflowID,
		Steps:      make([]StepResult, 0, len(request.Definition.Steps)),
	}
	pending := make(map[string]Step, len(request.Definition.Steps))
	for _, step := range request.Definition.Steps {
		pending[step.StepID] = step
	}
	completed := make(map[string]StepResult, len(pending))
	succeeded := make([]Step, 0, len(pending))
	for len(pending) > 0 {
		progressed := false
		for _, step := range request.Definition.Steps {
			if _, remaining := pending[step.StepID]; !remaining || !dependenciesComplete(step, completed) {
				continue
			}
			progressed = true
			delete(pending, step.StepID)
			if allowed, reason := conditionAllows(step.When, completed); !allowed {
				stepResult := StepResult{StepID: step.StepID, Command: step.Command, Status: "skipped", Reason: reason}
				result.Steps = append(result.Steps, stepResult)
				completed[step.StepID] = stepResult
				continue
			}
			stepResult, err := e.executeStep(ctx, request, step)
			if err != nil {
				e.compensate(ctx, request, succeeded, &result)
				return result, fmt.Errorf("workflow step %q: %w", step.StepID, err)
			}
			result.Steps = append(result.Steps, stepResult)
			completed[step.StepID] = stepResult
			succeeded = append(succeeded, step)
		}
		if !progressed {
			return result, fmt.Errorf("%w: unresolved step dependencies", ErrInvalidDefinition)
		}
	}
	return result, nil
}

func (e *Executor) executeStep(ctx context.Context, request Request, step Step) (StepResult, error) {
	confirmation := request.Confirmations[step.StepID]
	if step.ConfirmationRequired &&
		(confirmation == nil || strings.TrimSpace(confirmation.ChallengeID) == "") {
		return StepResult{}, gateway.ErrConfirmation
	}
	record, replayed, err := e.gateway.Execute(ctx, gateway.Envelope{
		Command:        step.Command,
		IdempotencyKey: stepIdempotencyKey(request.IdempotencyKey, step.StepID),
		Actor:          request.Actor,
		Payload:        step.Payload,
		Confirmation:   confirmation,
	})
	if err != nil {
		return StepResult{}, err
	}
	return StepResult{
		StepID:   step.StepID,
		Command:  step.Command,
		Record:   record,
		Replayed: replayed,
		Status:   "succeeded",
	}, nil
}

func (e *Executor) compensate(ctx context.Context, request Request, succeeded []Step, result *Result) {
	for index := len(succeeded) - 1; index >= 0; index-- {
		step := succeeded[index]
		if step.Compensation == nil {
			continue
		}
		compensation := step.Compensation
		confirmation := request.Confirmations[step.StepID+".compensation"]
		if compensation.ConfirmationRequired && (confirmation == nil || strings.TrimSpace(confirmation.ChallengeID) == "") {
			result.Steps = append(result.Steps, StepResult{
				StepID: step.StepID + ".compensation", Command: compensation.Command,
				Status: "compensation_failed", Reason: gateway.ErrConfirmation.Error(),
			})
			continue
		}
		record, replayed, err := e.gateway.Execute(ctx, gateway.Envelope{
			Command:        compensation.Command,
			IdempotencyKey: stepIdempotencyKey(request.IdempotencyKey, step.StepID+".compensation"),
			Actor:          request.Actor,
			Payload:        compensation.Payload,
			Confirmation:   confirmation,
		})
		stepResult := StepResult{
			StepID: step.StepID + ".compensation", Command: compensation.Command,
			Record: record, Replayed: replayed, Status: "compensated",
		}
		if err != nil {
			stepResult.Status = "compensation_failed"
			stepResult.Reason = err.Error()
		}
		result.Steps = append(result.Steps, stepResult)
	}
}

func validateDefinition(definition Definition) error {
	if strings.TrimSpace(definition.WorkflowID) == "" ||
		strings.TrimSpace(definition.Version) == "" ||
		len(definition.Steps) == 0 {
		return ErrInvalidDefinition
	}
	stepIDs := make(map[string]struct{}, len(definition.Steps))
	for _, step := range definition.Steps {
		if strings.TrimSpace(step.StepID) == "" || strings.TrimSpace(step.Command) == "" {
			return ErrInvalidDefinition
		}
		if _, found := stepIDs[step.StepID]; found {
			return fmt.Errorf("%w: duplicate step id %q", ErrInvalidDefinition, step.StepID)
		}
		stepIDs[step.StepID] = struct{}{}
	}
	for _, step := range definition.Steps {
		for _, dependency := range step.DependsOn {
			if dependency == step.StepID {
				return fmt.Errorf("%w: step %q cannot depend on itself", ErrInvalidDefinition, step.StepID)
			}
			if _, found := stepIDs[dependency]; !found {
				return fmt.Errorf("%w: step %q depends on unknown step %q", ErrInvalidDefinition, step.StepID, dependency)
			}
		}
		if step.Compensation != nil && strings.TrimSpace(step.Compensation.Command) == "" {
			return fmt.Errorf("%w: step %q compensation command is required", ErrInvalidDefinition, step.StepID)
		}
	}
	return nil
}

func dependenciesComplete(step Step, completed map[string]StepResult) bool {
	for _, dependency := range step.DependsOn {
		if _, found := completed[dependency]; !found {
			return false
		}
	}
	return true
}

func conditionAllows(expression string, completed map[string]StepResult) (bool, string) {
	expression = strings.TrimSpace(expression)
	if expression == "" || expression == "always" {
		return true, ""
	}
	const prefix = "result."
	if !strings.HasPrefix(expression, prefix) {
		return false, "unsupported condition"
	}
	parts := strings.SplitN(strings.TrimPrefix(expression, prefix), "==", 2)
	if len(parts) != 2 {
		return false, "unsupported condition"
	}
	path := strings.Split(strings.TrimSpace(parts[0]), ".")
	if len(path) != 2 || path[0] == "" || path[1] == "" {
		return false, "unsupported condition"
	}
	expected := strings.Trim(strings.TrimSpace(parts[1]), `"'`)
	step, found := completed[path[0]]
	if !found || step.Status != "succeeded" {
		return false, "condition dependency did not succeed"
	}
	output, ok := step.Record.Result.(map[string]any)
	if !ok {
		return false, "condition result is not an object"
	}
	actual, found := output[path[1]]
	if !found || fmt.Sprint(actual) != expected {
		return false, "condition did not match"
	}
	return true, ""
}

func stepIdempotencyKey(workflowKey, stepID string) string {
	return workflowKey + ":" + stepID
}
