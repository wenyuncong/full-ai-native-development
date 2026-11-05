package taskgraph

import (
	"errors"
	"testing"
	"time"
)

func TestValidateAcceptsOrderedGraph(t *testing.T) {
	graph := Graph{
		TaskGraphID: "graph-1", MissionID: "mission-1", Version: 1,
		Status: "active", CreatedAt: time.Now().UTC(),
		Tasks: []Task{
			{TaskID: "inspect", Role: "worker", Status: "completed", ReadOnly: true, Acceptance: []string{"Evidence recorded"}},
			{
				TaskID: "repair", Role: "worker", Status: "queued", DependsOn: []string{"inspect"},
				Resources:  []Resource{{Kind: "workspace", Mode: "exclusive"}},
				Acceptance: []string{"Tests pass"},
			},
			{TaskID: "review", Role: "reviewer", Status: "planned", DependsOn: []string{"repair"}, ReadOnly: true, Acceptance: []string{"Review complete"}},
		},
	}
	if err := Validate(graph); err != nil {
		t.Fatal(err)
	}
}

func TestValidateRejectsCycle(t *testing.T) {
	graph := Graph{
		TaskGraphID: "graph-1", MissionID: "mission-1", Version: 1,
		Status: "active", CreatedAt: time.Now().UTC(),
		Tasks: []Task{
			{TaskID: "a", Role: "worker", Status: "queued", DependsOn: []string{"b"}, Acceptance: []string{"a"}},
			{TaskID: "b", Role: "worker", Status: "queued", DependsOn: []string{"a"}, Acceptance: []string{"b"}},
		},
	}
	if err := Validate(graph); !errors.Is(err, ErrDependencyCycle) {
		t.Fatalf("expected dependency cycle, got %v", err)
	}
}

func TestValidateRejectsUnknownDependency(t *testing.T) {
	graph := Graph{
		TaskGraphID: "graph-1", MissionID: "mission-1", Version: 1,
		Status: "active", CreatedAt: time.Now().UTC(),
		Tasks: []Task{
			{TaskID: "a", Role: "worker", Status: "queued", DependsOn: []string{"missing"}, Acceptance: []string{"a"}},
		},
	}
	if err := Validate(graph); err == nil {
		t.Fatal("expected unknown dependency failure")
	}
}

func TestValidateRejectsNegativeTimeout(t *testing.T) {
	graph := Graph{
		TaskGraphID: "graph-1", MissionID: "mission-1", Version: 1,
		Status: "active", CreatedAt: time.Now().UTC(),
		Tasks: []Task{{
			TaskID: "inspect", Role: "worker", Status: "queued", ReadOnly: true,
			TimeoutSeconds: -1, Acceptance: []string{"evidence"},
		}},
	}
	if err := Validate(graph); err == nil {
		t.Fatal("expected negative timeout rejection")
	}
}

func TestValidateRequiresDeclaredWriteCompensationTarget(t *testing.T) {
	graph := Graph{
		TaskGraphID: "graph-1", MissionID: "mission-1", Version: 1,
		Status: "active", CreatedAt: time.Now().UTC(),
		Tasks: []Task{
			{
				TaskID: "write", Role: "worker", Status: "queued", ReadOnly: false,
				Capabilities: []string{"host.example.write"},
				Compensation: &Compensation{TaskID: "reverse", Capability: "host.example.reverse"},
				Acceptance:   []string{"effect"},
			},
			{
				TaskID: "reverse", Role: "worker", Status: "planned", ReadOnly: false,
				Capabilities: []string{"host.example.reverse"}, Acceptance: []string{"reversal evidence"},
			},
		},
	}
	if err := Validate(graph); err != nil {
		t.Fatal(err)
	}
	graph.Tasks[1].ReadOnly = true
	if err := Validate(graph); err == nil {
		t.Fatal("expected read-only compensation target rejection")
	}
}

func TestValidateRejectsInvalidOrDuplicateEvidenceRequirement(t *testing.T) {
	graph := Graph{
		TaskGraphID: "graph-1", MissionID: "mission-1", Version: 1,
		Status: "active", CreatedAt: time.Now().UTC(),
		Tasks: []Task{{
			TaskID: "review", Role: "reviewer", Status: "planned", ReadOnly: true,
			EvidenceRequirements: []EvidenceRequirement{
				{EvidenceID: "worktree-diff", Kind: "artifact", Required: true},
				{EvidenceID: "worktree-diff", Kind: "artifact", Required: true},
			},
			Acceptance: []string{"evidence complete"},
		}},
	}
	if err := Validate(graph); err == nil {
		t.Fatal("expected duplicate evidence requirement rejection")
	}
	graph.Tasks[0].EvidenceRequirements = []EvidenceRequirement{{
		EvidenceID: "worktree-diff", Kind: "unknown", Required: true,
	}}
	if err := Validate(graph); err == nil {
		t.Fatal("expected invalid evidence kind rejection")
	}
}
