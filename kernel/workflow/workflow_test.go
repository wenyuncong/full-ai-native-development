package workflow_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/audit"
	"github.com/ai-development-kernel/ai-development-kernel/kernel/gateway"
	"github.com/ai-development-kernel/ai-development-kernel/kernel/workflow"
	"github.com/ai-development-kernel/ai-development-kernel/policy"
)

type echoTarget struct{}

func (echoTarget) Execute(_ context.Context, envelope gateway.Envelope) (gateway.TargetResult, error) {
	return gateway.TargetResult{
		Reference: "example://echo/" + envelope.IdempotencyKey,
		Output:    map[string]any{"command": envelope.Command},
	}, nil
}

func newExecutor() *workflow.Executor {
	service := gateway.NewService(
		policy.NewEngine(map[string]policy.Requirement{
			"example.status.read": {RequiredRoles: []string{"developer"}},
		}),
		audit.NewStore(),
		map[string]gateway.Target{
			"example.status.read": echoTarget{},
		},
	)
	return workflow.NewExecutor(service)
}

func request() workflow.Request {
	return workflow.Request{
		Definition: workflow.Definition{
			WorkflowID: "example.preflight",
			Version:    "0.1.0",
			Steps: []workflow.Step{{
				StepID:  "status",
				Command: "example.status.read",
				Payload: map[string]any{},
			}},
		},
		Actor: policy.Actor{
			Subject:  "developer@example.com",
			TenantID: "tenant-a",
			Roles:    []string{"developer"},
		},
		IdempotencyKey: "workflow-0001",
	}
}

func TestExecuteDelegatesStepsToGateway(t *testing.T) {
	executor := newExecutor()
	result, err := executor.Execute(context.Background(), request())
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Steps) != 1 || result.Steps[0].Record.Evidence.ExecutionID == "" {
		t.Fatalf("result = %#v", result)
	}
}

func TestExecuteReplaysEachStepByWorkflowIdempotencyKey(t *testing.T) {
	executor := newExecutor()
	first, err := executor.Execute(context.Background(), request())
	if err != nil {
		t.Fatal(err)
	}
	second, err := executor.Execute(context.Background(), request())
	if err != nil {
		t.Fatal(err)
	}
	if !second.Steps[0].Replayed ||
		first.Steps[0].Record.Evidence.ExecutionID != second.Steps[0].Record.Evidence.ExecutionID {
		t.Fatalf("first = %#v, second = %#v", first, second)
	}
}

func TestExecuteRejectsDuplicateStepID(t *testing.T) {
	value := request()
	value.Definition.Steps = append(value.Definition.Steps, value.Definition.Steps[0])
	if _, err := newExecutor().Execute(context.Background(), value); err == nil {
		t.Fatal("expected invalid workflow")
	}
}

func TestExecuteRejectsWorkflowKeyThatOverflowsStepKeyLimit(t *testing.T) {
	value := request()
	value.IdempotencyKey = strings.Repeat("x", 128)
	if _, err := newExecutor().Execute(context.Background(), value); err == nil {
		t.Fatal("expected workflow idempotency key validation error")
	}
}

func TestExecuteRequiresWorkflowStepConfirmation(t *testing.T) {
	value := request()
	value.Definition.Steps[0].ConfirmationRequired = true
	if _, err := newExecutor().Execute(context.Background(), value); !errors.Is(err, gateway.ErrConfirmation) {
		t.Fatalf("expected workflow confirmation error, got %v", err)
	}

	value.Confirmations = map[string]*gateway.Confirmation{
		"status": {
			ChallengeID: "workflow-confirmation-0001",
			ApprovedAt:  time.Now().UTC(),
		},
	}
	if _, err := newExecutor().Execute(context.Background(), value); err != nil {
		t.Fatalf("execute with confirmation: %v", err)
	}
}
