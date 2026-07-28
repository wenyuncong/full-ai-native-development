package gateway_test

import (
	"context"
	"errors"
	"testing"

	"github.com/ai-development-kernel/ai-development-kernel/audit"
	"github.com/ai-development-kernel/ai-development-kernel/kernel/gateway"
	"github.com/ai-development-kernel/ai-development-kernel/policy"
)

type echoTarget struct{}

func (echoTarget) Execute(_ context.Context, envelope gateway.Envelope) (gateway.TargetResult, error) {
	return gateway.TargetResult{
		Reference: "demo://echo/record-1",
		Output:    map[string]any{"message": envelope.Payload["message"]},
	}, nil
}

func newService() *gateway.Service {
	return gateway.NewService(
		policy.NewEngine(map[string]policy.Requirement{
			"demo.echo": {RequiredRoles: []string{"developer"}},
			"demo.safe-write": {
				RequiredRoles:      []string{"developer"},
				ConfirmationNeeded: true,
			},
		}),
		audit.NewStore(),
		map[string]gateway.Target{
			"demo.echo":       echoTarget{},
			"demo.safe-write": echoTarget{},
		},
	)
}

func envelope(command, key string) gateway.Envelope {
	return gateway.Envelope{
		Command:        command,
		IdempotencyKey: key,
		Actor: policy.Actor{
			Subject:  "developer@example.com",
			TenantID: "tenant-a",
			Roles:    []string{"developer"},
		},
		Payload: map[string]any{"message": "hello"},
	}
}

func TestExecuteProducesVerifiableEvidence(t *testing.T) {
	service := newService()
	record, replayed, err := service.Execute(context.Background(), envelope("demo.echo", "key-0001"))
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if replayed {
		t.Fatal("first execution must not be replayed")
	}
	if record.Evidence.ExecutionID == "" || record.Evidence.RequestHash == "" || record.Evidence.ResultHash == "" {
		t.Fatalf("incomplete evidence: %#v", record.Evidence)
	}
	if record.Evidence.ChainSequence != 1 || record.Evidence.ChainHash == "" {
		t.Fatalf("missing persisted audit chain evidence: %#v", record.Evidence)
	}
}

func TestExecuteReturnsIdempotentReplay(t *testing.T) {
	service := newService()
	first, _, err := service.Execute(context.Background(), envelope("demo.echo", "key-0002"))
	if err != nil {
		t.Fatalf("first execute: %v", err)
	}
	second, replayed, err := service.Execute(context.Background(), envelope("demo.echo", "key-0002"))
	if err != nil {
		t.Fatalf("second execute: %v", err)
	}
	if !replayed || first.Evidence.ExecutionID != second.Evidence.ExecutionID {
		t.Fatalf("expected same idempotent execution, got %q and %q", first.Evidence.ExecutionID, second.Evidence.ExecutionID)
	}
}

func TestExecuteRequiresConfirmationWhenPolicyRequiresIt(t *testing.T) {
	service := newService()
	_, _, err := service.Execute(context.Background(), envelope("demo.safe-write", "key-0003"))
	if !errors.Is(err, gateway.ErrConfirmation) {
		t.Fatalf("expected confirmation error, got %v", err)
	}
}

func TestExecuteRejectsShortIdempotencyKey(t *testing.T) {
	service := newService()
	_, _, err := service.Execute(context.Background(), envelope("demo.echo", "short"))
	if !errors.Is(err, gateway.ErrInvalidIdempotencyKey) {
		t.Fatalf("expected invalid idempotency key error, got %v", err)
	}
}
