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
// P1 workflows are deliberately sequential: DAG execution, compensation, and
// resume semantics remain outside this contract version.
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
	for _, step := range request.Definition.Steps {
		confirmation := request.Confirmations[step.StepID]
		if step.ConfirmationRequired &&
			(confirmation == nil || strings.TrimSpace(confirmation.ChallengeID) == "") {
			return result, fmt.Errorf("workflow step %q: %w", step.StepID, gateway.ErrConfirmation)
		}
		record, replayed, err := e.gateway.Execute(ctx, gateway.Envelope{
			Command:        step.Command,
			IdempotencyKey: stepIdempotencyKey(request.IdempotencyKey, step.StepID),
			Actor:          request.Actor,
			Payload:        step.Payload,
			Confirmation:   confirmation,
		})
		if err != nil {
			return result, fmt.Errorf("workflow step %q: %w", step.StepID, err)
		}
		result.Steps = append(result.Steps, StepResult{
			StepID:   step.StepID,
			Command:  step.Command,
			Record:   record,
			Replayed: replayed,
		})
	}
	return result, nil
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
	return nil
}

func stepIdempotencyKey(workflowKey, stepID string) string {
	return workflowKey + ":" + stepID
}
