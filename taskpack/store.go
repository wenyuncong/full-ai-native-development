package taskpack

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// ErrPackNotFound is returned when a TaskPack id is unknown.
var ErrPackNotFound = errors.New("task pack not found")

// Store persists generated TaskPacks as JSON files (one per id), keyed by the
// deterministic id. Same input regenerates the same id (idempotent).
type Store struct {
	mu      sync.RWMutex
	root    string
	byID    map[string]TaskPack
}

// NewStore creates an in-memory TaskPack store.
func NewStore() *Store {
	return &Store{byID: map[string]TaskPack{}}
}

// NewPersistentStore opens (or creates) the TaskPack directory and loads all
// persisted packs.
func NewPersistentStore(root string) (*Store, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		return NewStore(), nil
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, fmt.Errorf("create task pack store: %w", err)
	}
	store := &Store{root: root, byID: map[string]TaskPack{}}
	paths, err := filepath.Glob(filepath.Join(root, "*.json"))
	if err != nil {
		return nil, err
	}
	for _, path := range paths {
		content, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var pack TaskPack
		if err := json.Unmarshal(content, &pack); err != nil {
			continue
		}
		if pack.ID != "" {
			store.byID[pack.ID] = pack
		}
	}
	return store, nil
}

// Save persists a TaskPack. If the id already exists it is replaced only when
// replace is true; otherwise the existing pack is returned.
func (store *Store) Save(pack TaskPack, replace bool) (TaskPack, bool, error) {
	store.mu.Lock()
	defer store.mu.Unlock()
	if existing, found := store.byID[pack.ID]; found {
		if !replace {
			return existing, false, nil
		}
	}
	store.byID[pack.ID] = pack
	if store.root != "" {
		target := filepath.Join(store.root, safeID(pack.ID)+".json")
		temporary, err := os.CreateTemp(store.root, ".task-pack-*.json")
		if err != nil {
			return TaskPack{}, false, err
		}
		path := temporary.Name()
		encoder := json.NewEncoder(temporary)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(pack); err != nil {
			_ = temporary.Close()
			_ = os.Remove(path)
			return TaskPack{}, false, err
		}
		if err := temporary.Close(); err != nil {
			_ = os.Remove(path)
			return TaskPack{}, false, err
		}
		if err := os.Rename(path, target); err != nil {
			_ = os.Remove(path)
			return TaskPack{}, false, err
		}
	}
	return pack, true, nil
}

// Find returns a TaskPack by id.
func (store *Store) Find(id string) (TaskPack, error) {
	store.mu.RLock()
	defer store.mu.RUnlock()
	pack, found := store.byID[id]
	if !found {
		return TaskPack{}, ErrPackNotFound
	}
	return pack, nil
}

// List returns packs ordered newest-first with keyword/template filters.
func (store *Store) List(keyword, templateID string, limit, offset int) ([]TaskPack, int) {
	store.mu.RLock()
	defer store.mu.RUnlock()
	keyword = strings.ToLower(strings.TrimSpace(keyword))
	all := make([]TaskPack, 0, len(store.byID))
	for _, pack := range store.byID {
		if templateID != "" && pack.TemplateID != templateID {
			continue
		}
		if keyword != "" && !strings.Contains(strings.ToLower(pack.Goal), keyword) {
			continue
		}
		all = append(all, pack)
	}
	sort.Slice(all, func(i, j int) bool {
		return all[i].CreatedAt.After(all[j].CreatedAt)
	})
	total := len(all)
	if limit <= 0 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	if offset >= len(all) {
		return []TaskPack{}, total
	}
	end := offset + limit
	if end > len(all) {
		end = len(all)
	}
	return all[offset:end], total
}

// Count returns the number of persisted packs.
func (store *Store) Count() int {
	store.mu.RLock()
	defer store.mu.RUnlock()
	return len(store.byID)
}

func safeID(id string) string {
	return strings.Map(func(character rune) rune {
		switch {
		case character >= 'a' && character <= 'z':
			return character
		case character >= '0' && character <= '9':
			return character
		default:
			return '_'
		}
	}, id)
}
