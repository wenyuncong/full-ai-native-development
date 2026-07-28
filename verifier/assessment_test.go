package verifier_test

import (
	"testing"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/audit"
	"github.com/ai-development-kernel/ai-development-kernel/policy"
	"github.com/ai-development-kernel/ai-development-kernel/verifier"
)

func TestAssessmentPassesL3ForSealedPolicyCompliantEvidence(t *testing.T) {
	request := map[string]any{"command": "example.read"}
	requestHash, err := verifier.Hash(request)
	if err != nil {
		t.Fatal(err)
	}
	result := map[string]any{"status": "ok"}
	resultHash, err := verifier.Hash(result)
	if err != nil {
		t.Fatal(err)
	}
	assessment := verifier.Assess(audit.Record{
		Evidence: audit.Evidence{
			Command:         "example.read",
			RequestHash:     requestHash,
			ResultHash:      resultHash,
			TargetReference: "example://read/1",
			RecordedAt:      time.Now().UTC(),
			PolicyDecision: policy.Decision{
				Allowed: true,
				Reason:  "allowed",
			},
		},
		Result: result,
	}, request, policy.Actor{Subject: "developer", TenantID: "tenant-a"}, verifier.LevelL3, time.Now())
	if !assessment.Passed || !assessment.FiveS.Seal {
		t.Fatalf("assessment = %#v", assessment)
	}
}

func TestAssessmentRequiresConfirmationAtL2(t *testing.T) {
	assessment := verifier.Assess(audit.Record{
		Evidence: audit.Evidence{
			Command:         "example.write",
			RequestHash:     "hash",
			ResultHash:      "hash",
			TargetReference: "example://write/1",
			RecordedAt:      time.Now().UTC(),
			PolicyDecision: policy.Decision{
				Allowed:            true,
				Reason:             "allowed",
				ConfirmationNeeded: true,
			},
		},
		Result: map[string]any{"status": "ok"},
	}, map[string]any{}, policy.Actor{Subject: "developer", TenantID: "tenant-a"}, verifier.LevelL2, time.Now())
	if assessment.Passed || assessment.Failure == "" {
		t.Fatalf("assessment = %#v", assessment)
	}
}
