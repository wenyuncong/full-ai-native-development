package review

import (
	"bytes"
	"embed"
	"fmt"
	"text/template"
)

// The confirmation card is rendered exclusively from this embedded template.
// No LLM, no randomness, no external service may compose the card: identical
// input must always produce byte-identical output.
//
//go:embed templates/card.md.tmpl
var cardTemplateFS embed.FS

var cardTemplate = template.Must(template.ParseFS(cardTemplateFS, "templates/card.md.tmpl"))

// RenderCard deterministically renders the external confirmation card for a
// challenge. The same challenge value always returns the same bytes.
func RenderCard(c ConfirmationChallenge) (string, error) {
	if err := c.Validate(); err != nil {
		return "", fmt.Errorf("render card: %w", err)
	}
	var buf bytes.Buffer
	if err := cardTemplate.Execute(&buf, c); err != nil {
		return "", fmt.Errorf("render card: %w", err)
	}
	return buf.String(), nil
}

// ConfirmationEvent is the typed body pushed to the external conversation
// endpoint. Field order is fixed and encoding/json sorts map keys, so the
// serialized event is also byte-deterministic.
type ConfirmationEvent struct {
	Type         string         `json:"type"`
	OccurredAt   string         `json:"occurredAt"`
	ChallengeID  string         `json:"challengeId"`
	Command      string         `json:"command"`
	RiskLevel    RiskLevel      `json:"riskLevel"`
	RequiredRole string         `json:"requiredRole"`
	Evidence     string         `json:"evidenceSummary"`
	Idempotency  string         `json:"idempotencyKey"`
	ExpiresAt    string         `json:"expiresAt"`
	Payload      map[string]any `json:"payload,omitempty"`
	CardText     string         `json:"cardText"`
}

// BuildEvent produces the outgoing forced-confirmation event.
func BuildEvent(c ConfirmationChallenge) (ConfirmationEvent, error) {
	card, err := RenderCard(c)
	if err != nil {
		return ConfirmationEvent{}, err
	}
	return ConfirmationEvent{
		Type:         "kernel.confirmation.required",
		OccurredAt:   c.IssuedAt.Format("2006-01-02T15:04:05Z07:00"),
		ChallengeID:  c.ChallengeID,
		Command:      c.Command,
		RiskLevel:    c.RiskLevel,
		RequiredRole: c.RequiredRole,
		Evidence:     c.EvidenceSummary,
		Idempotency:  c.IdempotencyKey,
		ExpiresAt:    c.ExpiresAt.Format("2006-01-02T15:04:05Z07:00"),
		Payload:      c.Payload,
		CardText:     card,
	}, nil
}
