package gateway_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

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

type blockingTarget struct {
	started chan struct{}
	release chan struct{}
}

func (t blockingTarget) Execute(_ context.Context, envelope gateway.Envelope) (gateway.TargetResult, error) {
	close(t.started)
	<-t.release
	return echoTarget{}.Execute(context.Background(), envelope)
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

func TestExecuteWithExternalIdempotencyRejectsConcurrentDuplicate(t *testing.T) {
	target := blockingTarget{started: make(chan struct{}), release: make(chan struct{})}
	service := gateway.NewService(
		policy.NewEngine(map[string]policy.Requirement{"demo.echo": {RequiredRoles: []string{"developer"}}}),
		audit.NewStore(),
		map[string]gateway.Target{"demo.echo": target},
	)
	service.SetIdempotencyStore(newMemoryIdempotencyStore(), time.Minute)
	done := make(chan error, 1)
	go func() {
		_, _, err := service.Execute(context.Background(), envelope("demo.echo", "key-claim-1"))
		done <- err
	}()
	<-target.started
	_, _, err := service.Execute(context.Background(), envelope("demo.echo", "key-claim-1"))
	if !errors.Is(err, gateway.ErrIdempotencyInProgress) {
		t.Fatalf("expected in-progress idempotency error, got %v", err)
	}
	close(target.release)
	if err := <-done; err != nil {
		t.Fatalf("first execution = %v", err)
	}
	_, replayed, err := service.Execute(context.Background(), envelope("demo.echo", "key-claim-1"))
	if err != nil || !replayed {
		t.Fatalf("completed idempotency replay = replayed %v, err %v", replayed, err)
	}
}

func TestExecuteRequiresConfirmationWhenPolicyRequiresIt(t *testing.T) {
	service := newService()
	_, _, err := service.Execute(context.Background(), envelope("demo.safe-write", "key-0003"))
	if !errors.Is(err, gateway.ErrConfirmation) {
		t.Fatalf("expected confirmation error, got %v", err)
	}
}

type memoryIdempotencyStore struct {
	mu      sync.Mutex
	pending map[string]string
	records map[string]audit.Record
}

func newMemoryIdempotencyStore() *memoryIdempotencyStore {
	return &memoryIdempotencyStore{pending: make(map[string]string), records: make(map[string]audit.Record)}
}

func (s *memoryIdempotencyStore) Begin(key string, _ time.Duration) (audit.Record, bool, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if record, found := s.records[key]; found {
		return record, true, "", nil
	}
	if _, found := s.pending[key]; found {
		return audit.Record{}, false, "", gateway.ErrIdempotencyInProgress
	}
	s.pending[key] = "token"
	return audit.Record{}, false, "token", nil
}

func (s *memoryIdempotencyStore) Complete(key string, token string, record audit.Record) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pending[key] != token {
		return gateway.ErrIdempotencyInProgress
	}
	delete(s.pending, key)
	s.records[key] = record
	return nil
}

func (s *memoryIdempotencyStore) Abort(key string, token string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pending[key] == token {
		delete(s.pending, key)
	}
	return nil
}

func (*memoryIdempotencyStore) Mode() string { return "memory-test" }

func TestExecuteRejectsShortIdempotencyKey(t *testing.T) {
	service := newService()
	_, _, err := service.Execute(context.Background(), envelope("demo.echo", "short"))
	if !errors.Is(err, gateway.ErrInvalidIdempotencyKey) {
		t.Fatalf("expected invalid idempotency key error, got %v", err)
	}
}
