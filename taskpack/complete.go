package taskpack

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/kernel/gateway"
	"github.com/ai-development-kernel/ai-development-kernel/policy"
)

// CompleteRequest is the input of POST /v1/taskpack/complete. Without an LLM
// the Kernel returns a structured "to be completed" skeleton instead of an
// error (taskpack-contract §2, §5).
type CompleteRequest struct {
	Goal string `json:"goal"`
}

// CompletionSkeleton is the no-LLM completion preview.
type CompletionSkeleton struct {
	Version        string            `json:"version"`
	Goal           string            `json:"goal"`
	Status         string            `json:"status"`
	PendingFields  []string          `json:"pendingFields"`
	EnvelopePreview gateway.Envelope `json:"envelopePreview"`
	Note           string            `json:"note"`
}

// Complete returns a structured completion skeleton. No inference is
// performed; fields an LLM would fill are declared as pending.
func Complete(request CompleteRequest, actor policy.Actor) (CompletionSkeleton, error) {
	goal := strings.TrimSpace(request.Goal)
	if goal == "" {
		return CompletionSkeleton{}, fmt.Errorf("goal is required")
	}
	if len([]rune(goal)) > 500 {
		return CompletionSkeleton{}, fmt.Errorf("goal must be at most 500 characters")
	}
	pending := []string{
		"tasks[].capabilityRef",
		"acceptance[].criterion",
		"scenarios[].given/when/then",
		"risks[].mitigation",
	}
	envelope := gateway.Envelope{
		Command:        "taskpack.complete",
		IdempotencyKey: "tpk-complete-" + IDFor(goal, "complete", nil),
		Actor:          actor,
		Payload: map[string]any{
			"goal": goal,
			"mode": "skeleton",
		},
		TraceID: "tpk-" + IDFor(goal, "trace", nil),
	}
	return CompletionSkeleton{
		Version:         Version,
		Goal:            goal,
		Status:          "pending_completion",
		PendingFields:   pending,
		EnvelopePreview: envelope,
		Note:            "Kernel 不做推理；待 LLM 补全字段经 SDK 校验后进入审计链",
	}, nil
}

// EnqueueRequest is the input of POST /v1/taskpack/{id}/enqueue.
type EnqueueRequest struct {
	IdempotencyKey string `json:"idempotencyKey"`
}

// Enqueue converts a validated TaskPack into a command envelope preview.
// The envelope still requires SDK validation before it enters the audit
// chain; the Kernel only materializes the preview deterministically.
func Enqueue(pack TaskPack, request EnqueueRequest, actor policy.Actor) (gateway.Envelope, error) {
	if pack.ID == "" {
		return gateway.Envelope{}, fmt.Errorf("pack is required")
	}
	key := strings.TrimSpace(request.IdempotencyKey)
	if key == "" {
		key = "tpk-enqueue-" + pack.ID
	}
	payload, err := packPayload(pack)
	if err != nil {
		return gateway.Envelope{}, err
	}
	return gateway.Envelope{
		Command:        "taskpack.apply",
		IdempotencyKey: key,
		Actor:          actor,
		Payload:        payload,
		TraceID:        "tpk-" + pack.ID,
	}, nil
}

func packPayload(pack TaskPack) (map[string]any, error) {
	encoded, err := json.Marshal(pack)
	if err != nil {
		return nil, err
	}
	var payload map[string]any
	if err := json.Unmarshal(encoded, &payload); err != nil {
		return nil, err
	}
	return payload, nil
}

var _ = time.Now
