package policy

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
)

type Actor struct {
	Subject  string   `json:"subject"`
	TenantID string   `json:"tenantId"`
	Roles    []string `json:"roles"`
}

type Requirement struct {
	RequiredRoles      []string
	ConfirmationNeeded bool
	RateLimit          int
	RateWindowSeconds  int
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
	RateLimit            int      `json:"rateLimit,omitempty"`
	RateWindowSeconds    int      `json:"rateWindowSeconds,omitempty"`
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
			RateLimit:            requirement.RateLimit,
			RateWindowSeconds:    requirement.RateWindowSeconds,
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

func (e *Engine) Requirements() map[string]Requirement {
	result := make(map[string]Requirement, len(e.requirements))
	for command, requirement := range e.requirements {
		requirement.RequiredRoles = append([]string(nil), requirement.RequiredRoles...)
		result[command] = requirement
	}
	return result
}

type File struct {
	Commands map[string]FileRequirement `json:"commands"`
}

type FileRequirement struct {
	RequiredRoles      []string `json:"requiredRoles"`
	ConfirmationNeeded bool     `json:"confirmationRequired"`
	RateLimit          int      `json:"rateLimit,omitempty"`
	RateWindowSeconds  int      `json:"rateWindowSeconds,omitempty"`
}

func LoadFile(path string) (map[string]Requirement, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(strings.NewReader(string(content)))
	decoder.DisallowUnknownFields()
	var value File
	if err := decoder.Decode(&value); err != nil {
		return nil, fmt.Errorf("decode policy file: %w", err)
	}
	if len(value.Commands) == 0 {
		return nil, errors.New("policy file must declare at least one command")
	}
	result := make(map[string]Requirement, len(value.Commands))
	for command, requirement := range value.Commands {
		if strings.TrimSpace(command) == "" {
			return nil, errors.New("policy file contains an empty command")
		}
		if len(requirement.RequiredRoles) == 0 {
			return nil, fmt.Errorf("policy command %q must require at least one role", command)
		}
		if requirement.RateLimit < 0 || requirement.RateWindowSeconds < 0 {
			return nil, fmt.Errorf("policy command %q rate limit values must be positive", command)
		}
		if (requirement.RateLimit == 0) != (requirement.RateWindowSeconds == 0) {
			return nil, fmt.Errorf("policy command %q must set both rateLimit and rateWindowSeconds", command)
		}
		result[command] = Requirement{
			RequiredRoles:      append([]string(nil), requirement.RequiredRoles...),
			ConfirmationNeeded: requirement.ConfirmationNeeded,
			RateLimit:          requirement.RateLimit,
			RateWindowSeconds:  requirement.RateWindowSeconds,
		}
	}
	return result, nil
}
