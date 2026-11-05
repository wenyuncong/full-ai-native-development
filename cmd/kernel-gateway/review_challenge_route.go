package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/review"
)

// challengeIssueRequest is the body accepted when a client asks the Kernel to
// issue a forced human confirmation for a guarded command.
type challengeIssueRequest struct {
	Command         string         `json:"command"`
	Payload         map[string]any `json:"payload"`
	IdempotencyKey  string         `json:"idempotencyKey"`
	RiskLevel       string         `json:"riskLevel"`
	RequiredRole    string         `json:"requiredRole"`
	EvidenceSummary string         `json:"evidenceSummary"`
	TTLSeconds      int            `json:"ttlSeconds"`
}

// registerReviewChallengeRoute exposes the challenge-issuing endpoint. The
// Kernel renders the deterministic event and pushes it to the external
// conversation endpoint; it never displays a review card itself.
func registerReviewChallengeRoute(
	mux *http.ServeMux,
	reviewStore *review.Store,
	callbackSecret string,
	protected func(http.HandlerFunc) http.HandlerFunc,
) {
	mux.Handle("POST /v1/review/challenges", protected(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var body challengeIssueRequest
		decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20))
		if err := decoder.Decode(&body); err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("INVALID_REQUEST", "challenge body is invalid: "+err.Error(), false, "validation"))
			return
		}
		ttl := body.TTLSeconds
		if ttl <= 0 {
			ttl = 600
		}
		if ttl < 60 {
			ttl = 60
		}
		if ttl > 3600 {
			ttl = 3600
		}
		now := time.Now().UTC()
		challengeID, err := newChallengeID()
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, errorResponse("ISSUE_FAILED", err.Error(), true, "system"))
			return
		}
		challenge := review.ConfirmationChallenge{
			ChallengeID:     challengeID,
			Command:         strings.TrimSpace(body.Command),
			Payload:         body.Payload,
			RiskLevel:       review.RiskLevel(strings.TrimSpace(body.RiskLevel)),
			RequiredRole:    strings.TrimSpace(body.RequiredRole),
			EvidenceSummary: strings.TrimSpace(body.EvidenceSummary),
			IdempotencyKey:  strings.TrimSpace(body.IdempotencyKey),
			IssuedAt:        now,
			ExpiresAt:       now.Add(time.Duration(ttl) * time.Second),
			State:           review.ChallengePending,
		}
		issued, err := reviewStore.IssueChallenge(challenge, now)
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, errorResponse("ISSUE_FAILED", err.Error(), false, "validation"))
			return
		}

		endpoint := strings.TrimSpace(os.Getenv("AI_KERNEL_REVIEW_WEBHOOK_URL"))
		if endpoint == "" {
			log.Printf("review challenge %s issued; AI_KERNEL_REVIEW_WEBHOOK_URL unset, external push skipped", challengeID)
		} else {
			dispatcher, dispatcherErr := review.NewConfirmationDispatcher(endpoint, callbackSecret)
			if dispatcherErr != nil {
				log.Printf("review challenge %s: invalid dispatcher: %v", challengeID, dispatcherErr)
			} else if pushErr := dispatcher.Push(request.Context(), issued); pushErr != nil {
				log.Printf("review challenge %s: external push failed: %v", challengeID, pushErr)
			}
		}

		writeJSON(writer, http.StatusCreated, map[string]any{"challenge": issued})
	})))
}

func newChallengeID() (string, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return "ch-" + hex.EncodeToString(raw), nil
}
