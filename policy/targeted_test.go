package policy

import "testing"

func TestTargetedPolicyObjectifiedDefaultDeny(t *testing.T) {
	policy := NewTargetedPolicy([]TargetedRule{
		{Role: "operator", CommandClass: "read", Target: "tenant-a"},
		{Role: "operator", CommandClass: "write", Target: "tenant-a"},
		{Role: "auditor", CommandClass: "read", Target: "tenant-a"},
	})
	cases := []struct {
		role, class, target string
		wantAllowed         bool
	}{
		{"operator", "read", "tenant-a", true},
		{"operator", "write", "tenant-a", true},
		{"auditor", "read", "tenant-a", true},
		{"operator", "write", "tenant-b", false},  // different target -> deny
		{"operator", "admin", "tenant-a", false},  // different class -> deny
		{"admin", "read", "tenant-a", false},      // different role -> deny
		{"operator", "read", "", false},           // missing target -> deny
		{"", "read", "tenant-a", false},           // missing role -> deny
	}
	for index, testCase := range cases {
		decision := policy.Decide(testCase.role, testCase.class, testCase.target)
		if decision.Allowed != testCase.wantAllowed {
			t.Fatalf("case %d: %s/%s/%s allowed=%v want %v (%s)",
				index, testCase.role, testCase.class, testCase.target,
				decision.Allowed, testCase.wantAllowed, decision.Reason)
		}
	}
	// No rules at all -> everything denies.
	empty := NewTargetedPolicy(nil)
	if empty.Decide("operator", "read", "tenant-a").Allowed {
		t.Fatal("empty targeted policy must deny all")
	}
}
