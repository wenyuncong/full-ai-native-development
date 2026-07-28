package policy

import (
	"fmt"
	"slices"
)

type Actor struct {
	Subject  string   `json:"subject"`
	TenantID string   `json:"tenantId"`
	Roles    []string `json:"roles"`
}

type Requirement struct {
	RequiredRoles      []string
	ConfirmationNeeded bool
}

type Decision struct {
	Allowed            bool   `json:"allowed"`
	Reason             string `json:"reason"`
	ConfirmationNeeded bool   `json:"confirmationRequired"`
}

type Capability struct {
	Command              string   `json:"command"`
	RequiredRoles        []string `json:"requiredRoles"`
	ConfirmationRequired bool     `json:"confirmationRequired"`
}

type Engine struct {
	requirements map[string]Requirement
}

func NewEngine(requirements map[string]Requirement) *Engine {
	copied := make(map[string]Requirement, len(requirements))
	for command, requirement := range requirements {
		copied[command] = requirement
	}
	return &Engine{requirements: copied}
}

func (e *Engine) Evaluate(command string, actor Actor) Decision {
	requirement, known := e.requirements[command]
	if !known {
		return Decision{Reason: "command is not registered in policy"}
	}
	if actor.Subject == "" || actor.TenantID == "" {
		return Decision{Reason: "actor subject and tenant are required"}
	}
	for _, requiredRole := range requirement.RequiredRoles {
		if !slices.Contains(actor.Roles, requiredRole) {
			return Decision{Reason: fmt.Sprintf("missing required role: %s", requiredRole)}
		}
	}
	return Decision{
		Allowed:            true,
		Reason:             "policy allowed command",
		ConfirmationNeeded: requirement.ConfirmationNeeded,
	}
}

func (e *Engine) Capabilities() []Capability {
	result := make([]Capability, 0, len(e.requirements))
	for command, requirement := range e.requirements {
		result = append(result, Capability{
			Command:              command,
			RequiredRoles:        append([]string(nil), requirement.RequiredRoles...),
			ConfirmationRequired: requirement.ConfirmationNeeded,
		})
	}
	slices.SortFunc(result, func(left, right Capability) int {
		if left.Command < right.Command {
			return -1
		}
		if left.Command > right.Command {
			return 1
		}
		return 0
	})
	return result
}

func (e *Engine) Requirement(command string) (Requirement, bool) {
	requirement, found := e.requirements[command]
	if !found {
		return Requirement{}, false
	}
	requirement.RequiredRoles = append([]string(nil), requirement.RequiredRoles...)
	return requirement, true
}
