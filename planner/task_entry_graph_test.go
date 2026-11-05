package planner

import (
	"errors"
	"testing"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/mission"
)

func TestBuildTaskEntryGraphUsesLatestLedgerEntryAndGovernedBoundaries(t *testing.T) {
	at := time.Date(2026, 8, 12, 9, 0, 0, 0, time.UTC)
	result, err := BuildTaskEntryGraph(
		mission.Mission{
			MissionID: "mission-1", MethodPackRef: "method-pack-1",
		},
		[]mission.Event{
			{
				Type: mission.EventTaskEntryRequested,
				Payload: map[string]any{"entry": mission.TaskEntryRequest{
					EntryID: "entry-old", Text: "old",
				}},
			},
			{
				Type: mission.EventTaskEntryRequested,
				Payload: map[string]any{"entry": mission.TaskEntryRequest{
					EntryID: "entry-new", Text: "修复桌面输入闭环",
					ProjectContext: map[string]any{
						"source":        "aios-native-host",
						"ruleFiles":     float64(1),
						"skills":        float64(2),
						"markdownFiles": float64(74),
					},
				}},
			},
		},
		at,
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.Entry.EntryID != "entry-new" || result.Graph.MissionID != "mission-1" ||
		result.Graph.MethodPackRef != "method-pack-1" || result.Graph.Status != "active" {
		t.Fatalf("unexpected task-entry graph result: %#v", result)
	}
	if len(result.Graph.Tasks) != 7 {
		t.Fatalf("expected 7 governed tasks, got %d", len(result.Graph.Tasks))
	}
	if result.Entry.ProjectContext["source"] != "aios-native-host" ||
		len(result.Graph.Tasks[0].Acceptance) != 3 {
		t.Fatalf("project context was not consumed by inspect task: %#v", result)
	}
	writeTask := result.Graph.Tasks[2]
	if writeTask.TaskID != "apply-structured-patch" || writeTask.ReadOnly ||
		!writeTask.ConfirmationRequired || len(writeTask.Resources) != 2 ||
		writeTask.Compensation == nil || writeTask.Compensation.TaskID != "reconcile-patch-effect" {
		t.Fatalf("write task is not governed: %#v", writeTask)
	}
	reviewTask := result.Graph.Tasks[4]
	if len(reviewTask.EvidenceRequirements) != 3 {
		t.Fatalf("review task should require complete evidence: %#v", reviewTask)
	}
}

func TestBuildTaskEntryGraphRequiresLedgerEntry(t *testing.T) {
	_, err := BuildTaskEntryGraph(
		mission.Mission{MissionID: "mission-1", MethodPackRef: "method-pack-1"},
		nil,
		time.Time{},
	)
	if !errors.Is(err, ErrTaskEntryNotFound) {
		t.Fatalf("expected missing task-entry error, got %v", err)
	}
}
