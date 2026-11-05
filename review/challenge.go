package review

import (
	"fmt"
	"time"
)

// IssueChallenge validates and stores a forced-confirmation envelope. It also
// records the evidence bundle the eventual human decision references, so the
// persisted ReviewDecision always points at a known evidence bundle. Issue
// does not send the webhook; callers push the rendered event afterwards.
func (s *Store) IssueChallenge(c ConfirmationChallenge, now time.Time) (ConfirmationChallenge, error) {
	if c.State == "" {
		c.State = ChallengePending
	}
	if c.IssuedAt.IsZero() {
		c.IssuedAt = now.UTC()
	}
	if err := c.Validate(); err != nil {
		return ConfirmationChallenge{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return ConfirmationChallenge{}, err
	}
	if _, found := s.challenges[c.ChallengeID]; found {
		return ConfirmationChallenge{}, fmt.Errorf("%w: challenge %q already issued", ErrInvalidRecord, c.ChallengeID)
	}
	if _, found := s.bundles[c.BundleID()]; !found {
		bundle := Bundle{
			EvidenceBundleID: c.BundleID(),
			MissionID:        "external-confirm",
			TaskRunID:        c.IdempotencyKey,
			Status:           "incomplete",
			RecordedAt:       c.IssuedAt,
			Items: []EvidenceItem{{
				EvidenceID: "evidence-summary",
				Kind:       "review",
				Reference:  c.EvidenceSummary,
				Required:   true,
			}},
		}
		if err := bundle.Validate(); err != nil {
			return ConfirmationChallenge{}, err
		}
		s.bundles[bundle.EvidenceBundleID] = bundle
	}
	s.challenges[c.ChallengeID] = c
	if err := s.persistLocked(); err != nil {
		return ConfirmationChallenge{}, err
	}
	return c, nil
}

// ChallengeStatus returns the current state of a challenge. A pending
// challenge whose expiry has passed is lazily transitioned to expired and
// persisted, so later readers and the execution gate see one truth.
func (s *Store) ChallengeStatus(id string, now time.Time) (ConfirmationChallenge, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return ConfirmationChallenge{}, err
	}
	challenge, found := s.challenges[id]
	if !found {
		return ConfirmationChallenge{}, ErrChallengeUnknown
	}
	if challenge.State == ChallengePending && now.UTC().After(challenge.ExpiresAt) {
		challenge.State = ChallengeExpired
		challenge.DecidedAt = now.UTC()
		s.challenges[id] = challenge
		_ = s.persistLocked()
	}
	return challenge, nil
}

// Approve records the external human approval and the linked ReviewDecision.
// It is idempotent: a repeated callback for an already-approved challenge
// returns the stored challenge without persisting a second decision.
func (s *Store) Approve(id string, reviewerRef string, now time.Time) (ConfirmationChallenge, error) {
	return s.applyDecision(id, ChallengeApproved, "", reviewerRef, now)
}

// Reject records the external human rejection. A reason is mandatory. It is
// idempotent like Approve.
func (s *Store) Reject(id string, reason string, reviewerRef string, now time.Time) (ConfirmationChallenge, error) {
	return s.applyDecision(id, ChallengeRejected, reason, reviewerRef, now)
}

func (s *Store) applyDecision(id string, state ChallengeState, reason string, reviewerRef string, now time.Time) (ConfirmationChallenge, error) {
	if state == ChallengeRejected && reason == "" {
		return ConfirmationChallenge{}, fmt.Errorf("%w: rejected callback requires a reason", ErrInvalidRecord)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return ConfirmationChallenge{}, err
	}
	challenge, found := s.challenges[id]
	if !found {
		return ConfirmationChallenge{}, ErrChallengeUnknown
	}
	if challenge.State == ChallengePending && now.UTC().After(challenge.ExpiresAt) {
		challenge.State = ChallengeExpired
		challenge.DecidedAt = now.UTC()
		s.challenges[id] = challenge
		_ = s.persistLocked()
		return ConfirmationChallenge{}, ErrChallengeExpired
	}
	if challenge.Final() {
		// Idempotent callback: return the stored result, never a second decision.
		return challenge, nil
	}
	challenge.State = state
	challenge.DecisionReason = reason
	challenge.ReviewerRef = reviewerRef
	challenge.DecidedAt = now.UTC()
	s.challenges[id] = challenge

	decision := Decision{
		ReviewDecisionID:  challenge.DecisionID(),
		ReviewTaskRunID:   "external-confirm:" + challenge.ChallengeID,
		TargetTaskRunID:   challenge.IdempotencyKey,
		Status:            "accepted",
		ReviewerRef:       reviewerRef,
		EvidenceBundleID:  challenge.BundleID(),
		RecordedAt:        now.UTC(),
	}
	if state == ChallengeRejected {
		decision.Status = "rejected"
		decision.Reason = reason
	}
	if err := decision.Validate(); err != nil {
		return ConfirmationChallenge{}, err
	}
	if _, exists := s.decisions[decision.ReviewDecisionID]; !exists {
		s.decisions[decision.ReviewDecisionID] = decision
	}
	if err := s.persistLocked(); err != nil {
		return ConfirmationChallenge{}, err
	}
	return challenge, nil
}

// GateApproved reports whether a guarded command may execute against the
// gateway's Confirmation.ChallengeID. Integration code wires this into the
// gateway execution path: a high-risk command with no valid approval is
// rejected here, exactly matching ErrConfirmation semantics.
//
// The returned error is non-nil when the challenge is unknown, expired or
// rejected; the boolean is true only for an approved, unexpired challenge.
func (s *Store) GateApproved(challengeID string, now time.Time) (bool, error) {
	challenge, err := s.ChallengeStatus(challengeID, now)
	if err != nil {
		return false, err
	}
	if challenge.State == ChallengeApproved && !now.UTC().After(challenge.ExpiresAt) {
		return true, nil
	}
	return false, fmt.Errorf("%w: challenge state %s", ErrChallengeExpired, challenge.State)
}
