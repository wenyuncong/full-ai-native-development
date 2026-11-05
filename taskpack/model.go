// Package taskpack implements the task-pack.v1 interpretation layer:
// deterministic template generation of TaskPacks from a goal, a frozen
// template set, a derived domain/capability map, and no-LLM completion
// skeletons. The Kernel provides structure and determinism only; it never
// performs model inference. See E:\wt\taskpack-contract.md (frozen v1).
package taskpack

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

const (
	Version = "task-pack.v1"

	TemplateDomainService   = "domain-service"
	TemplateAtomicCapability = "atomic-capability"
	TemplateAggregateRead    = "aggregate-read"
	TemplateCommandBoundary  = "command-boundary"
	TemplateFrontendHost     = "frontend-host"
)

// Input describes a single declared input of a TaskPack.
type Input struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Required    bool   `json:"required"`
	Description string `json:"description"`
}

// Output describes a single declared output of a TaskPack.
type Output struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Description string `json:"description"`
}

// Acceptance is a single verifiable acceptance criterion.
type Acceptance struct {
	ID         string `json:"id"`
	Criterion  string `json:"criterion"`
	Verifiable bool   `json:"verifiable"`
}

// Scenario is a Gherkin-style scenario block.
type Scenario struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Given string `json:"given"`
	When  string `json:"when"`
	Then  string `json:"then"`
}

// Boundary is a scope/risk/dependency/permission rule.
type Boundary struct {
	Kind string `json:"kind"`
	Rule string `json:"rule"`
}

// Risk is a declared risk with level and mitigation.
type Risk struct {
	ID          string `json:"id"`
	Description string `json:"description"`
	Level       string `json:"level"`
	Mitigation  string `json:"mitigation"`
}

// TaskItem is a decomposed work item within the TaskPack.
type TaskItem struct {
	ID             string   `json:"id"`
	Title          string   `json:"title"`
	CapabilityRef  string   `json:"capabilityRef,omitempty"`
	DependsOn      []string `json:"dependsOn,omitempty"`
	AcceptanceRefs []string `json:"acceptanceRefs,omitempty"`
}

// Provenance records where and how the TaskPack was produced.
type Provenance struct {
	ProjectID       string `json:"projectId,omitempty"`
	TemplateVersion string `json:"templateVersion"`
	GeneratedBy     string `json:"generatedBy"`
}

// TaskPack is the task-pack.v1 machine-readable structure.
type TaskPack struct {
	ID          string      `json:"id"`
	Version     string      `json:"version"`
	Goal        string      `json:"goal"`
	TemplateID  string      `json:"templateId"`
	CreatedAt   time.Time   `json:"createdAt"`
	UpdatedAt   time.Time   `json:"updatedAt,omitempty"`
	Inputs      []Input     `json:"inputs"`
	Outputs     []Output    `json:"outputs"`
	NonGoals    []string    `json:"nonGoals"`
	Acceptance  []Acceptance `json:"acceptance"`
	Scenarios   []Scenario  `json:"scenarios"`
	Boundaries  []Boundary  `json:"boundaries"`
	Risks       []Risk      `json:"risks"`
	Tasks       []TaskItem  `json:"tasks"`
	Provenance  Provenance  `json:"provenance"`
}

// DomainMap is the domain-map.v1 structure derived from the project model.
type DomainMap struct {
	Version       string             `json:"version"`
	Domains       []Domain           `json:"domains"`
	Capabilities  []DomainCapability `json:"capabilities"`
	Relationships []Relationship     `json:"relationships"`
}

// Domain is one derived domain.
type Domain struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	CapabilityRefs []string `json:"capabilityRefs,omitempty"`
	Description    string   `json:"description,omitempty"`
}

// DomainCapability is a capability entry within the domain map.
type DomainCapability struct {
	ID        string `json:"id"`
	Command   string `json:"command"`
	RiskLevel string `json:"riskLevel"`
	DomainRef string `json:"domainRef,omitempty"`
	Active    bool   `json:"active"`
}

// Relationship is a declared relationship between domains.
type Relationship struct {
	From string `json:"from"`
	To   string `json:"to"`
	Type string `json:"type"`
}

// template is the frozen default skeleton for one templateId.
type template struct {
	ID          string
	Summary     string
	Inputs      []Input
	Outputs     []Output
	NonGoals    []string
	Acceptance  []Acceptance
	Scenarios   []Scenario
	Boundaries  []Boundary
	Risks       []Risk
	TaskTitles  []string
	Capability  string
}

// IDFor derives the deterministic id from canonical content.
func IDFor(goal, templateID string, inputs []Input) string {
	canonical := goal + "\x00" + templateID
	for _, input := range inputs {
		canonical += "\x00" + input.Name + "=" + input.Type + fmt.Sprintf("=%v", input.Required)
	}
	sum := sha256.Sum256([]byte(canonical))
	return "tpk_" + hex.EncodeToString(sum[:8])
}

// slugFor turns a title/name into a lowercase id-safe token.
func slugFor(value string) string {
	var builder strings.Builder
	seen := false
	for _, character := range strings.ToLower(value) {
		switch {
		case character >= 'a' && character <= 'z':
			builder.WriteRune(character)
			seen = true
		case character >= '0' && character <= '9':
			builder.WriteRune(character)
			seen = true
		case character == ' ' && seen:
			builder.WriteRune('-')
		}
	}
	return strings.Trim(builder.String(), "-")
}
