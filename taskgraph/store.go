package taskgraph

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
)

var ErrGraphNotFound = errors.New("TaskGraph was not found")

// Store persists validated TaskGraph definitions independently of an agent
// runtime. It is intentionally a state foundation, not a scheduler.
type Store struct {
	mu      sync.RWMutex
	root    string
	byID    map[string]Graph
	backend StateBackend
	version int64
}

func NewStore() *Store {
	return &Store{byID: make(map[string]Graph)}
}

func NewPersistentStore(root string) (*Store, error) {
	return NewPersistentStoreWithBackend(root, nil)
}

func NewPersistentStoreWithBackend(root string, backend StateBackend) (*Store, error) {
	store := NewStore()
	store.root = root
	store.backend = backend
	if strings.TrimSpace(root) == "" {
		if backend == nil {
			return store, nil
		}
		if err := store.refreshBackendLocked(); err != nil {
			return nil, err
		}
		return store, nil
	}
	if err := store.load(); err != nil {
		return nil, err
	}
	if backend != nil {
		if err := store.refreshBackendLocked(); err != nil {
			return nil, err
		}
	}
	return store, nil
}

func (s *Store) StatePersistenceMode() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.backend != nil {
		return s.backend.Mode()
	}
	return "local-json"
}

func (s *Store) Save(graph Graph) error {
	if err := Validate(graph); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return err
	}
	if existing, found := s.byID[graph.TaskGraphID]; found && graph.Version <= existing.Version {
		return fmt.Errorf(
			"TaskGraph %q version %d must be greater than stored version %d",
			graph.TaskGraphID,
			graph.Version,
			existing.Version,
		)
	}
	previous, existed := s.byID[graph.TaskGraphID]
	s.byID[graph.TaskGraphID] = graph
	if err := s.persist(graph); err != nil {
		if existed {
			s.byID[graph.TaskGraphID] = previous
		} else {
			delete(s.byID, graph.TaskGraphID)
		}
		return err
	}
	return nil
}

func (s *Store) Find(taskGraphID string) (Graph, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refreshBackendLocked(); err != nil {
		return Graph{}, err
	}
	graph, found := s.byID[taskGraphID]
	if !found {
		return Graph{}, ErrGraphNotFound
	}
	return graph, nil
}

func (s *Store) MissionOwns(missionID string, taskGraphID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = s.refreshBackendLocked()
	graph, found := s.byID[taskGraphID]
	return found && graph.MissionID == missionID
}

func (s *Store) List(missionID string) []Graph {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = s.refreshBackendLocked()
	result := make([]Graph, 0, len(s.byID))
	for _, graph := range s.byID {
		if missionID == "" || graph.MissionID == missionID {
			result = append(result, graph)
		}
	}
	sort.Slice(result, func(left, right int) bool {
		if result[left].MissionID == result[right].MissionID {
			return result[left].Version > result[right].Version
		}
		return result[left].MissionID < result[right].MissionID
	})
	return result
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
		return "taskgraph"
	}
	return result.String()
}
