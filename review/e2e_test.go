package review

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const testSecret = "e2e-secret"

func e2eChallenge(id string, issued, expires time.Time) ConfirmationChallenge {
	return ConfirmationChallenge{
		ChallengeID:     id,
		Command:         "deploy.release",
		Payload:         map[string]any{"version": "v1.4.0", "channel": "prod"},
		RiskLevel:       RiskL2,
		RequiredRole:    "ops-admin",
		EvidenceSummary: "full regression green on 37 packages",
		IdempotencyKey:  "idem-" + id,
		IssuedAt:        issued,
		ExpiresAt:       expires,
		State:           ChallengePending,
	}
}

func mustIssue(t *testing.T, store *Store, challenge ConfirmationChallenge, now time.Time) {
	t.Helper()
	if _, err := store.IssueChallenge(challenge, now); err != nil {
		t.Fatal(err)
	}
}

func postCallback(t *testing.T, handler http.Handler, path string, body CallbackRequest, sign bool) *httptest.ResponseRecorder {
	t.Helper()
	payload, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(payload))
	if sign {
		request.Header.Set("X-AI-Kernel-Signature", SignCallback(testSecret, payload))
	} else {
		request.Header.Set("X-AI-Kernel-Signature", "sha256=deadbeef")
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

// 1) Pending -> external approve -> gate allows execution.
func TestFlowApproveThenGatePasses(t *testing.T) {
	store, err := NewPersistentStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 5, 9, 0, 0, 0, time.UTC)
	mustIssue(t, store, e2eChallenge("ch-approve", now, now.Add(30*time.Minute)), now)
	handler := NewCallbackHandler(store, testSecret)
	handler.SetClock(func() time.Time { return now })
	rec := postCallback(t, handler.Handler(), "/confirmations/ch-approve/decision",
		CallbackRequest{Action: "approve", ReviewerRef: "ops-zhang"}, true)
	if rec.Code != http.StatusOK {
		t.Fatalf("approve callback = %d body=%s", rec.Code, rec.Body.String())
	}
	var resp CallbackResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.State != "approved" {
		t.Fatalf("state = %s", resp.State)
	}
	ok, err := store.GateApproved("ch-approve", now.Add(time.Minute))
	if err != nil || !ok {
		t.Fatalf("gate approved = %v, err = %v", ok, err)
	}
	decision, err := store.FindDecision("decision:ch-approve")
	if err != nil || decision.Status != "accepted" || decision.ReviewerRef != "ops-zhang" {
		t.Fatalf("decision = %#v err = %v", decision, err)
	}
}

// 2) Pending -> external reject with reason -> gate blocks.
func TestFlowRejectWithReasonTerminates(t *testing.T) {
	store, err := NewPersistentStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 5, 9, 0, 0, 0, time.UTC)
	mustIssue(t, store, e2eChallenge("ch-reject", now, now.Add(30*time.Minute)), now)
	handler := NewCallbackHandler(store, testSecret)
	handler.SetClock(func() time.Time { return now })
	rec := postCallback(t, handler.Handler(), "/confirmations/ch-reject/decision",
		CallbackRequest{Action: "reject", Reason: "regression red on scheduler", ReviewerRef: "ops-li"}, true)
	if rec.Code != http.StatusOK {
		t.Fatalf("reject callback = %d body=%s", rec.Code, rec.Body.String())
	}
	ok, err := store.GateApproved("ch-reject", now.Add(time.Minute))
	if err == nil || ok {
		t.Fatalf("gate after reject = %v, err = %v", ok, err)
	}
	decision, err := store.FindDecision("decision:ch-reject")
	if err != nil || decision.Status != "rejected" || decision.Reason != "regression red on scheduler" {
		t.Fatalf("decision = %#v err = %v", decision, err)
	}

	// Reject without reason must be refused.
	store2, _ := NewPersistentStore(t.TempDir())
	mustIssue(t, store2, e2eChallenge("ch-reject-noreason", now, now.Add(30*time.Minute)), now)
	handler2 := NewCallbackHandler(store2, testSecret)
	handler2.SetClock(func() time.Time { return now })
	rec2 := postCallback(t, handler2.Handler(), "/confirmations/ch-reject-noreason/decision",
		CallbackRequest{Action: "reject"}, true)
	if rec2.Code != http.StatusBadRequest {
		t.Fatalf("reject without reason = %d body=%s", rec2.Code, rec2.Body.String())
	}
}

// 3) Forged / wrong signature callback is rejected.
func TestForgedSignatureRejected(t *testing.T) {
	store, err := NewPersistentStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 5, 9, 0, 0, 0, time.UTC)
	mustIssue(t, store, e2eChallenge("ch-forged", now, now.Add(30*time.Minute)), now)
	handler := NewCallbackHandler(store, testSecret)
	rec := postCallback(t, handler.Handler(), "/confirmations/ch-forged/decision",
		CallbackRequest{Action: "approve"}, false)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("forged callback = %d body=%s", rec.Code, rec.Body.String())
	}
	ok, err := store.GateApproved("ch-forged", now.Add(time.Minute))
	if err == nil || ok {
		t.Fatalf("gate must stay blocked after forged callback, ok=%v err=%v", ok, err)
	}
	if _, err := store.FindDecision("decision:ch-forged"); err == nil {
		t.Fatal("forged callback must not persist a decision")
	}
}

// 4) Repeated callback is idempotent: same result, no second decision.
func TestReplayCallbackIsIdempotent(t *testing.T) {
	store, err := NewPersistentStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 5, 9, 0, 0, 0, time.UTC)
	mustIssue(t, store, e2eChallenge("ch-replay", now, now.Add(30*time.Minute)), now)
	handler := NewCallbackHandler(store, testSecret)
	handler.SetClock(func() time.Time { return now })
	first := postCallback(t, handler.Handler(), "/confirmations/ch-replay/decision",
		CallbackRequest{Action: "approve"}, true)
	if first.Code != http.StatusOK {
		t.Fatalf("first callback = %d", first.Code)
	}
	second := postCallback(t, handler.Handler(), "/confirmations/ch-replay/decision",
		CallbackRequest{Action: "approve"}, true)
	if second.Code != http.StatusOK {
		t.Fatalf("replay callback = %d", second.Code)
	}
	var resp CallbackResponse
	if err := json.Unmarshal(second.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.Idempotent || resp.State != "approved" {
		t.Fatalf("replay response = %#v", resp)
	}
	// A replay carrying a different decision must not flip the state.
	third := postCallback(t, handler.Handler(), "/confirmations/ch-replay/decision",
		CallbackRequest{Action: "reject", Reason: "late flip"}, true)
	if third.Code != http.StatusOK {
		t.Fatalf("third callback = %d", third.Code)
	}
	var resp3 CallbackResponse
	_ = json.Unmarshal(third.Body.Bytes(), &resp3)
	if resp3.State != "approved" {
		t.Fatalf("state flipped on replay = %#v", resp3)
	}
}

// 5) Kernel restart: decision and challenge survive in the JSON file.
func TestRestartPersistsApproval(t *testing.T) {
	root := t.TempDir()
	store, err := NewPersistentStore(root)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 5, 9, 0, 0, 0, time.UTC)
	mustIssue(t, store, e2eChallenge("ch-restart", now, now.Add(30*time.Minute)), now)
	handler := NewCallbackHandler(store, testSecret)
	handler.SetClock(func() time.Time { return now })
	postCallback(t, handler.Handler(), "/confirmations/ch-restart/decision",
		CallbackRequest{Action: "approve"}, true)

	reloaded, err := NewPersistentStore(root)
	if err != nil {
		t.Fatal(err)
	}
	ok, err := reloaded.GateApproved("ch-restart", now.Add(time.Minute))
	if err != nil || !ok {
		t.Fatalf("gate after restart = %v err = %v", ok, err)
	}
	if _, err := reloaded.FindDecision("decision:ch-restart"); err != nil {
		t.Fatalf("decision lost after restart: %v", err)
	}
	if _, err := reloaded.ChallengeStatus("ch-restart", now); err != nil {
		t.Fatalf("challenge lost after restart: %v", err)
	}
}

// 6) Expired challenge: callback after expiry is gone, gate blocks.
func TestExpiredChallengeHandling(t *testing.T) {
	store, err := NewPersistentStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 5, 9, 0, 0, 0, time.UTC)
	mustIssue(t, store, e2eChallenge("ch-expired", now, now.Add(10*time.Minute)), now)
	handler := NewCallbackHandler(store, testSecret)
	handler.SetClock(func() time.Time { return now.Add(20 * time.Minute) })
	rec := postCallback(t, handler.Handler(), "/confirmations/ch-expired/decision",
		CallbackRequest{Action: "approve"}, true)
	if rec.Code != http.StatusGone {
		t.Fatalf("expired callback = %d body=%s", rec.Code, rec.Body.String())
	}
	ok, err := store.GateApproved("ch-expired", now.Add(25*time.Minute))
	if err == nil || ok {
		t.Fatalf("gate after expiry = %v err = %v", ok, err)
	}
	if _, err := store.FindDecision("decision:ch-expired"); err == nil {
		t.Fatal("expired callback must not persist a decision")
	}
}

// 7) Deterministic template: byte-identical across renders and all required
// fields are present.
func TestCardTemplateDeterministicAndComplete(t *testing.T) {
	now := time.Date(2026, 11, 5, 9, 0, 0, 0, time.UTC)
	challenge := e2eChallenge("ch-tmpl", now, now.Add(30*time.Minute))
	first, err := RenderCard(challenge)
	if err != nil {
		t.Fatal(err)
	}
	second, err := RenderCard(challenge)
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatal("card rendering is not byte-deterministic")
	}
	for _, want := range []string{
		"ch-tmpl", "deploy.release", "L2", "ops-admin",
		"full regression green on 37 packages", "idem-ch-tmpl",
	} {
		if !strings.Contains(first, want) {
			t.Fatalf("card missing %q:\n%s", want, first)
		}
	}
	// Payload keys must appear sorted (channel before version alphabetically).
	if strings.Index(first, "channel") > strings.Index(first, "version") {
		t.Fatalf("payload not sorted:\n%s", first)
	}
}

// Event body is deterministic JSON with the card embedded.
func TestBuildEventDeterministic(t *testing.T) {
	now := time.Date(2026, 11, 5, 9, 0, 0, 0, time.UTC)
	challenge := e2eChallenge("ch-event", now, now.Add(30*time.Minute))
	a, _ := BuildEvent(challenge)
	b, _ := BuildEvent(challenge)
	rawA, _ := json.Marshal(a)
	rawB, _ := json.Marshal(b)
	if !bytes.Equal(rawA, rawB) {
		t.Fatalf("event not deterministic:\n%s\n%s", rawA, rawB)
	}
	if a.Type != "kernel.confirmation.required" || a.CardText == "" {
		t.Fatalf("event = %#v", a)
	}
}

// Outgoing dispatcher pushes a signed event to the mock external endpoint.
func TestOutgoingDispatcherPushesSignedEvent(t *testing.T) {
	var received []byte
	var eventHeader, sigHeader string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received, _ = io.ReadAll(r.Body)
		eventHeader = r.Header.Get("X-AI-Kernel-Event")
		sigHeader = r.Header.Get("X-AI-Kernel-Signature")
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()
	dispatcher, err := NewConfirmationDispatcher(server.URL, testSecret)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 5, 9, 0, 0, 0, time.UTC)
	if err := dispatcher.Push(context.Background(), e2eChallenge("ch-push", now, now.Add(30*time.Minute))); err != nil {
		t.Fatal(err)
	}
	if eventHeader != "kernel.confirmation.required" || sigHeader == "" {
		t.Fatalf("headers = %q %q", eventHeader, sigHeader)
	}
	var event ConfirmationEvent
	if err := json.Unmarshal(received, &event); err != nil {
		t.Fatal(err)
	}
	if event.ChallengeID != "ch-push" || event.CardText == "" {
		t.Fatalf("event = %#v", event)
	}
}
