// Package review: external manual confirmation protocol.
//
// A ConfirmationChallenge is the Kernel-side record of a forced human
// approval gate. The Kernel never renders or shows any review card inside
// itself; it issues a challenge, pushes a signed, template-rendered event to
// an external conversation endpoint (Doubao / WorkBuddy / IM), and waits for
// a signed callback carrying the human decision.
package review

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// RiskLevel classifies the guarded command for the human reviewer.
type RiskLevel string

const (
	// RiskL0 is read-only / no side effect.
	RiskL0 RiskLevel = "L0"
	// RiskL1 is mutating but reversible.
	RiskL1 RiskLevel = "L1"
	// RiskL2 is high-impact or irreversible.
	RiskL2 RiskLevel = "L2"
)

// ChallengeState is the lifecycle state of a ConfirmationChallenge.
type ChallengeState string

const (
	ChallengePending  ChallengeState = "pending"
	ChallengeApproved ChallengeState = "approved"
	ChallengeRejected ChallengeState = "rejected"
	ChallengeExpired  ChallengeState = "expired"
)

var (
	// ErrChallengeUnknown is returned when a callback references a challenge
	// the Kernel never issued.
	ErrChallengeUnknown = errors.New("confirmation challenge is unknown")
	// ErrChallengeExpired is returned when a pending challenge passes its
	// expiry time before a decision arrives.
	ErrChallengeExpired = errors.New("confirmation challenge expired")
	// ErrChallengeDecided is returned when a transition targets a challenge
	// that already carries a final decision.
	ErrChallengeDecided = errors.New("confirmation challenge already decided")
)

// ConfirmationChallenge is the standard confirmation envelope. Every field
// required by the external card and by the execution gate is persisted
// verbatim so that a Kernel restart cannot lose approval state.
type ConfirmationChallenge struct {
	// ChallengeID is the globally unique idempotency key of the challenge
	// itself. It doubles as the gateway Confirmation.ChallengeID.
	ChallengeID string `json:"challengeId"`
	// Command is the guarded Kernel command.
	Command string `json:"command"`
	// Payload is the guarded command payload, rendered deterministically.
	Payload map[string]any `json:"payload,omitempty"`
	// RiskLevel is L0, L1 or L2.
	RiskLevel RiskLevel `json:"riskLevel"`
	// RequiredRole is the role the human reviewer must hold externally.
	RequiredRole string `json:"requiredRole"`
	// EvidenceSummary is a short, evidence-grade summary of why the command
	// needs human approval.
	EvidenceSummary string `json:"evidenceSummary"`
	// IdempotencyKey is the idempotency key of the guarded command envelope.
	IdempotencyKey string `json:"idempotencyKey"`
	// IssuedAt is when the Kernel pushed the forced confirmation event.
	IssuedAt time.Time `json:"issuedAt"`
	// ExpiresAt is the hard deadline for the external callback.
	ExpiresAt time.Time `json:"expiresAt"`
	// State is pending/approved/rejected/expired.
	State ChallengeState `json:"state"`
	// DecidedAt is set once the external callback lands.
	DecidedAt time.Time `json:"decidedAt,omitempty"`
	// DecisionReason is required when State is rejected.
	DecisionReason string `json:"decisionReason,omitempty"`
	// ReviewerRef identifies the external human who decided.
	ReviewerRef string `json:"reviewerRef,omitempty"`
}

// Validate checks the envelope shape. It does not consult a clock.
func (c ConfirmationChallenge) Validate() error {
	if strings.TrimSpace(c.ChallengeID) == "" {
		return fmt.Errorf("%w: challenge id is required", ErrInvalidRecord)
	}
	if strings.TrimSpace(c.Command) == "" {
		return fmt.Errorf("%w: command is required", ErrInvalidRecord)
	}
	switch c.RiskLevel {
	case RiskL0, RiskL1, RiskL2:
	default:
		return fmt.Errorf("%w: risk level must be L0/L1/L2, got %q", ErrInvalidRecord, c.RiskLevel)
	}
	if strings.TrimSpace(c.RequiredRole) == "" {
		return fmt.Errorf("%w: required role is required", ErrInvalidRecord)
	}
	if strings.TrimSpace(c.EvidenceSummary) == "" {
		return fmt.Errorf("%w: evidence summary is required", ErrInvalidRecord)
	}
	if strings.TrimSpace(c.IdempotencyKey) == "" {
		return fmt.Errorf("%w: idempotency key is required", ErrInvalidRecord)
	}
	if c.IssuedAt.IsZero() || c.ExpiresAt.IsZero() {
		return fmt.Errorf("%w: issued and expiry times are required", ErrInvalidRecord)
	}
	if !c.ExpiresAt.After(c.IssuedAt) {
		return fmt.Errorf("%w: expiry must be after issue time", ErrInvalidRecord)
	}
	switch c.State {
	case ChallengePending, ChallengeApproved, ChallengeRejected, ChallengeExpired:
	default:
		return fmt.Errorf("%w: unsupported challenge state %q", ErrInvalidRecord, c.State)
	}
	if c.State == ChallengeRejected && strings.TrimSpace(c.DecisionReason) == "" {
		return fmt.Errorf("%w: rejected challenge requires a reason", ErrInvalidRecord)
	}
	return nil
}

// Final reports whether the challenge reached a terminal state.
func (c ConfirmationChallenge) Final() bool {
	return c.State == ChallengeApproved || c.State == ChallengeRejected || c.State == ChallengeExpired
}

// SortedPayload renders the payload keys in a deterministic order. The
// returned slice is used by every template so the card byte output never
// depends on map iteration order.
func (c ConfirmationChallenge) SortedPayload() []PayloadEntry {
	keys := make([]string, 0, len(c.Payload))
	for key := range c.Payload {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	entries := make([]PayloadEntry, 0, len(keys))
	for _, key := range keys {
		entries = append(entries, PayloadEntry{Key: key, Value: c.Payload[key]})
	}
	return entries
}

// PayloadEntry is one ordered payload line for templates.
type PayloadEntry struct {
	Key   string
	Value any
}

// BundleID returns the evidence bundle id the Kernel records alongside the
// challenge so the persisted decision can reference a known bundle.
func (c ConfirmationChallenge) BundleID() string {
	return "bundle:" + c.ChallengeID
}

// DecisionID returns the review decision id a callback must persist.
func (c ConfirmationChallenge) DecisionID() string {
	return "decision:" + c.ChallengeID
}
