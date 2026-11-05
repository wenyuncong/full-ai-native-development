package taskgraph

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

type persisted struct {
	Graphs []Graph `json:"graphs"`
}

func (s *Store) load() error {
	if err := os.MkdirAll(s.root, 0o755); err != nil {
		return err
	}
	files, err := filepath.Glob(filepath.Join(s.root, "*.json"))
	if err != nil {
		return err
	}
	for _, path := range files {
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var graph Graph
		if err := json.Unmarshal(content, &graph); err != nil {
			return fmt.Errorf("decode persisted TaskGraph %s: %w", filepath.Base(path), err)
		}
		if err := Validate(graph); err != nil {
			return fmt.Errorf("validate persisted TaskGraph %s: %w", filepath.Base(path), err)
		}
		if _, found := s.byID[graph.TaskGraphID]; found {
			return fmt.Errorf("duplicate persisted TaskGraph %q", graph.TaskGraphID)
		}
		s.byID[graph.TaskGraphID] = graph
	}
	return nil
}

func (s *Store) persist(graph Graph) error {
	if s.backend != nil {
		next, err := s.backend.Save(s.version, persisted{Graphs: s.sortedGraphsLocked()})
		if err != nil {
			return err
		}
		s.version = next
		return nil
	}
	if s.root == "" {
		return nil
	}
	if err := os.MkdirAll(s.root, 0o755); err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(graph, "", "  ")
	if err != nil {
		return err
	}
	target := filepath.Join(s.root, safeFileName(graph.TaskGraphID)+".json")
	temporary, err := os.CreateTemp(s.root, ".taskgraph-*.json")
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
	s.byID = make(map[string]Graph, len(value.Graphs))
	for _, graph := range value.Graphs {
		if err := Validate(graph); err != nil {
			return err
		}
		s.byID[graph.TaskGraphID] = graph
	}
	s.version = version
	return nil
}

func (s *Store) sortedGraphsLocked() []Graph {
	result := make([]Graph, 0, len(s.byID))
	for _, graph := range s.byID {
		result = append(result, graph)
	}
	sort.Slice(result, func(left, right int) bool { return result[left].TaskGraphID < result[right].TaskGraphID })
	return result
}
