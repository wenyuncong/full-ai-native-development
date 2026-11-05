package review

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

// CallbackRequest is the external conversation endpoint's signed callback body.
type CallbackRequest struct {
	Action      string `json:"action"`
	Reason      string `json:"reason,omitempty"`
	ReviewerRef string `json:"reviewerRef,omitempty"`
}

// CallbackResponse is returned to the external endpoint.
type CallbackResponse struct {
	ChallengeID string `json:"challengeId"`
	State       string `json:"state"`
	DecisionID  string `json:"decisionId,omitempty"`
	Reason      string `json:"reason,omitempty"`
	Idempotent  bool   `json:"idempotentReplay"`
}

// CallbackHandler is the self-contained external signed-callback endpoint.
// It verifies the HMAC signature, enforces idempotency and expiry, and
// persists the human decision.
type CallbackHandler struct {
	store  *Store
	secret []byte
	now    func() time.Time
}

// NewCallbackHandler builds the handler. The secret is the shared HMAC
// secret the external conversation endpoint uses to sign callbacks.
func NewCallbackHandler(store *Store, secret string) *CallbackHandler {
	return &CallbackHandler{
		store:  store,
		secret: []byte(secret),
		now:    func() time.Time { return time.Now().UTC() },
	}
}

// SetClock overrides the clock (tests inject a fixed clock).
func (h *CallbackHandler) SetClock(now func() time.Time) {
	h.now = now
}

// Handler returns an http.Handler wired to the standard routes:
//   POST /confirmations/{challengeId}/decision
//   GET  /confirmations/{challengeId}
func (h *CallbackHandler) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /confirmations/{id}/decision", h.decision)
	mux.HandleFunc("GET /confirmations/{id}", h.status)
	return mux
}

func (h *CallbackHandler) status(w http.ResponseWriter, r *http.Request) {
	challenge, err := h.store.ChallengeStatus(r.PathValue("id"), h.now())
	if err != nil {
		h.respondErr(w, http.StatusNotFound, err)
		return
	}
	h.respondJSON(w, http.StatusOK, CallbackResponse{
		ChallengeID: challenge.ChallengeID,
		State:       string(challenge.State),
		DecisionID:  challenge.DecisionID(),
		Reason:      challenge.DecisionReason,
	})
}

func (h *CallbackHandler) decision(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64*1024))
	if err != nil {
		h.respondErr(w, http.StatusBadRequest, err)
		return
	}
	if !h.verifySignature(raw, r.Header.Get("X-AI-Kernel-Signature")) {
		h.respondErr(w, http.StatusUnauthorized, errors.New("signature verification failed"))
		return
	}
	var req CallbackRequest
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		h.respondErr(w, http.StatusBadRequest, err)
		return
	}
	if req.ReviewerRef == "" {
		req.ReviewerRef = "external-human"
	}
	now := h.now()

	// Idempotency probe: a replay of a decided challenge returns the stored
	// result. We deliberately do not persist a second ReviewDecision.
	existing, err := h.store.ChallengeStatus(id, now)
	if err != nil {
		if errors.Is(err, ErrChallengeExpired) {
			h.respondErr(w, http.StatusGone, err)
			return
		}
		h.respondErr(w, http.StatusNotFound, err)
		return
	}
	if existing.State == ChallengeExpired {
		h.respondErr(w, http.StatusGone, ErrChallengeExpired)
		return
	}
	if existing.Final() {
		h.respondJSON(w, http.StatusOK, CallbackResponse{
			ChallengeID: existing.ChallengeID,
			State:       string(existing.State),
			DecisionID:  existing.DecisionID(),
			Reason:      existing.DecisionReason,
			Idempotent:  true,
		})
		return
	}

	switch strings.ToLower(strings.TrimSpace(req.Action)) {
	case "approve":
		decided, err := h.store.Approve(id, req.ReviewerRef, now)
		if err != nil {
			h.mapDecisionError(w, err)
			return
		}
		h.respondJSON(w, http.StatusOK, CallbackResponse{
			ChallengeID: decided.ChallengeID,
			State:       string(decided.State),
			DecisionID:  decided.DecisionID(),
		})
	case "reject":
		decided, err := h.store.Reject(id, strings.TrimSpace(req.Reason), req.ReviewerRef, now)
		if err != nil {
			h.mapDecisionError(w, err)
			return
		}
		h.respondJSON(w, http.StatusOK, CallbackResponse{
			ChallengeID: decided.ChallengeID,
			State:       string(decided.State),
			DecisionID:  decided.DecisionID(),
			Reason:       decided.DecisionReason,
		})
	default:
		h.respondErr(w, http.StatusBadRequest, errors.New("action must be approve or reject"))
	}
}

func (h *CallbackHandler) mapDecisionError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrChallengeUnknown):
		h.respondErr(w, http.StatusNotFound, err)
	case errors.Is(err, ErrChallengeExpired):
		h.respondErr(w, http.StatusGone, err)
	case errors.Is(err, ErrInvalidRecord):
		h.respondErr(w, http.StatusBadRequest, err)
	default:
		h.respondErr(w, http.StatusInternalServerError, err)
	}
}

func (h *CallbackHandler) verifySignature(body []byte, header string) bool {
	header = strings.TrimSpace(header)
	const prefix = "sha256="
	if !strings.HasPrefix(header, prefix) {
		return false
	}
	supplied, err := hex.DecodeString(strings.TrimPrefix(header, prefix))
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, h.secret)
	_, _ = mac.Write(body)
	expected := mac.Sum(nil)
	return hmac.Equal(supplied, expected)
}

func (h *CallbackHandler) respondJSON(w http.ResponseWriter, status int, value CallbackResponse) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func (h *CallbackHandler) respondErr(w http.ResponseWriter, status int, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

// SignCallback is a helper for tests and demo external endpoints: it signs a
// callback body exactly the way a production external conversation endpoint must.
func SignCallback(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}
