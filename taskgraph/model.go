// Package taskgraph validates neutral TaskGraph definitions before a runtime
// persists, schedules, or delegates them to an agent adapter.
package taskgraph

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

var ErrDependencyCycle = errors.New("TaskGraph contains a dependency cycle")

type Graph struct {
	TaskGraphID   string    `json:"taskGraphId"`
	MissionID     string    `json:"missionId"`
	Version       int       `json:"version"`
	Status        string    `json:"status"`
	MethodPackRef string    `json:"methodPackRef,omitempty"`
	Tasks         []Task    `json:"tasks"`
	CreatedAt     time.Time `json:"createdAt"`
}

type Task struct {
	TaskID               string                `json:"taskId"`
	Role                 string                `json:"role"`
	Status               string                `json:"status"`
	DependsOn            []string              `json:"dependsOn"`
	ReadOnly             bool                  `json:"readOnly"`
	ConfirmationRequired bool                  `json:"confirmationRequired,omitempty"`
	TimeoutSeconds       int                   `json:"timeoutSeconds,omitempty"`
	Resources            []Resource            `json:"resources,omitempty"`
	Capabilities         []string              `json:"capabilities,omitempty"`
	EvidenceRequirements []EvidenceRequirement `json:"evidenceRequirements,omitempty"`
	Compensation         *Compensation         `json:"compensation,omitempty"`
	Acceptance           []string              `json:"acceptance"`
}

type Resource struct {
	Kind string `json:"kind"`
	Mode string `json:"mode"`
}

// Compensation declares a separate TaskGraph task and capability that an
// external Worker may use to reverse an accepted effect.
type Compensation struct {
	TaskID     string `json:"taskId"`
	Capability string `json:"capability"`
}

type EvidenceRequirement struct {
	EvidenceID string `json:"evidenceId"`
	Kind       string `json:"kind"`
	Required   bool   `json:"required"`
}

func Validate(value Graph) error {
	if strings.TrimSpace(value.TaskGraphID) == "" || strings.TrimSpace(value.MissionID) == "" {
		return errors.New("TaskGraph requires taskGraphId and missionId")
	}
	if value.Version < 1 {
		return errors.New("TaskGraph version must be at least 1")
	}
	if !graphStatus(value.Status) {
		return fmt.Errorf("TaskGraph has unsupported status %q", value.Status)
	}
	if value.CreatedAt.IsZero() {
		return errors.New("TaskGraph requires createdAt")
	}
	if len(value.Tasks) == 0 {
		return errors.New("TaskGraph requires at least one task")
	}
	tasks := make(map[string]Task, len(value.Tasks))
	for _, task := range value.Tasks {
		if strings.TrimSpace(task.TaskID) == "" {
			return errors.New("TaskGraph taskId is required")
		}
		if _, found := tasks[task.TaskID]; found {
			return fmt.Errorf("TaskGraph task %q is duplicated", task.TaskID)
		}
		if !taskRole(task.Role) || !taskStatus(task.Status) {
			return fmt.Errorf("TaskGraph task %q has unsupported role or status", task.TaskID)
		}
		if len(task.Acceptance) == 0 {
			return fmt.Errorf("TaskGraph task %q requires acceptance", task.TaskID)
		}
		if task.TimeoutSeconds < 0 {
			return fmt.Errorf("TaskGraph task %q timeoutSeconds cannot be negative", task.TaskID)
		}
		for _, resource := range task.Resources {
			if strings.TrimSpace(resource.Kind) == "" || (resource.Mode != "shared" && resource.Mode != "exclusive") {
				return fmt.Errorf("TaskGraph task %q has invalid resource", task.TaskID)
			}
		}
		evidenceIDs := make(map[string]struct{}, len(task.EvidenceRequirements))
		for _, evidence := range task.EvidenceRequirements {
			if strings.TrimSpace(evidence.EvidenceID) == "" || !evidenceKind(evidence.Kind) {
				return fmt.Errorf("TaskGraph task %q has invalid evidence requirement", task.TaskID)
			}
			if _, found := evidenceIDs[evidence.EvidenceID]; found {
				return fmt.Errorf("TaskGraph task %q repeats evidence requirement %q", task.TaskID, evidence.EvidenceID)
			}
			evidenceIDs[evidence.EvidenceID] = struct{}{}
		}
		if task.Compensation != nil {
			if task.ReadOnly || strings.TrimSpace(task.Compensation.TaskID) == "" ||
				strings.TrimSpace(task.Compensation.Capability) == "" {
				return fmt.Errorf("TaskGraph task %q has invalid compensation declaration", task.TaskID)
			}
		}
		tasks[task.TaskID] = task
	}
	for _, task := range value.Tasks {
		seen := make(map[string]struct{}, len(task.DependsOn))
		for _, dependency := range task.DependsOn {
			if dependency == task.TaskID {
				return fmt.Errorf("TaskGraph task %q cannot depend on itself", task.TaskID)
			}
			if _, found := tasks[dependency]; !found {
				return fmt.Errorf("TaskGraph task %q depends on unknown task %q", task.TaskID, dependency)
			}
			if _, found := seen[dependency]; found {
				return fmt.Errorf("TaskGraph task %q repeats dependency %q", task.TaskID, dependency)
			}
			seen[dependency] = struct{}{}
		}
		if task.Compensation != nil {
			target, found := tasks[task.Compensation.TaskID]
			if !found || target.TaskID == task.TaskID || target.ReadOnly ||
				!contains(target.Capabilities, task.Compensation.Capability) {
				return fmt.Errorf("TaskGraph task %q compensation target is not a declared write task capability", task.TaskID)
			}
		}
	}
	if hasCycle(tasks) {
		return ErrDependencyCycle
	}
	return nil
}

func contains(values []string, expected string) bool {
	for _, value := range values {
		if value == expected {
			return true
		}
	}
	return false
}

func hasCycle(tasks map[string]Task) bool {
	const (
		unseen = iota
		visiting
		done
	)
	states := make(map[string]int, len(tasks))
	var visit func(string) bool
	visit = func(id string) bool {
		switch states[id] {
		case visiting:
			return true
		case done:
			return false
		}
		states[id] = visiting
		for _, dependency := range tasks[id].DependsOn {
			if visit(dependency) {
				return true
			}
		}
		states[id] = done
		return false
	}
	for id := range tasks {
		if states[id] == unseen && visit(id) {
			return true
		}
	}
	return false
}

func graphStatus(status string) bool {
	switch status {
	case "draft", "active", "superseded", "completed", "cancelled":
		return true
	default:
		return false
	}
}

func taskRole(role string) bool {
	switch role {
	case "planner", "worker", "reviewer", "integrator":
		return true
	default:
		return false
	}
}

func taskStatus(status string) bool {
	switch status {
	case "draft", "planned", "queued", "running", "waiting_approval", "paused",
		"blocked", "retrying", "cancelled", "review", "completed", "rejected":
		return true
	default:
		return false
	}
}

func evidenceKind(kind string) bool {
	switch kind {
	case "command", "artifact", "test", "review", "environment":
		return true
	default:
		return false
	}
}
