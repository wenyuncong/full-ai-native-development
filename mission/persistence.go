package mission

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type persisted struct {
	Events map[string][]Event `json:"events"`
	Outbox map[string]uint64  `json:"outbox"`
}

func (s *Store) load() error {
	files, err := filepath.Glob(filepath.Join(s.root, "*.jsonl"))
	if err != nil {
		return err
	}
	for _, path := range files {
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			var event Event
			if err := json.Unmarshal(scanner.Bytes(), &event); err != nil {
				file.Close()
				return fmt.Errorf("decode mission event %s: %w", filepath.Base(path), err)
			}
			if err := s.validateLoadedEvent(event); err != nil {
				file.Close()
				return fmt.Errorf("validate mission event %s: %w", filepath.Base(path), err)
			}
			s.events[event.MissionID] = append(s.events[event.MissionID], event)
			s.applyLocked(event)
		}
		if err := scanner.Err(); err != nil {
			file.Close()
			return err
		}
		if err := file.Close(); err != nil {
			return err
		}
	}
	return s.loadOutbox()
}

func (s *Store) loadOutbox() error {
	path := filepath.Join(s.root, "outbox-checkpoints.json")
	content, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(content, &s.outbox); err != nil {
		return fmt.Errorf("decode outbox checkpoints: %w", err)
	}
	for missionID, sequence := range s.outbox {
		if _, found := s.missions[missionID]; !found || sequence > uint64(len(s.events[missionID])) {
			return fmt.Errorf("invalid outbox checkpoint for mission %q", missionID)
		}
	}
	return nil
}

func (s *Store) persistOutboxStateLocked() error {
	if s.backend != nil {
		return s.persistStateLocked()
	}
	if s.root == "" {
		return nil
	}
	encoded, err := json.MarshalIndent(s.outbox, "", "  ")
	if err != nil {
		return err
	}
	target := filepath.Join(s.root, "outbox-checkpoints.json")
	temporary, err := os.CreateTemp(s.root, ".outbox-*.json")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if _, err := temporary.Write(append(encoded, '\n')); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(temporaryPath, target)
}

func (s *Store) refreshBackendLocked() error {
	if s.backend == nil {
		return nil
	}
	value, version, err := s.backend.Load()
	if err != nil {
		return err
	}
	s.events = make(map[string][]Event, len(value.Events))
	s.missions = make(map[string]Mission)
	s.outbox = make(map[string]uint64, len(value.Outbox))
	for missionID, events := range value.Events {
		for _, event := range events {
			if err := s.validateLoadedEvent(event); err != nil {
				return err
			}
			s.events[missionID] = append(s.events[missionID], event)
			s.applyLocked(event)
		}
	}
	for missionID, sequence := range value.Outbox {
		if _, found := s.missions[missionID]; !found || sequence > uint64(len(s.events[missionID])) {
			return fmt.Errorf("invalid outbox checkpoint for mission %q", missionID)
		}
		s.outbox[missionID] = sequence
	}
	s.version = version
	return nil
}

func (s *Store) persistStateLocked() error {
	next, err := s.backend.Save(s.version, persisted{Events: s.events, Outbox: s.outbox})
	if err != nil {
		return err
	}
	s.version = next
	return nil
}
