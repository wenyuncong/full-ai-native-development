package main

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/assets"
	"github.com/ai-development-kernel/ai-development-kernel/mission"
	"github.com/ai-development-kernel/ai-development-kernel/projectmodel"
	"github.com/ai-development-kernel/ai-development-kernel/review"
	"github.com/ai-development-kernel/ai-development-kernel/taskgraph"
	"github.com/ai-development-kernel/ai-development-kernel/taskrun"
)

type codeContextPackProjection struct {
	Version       string                    `json:"version"`
	GeneratedAt   time.Time                 `json:"generatedAt"`
	Project       codeContextProject        `json:"project"`
	Repository    codeContextRepository     `json:"repository"`
	Sources       codeContextSources        `json:"sources"`
	Validation    codeContextValidation     `json:"validation"`
	Missions      codeContextMissionSummary `json:"missions"`
	RecentMission *codeContextMissionDetail `json:"recentMission,omitempty"`
}

type codeContextProject struct {
	ProjectID string `json:"projectId"`
	Name      string `json:"name"`
	Summary   string `json:"summary"`
}

type codeContextRepository struct {
	RootLabel            string   `json:"rootLabel"`
	GitAvailable         bool     `json:"gitAvailable"`
	Branch               string   `json:"branch,omitempty"`
	Commit               string   `json:"commit,omitempty"`
	Dirty                bool     `json:"dirty"`
	CandidateChangeFiles []string `json:"candidateChangeFiles,omitempty"`
	Failure              string   `json:"failure,omitempty"`
}

type codeContextSources struct {
	RegistryConfigured bool `json:"registryConfigured"`
	Available          int  `json:"available"`
	Unavailable        int  `json:"unavailable"`
	RuleFiles          int  `json:"ruleFiles"`
	SkillEntrypoints   int  `json:"skillEntrypoints"`
	Skills             int  `json:"skills"`
	MarkdownFiles      int  `json:"markdownFiles"`
}

type codeContextValidation struct {
	ProjectEvidence []codeContextEvidence          `json:"projectEvidence"`
	Profiles        []codeContextValidationProfile `json:"profiles"`
}

type codeContextEvidence struct {
	EvidenceID string `json:"evidenceId"`
	Kind       string `json:"kind"`
	Reference  string `json:"reference"`
	Status     string `json:"status"`
	Summary    string `json:"summary,omitempty"`
}

type codeContextValidationProfile struct {
	TaskID     string   `json:"taskId"`
	ProfileID  string   `json:"profileId"`
	Kind       string   `json:"kind"`
	References []string `json:"references,omitempty"`
	Source     string   `json:"source"`
}

type codeContextMissionSummary struct {
	Total     int `json:"total"`
	Active    int `json:"active"`
	Review    int `json:"review"`
	Completed int `json:"completed"`
}

type codeContextMissionDetail struct {
	MissionID         string                  `json:"missionId"`
	ProjectID         string                  `json:"projectId"`
	Title             string                  `json:"title"`
	Status            string                  `json:"status"`
	TaskGraphIDs      []string                `json:"taskGraphIds,omitempty"`
	ConversationCount int                     `json:"conversationCount"`
	TaskEntryCount    int                     `json:"taskEntryCount"`
	TaskGraphs        []codeContextTaskGraph  `json:"taskGraphs,omitempty"`
	Review            reviewResumeProjection  `json:"review"`
	ReviewAction      reviewActionProjection  `json:"reviewAction"`
	ClosureAction     closureActionProjection `json:"closureAction"`
}

type codeContextTaskGraph struct {
	TaskGraphID string                          `json:"taskGraphId"`
	Status      string                          `json:"status"`
	TaskCount   int                             `json:"taskCount"`
	Roles       map[string]int                  `json:"roles"`
	Evidence    []taskgraph.EvidenceRequirement `json:"evidence,omitempty"`
}

func buildCodeContextPackProjection(
	projectMapPath string,
	catalog assets.Catalog,
	catalogErr error,
	missions *mission.Store,
	graphs *taskgraph.Store,
	runs *taskrun.Store,
	reviews *review.Store,
	missionID string,
	at time.Time,
) (codeContextPackProjection, error) {
	if at.IsZero() {
		at = time.Now().UTC()
	}
	snapshot, err := projectmodel.SnapshotFor(projectMapPath)
	if err != nil {
		return codeContextPackProjection{}, err
	}
	allMissions := missions.List()
	selectedMission, found := selectContextPackMission(allMissions, missionID)
	if strings.TrimSpace(missionID) != "" && !found {
		return codeContextPackProjection{}, mission.ErrMissionNotFound
	}
	sourceSummary := codeContextSources{}
	if catalogErr == nil {
		sourceSummary = summarizeCodeContextSources(catalog)
	}
	sourceSummary.RegistryConfigured = catalogErr == nil
	result := codeContextPackProjection{
		Version:     "code-context-pack.v1",
		GeneratedAt: at.UTC(),
		Project: codeContextProject{
			ProjectID: snapshot.Map.ProjectID,
			Name:      snapshot.Map.Name,
			Summary:   snapshot.Map.Summary,
		},
		Repository: codeContextRepository{
			RootLabel:            filepath.Base(snapshot.Map.RepositoryRoot),
			GitAvailable:         snapshot.Git.Available,
			Branch:               snapshot.Git.Branch,
			Commit:               snapshot.Git.Commit,
			Dirty:                snapshot.Git.Dirty,
			CandidateChangeFiles: candidateChangeFiles(snapshot.Git.Changes),
			Failure:              snapshot.Git.Failure,
		},
		Sources:    sourceSummary,
		Validation: buildCodeContextValidation(snapshot.Map),
		Missions:   summarizeCodeContextMissions(allMissions),
	}
	if found {
		detail, err := buildCodeContextMissionDetail(selectedMission, missions, graphs, runs, reviews)
		if err != nil {
			return codeContextPackProjection{}, err
		}
		result.RecentMission = &detail
	}
	return result, nil
}

func selectContextPackMission(values []mission.Mission, missionID string) (mission.Mission, bool) {
	if strings.TrimSpace(missionID) != "" {
		for _, value := range values {
			if value.MissionID == missionID {
				return value, true
			}
		}
		return mission.Mission{}, false
	}
	if len(values) == 0 {
		return mission.Mission{}, false
	}
	return values[0], true
}

func summarizeCodeContextSources(catalog assets.Catalog) codeContextSources {
	result := codeContextSources{RegistryConfigured: true}
	for _, source := range catalog.Metadata().Sources {
		if source.Available {
			result.Available++
		} else {
			result.Unavailable++
		}
		result.RuleFiles += len(source.Rules)
		result.SkillEntrypoints += len(source.Entrypoints)
		result.Skills += len(source.Skills)
		for _, file := range append(append([]assets.File{}, source.Rules...), source.Entrypoints...) {
			if strings.EqualFold(filepath.Ext(file.Path), ".md") {
				result.MarkdownFiles++
			}
		}
		for _, skill := range source.Skills {
			if strings.EqualFold(filepath.Ext(skill.Path), ".md") {
				result.MarkdownFiles++
			}
		}
	}
	return result
}

func buildCodeContextValidation(project projectmodel.Map) codeContextValidation {
	result := codeContextValidation{
		ProjectEvidence: make([]codeContextEvidence, 0, len(project.Evidence)),
		Profiles:        make([]codeContextValidationProfile, 0),
	}
	for _, evidence := range project.Evidence {
		result.ProjectEvidence = append(result.ProjectEvidence, codeContextEvidence{
			EvidenceID: evidence.ID,
			Kind:       evidence.Kind,
			Reference:  evidence.Reference,
			Status:     evidence.Status,
			Summary:    evidence.Summary,
		})
		if evidence.Kind == "test" || evidence.Kind == "runtime" {
			result.Profiles = append(result.Profiles, codeContextValidationProfile{
				TaskID:     "project-map",
				ProfileID:  evidence.ID,
				Kind:       evidence.Kind,
				References: []string{evidence.Reference},
				Source:     "project-map.evidence",
			})
		}
	}
	for _, task := range project.Tasks {
		if len(task.Acceptance) == 0 {
			continue
		}
		result.Profiles = append(result.Profiles, codeContextValidationProfile{
			TaskID:     task.ID,
			ProfileID:  task.ID + "-acceptance",
			Kind:       "acceptance",
			References: append([]string(nil), task.Acceptance...),
			Source:     "project-map.tasks",
		})
	}
	return result
}

func summarizeCodeContextMissions(values []mission.Mission) codeContextMissionSummary {
	result := codeContextMissionSummary{Total: len(values)}
	for _, value := range values {
		switch value.Status {
		case mission.StatusActive, mission.StatusDraft, mission.StatusWaitingApproval:
			result.Active++
		case mission.StatusReview:
			result.Review++
		case mission.StatusCompleted:
			result.Completed++
		}
	}
	return result
}

func buildCodeContextMissionDetail(
	value mission.Mission,
	missions *mission.Store,
	graphs *taskgraph.Store,
	runs *taskrun.Store,
	reviews *review.Store,
) (codeContextMissionDetail, error) {
	events, err := missions.Events(value.MissionID)
	if err != nil {
		return codeContextMissionDetail{}, err
	}
	taskEntryCount := 0
	for _, event := range events {
		if event.Type == mission.EventTaskEntryRequested {
			taskEntryCount++
		}
	}
	graphList := graphs.List(value.MissionID)
	bundles, decisions, closures := reviewRecordsWithCheckpointEvidence(reviews, runs, value.MissionID)
	detail := codeContextMissionDetail{
		MissionID:         value.MissionID,
		ProjectID:         value.ProjectID,
		Title:             value.Title,
		Status:            string(value.Status),
		TaskGraphIDs:      append([]string(nil), value.TaskGraphIDs...),
		ConversationCount: len(value.ConversationLinks),
		TaskEntryCount:    taskEntryCount,
		TaskGraphs:        make([]codeContextTaskGraph, 0, len(graphList)),
		Review: reviewResumeProjection{
			EvidenceBundleCount: len(bundles),
			ReviewDecisionCount: len(decisions),
			ClosureRecordCount:  len(closures),
			LatestDecisionID:    latestReviewDecisionID(decisions),
			LatestClosureID:     latestClosureRecordID(closures),
		},
	}
	for _, graph := range graphList {
		detail.TaskGraphs = append(detail.TaskGraphs, summarizeCodeContextTaskGraph(graph))
	}
	if len(graphList) > 0 {
		graph := graphList[0]
		detail.ReviewAction = buildReviewActionProjection(graph, runs.List(value.MissionID), bundles)
		detail.ClosureAction = buildClosureActionProjection(graph, runs.List(value.MissionID), decisions, closures)
	}
	return detail, nil
}

func summarizeCodeContextTaskGraph(graph taskgraph.Graph) codeContextTaskGraph {
	result := codeContextTaskGraph{
		TaskGraphID: graph.TaskGraphID,
		Status:      graph.Status,
		TaskCount:   len(graph.Tasks),
		Roles:       map[string]int{},
	}
	for _, task := range graph.Tasks {
		result.Roles[task.Role]++
		for _, requirement := range task.EvidenceRequirements {
			if requirement.Required {
				result.Evidence = append(result.Evidence, requirement)
			}
		}
	}
	return result
}

func candidateChangeFiles(changes []string) []string {
	result := make([]string, 0, len(changes))
	seen := map[string]struct{}{}
	for _, change := range changes {
		path := gitStatusPath(change)
		if path == "" {
			continue
		}
		if _, found := seen[path]; found {
			continue
		}
		seen[path] = struct{}{}
		result = append(result, path)
		if len(result) == 50 {
			break
		}
	}
	return result
}

func gitStatusPath(line string) string {
	line = strings.TrimSpace(line)
	if len(line) < 4 {
		return ""
	}
	if strings.Contains(line, " -> ") {
		parts := strings.Split(line, " -> ")
		line = parts[len(parts)-1]
	} else {
		line = strings.TrimSpace(line[2:])
	}
	line = strings.Trim(line, `"`)
	if filepath.IsAbs(line) || strings.Contains(line, "..") {
		return ""
	}
	return filepath.ToSlash(line)
}
