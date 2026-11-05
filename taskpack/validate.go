package taskpack

import (
	"fmt"
	"strings"
)

var riskLevels = map[string]bool{"low": true, "medium": true, "high": true}
var boundaryKinds = map[string]bool{"scope": true, "risk": true, "dependency": true, "permission": true}

// Validate checks the field-level constraints of the frozen contract
// (taskpack-contract §1): goal length, non-empty array items, enum levels.
func Validate(pack TaskPack) error {
	goalLength := len([]rune(strings.TrimSpace(pack.Goal)))
	if goalLength < 1 || goalLength > 500 {
		return fmt.Errorf("goal must be 1-500 characters")
	}
	if strings.TrimSpace(pack.Version) != Version {
		return fmt.Errorf("version must be %q", Version)
	}
	if pack.ID == "" {
		return fmt.Errorf("id is required")
	}
	if strings.TrimSpace(pack.TemplateID) == "" {
		return fmt.Errorf("templateId is required")
	}
	if _, found := templateByID(pack.TemplateID); !found {
		return fmt.Errorf("unknown templateId %q", pack.TemplateID)
	}
	for index, input := range pack.Inputs {
		if strings.TrimSpace(input.Name) == "" {
			return fmt.Errorf("inputs[%d] requires a name", index)
		}
	}
	for index, output := range pack.Outputs {
		if strings.TrimSpace(output.Name) == "" {
			return fmt.Errorf("outputs[%d] requires a name", index)
		}
	}
	for index, criterion := range pack.Acceptance {
		if strings.TrimSpace(criterion.Criterion) == "" {
			return fmt.Errorf("acceptance[%d] requires a criterion", index)
		}
	}
	for index, scenario := range pack.Scenarios {
		if strings.TrimSpace(scenario.Name) == "" {
			return fmt.Errorf("scenarios[%d] requires a name", index)
		}
	}
	for index, boundary := range pack.Boundaries {
		if !boundaryKinds[boundary.Kind] {
			return fmt.Errorf("boundaries[%d].kind must be one of scope|risk|dependency|permission", index)
		}
		if strings.TrimSpace(boundary.Rule) == "" {
			return fmt.Errorf("boundaries[%d] requires a rule", index)
		}
	}
	for index, risk := range pack.Risks {
		if !riskLevels[risk.Level] {
			return fmt.Errorf("risks[%d].level must be one of low|medium|high", index)
		}
		if strings.TrimSpace(risk.Description) == "" {
			return fmt.Errorf("risks[%d] requires a description", index)
		}
	}
	for index, task := range pack.Tasks {
		if strings.TrimSpace(task.Title) == "" {
			return fmt.Errorf("tasks[%d] requires a title", index)
		}
	}
	if pack.Provenance.GeneratedBy != "deterministic" && pack.Provenance.GeneratedBy != "manual" && pack.Provenance.GeneratedBy != "llm-preview" {
		return fmt.Errorf("provenance.generatedBy must be deterministic|manual|llm-preview")
	}
	if pack.CreatedAt.IsZero() {
		return fmt.Errorf("createdAt is required")
	}
	return nil
}
