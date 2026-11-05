// Package methodpack resolves and persists task-scoped methodology snapshots.
// The source remains read-only and authoritative; a persisted pack contains
// provenance and content hashes rather than copied methodology text.
package methodpack

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/assets"
	"github.com/ai-development-kernel/ai-development-kernel/taskcontext"
)

var (
	ErrSourceUnavailable = errors.New("MethodPack source is unavailable")
	ErrSourceNotReadonly = errors.New("MethodPack source is not read-only")
	ErrSourceNotFound    = errors.New("MethodPack source was not found")
	ErrPackNotFound      = errors.New("MethodPack was not found")
)

type Item struct {
	ID       string `json:"id,omitempty"`
	Path     string `json:"path"`
	SHA256   string `json:"sha256"`
	SourceID string `json:"sourceId"`
}

type Pack struct {
	MethodPackRef string    `json:"methodPackRef"`
	Version       string    `json:"version"`
	ResolvedAt    time.Time `json:"resolvedAt"`
	TaskID        string    `json:"taskId"`
	TaskTitle     string    `json:"taskTitle"`
	SourceID      string    `json:"sourceId"`
	Owner         string    `json:"owner"`
	Root          string    `json:"root"`
	Commit        string    `json:"commit"`
	Branch        string    `json:"branch"`
	Rules         []Item    `json:"rules"`
	Skills        []Item    `json:"skills"`
}

func Resolve(task taskcontext.Package, sourceID string) (Pack, error) {
	sourceID = strings.TrimSpace(sourceID)
	if sourceID == "" {
		return Pack{}, ErrSourceNotFound
	}
	var source *assets.SourceStatus
	for index := range task.Context.Sources {
		if task.Context.Sources[index].ID == sourceID {
			source = &task.Context.Sources[index]
			break
		}
	}
	if source == nil {
		return Pack{}, fmt.Errorf("%w: %s", ErrSourceNotFound, sourceID)
	}
	if !source.Available || !source.Fingerprint.Available {
		return Pack{}, fmt.Errorf("%w: %s", ErrSourceUnavailable, sourceID)
	}
	if !source.ReadOnly {
		return Pack{}, fmt.Errorf("%w: %s", ErrSourceNotReadonly, sourceID)
	}
	if strings.TrimSpace(source.Fingerprint.Commit) == "" {
		return Pack{}, fmt.Errorf("%w: source fingerprint has no commit", ErrSourceUnavailable)
	}
	pack := Pack{
		Version:    "method-pack.v1",
		ResolvedAt: task.PreparedAt.UTC(),
		TaskID:     task.Task.ID,
		TaskTitle:  task.Task.Title,
		SourceID:   source.ID,
		Owner:      source.Owner,
		Root:       source.Root,
		Commit:     source.Fingerprint.Commit,
		Branch:     source.Fingerprint.Branch,
		Rules:      itemsForFiles(task.Context.Rules, sourceID),
		Skills:     itemsForSkills(task.Context.SelectedSkills, sourceID),
	}
	if len(pack.Rules) == 0 && len(pack.Skills) == 0 {
		return Pack{}, fmt.Errorf("%w: task %q selected no formal methodology material", ErrSourceUnavailable, task.Task.ID)
	}
	pack.MethodPackRef = referenceFor(pack)
	return pack, nil
}

type Store struct {
	mu    sync.RWMutex
	root  string
	byRef map[string]Pack
}

func NewPersistentStore(root string) (*Store, error) {
	store := &Store{root: strings.TrimSpace(root), byRef: make(map[string]Pack)}
	if store.root == "" {
		return store, nil
	}
	if err := os.MkdirAll(store.root, 0o755); err != nil {
		return nil, err
	}
	paths, err := filepath.Glob(filepath.Join(store.root, "*.json"))
	if err != nil {
		return nil, err
	}
	for _, path := range paths {
		content, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		var pack Pack
		if err := json.Unmarshal(content, &pack); err != nil {
			return nil, fmt.Errorf("decode MethodPack %s: %w", filepath.Base(path), err)
		}
		if err := validate(pack); err != nil {
			return nil, fmt.Errorf("validate MethodPack %s: %w", filepath.Base(path), err)
		}
		store.byRef[pack.MethodPackRef] = pack
	}
	return store, nil
}

func (s *Store) Save(pack Pack) (Pack, error) {
	if err := validate(pack); err != nil {
		return Pack{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if existing, found := s.byRef[pack.MethodPackRef]; found {
		return existing, nil
	}
	if s.root != "" {
		encoded, err := json.MarshalIndent(pack, "", "  ")
		if err != nil {
			return Pack{}, err
		}
		target := filepath.Join(s.root, safeFileName(pack.MethodPackRef)+".json")
		temporary, err := os.CreateTemp(s.root, ".method-pack-*.json")
		if err != nil {
			return Pack{}, err
		}
		temporaryPath := temporary.Name()
		defer os.Remove(temporaryPath)
		if _, err := temporary.Write(append(encoded, '\n')); err != nil {
			temporary.Close()
			return Pack{}, err
		}
		if err := temporary.Sync(); err != nil {
			temporary.Close()
			return Pack{}, err
		}
		if err := temporary.Close(); err != nil {
			return Pack{}, err
		}
		if err := os.Rename(temporaryPath, target); err != nil {
			return Pack{}, err
		}
	}
	s.byRef[pack.MethodPackRef] = pack
	return pack, nil
}

func (s *Store) Find(reference string) (Pack, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	pack, found := s.byRef[reference]
	if !found {
		return Pack{}, ErrPackNotFound
	}
	return pack, nil
}

func validate(pack Pack) error {
	if strings.TrimSpace(pack.MethodPackRef) == "" || strings.TrimSpace(pack.TaskID) == "" ||
		strings.TrimSpace(pack.SourceID) == "" || strings.TrimSpace(pack.Commit) == "" {
		return errors.New("MethodPack requires reference, task, source, and commit")
	}
	if pack.Version != "method-pack.v1" || pack.ResolvedAt.IsZero() {
		return errors.New("MethodPack version and resolvedAt are required")
	}
	return nil
}

func itemsForFiles(files []assets.File, sourceID string) []Item {
	result := make([]Item, 0, len(files))
	for _, file := range files {
		if file.SourceID == sourceID {
			result = append(result, Item{Path: file.Path, SHA256: digest(file.Content), SourceID: sourceID})
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Path < result[j].Path })
	return result
}

func itemsForSkills(skills []assets.Skill, sourceID string) []Item {
	result := make([]Item, 0, len(skills))
	for _, skill := range skills {
		if skill.SourceID == sourceID {
			result = append(result, Item{ID: skill.ID, Path: skill.Path, SHA256: digest(skill.Content), SourceID: sourceID})
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Path < result[j].Path })
	return result
}

func referenceFor(pack Pack) string {
	encoded, _ := json.Marshal(struct {
		TaskID string `json:"taskId"`
		Source string `json:"source"`
		Commit string `json:"commit"`
		Rules  []Item `json:"rules"`
		Skills []Item `json:"skills"`
	}{pack.TaskID, pack.SourceID, pack.Commit, pack.Rules, pack.Skills})
	return fmt.Sprintf("%s@%s:%s", pack.SourceID, pack.Commit, digest(string(encoded))[:16])
}

func digest(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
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
	return result.String()
}
