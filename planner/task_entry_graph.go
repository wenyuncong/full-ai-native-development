package planner

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/mission"
	"github.com/ai-development-kernel/ai-development-kernel/taskgraph"
)

var ErrTaskEntryNotFound = errors.New("Mission has no task-entry request")

type TaskEntryGraphPlan struct {
	Graph taskgraph.Graph
	Entry mission.TaskEntryRequest
}

func BuildTaskEntryGraph(
	value mission.Mission,
	events []mission.Event,
	at time.Time,
) (TaskEntryGraphPlan, error) {
	entry, err := latestTaskEntry(events)
	if err != nil {
		return TaskEntryGraphPlan{}, err
	}
	if strings.TrimSpace(value.MissionID) == "" || strings.TrimSpace(value.MethodPackRef) == "" {
		return TaskEntryGraphPlan{}, errors.New("Mission requires missionId and methodPackRef")
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	graph := taskgraph.Graph{
		TaskGraphID:   taskEntryGraphID(value.MissionID, entry.EntryID),
		MissionID:     value.MissionID,
		Version:       1,
		Status:        "active",
		MethodPackRef: value.MethodPackRef,
		CreatedAt:     at.UTC(),
		Tasks: []taskgraph.Task{
			{
				TaskID: "inspect-context", Role: "worker", Status: "planned",
				ReadOnly: true, TimeoutSeconds: 120,
				Capabilities: []string{"workspace.inspect.readonly"},
				Acceptance: []string{
					"Workspace context is inspected through a bounded read-only Host capability",
					"A hash-addressed checkpoint is recorded before implementation planning proceeds",
				},
			},
			{
				TaskID: "plan-repair", Role: "planner", Status: "planned",
				DependsOn: []string{"inspect-context"}, ReadOnly: true,
				Acceptance: []string{
					"The task-entry request is converted into a scoped implementation plan",
					"The plan declares files, risks, validation profile, and review evidence needs",
				},
			},
			{
				TaskID: "apply-structured-patch", Role: "worker", Status: "planned",
				DependsOn: []string{"plan-repair"}, ReadOnly: false,
				ConfirmationRequired: true, TimeoutSeconds: 300,
				Resources: []taskgraph.Resource{
					{Kind: "git-worktree", Mode: "exclusive"},
					{Kind: "declared-file-set", Mode: "exclusive"},
				},
				Capabilities: []string{"workspace.patch.reversible.apply"},
				EvidenceRequirements: []taskgraph.EvidenceRequirement{
					{EvidenceID: "worktree-diff", Kind: "artifact", Required: true},
				},
				Compensation: &taskgraph.Compensation{
					TaskID:     "reconcile-patch-effect",
					Capability: "workspace.patch.reversible.apply",
				},
				Acceptance: []string{
					"Only a structured exact patch envelope is accepted",
					"Kernel approval, active leases, EffectReceipt, and patch checkpoint are present",
				},
			},
			{
				TaskID: "run-fixed-validation", Role: "worker", Status: "planned",
				DependsOn: []string{"apply-structured-patch"}, ReadOnly: true,
				TimeoutSeconds: 180, Capabilities: []string{"workspace.test.execute"},
				Resources: []taskgraph.Resource{{Kind: "git-worktree", Mode: "shared"}},
				EvidenceRequirements: []taskgraph.EvidenceRequirement{
					{EvidenceID: "focused-test-output", Kind: "test", Required: true},
				},
				Acceptance: []string{
					"Only the registered fixed validation profile is executed",
					"Test output is recorded as bounded hash-addressed evidence",
				},
			},
			{
				TaskID: "review-evidence", Role: "reviewer", Status: "planned",
				DependsOn: []string{"run-fixed-validation"}, ReadOnly: true,
				EvidenceRequirements: []taskgraph.EvidenceRequirement{
					{EvidenceID: "worktree-diff", Kind: "artifact", Required: true},
					{EvidenceID: "focused-test-output", Kind: "test", Required: true},
					{EvidenceID: "independent-review", Kind: "review", Required: true},
				},
				Acceptance: []string{
					"Review accepts only complete evidence matching the TaskGraph requirements",
					"Rejected review records an immutable reason and keeps the work recoverable",
				},
			},
			{
				TaskID: "integrate-closure", Role: "integrator", Status: "planned",
				DependsOn: []string{"review-evidence"}, ReadOnly: true,
				Acceptance: []string{
					"Closure is created only from a succeeded integrator TaskRun and accepted review decision",
					"Mission completion remains derived from Kernel review and closure records",
				},
			},
			{
				TaskID: "reconcile-patch-effect", Role: "worker", Status: "planned",
				DependsOn: []string{"apply-structured-patch"}, ReadOnly: false,
				ConfirmationRequired: true, TimeoutSeconds: 180,
				Resources: []taskgraph.Resource{
					{Kind: "git-worktree", Mode: "exclusive"},
					{Kind: "declared-file-set", Mode: "exclusive"},
				},
				Capabilities: []string{"workspace.patch.reversible.apply"},
				Acceptance: []string{
					"Uncertain patch effects are reconciled before another write attempt",
					"Reconciliation records evidence before retry or rollback proceeds",
				},
			},
		},
	}
	if len(entry.ProjectContext) > 0 {
		graph.Tasks[0].Acceptance = append(graph.Tasks[0].Acceptance,
			"Project rules, Skill, and Markdown context from the task entry are included in the inspection scope")
	}
	if err := taskgraph.Validate(graph); err != nil {
		return TaskEntryGraphPlan{}, err
	}
	return TaskEntryGraphPlan{Graph: graph, Entry: entry}, nil
}

func latestTaskEntry(events []mission.Event) (mission.TaskEntryRequest, error) {
	for index := len(events) - 1; index >= 0; index-- {
		if events[index].Type != mission.EventTaskEntryRequested {
			continue
		}
		raw, _ := json.Marshal(events[index].Payload["entry"])
		var entry mission.TaskEntryRequest
		if err := json.Unmarshal(raw, &entry); err != nil {
			return mission.TaskEntryRequest{}, err
		}
		if strings.TrimSpace(entry.EntryID) == "" || strings.TrimSpace(entry.Text) == "" {
			return mission.TaskEntryRequest{}, errors.New("task-entry event is incomplete")
		}
		return entry, nil
	}
	return mission.TaskEntryRequest{}, ErrTaskEntryNotFound
}

func taskEntryGraphID(missionID string, entryID string) string {
	digest := sha256.Sum256([]byte(missionID + "\n" + entryID))
	return fmt.Sprintf("graph-%s", hex.EncodeToString(digest[:])[:16])
}
