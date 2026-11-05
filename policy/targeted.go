package policy

import (
	"fmt"
	"strings"
)

// TargetedRule expresses "which role may run which command class against
// which target namespace" (G-3). Everything is explicit; there is no
// implicit allow.
type TargetedRule struct {
	Role         string `json:"role"`
	CommandClass string `json:"commandClass"` // read|write|admin
	Target       string `json:"target"`       // namespace / domain
}

// TargetedPolicy is an objectified authorization model: a decision is
// computed from (role, commandClass, target) triples, default deny.
type TargetedPolicy struct {
	rules []TargetedRule
}

// NewTargetedPolicy creates a policy with the given rules.
func NewTargetedPolicy(rules []TargetedRule) *TargetedPolicy {
	copied := make([]TargetedRule, len(rules))
	copy(copied, rules)
	return &TargetedPolicy{rules: copied}
}

// Decide evaluates one access request. Unknown role, class, or target fails
// closed.
func (policy *TargetedPolicy) Decide(role, commandClass, target string) Decision {
	role = strings.TrimSpace(role)
	commandClass = strings.TrimSpace(commandClass)
	target = strings.TrimSpace(target)
	if role == "" || commandClass == "" || target == "" {
		return Decision{Reason: "role, commandClass and target are required"}
	}
	for _, rule := range policy.rules {
		if rule.Role == role && rule.CommandClass == commandClass && rule.Target == target {
			return Decision{Allowed: true, Reason: "targeted policy allowed access"}
		}
	}
	return Decision{Reason: fmt.Sprintf("no targeted rule for %s/%s/%s", role, commandClass, target)}
}

// Rules returns a copy of the configured rules.
func (policy *TargetedPolicy) Rules() []TargetedRule {
	result := make([]TargetedRule, len(policy.rules))
	copy(result, policy.rules)
	return result
}
