package delivery

import "testing"

func TestValidateCompleteRecord(t *testing.T) {
	record := Record{
		Version: "0.1.0", DeliveryID: "delivery-001", Title: "OA leave flow",
		ChangeType: "new_capability", TargetLine: "main", State: "complete",
		Scope:     Scope{Status: "complete", In: []string{"leave flow"}},
		Specify:   Specify{Status: "complete", TruthOwner: "OA backend", Gate: "L2", Rollback: "revert commit", Acceptance: []string{"readback"}},
		Ship:      Ship{Status: "complete", Commit: "abc1234"},
		Safeguard: Safeguard{Status: "complete", Evidence: []string{"evidence/runtime.json"}},
		Sell:      Sell{Status: "complete", Decision: "approved-local", Target: "local demo"},
	}
	if err := Validate(record); err != nil {
		t.Fatal(err)
	}
	if !Ready(record) {
		t.Fatal("expected ready record")
	}
}

func TestValidateRejectsIncompleteCompleteRecord(t *testing.T) {
	record := Record{
		Version: "0.1.0", DeliveryID: "delivery-001", Title: "OA leave flow",
		ChangeType: "new_capability", TargetLine: "main", State: "complete",
		Scope:     Scope{Status: "complete", In: []string{"leave flow"}},
		Specify:   Specify{Status: "complete", TruthOwner: "OA backend", Gate: "L2", Rollback: "revert commit", Acceptance: []string{"readback"}},
		Ship:      Ship{Status: "complete", Commit: "abc1234"},
		Safeguard: Safeguard{Status: "planned"},
		Sell:      Sell{Status: "complete", Decision: "approved-local", Target: "local demo"},
	}
	if err := Validate(record); err == nil {
		t.Fatal("expected incomplete record rejection")
	}
}
