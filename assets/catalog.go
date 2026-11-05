// Package assets loads read-only rules and skills from explicitly configured source projects.
package assets

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const maxSelectedSkills = 5

type Registry struct {
	Version            string              `json:"version"`
	Owner              string              `json:"owner,omitempty"`
	Scope              string              `json:"scope,omitempty"`
	Sources            []Source            `json:"sources"`
	ExternalReferences []ExternalReference `json:"externalReferences,omitempty"`
}

type Source struct {
	ID               string   `json:"id"`
	Kind             string   `json:"kind"`
	Root             string   `json:"root"`
	Manifest         string   `json:"manifest,omitempty"`
	Rules            []string `json:"rules,omitempty"`
	SkillEntrypoints []string `json:"skillEntrypoints,omitempty"`
	ReadOnly         bool     `json:"readOnly"`
	Owner            string   `json:"owner,omitempty"`
}

// ExternalReference 是只读的外部来源声明（如上游方法论、参考内核），
// 仅在显式升级对比或契约采纳时使用，不进入默认 MethodPack。
type ExternalReference struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Root     string `json:"root"`
	Use      string `json:"use,omitempty"`
	ReadOnly bool   `json:"readOnly"`
}

type Fingerprint struct {
	Available bool   `json:"available"`
	Commit    string `json:"commit,omitempty"`
	Branch    string `json:"branch,omitempty"`
	Failure   string `json:"failure,omitempty"`
}

type File struct {
	Path     string `json:"path"`
	SourceID string `json:"sourceId,omitempty"`
	Content  string `json:"content,omitempty"`
}

type Skill struct {
	ID          string `json:"id"`
	Layer       string `json:"layer,omitempty"`
	Path        string `json:"path"`
	SourceID    string `json:"sourceId,omitempty"`
	Source      string `json:"source,omitempty"`
	Maturity    string `json:"maturity,omitempty"`
	Description string `json:"description,omitempty"`
	Content     string `json:"content,omitempty"`
}

type SourceStatus struct {
	ID          string      `json:"id"`
	Kind        string      `json:"kind"`
	Owner       string      `json:"owner,omitempty"`
	ReadOnly    bool        `json:"readOnly"`
	Available   bool        `json:"available"`
	Root        string      `json:"root,omitempty"`
	Fingerprint Fingerprint `json:"fingerprint"`
	Failure     string      `json:"failure,omitempty"`
	Rules       []File      `json:"rules"`
	Entrypoints []File      `json:"skillEntrypoints"`
	Skills      []Skill     `json:"skills"`
}

type Catalog struct {
	Version  string         `json:"version"`
	LoadedAt time.Time      `json:"loadedAt"`
	Sources  []SourceStatus `json:"sources"`
}

type ContextRequest struct {
	Task     string   `json:"task"`
	SkillIDs []string `json:"skillIds,omitempty"`
}

type Context struct {
	Task           string         `json:"task"`
	LoadedAt       time.Time      `json:"loadedAt"`
	Sources        []SourceStatus `json:"sources"`
	SelectedSkills []Skill        `json:"selectedSkills"`
	Rules          []File         `json:"rules"`
}

type manifest struct {
	OfficialSkills []manifestSkill `json:"officialSkills"`
}

type manifestSkill struct {
	Name        string `json:"name"`
	Layer       string `json:"layer"`
	Path        string `json:"path"`
	Source      string `json:"source"`
	Maturity    string `json:"maturity"`
	Description string `json:"description"`
}

func LoadRegistry(path string) (Registry, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return Registry{}, err
	}
	var registry Registry
	decoder := json.NewDecoder(strings.NewReader(string(content)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&registry); err != nil {
		return Registry{}, fmt.Errorf("decode source registry: %w", err)
	}
	if strings.TrimSpace(registry.Version) == "" {
		return Registry{}, errors.New("source registry requires version")
	}
	if len(registry.Sources) == 0 {
		return Registry{}, errors.New("source registry requires at least one source")
	}
	known := map[string]struct{}{}
	for index := range registry.Sources {
		source := &registry.Sources[index]
		source.Root = os.ExpandEnv(strings.TrimSpace(source.Root))
		if strings.TrimSpace(source.ID) == "" || strings.TrimSpace(source.Kind) == "" {
			return Registry{}, errors.New("every source requires id and kind")
		}
		if _, exists := known[source.ID]; exists {
			return Registry{}, fmt.Errorf("source id %q is duplicated", source.ID)
		}
		known[source.ID] = struct{}{}
	}
	for index := range registry.ExternalReferences {
		reference := &registry.ExternalReferences[index]
		reference.Root = os.ExpandEnv(strings.TrimSpace(reference.Root))
		if strings.TrimSpace(reference.ID) == "" || strings.TrimSpace(reference.Kind) == "" {
			return Registry{}, errors.New("every external reference requires id and kind")
		}
		if _, exists := known[reference.ID]; exists {
			return Registry{}, fmt.Errorf("external reference id %q is duplicated", reference.ID)
		}
		known[reference.ID] = struct{}{}
	}
	return registry, nil
}

func Inspect(path string) (Catalog, error) {
	registry, err := LoadRegistry(path)
	if err != nil {
		return Catalog{}, err
	}
	return InspectRegistry(registry), nil
}

func InspectRegistry(registry Registry) Catalog {
	result := Catalog{
		Version:  registry.Version,
		LoadedAt: time.Now().UTC(),
		Sources:  make([]SourceStatus, 0, len(registry.Sources)),
	}
	for _, source := range registry.Sources {
		result.Sources = append(result.Sources, inspectSource(source))
	}
	return result
}

func Resolve(path string, request ContextRequest) (Context, error) {
	catalog, err := Inspect(path)
	if err != nil {
		return Context{}, err
	}
	return ResolveCatalog(catalog, request), nil
}

func ResolveCatalog(catalog Catalog, request ContextRequest) Context {
	context := Context{
		Task:     strings.TrimSpace(request.Task),
		LoadedAt: catalog.LoadedAt,
		Sources:  catalog.Metadata().Sources,
	}
	explicit := make(map[string]struct{}, len(request.SkillIDs))
	for _, id := range request.SkillIDs {
		if normalized := strings.TrimSpace(id); normalized != "" {
			explicit[normalized] = struct{}{}
		}
	}
	for _, source := range catalog.Sources {
		context.Rules = append(context.Rules, source.Rules...)
		context.Rules = append(context.Rules, source.Entrypoints...)
		for _, skill := range source.Skills {
			if len(context.SelectedSkills) >= maxSelectedSkills {
				break
			}
			if _, selected := explicit[skill.ID]; selected || len(explicit) == 0 && matches(request.Task, skill) {
				skill.Content = loadSkill(source.Root, skill.Path)
				context.SelectedSkills = append(context.SelectedSkills, skill)
			}
		}
	}
	if len(context.SelectedSkills) == 0 && len(explicit) == 0 {
		for _, source := range catalog.Sources {
			for _, skill := range source.Skills {
				skill.Content = loadSkill(source.Root, skill.Path)
				context.SelectedSkills = append(context.SelectedSkills, skill)
				if len(context.SelectedSkills) == maxSelectedSkills {
					return context
				}
			}
		}
	}
	return context
}

func (catalog Catalog) Metadata() Catalog {
	result := catalog
	result.Sources = make([]SourceStatus, 0, len(catalog.Sources))
	for _, source := range catalog.Sources {
		copySource := source
		copySource.Rules = fileMetadata(source.Rules)
		copySource.Entrypoints = fileMetadata(source.Entrypoints)
		result.Sources = append(result.Sources, copySource)
	}
	return result
}

func inspectSource(source Source) SourceStatus {
	result := SourceStatus{
		ID:          source.ID,
		Kind:        source.Kind,
		Owner:       source.Owner,
		ReadOnly:    source.ReadOnly,
		Root:        source.Root,
		Rules:       []File{},
		Entrypoints: []File{},
		Skills:      []Skill{},
	}
	if source.Root == "" {
		result.Failure = "source root is not configured"
		result.Fingerprint.Failure = result.Failure
		return result
	}
	root, err := filepath.Abs(source.Root)
	if err != nil {
		result.Failure = fmt.Sprintf("resolve source root: %v", err)
		result.Fingerprint.Failure = result.Failure
		return result
	}
	result.Root = root
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		result.Failure = "source root is unavailable"
		result.Fingerprint.Failure = result.Failure
		return result
	}
	result.Available = true
	result.Fingerprint = fingerprint(root)
	result.Rules = loadFiles(root, source.ID, source.Rules)
	result.Entrypoints = loadFiles(root, source.ID, source.SkillEntrypoints)
	if source.Manifest != "" {
		manifestPath, ok := safePath(root, source.Manifest)
		if !ok {
			result.Failure = "manifest path escapes source root"
			return result
		}
		content, err := os.ReadFile(manifestPath)
		if err != nil {
			result.Failure = fmt.Sprintf("manifest unavailable: %v", err)
			return result
		}
		var parsed manifest
		if err := json.Unmarshal(content, &parsed); err != nil {
			result.Failure = fmt.Sprintf("decode manifest: %v", err)
			return result
		}
		for _, item := range parsed.OfficialSkills {
			skill := Skill{
				ID:          item.Name,
				Layer:       item.Layer,
				Path:        item.Path,
				SourceID:    source.ID,
				Source:      item.Source,
				Maturity:    item.Maturity,
				Description: item.Description,
			}
			if skill.ID == "" || skill.Path == "" {
				continue
			}
			if _, ok := safePath(root, skill.Path); ok {
				result.Skills = append(result.Skills, skill)
			}
		}
		sort.Slice(result.Skills, func(left, right int) bool {
			return result.Skills[left].ID < result.Skills[right].ID
		})
	}
	return result
}

func loadFiles(root string, sourceID string, paths []string) []File {
	result := make([]File, 0, len(paths))
	for _, relative := range paths {
		target, ok := safePath(root, relative)
		if !ok {
			continue
		}
		content, err := os.ReadFile(target)
		if err != nil {
			continue
		}
		result = append(result, File{
			Path: filepath.ToSlash(relative), SourceID: sourceID, Content: string(content),
		})
	}
	return result
}

func fileMetadata(files []File) []File {
	result := make([]File, 0, len(files))
	for _, file := range files {
		result = append(result, File{Path: file.Path, SourceID: file.SourceID})
	}
	return result
}

func loadSkill(root, relative string) string {
	target, ok := safePath(root, relative)
	if !ok {
		return ""
	}
	content, err := os.ReadFile(target)
	if err != nil {
		return ""
	}
	return string(content)
}

func safePath(root, relative string) (string, bool) {
	if strings.TrimSpace(relative) == "" || filepath.IsAbs(relative) {
		return "", false
	}
	target := filepath.Clean(filepath.Join(root, relative))
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", false
	}
	return target, true
}

func fingerprint(root string) Fingerprint {
	commit, err := git(root, "rev-parse", "HEAD")
	if err != nil {
		return Fingerprint{Failure: err.Error()}
	}
	branch, err := git(root, "branch", "--show-current")
	if err != nil {
		return Fingerprint{Failure: err.Error()}
	}
	return Fingerprint{Available: true, Commit: commit, Branch: branch}
}

func git(root string, args ...string) (string, error) {
	command := exec.Command("git", append([]string{"-C", root}, args...)...)
	output, err := command.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %s", strings.Join(args, " "), strings.TrimSpace(string(output)))
	}
	return strings.TrimSpace(string(output)), nil
}

func matches(task string, skill Skill) bool {
	terms := strings.FieldsFunc(strings.ToLower(task), func(character rune) bool {
		return !(character >= 'a' && character <= 'z' || character >= '0' && character <= '9' || character >= 0x4e00 && character <= 0x9fff)
	})
	if len(terms) == 0 {
		return false
	}
	haystack := strings.ToLower(strings.Join([]string{skill.ID, skill.Layer, skill.Source, skill.Description}, " "))
	for _, term := range terms {
		if len([]rune(term)) > 1 && strings.Contains(haystack, term) {
			return true
		}
	}
	return false
}
