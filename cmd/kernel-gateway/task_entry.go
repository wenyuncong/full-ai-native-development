package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/mission"
)

const taskEntryDefaultAcceptance = "Planner must convert the request into a governed TaskGraph before execution"

type taskEntryRequest struct {
	Text           string         `json:"text"`
	MissionID      string         `json:"missionId,omitempty"`
	ProjectID      string         `json:"projectId,omitempty"`
	ConversationID string         `json:"conversationId,omitempty"`
	ActorRef       string         `json:"actorRef,omitempty"`
	ProjectContext map[string]any `json:"projectContext,omitempty"`
}

type taskEntryResponse struct {
	Status          string          `json:"status"`
	Mission         mission.Mission `json:"mission"`
	EntryID         string          `json:"entryId"`
	RequiresPlanner bool            `json:"requiresPlanner"`
	Message         string          `json:"message"`
}

func validateTaskEntry(input taskEntryRequest) (taskEntryRequest, error) {
	input.Text = strings.TrimSpace(input.Text)
	input.MissionID = strings.TrimSpace(input.MissionID)
	input.ProjectID = strings.TrimSpace(input.ProjectID)
	input.ConversationID = strings.TrimSpace(input.ConversationID)
	input.ActorRef = strings.TrimSpace(input.ActorRef)
	input.ProjectContext = sanitizeTaskEntryProjectContext(input.ProjectContext)
	if input.Text == "" {
		return input, fmt.Errorf("%w: task entry text is required", mission.ErrInvalidMission)
	}
	if len([]rune(input.Text)) > 4000 {
		return input, fmt.Errorf("%w: task entry text is too long", mission.ErrInvalidMission)
	}
	return input, nil
}

func sanitizeTaskEntryProjectContext(context map[string]any) map[string]any {
	if len(context) == 0 {
		return nil
	}
	allowed := map[string]bool{
		"source":         true,
		"status":         true,
		"workspaceLabel": true,
		"readOnly":       true,
		"ruleFiles":      true,
		"skillManifests": true,
		"skills":         true,
		"markdownFiles":  true,
		"planFiles":      true,
		"ruleTitles":     true,
		"skillTitles":    true,
	}
	sanitized := map[string]any{}
	for key, value := range context {
		if !allowed[key] {
			continue
		}
		switch typed := value.(type) {
		case string:
			sanitized[key] = truncateString(strings.TrimSpace(typed), 200)
		case bool:
			sanitized[key] = typed
		case float64:
			if typed >= 0 && typed <= 10000 {
				sanitized[key] = typed
			}
		case []any:
			items := []string{}
			for _, item := range typed {
				text, ok := item.(string)
				if !ok {
					continue
				}
				text = truncateString(strings.TrimSpace(text), 160)
				if text != "" {
					items = append(items, text)
				}
				if len(items) == 3 {
					break
				}
			}
			if len(items) > 0 {
				sanitized[key] = items
			}
		}
	}
	if len(sanitized) == 0 {
		return nil
	}
	return sanitized
}

func latestTaskEntryProjectContext(events []mission.Event) map[string]any {
	for index := len(events) - 1; index >= 0; index-- {
		if events[index].Type != mission.EventTaskEntryRequested {
			continue
		}
		raw, _ := json.Marshal(events[index].Payload["entry"])
		var entry mission.TaskEntryRequest
		if err := json.Unmarshal(raw, &entry); err != nil {
			return nil
		}
		return sanitizeTaskEntryProjectContext(entry.ProjectContext)
	}
	return nil
}

func truncateString(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}

func makeTaskEntryID(input taskEntryRequest, at time.Time) string {
	digest := sha256.Sum256([]byte(strings.Join([]string{
		input.MissionID,
		input.ProjectID,
		input.ConversationID,
		input.ActorRef,
		input.Text,
		at.UTC().Format(time.RFC3339Nano),
	}, "\n")))
	return "entry-" + hex.EncodeToString(digest[:])[:16]
}

func makeTaskEntryMissionID(input taskEntryRequest, entryID string) string {
	if input.MissionID != "" {
		return input.MissionID
	}
	return "mission-" + entryID
}

func taskEntryMissionTitle(text string) string {
	runes := []rune(strings.TrimSpace(text))
	if len(runes) > 36 {
		runes = runes[:36]
	}
	title := strings.TrimSpace(string(runes))
	if title == "" {
		return "新建开发工作"
	}
	return title
}

func taskEntryProjectID(input taskEntryRequest) string {
	if input.ProjectID != "" {
		return input.ProjectID
	}
	if value := strings.TrimSpace(os.Getenv("AI_KERNEL_DEFAULT_PROJECT_ID")); value != "" {
		return value
	}
	return "ai-os"
}

func taskEntryTaskID() string {
	if value := strings.TrimSpace(os.Getenv("AI_KERNEL_DEFAULT_TASK_ENTRY_TASK_ID")); value != "" {
		return value
	}
	return "task-studio"
}
