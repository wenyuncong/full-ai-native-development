package taskpack

import (
	"fmt"
	"strings"
	"time"
)

// GenerateRequest is the input of POST /v1/taskpack/generate.
type GenerateRequest struct {
	Goal       string  `json:"goal"`
	TemplateID string  `json:"templateId"`
	Inputs     []Input `json:"inputs"`
}

// Generate deterministically builds a TaskPack from a goal and a template.
// The id is derived from the content, so identical input yields the same id
// (idempotent). Generation is purely structural: no LLM inference.
func Generate(request GenerateRequest, projectID string) (TaskPack, error) {
	goal := strings.TrimSpace(request.Goal)
	if len([]rune(goal)) < 1 || len([]rune(goal)) > 500 {
		return TaskPack{}, fmt.Errorf("goal must be 1-500 characters")
	}
	templateID := strings.TrimSpace(request.TemplateID)
	if templateID == "" {
		templateID = TemplateDomainService
	}
	base, found := templateByID(templateID)
	if !found {
		return TaskPack{}, fmt.Errorf("unknown templateId %q", templateID)
	}
	inputs := cloneInputs(request.Inputs)
	if len(inputs) == 0 {
		inputs = cloneInputs(base.Inputs)
	}
	for index := range inputs {
		if strings.TrimSpace(inputs[index].Name) == "" {
			return TaskPack{}, fmt.Errorf("input %d requires a name", index)
		}
	}

	now := time.Now().UTC()
	pack := TaskPack{
		ID:         IDFor(goal, templateID, inputs),
		Version:    Version,
		Goal:       goal,
		TemplateID: templateID,
		CreatedAt:  now,
		Inputs:     inputs,
		Outputs:    cloneOutputs(base.Outputs),
		NonGoals:   append([]string(nil), base.NonGoals...),
		Acceptance: cloneAcceptance(base.Acceptance),
		Scenarios:  cloneScenarios(base.Scenarios),
		Boundaries: cloneBoundaries(base.Boundaries),
		Risks:      cloneRisks(base.Risks),
		Tasks:      buildTasks(base),
		Provenance: Provenance{
			ProjectID:       projectID,
			TemplateVersion: Version,
			GeneratedBy:     "deterministic",
		},
	}
	return pack, nil
}

func buildTasks(base template) []TaskItem {
	tasks := make([]TaskItem, 0, len(base.TaskTitles))
	previous := ""
	for index, title := range base.TaskTitles {
		task := TaskItem{
			ID:    fmt.Sprintf("t%d", index+1),
			Title: title,
		}
		if previous != "" {
			task.DependsOn = []string{previous}
		}
		if base.Capability != "" {
			task.CapabilityRef = base.Capability
		}
		tasks = append(tasks, task)
		previous = task.ID
	}
	return tasks
}

func cloneInputs(inputs []Input) []Input {
	result := make([]Input, 0, len(inputs))
	for _, input := range inputs {
		copy := input
		copy.Name = strings.TrimSpace(copy.Name)
		copy.Type = strings.TrimSpace(copy.Type)
		copy.Description = strings.TrimSpace(copy.Description)
		if copy.Type == "" {
			copy.Type = "string"
		}
		result = append(result, copy)
	}
	return result
}

func cloneOutputs(outputs []Output) []Output {
	result := make([]Output, 0, len(outputs))
	for _, output := range outputs {
		copy := output
		result = append(result, copy)
	}
	return result
}

func cloneAcceptance(items []Acceptance) []Acceptance {
	result := make([]Acceptance, 0, len(items))
	for _, item := range items {
		copy := item
		result = append(result, copy)
	}
	return result
}

func cloneScenarios(items []Scenario) []Scenario {
	result := make([]Scenario, 0, len(items))
	for _, item := range items {
		copy := item
		result = append(result, copy)
	}
	return result
}

func cloneBoundaries(items []Boundary) []Boundary {
	result := make([]Boundary, 0, len(items))
	for _, item := range items {
		copy := item
		result = append(result, copy)
	}
	return result
}

func cloneRisks(items []Risk) []Risk {
	result := make([]Risk, 0, len(items))
	for _, item := range items {
		copy := item
		result = append(result, copy)
	}
	return result
}
