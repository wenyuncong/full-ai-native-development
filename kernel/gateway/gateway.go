package gateway

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/audit"
	"github.com/ai-development-kernel/ai-development-kernel/policy"
	"github.com/ai-development-kernel/ai-development-kernel/verifier"
)

var (
	ErrInvalidEnvelope       = errors.New("command, idempotency key, actor subject, and tenant are required")
	ErrInvalidIdempotencyKey = errors.New("idempotency key must contain between 8 and 128 characters")
	ErrDenied                = errors.New("command denied by policy")
	ErrConfirmation          = errors.New("command requires a confirmation reference")
	ErrNoTarget              = errors.New("command target is not registered")
	ErrTargetUnavailable     = errors.New("target is unavailable")
	ErrUpstreamRejected      = errors.New("target rejected the request")
	ErrRateLimited           = errors.New("command rate limit exceeded")
)

type Envelope struct {
	Command        string         `json:"command"`
	IdempotencyKey string         `json:"idempotencyKey"`
	Actor          policy.Actor   `json:"actor"`
	Payload        map[string]any `json:"payload"`
	Confirmation   *Confirmation  `json:"confirmation,omitempty"`
	TraceID        string         `json:"traceId,omitempty"`
}

type Confirmation struct {
	ChallengeID string    `json:"challengeId"`
	ApprovedAt  time.Time `json:"approvedAt"`
}

type TargetResult struct {
	Reference string `json:"reference"`
	Output    any    `json:"output"`
}

type Target interface {
	Execute(context.Context, Envelope) (TargetResult, error)
}

type Service struct {
	policy           *policy.Engine
	audit            *audit.Store
	targets          map[string]Target
	limiter          RateLimiter
	idem             IdempotencyStore
	idemTTL          time.Duration
	confirmationGate ConfirmationGate
	observer         func(audit.Record)
	now              func() time.Time
	newID            func() string
}

type RateLimiter interface {
	Allow(policy.Actor, string, policy.Requirement) bool
}

// ConfirmationGate validates that a confirmation's challenge reference maps to
// a real, approved human decision. It is the runtime enforcement point for the
// external review protocol: a high-risk command whose challenge is missing,
// expired, rejected or not yet approved cannot pass. When no gate is
// configured the service keeps the legacy field-presence check.
type ConfirmationGate interface {
	Approved(challengeID string) (bool, error)
}

func NewService(engine *policy.Engine, store *audit.Store, targets map[string]Target) *Service {
	copiedTargets := make(map[string]Target, len(targets))
	for command, target := range targets {
		copiedTargets[command] = target
	}
	return &Service{
		policy:  engine,
		audit:   store,
		targets: copiedTargets,
		now:     time.Now().UTC,
		newID:   newExecutionID,
	}
}

func (s *Service) SetRateLimiter(limiter RateLimiter) {
	s.limiter = limiter
}

func (s *Service) SetIdempotencyStore(store IdempotencyStore, ttl time.Duration) {
	s.idem = store
	s.idemTTL = ttl
}

// SetConfirmationGate installs the external-review gate that validates
// challenge references before a confirmation-required command can execute.
func (s *Service) SetConfirmationGate(gate ConfirmationGate) {
	s.confirmationGate = gate
}

func (s *Service) IdempotencyMode() string {
	if s.idem != nil {
		return s.idem.Mode()
	}
	return "audit-local"
}

func (s *Service) SetObserver(observer func(audit.Record)) {
	s.observer = observer
}

func (s *Service) Execute(ctx context.Context, envelope Envelope) (audit.Record, bool, error) {
	if err := validate(envelope); err != nil {
		return audit.Record{}, false, err
	}
	var claimToken string
	if s.idem != nil {
		record, replayed, token, err := s.idem.Begin(envelope.IdempotencyKey, s.idemTTL)
		if err != nil {
			return audit.Record{}, false, err
		}
		if replayed {
			return record, true, nil
		}
		claimToken = token
		defer func() {
			if claimToken != "" {
				_ = s.idem.Abort(envelope.IdempotencyKey, claimToken)
			}
		}()
	} else if record, found := s.audit.FindByIdempotency(envelope.IdempotencyKey); found {
		return record, true, nil
	}
	decision := s.policy.Evaluate(envelope.Command, envelope.Actor)
	if !decision.Allowed {
		return audit.Record{}, false, fmt.Errorf("%w: %s", ErrDenied, decision.Reason)
	}
	requirement, _ := s.policy.Requirement(envelope.Command)
	if s.limiter != nil && !s.limiter.Allow(envelope.Actor, envelope.Command, requirement) {
		return audit.Record{}, false, ErrRateLimited
	}
	if decision.ConfirmationNeeded && (envelope.Confirmation == nil || envelope.Confirmation.ChallengeID == "") {
		return audit.Record{}, false, ErrConfirmation
	}
	if decision.ConfirmationNeeded && s.confirmationGate != nil {
		approved, gateErr := s.confirmationGate.Approved(envelope.Confirmation.ChallengeID)
		if gateErr != nil || !approved {
			if gateErr == nil {
				gateErr = errors.New("challenge has no approved human decision")
			}
			return audit.Record{}, false, fmt.Errorf("%w: %v", ErrConfirmation, gateErr)
		}
	}
	target, found := s.targets[envelope.Command]
	if !found {
		return audit.Record{}, false, ErrNoTarget
	}
	requestHash, err := verifier.Hash(envelope)
	if err != nil {
		return audit.Record{}, false, err
	}
	targetResult, err := target.Execute(ctx, envelope)
	if err != nil {
		return audit.Record{}, false, err
	}
	resultHash, err := verifier.Hash(targetResult.Output)
	if err != nil {
		return audit.Record{}, false, err
	}
	record := audit.Record{
		Evidence: audit.Evidence{
			ExecutionID:           s.newID(),
			Command:               envelope.Command,
			RequestHash:           requestHash,
			PolicyDecision:        decision,
			ConfirmationReference: confirmationReference(envelope.Confirmation),
			TargetReference:       targetResult.Reference,
			ResultHash:            resultHash,
			RecordedAt:            s.now(),
		},
		Result: targetResult.Output,
	}
	if err := verifier.Verify(record, envelope); err != nil {
		return audit.Record{}, false, err
	}
	if err := s.audit.Save(envelope.IdempotencyKey, record); err != nil {
		return audit.Record{}, false, err
	}
	persisted, found := s.audit.FindByIdempotency(envelope.IdempotencyKey)
	if !found {
		return audit.Record{}, false, errors.New("persisted audit record is unavailable")
	}
	if s.idem != nil {
		if err := s.idem.Complete(envelope.IdempotencyKey, claimToken, persisted); err != nil {
			return audit.Record{}, false, err
		}
		claimToken = ""
	}
	if s.observer != nil {
		s.observer(persisted)
	}
	return persisted, false, nil
}

func (s *Service) FindAudit(executionID string) (audit.Record, error) {
	return s.audit.FindByExecutionID(executionID)
}

func (s *Service) ListAudit(limit int) []audit.Record {
	return s.audit.List(limit)
}

func (s *Service) Capabilities() []policy.Capability {
	return s.policy.Capabilities()
}

func validate(envelope Envelope) error {
	if envelope.Command == "" || envelope.IdempotencyKey == "" ||
		envelope.Actor.Subject == "" || envelope.Actor.TenantID == "" {
		return ErrInvalidEnvelope
	}
	if len(envelope.IdempotencyKey) < 8 || len(envelope.IdempotencyKey) > 128 {
		return ErrInvalidIdempotencyKey
	}
	return nil
}

func confirmationReference(confirmation *Confirmation) string {
	if confirmation == nil {
		return ""
	}
	return confirmation.ChallengeID
}

func newExecutionID() string {
	var bytes [12]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return fmt.Sprintf("exec-%d", time.Now().UnixNano())
	}
	return "exec-" + hex.EncodeToString(bytes[:])
}
