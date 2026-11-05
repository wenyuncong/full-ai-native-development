package mission

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

func (s *Store) applyLocked(event Event) {
	switch event.Type {
	case EventMissionCreated:
		mission := missionFromPayload(event.Payload)
		s.missions[mission.MissionID] = mission
	case EventStatusChanged:
		current := s.missions[event.MissionID]
		current.Status = Status(event.Payload["status"].(string))
		current.Version++
		current.UpdatedAt = event.At
		s.missions[event.MissionID] = current
	case EventConversationLinked:
		current := s.missions[event.MissionID]
		raw, _ := json.Marshal(event.Payload["link"])
		var link ConversationLink
		_ = json.Unmarshal(raw, &link)
		current.ConversationLinks = append(current.ConversationLinks, link)
		current.Version++
		current.UpdatedAt = event.At
		s.missions[event.MissionID] = current
	case EventTaskGraphLinked:
		current := s.missions[event.MissionID]
		current.TaskGraphIDs = append(current.TaskGraphIDs, event.Payload["taskGraphId"].(string))
		current.Version++
		current.UpdatedAt = event.At
		s.missions[event.MissionID] = current
	case EventExecutionUpdated:
		current := s.missions[event.MissionID]
		current.Version++
		current.UpdatedAt = event.At
		s.missions[event.MissionID] = current
	case EventTaskEntryRequested:
		current := s.missions[event.MissionID]
		current.Version++
		current.UpdatedAt = event.At
		s.missions[event.MissionID] = current
	}
}

func missionPayload(value Mission) map[string]any {
	return map[string]any{"mission": value}
}

func missionFromPayload(payload map[string]any) Mission {
	raw, _ := json.Marshal(payload["mission"])
	var value Mission
	_ = json.Unmarshal(raw, &value)
	return value
}

func cloneMission(value Mission) Mission {
	value.Acceptance = append([]string(nil), value.Acceptance...)
	value.ConversationLinks = append([]ConversationLink(nil), value.ConversationLinks...)
	value.TaskGraphIDs = append([]string(nil), value.TaskGraphIDs...)
	return value
}

func safeFileName(value string) string {
	var result strings.Builder
	for _, character := range value {
		if (character >= 'a' && character <= 'z') ||
			(character >= 'A' && character <= 'Z') ||
			(character >= '0' && character <= '9') ||
			character == '-' || character == '_' {
			result.WriteRune(character)
		} else {
			result.WriteRune('_')
		}
	}
	if result.Len() == 0 {
		return "mission"
	}
	return result.String()
}

func newEventID(missionID string, sequence uint64, at time.Time) string {
	return fmt.Sprintf("%s-%d-%d", safeFileName(missionID), sequence, at.UnixNano())
}
