// Package projectmodel holds the project-level source of truth shared by people and AI agents.
package projectmodel

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type Map struct {
	Version        string       `json:"version"`
	ProjectID      string       `json:"projectId"`
	Name           string       `json:"name"`
	Summary        string       `json:"summary"`
	RepositoryRoot string       `json:"repositoryRoot"`
	UpdatedAt      time.Time    `json:"updatedAt"`
	Goals          []Goal       `json:"goals"`
	Truths         []Truth      `json:"truths"`
	Capabilities   []Capability `json:"capabilities"`
	Tasks          []Task       `json:"tasks"`
	Evidence       []Evidence   `json:"evidence"`
}

type Goal struct {
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	Acceptance []string `json:"acceptance"`
	Status     string   `json:"status"`
}

type Truth struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Owner    string `json:"owner"`
	Location string `json:"location"`
	Kind     string `json:"kind"`
}

type Capability struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Owner       string `json:"owner"`
	Entry       string `json:"entry"`
	HostCommand string `json:"hostCommand,omitempty"`
	Risk        string `json:"risk"`
	Status      string `json:"status"`
}

type Task struct {
	ID             string   `json:"id"`
	Title          string   `json:"title"`
	Status         string   `json:"status"`
	Scope          []string `json:"scope"`
	TruthRefs      []string `json:"truthRefs"`
	CapabilityRefs []string `json:"capabilityRefs"`
	Acceptance     []string `json:"acceptance"`
}

type Evidence struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Reference string `json:"reference"`
	Status    string `json:"status"`
	Summary   string `json:"summary"`
}

type GitStatus struct {
	Available bool     `json:"available"`
	Commit    string   `json:"commit,omitempty"`
	Branch    string   `json:"branch,omitempty"`
	Dirty     bool     `json:"dirty"`
	Changes   []string `json:"changes,omitempty"`
	Failure   string   `json:"failure,omitempty"`
	root      string
}

type Snapshot struct {
	Map Map       `json:"project"`
	Git GitStatus `json:"git"`
}

func Load(path string) (Map, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return Map{}, err
	}
	decoder := json.NewDecoder(strings.NewReader(string(content)))
	decoder.DisallowUnknownFields()
	var value Map
	if err := decoder.Decode(&value); err != nil {
		return Map{}, fmt.Errorf("decode project map: %w", err)
	}
	if value.RepositoryRoot != "" && !filepath.IsAbs(value.RepositoryRoot) {
		value.RepositoryRoot, err = filepath.Abs(filepath.Join(filepath.Dir(path), value.RepositoryRoot))
		if err != nil {
			return Map{}, fmt.Errorf("resolve project repository root: %w", err)
		}
	}
	if err := Validate(value); err != nil {
		return Map{}, err
	}
	return value, nil
}

func Validate(value Map) error {
	if strings.TrimSpace(value.Version) == "" || strings.TrimSpace(value.ProjectID) == "" ||
		strings.TrimSpace(value.Name) == "" || strings.TrimSpace(value.Summary) == "" {
		return errors.New("project map requires version, projectId, name, and summary")
	}
	if len(value.Goals) == 0 || len(value.Truths) == 0 || len(value.Capabilities) == 0 ||
		len(value.Tasks) == 0 || len(value.Evidence) == 0 {
		return errors.New("project map requires goal, truth, capability, task, and evidence entries")
	}
	ids := make(map[string]string)
	for _, entry := range value.Truths {
		if err := uniqueRequired(ids, entry.ID, "truth"); err != nil {
			return err
		}
		if entry.Owner == "" || entry.Location == "" {
			return fmt.Errorf("truth %q requires owner and location", entry.ID)
		}
	}
	for _, entry := range value.Capabilities {
		if err := uniqueRequired(ids, entry.ID, "capability"); err != nil {
			return err
		}
		if entry.Owner == "" || entry.Entry == "" {
			return fmt.Errorf("capability %q requires owner and entry", entry.ID)
		}
	}
	for _, entry := range value.Goals {
		if err := uniqueRequired(ids, entry.ID, "goal"); err != nil {
			return err
		}
		if entry.Title == "" || len(entry.Acceptance) == 0 {
			return fmt.Errorf("goal %q requires title and acceptance", entry.ID)
		}
	}
	for _, entry := range value.Tasks {
		if err := uniqueRequired(ids, entry.ID, "task"); err != nil {
			return err
		}
		if entry.Title == "" || len(entry.Scope) == 0 || len(entry.Acceptance) == 0 {
			return fmt.Errorf("task %q requires title, scope, and acceptance", entry.ID)
		}
		for _, truthID := range entry.TruthRefs {
			if !containsTruth(value.Truths, truthID) {
				return fmt.Errorf("task %q references unknown truth %q", entry.ID, truthID)
			}
		}
		for _, capabilityID := range entry.CapabilityRefs {
			if !containsCapability(value.Capabilities, capabilityID) {
				return fmt.Errorf("task %q references unknown capability %q", entry.ID, capabilityID)
			}
		}
	}
	for _, entry := range value.Evidence {
		if err := uniqueRequired(ids, entry.ID, "evidence"); err != nil {
			return err
		}
		if entry.Kind == "" || entry.Reference == "" || entry.Status == "" {
			return fmt.Errorf("evidence %q requires kind, reference, and status", entry.ID)
		}
	}
	return nil
}

func SnapshotFor(path string) (Snapshot, error) {
	value, err := Load(path)
	if err != nil {
		return Snapshot{}, err
	}
	return Snapshot{Map: value, Git: InspectGit(value.RepositoryRoot)}, nil
}

func InspectGit(root string) GitStatus {
	if strings.TrimSpace(root) == "" {
		return GitStatus{Failure: "repositoryRoot is not configured"}
	}
	commit, err := git(root, "rev-parse", "--short", "HEAD")
	if err != nil {
		return GitStatus{Failure: err.Error()}
	}
	branch, err := git(root, "branch", "--show-current")
	if err != nil {
		return GitStatus{Failure: err.Error()}
	}
	changes, err := git(root, "status", "--short")
	if err != nil {
		return GitStatus{Failure: err.Error()}
	}
	result := GitStatus{Available: true, Commit: commit, Branch: branch, root: root}
	if changes != "" {
		result.Dirty = true
		result.Changes = strings.Split(changes, "\n")
	}
	return result
}

func CommitExists(commit string, status GitStatus) bool {
	if !status.Available || strings.TrimSpace(commit) == "" || strings.TrimSpace(status.root) == "" {
		return false
	}
	command := exec.Command("git", "-C", status.root, "merge-base", "--is-ancestor", commit, "HEAD")
	return command.Run() == nil
}

func git(root string, args ...string) (string, error) {
	command := exec.Command("git", append([]string{"-C", root}, args...)...)
	output, err := command.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %s", strings.Join(args, " "), strings.TrimSpace(string(output)))
	}
	return strings.TrimSpace(string(output)), nil
}

func uniqueRequired(known map[string]string, id string, kind string) error {
	if strings.TrimSpace(id) == "" {
		return fmt.Errorf("%s id is required", kind)
	}
	if existing, found := known[id]; found {
		return fmt.Errorf("%s id %q duplicates %s", kind, id, existing)
	}
	known[id] = kind
	return nil
}

func containsTruth(entries []Truth, id string) bool {
	for _, entry := range entries {
		if entry.ID == id {
			return true
		}
	}
	return false
}

func containsCapability(entries []Capability, id string) bool {
	for _, entry := range entries {
		if entry.ID == id {
			return true
		}
	}
	return false
}

// NormalizeRiskLevel maps any accepted risk label to the canonical
// low/medium/high enum. L0->low, L1->medium, L2->high; values already in the
// canonical set are preserved. Empty input defaults to "medium".
func NormalizeRiskLevel(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "L0", "LOW":
		return "low"
	case "L1", "MEDIUM", "":
		return "medium"
	case "L2", "HIGH":
		return "high"
	default:
		return "medium"
	}
}
