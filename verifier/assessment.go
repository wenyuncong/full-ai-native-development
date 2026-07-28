package verifier

import (
	"errors"
	"strings"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/audit"
	"github.com/ai-development-kernel/ai-development-kernel/policy"
)

var ErrUnsupportedLevel = errors.New("verification level must be L0, L1, L2, or L3")

type Level string

const (
	LevelL0 Level = "L0"
	LevelL1 Level = "L1"
	LevelL2 Level = "L2"
	LevelL3 Level = "L3"
)

type FiveS struct {
	Source bool `json:"source"`
	Scope  bool `json:"scope"`
	Safety bool `json:"safety"`
	State  bool `json:"state"`
	Seal   bool `json:"seal"`
}

type Assessment struct {
	Level     Level     `json:"level"`
	Passed    bool      `json:"passed"`
	FiveS     FiveS     `json:"fiveS"`
	CheckedAt time.Time `json:"checkedAt"`
	Failure   string    `json:"failure,omitempty"`
}

// Assess applies the Kernel v0.1 evidence scale.
// L0 validates minimum evidence shape; L1 validates hash integrity; L2 validates
// policy and confirmation evidence; L3 validates target reference and result.
// FiveS means Source, Scope, Safety, State, and Seal.
func Assess(record audit.Record, request any, actor policy.Actor, level Level, now time.Time) Assessment {
	assessment := Assessment{
		Level:     level,
		CheckedAt: now.UTC(),
		FiveS: FiveS{
			Source: strings.TrimSpace(record.Evidence.TargetReference) != "",
			Scope:  strings.TrimSpace(record.Evidence.Command) != "" && strings.TrimSpace(actor.Subject) != "" && strings.TrimSpace(actor.TenantID) != "",
			Safety: record.Evidence.PolicyDecision.Allowed &&
				(!record.Evidence.PolicyDecision.ConfirmationNeeded || strings.TrimSpace(record.Evidence.ConfirmationReference) != ""),
			State: !record.Evidence.RecordedAt.IsZero(),
			Seal:  strings.TrimSpace(record.Evidence.RequestHash) != "" && strings.TrimSpace(record.Evidence.ResultHash) != "",
		},
	}
	if level != LevelL0 && level != LevelL1 && level != LevelL2 && level != LevelL3 {
		assessment.Failure = ErrUnsupportedLevel.Error()
		return assessment
	}
	if !assessment.FiveS.Source || !assessment.FiveS.Scope || !assessment.FiveS.State {
		assessment.Failure = "L0 minimum evidence shape is incomplete"
		return assessment
	}
	if level == LevelL0 {
		assessment.Passed = true
		return assessment
	}
	if err := Verify(record, request); err != nil {
		assessment.Failure = err.Error()
		return assessment
	}
	if level == LevelL1 {
		assessment.Passed = true
		return assessment
	}
	if !assessment.FiveS.Safety {
		assessment.Failure = "L2 policy or confirmation evidence is incomplete"
		return assessment
	}
	if level == LevelL2 {
		assessment.Passed = true
		return assessment
	}
	if record.Result == nil {
		assessment.Failure = "L3 target result is missing"
		return assessment
	}
	assessment.Passed = true
	return assessment
}
