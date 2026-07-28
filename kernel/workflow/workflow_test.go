package workflow_test

import (
	"context"
	"errors"
	"fmt"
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

type targetFunc func(context.Context, gateway.Envelope) (gateway.TargetResult, error)

func (f targetFunc) Execute(ctx context.Context, envelope gateway.Envelope) (gateway.TargetResult, error) {
	return f(ctx, envelope)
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

func newExecutorWithTargets(requirements map[string]policy.Requirement, targets map[string]gateway.Target) *workflow.Executor {
	return workflow.NewExecutor(gateway.NewService(
		policy.NewEngine(requirements),
		audit.NewStore(),
		targets,
	))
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

func TestExecuteOrdersDAGDependenciesAndAppliesConditions(t *testing.T) {
	executor := newExecutorWithTargets(
		map[string]policy.Requirement{
			"example.first":  {RequiredRoles: []string{"developer"}},
			"example.second": {RequiredRoles: []string{"developer"}},
			"example.third":  {RequiredRoles: []string{"developer"}},
		},
		map[string]gateway.Target{
			"example.first": targetFunc(func(_ context.Context, _ gateway.Envelope) (gateway.TargetResult, error) {
				return gateway.TargetResult{Reference: "example://first", Output: map[string]any{"state": "ready"}}, nil
			}),
			"example.second": echoTarget{},
			"example.third":  echoTarget{},
		},
	)
	value := request()
	value.Definition.Steps = []workflow.Step{
		{StepID: "third", Command: "example.third", DependsOn: []string{"second"}, When: "result.first.state == 'ready'"},
		{StepID: "second", Command: "example.second", DependsOn: []string{"first"}},
		{StepID: "first", Command: "example.first"},
	}
	result, err := executor.Execute(context.Background(), value)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Steps) != 3 ||
		result.Steps[0].StepID != "first" ||
		result.Steps[1].StepID != "second" ||
		result.Steps[2].StepID != "third" {
		t.Fatalf("DAG result = %#v", result)
	}
}

func TestExecuteSkipsConditionThatDoesNotMatch(t *testing.T) {
	executor := newExecutorWithTargets(
		map[string]policy.Requirement{
			"example.first":  {RequiredRoles: []string{"developer"}},
			"example.second": {RequiredRoles: []string{"developer"}},
		},
		map[string]gateway.Target{
			"example.first": targetFunc(func(_ context.Context, _ gateway.Envelope) (gateway.TargetResult, error) {
				return gateway.TargetResult{Reference: "example://first", Output: map[string]any{"state": "not-ready"}}, nil
			}),
			"example.second": echoTarget{},
		},
	)
	value := request()
	value.Definition.Steps = []workflow.Step{
		{StepID: "first", Command: "example.first"},
		{StepID: "second", Command: "example.second", DependsOn: []string{"first"}, When: "result.first.state == 'ready'"},
	}
	result, err := executor.Execute(context.Background(), value)
	if err != nil {
		t.Fatal(err)
	}
	if result.Steps[1].Status != "skipped" {
		t.Fatalf("result = %#v", result)
	}
}

func TestExecuteCompensatesSucceededStepsAfterFailure(t *testing.T) {
	events := make([]string, 0, 3)
	executor := newExecutorWithTargets(
		map[string]policy.Requirement{
			"example.create": {RequiredRoles: []string{"developer"}},
			"example.fail":   {RequiredRoles: []string{"developer"}},
			"example.delete": {RequiredRoles: []string{"developer"}},
		},
		map[string]gateway.Target{
			"example.create": targetFunc(func(_ context.Context, _ gateway.Envelope) (gateway.TargetResult, error) {
				events = append(events, "create")
				return gateway.TargetResult{Reference: "example://create", Output: map[string]any{"ok": true}}, nil
			}),
			"example.fail": targetFunc(func(_ context.Context, _ gateway.Envelope) (gateway.TargetResult, error) {
				events = append(events, "fail")
				return gateway.TargetResult{}, fmt.Errorf("intentional failure")
			}),
			"example.delete": targetFunc(func(_ context.Context, _ gateway.Envelope) (gateway.TargetResult, error) {
				events = append(events, "delete")
				return gateway.TargetResult{Reference: "example://delete", Output: map[string]any{"ok": true}}, nil
			}),
		},
	)
	value := request()
	value.Definition.Steps = []workflow.Step{
		{StepID: "create", Command: "example.create", Compensation: &workflow.Compensation{Command: "example.delete"}},
		{StepID: "fail", Command: "example.fail", DependsOn: []string{"create"}},
	}
	result, err := executor.Execute(context.Background(), value)
	if err == nil {
		t.Fatal("expected failure")
	}
	if strings.Join(events, ",") != "create,fail,delete" ||
		len(result.Steps) != 2 ||
		result.Steps[1].Status != "compensated" {
		t.Fatalf("events = %v result = %#v", events, result)
	}
}
