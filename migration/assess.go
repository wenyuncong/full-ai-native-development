// Package migration provides read-only assessment and phased adoption planning.
package migration

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ai-development-kernel/ai-development-kernel/projectmodel"
)

type Finding struct {
	ID       string   `json:"id"`
	Severity string   `json:"severity"`
	Summary  string   `json:"summary"`
	Evidence []string `json:"evidence"`
}

type Assessment struct {
	Version         string                 `json:"version"`
	ProjectRoot     string                 `json:"projectRoot"`
	AssessedAt      time.Time              `json:"assessedAt"`
	Technologies    []string               `json:"technologies"`
	Signals         map[string][]string    `json:"signals"`
	Findings        []Finding              `json:"findings"`
	Git             projectmodel.GitStatus `json:"git"`
	RecommendedGate string                 `json:"recommendedGate"`
}

type PlanStep struct {
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	Goal       string   `json:"goal"`
	Scope      []string `json:"scope"`
	Acceptance []string `json:"acceptance"`
}

type MigrationPlan struct {
	Version         string         `json:"version"`
	ProjectRoot     string         `json:"projectRoot"`
	CreatedAt       time.Time      `json:"createdAt"`
	Assessment      Assessment     `json:"assessment"`
	Steps           []PlanStep     `json:"steps"`
	ProjectMapDraft map[string]any `json:"projectMapDraft"`
}

func Assess(directory string) (Assessment, error) {
	root, err := filepath.Abs(directory)
	if err != nil {
		return Assessment{}, err
	}
	signals := map[string][]string{
		"backend": {}, "frontend": {}, "data": {}, "api": {}, "governance": {}, "frontendCalls": {},
	}
	err = filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			switch entry.Name() {
			case ".git", "node_modules", "vendor", "dist", "build", "target", "bin", "obj", ".idea", ".vscode":
				if relative != "." {
					return filepath.SkipDir
				}
			}
			return nil
		}
		if len(relative) > 240 {
			return nil
		}
		name := strings.ToLower(entry.Name())
		add := func(group string) { signals[group] = appendUnique(signals[group], filepath.ToSlash(relative)) }
		switch name {
		case "pom.xml", "build.gradle", "build.gradle.kts":
			add("backend")
		case "go.mod", "cargo.toml", "requirements.txt", "pyproject.toml", "package.json", "composer.json", "gemfile", "cargot.toml":
			add("backend")
		case "cmakelists.txt", "makefile":
			add("backend")
		case "openapi.yaml", "openapi.yml", "swagger.yaml", "swagger.yml", "proto":
			add("api")
		case "dockerfile", "docker-compose.yml", "docker-compose.yaml", ".cnb.yml":
			add("governance")
		}
		extension := strings.ToLower(filepath.Ext(name))
		switch extension {
		case ".vue", ".tsx", ".jsx", ".html", ".css", ".scss":
			add("frontend")
		case ".sql":
			add("data")
		case ".proto":
			add("api")
		}
		if isSourceFile(extension) {
			inspectSourceSignals(path, filepath.ToSlash(relative), extension, signals)
		}
		return nil
	})
	if err != nil {
		return Assessment{}, err
	}
	technologies := detectTechnologies(signals)
	findings := buildFindings(signals)
	for key := range signals {
		sort.Strings(signals[key])
	}
	return Assessment{
		Version: "0.1.0", ProjectRoot: root, AssessedAt: time.Now().UTC(),
		Technologies: technologies, Signals: signals, Findings: findings,
		Git: projectmodel.InspectGit(root), RecommendedGate: recommendedGate(signals),
	}, nil
}

func Plan(directory string) (MigrationPlan, error) {
	assessment, err := Assess(directory)
	if err != nil {
		return MigrationPlan{}, err
	}
	steps := []PlanStep{
		{
			ID: "migration-map", Title: "Freeze the current boundary map",
			Goal:       "Declare authoritative domain services, data stores, existing clients, and one pilot flow without changing behavior.",
			Scope:      append([]string{"project-map.json", "migration evidence"}, sample(assessment.Signals["backend"], 3)...),
			Acceptance: []string{"Truth owner and pilot flow are reviewed", "No business behavior changes", "Git baseline is recorded"},
		},
		{
			ID: "migration-read-aggregate", Title: "Introduce one read aggregate",
			Goal:       "Replace client-side composition for one pilot screen or agent use case with a backend-owned aggregate interface.",
			Scope:      append([]string{"one backend aggregate endpoint"}, sample(assessment.Signals["frontend"], 3)...),
			Acceptance: []string{"Frontend or agent reads the aggregate only", "Existing domain source remains authoritative", "L1 runtime readback is captured"},
		},
		{
			ID: "migration-write-command", Title: "Govern one low-risk write command",
			Goal:       "Wrap an existing domain write through a Host command without duplicating its business rule.",
			Scope:      []string{"kernel-host.json", "one existing write endpoint or service", "idempotency and audit adapter"},
			Acceptance: []string{"Authorization and current state remain domain-owned", "Gateway confirmation/idempotency/audit are exercised", "Authoritative readback passes at L2"},
		},
		{
			ID: "migration-expand", Title: "Expand only after the pilot closes",
			Goal:       "Migrate adjacent reads and writes one complete flow at a time; expose MCP only for verified Host commands.",
			Scope:      []string{"approved pilot flow", "MCP allowlist", "5S delivery record"},
			Acceptance: []string{"No client bypasses a governed write", "Each additional flow has evidence and rollback", "Release decision is explicit"},
		},
	}
	draft := map[string]any{
		"version":        "0.1.0",
		"projectId":      "replace-with-" + slug(filepath.Base(assessment.ProjectRoot)),
		"name":           "Migration draft: " + filepath.Base(assessment.ProjectRoot),
		"summary":        "Generated read-only migration draft. Replace placeholders after domain review.",
		"repositoryRoot": ".",
		"goals":          []map[string]any{{"id": "goal-governed-pilot", "title": "Govern one existing flow without a rewrite", "acceptance": steps[2].Acceptance, "status": "planned"}},
		"truths":         []map[string]any{{"id": "truth-existing-domain", "name": "Existing project domain truth", "owner": "Replace after assessment review", "location": "Existing service/database boundary", "kind": "domain"}},
		"capabilities":   []map[string]any{{"id": "cap-pilot-read", "name": "Pilot aggregate read", "owner": "Existing project backend", "entry": "Replace with backend aggregate endpoint", "risk": "L1", "status": "planned"}},
		"tasks":          []map[string]any{{"id": "task-migration-pilot", "title": "Run the generated migration pilot", "status": "planned", "scope": steps[0].Scope, "truthRefs": []string{"truth-existing-domain"}, "capabilityRefs": []string{"cap-pilot-read"}, "acceptance": steps[0].Acceptance}},
		"evidence":       []map[string]any{{"id": "evidence-assessment", "kind": "assessment", "reference": "kernel assess", "status": "planned", "summary": "Generated assessment must be reviewed before implementation."}},
	}
	return MigrationPlan{
		Version: "0.1.0", ProjectRoot: assessment.ProjectRoot, CreatedAt: time.Now().UTC(),
		Assessment: assessment, Steps: steps, ProjectMapDraft: draft,
	}, nil
}

func detectTechnologies(signals map[string][]string) []string {
	all := strings.ToLower(strings.Join(append(append([]string{}, signals["backend"]...), signals["frontend"]...), " "))
	var result []string
	for marker, label := range map[string]string{
		"go.mod": "Go", "pom.xml": "Java/Maven", "build.gradle": "Java/Gradle", "pyproject.toml": "Python",
		"requirements.txt": "Python", "package.json": "Node.js", "cargo.toml": "Rust", "cmakelists.txt": "C/C++",
		".vue": "Vue", ".tsx": "React/TypeScript",
	} {
		if strings.Contains(all, marker) {
			result = append(result, label)
		}
	}
	sort.Strings(result)
	return result
}

func buildFindings(signals map[string][]string) []Finding {
	var findings []Finding
	if len(signals["backend"]) == 0 {
		findings = append(findings, Finding{ID: "backend-not-detected", Severity: "review", Summary: "No recognized backend build marker was found; review the domain entrypoint manually."})
	}
	if len(signals["frontend"]) > 0 && len(signals["api"]) == 0 {
		findings = append(findings, Finding{ID: "aggregate-review", Severity: "review", Summary: "Frontend files exist but no API contract marker was found; identify one backend-owned aggregate before changing UI.", Evidence: sample(signals["frontend"], 5)})
	}
	if len(signals["frontendCalls"]) > 0 {
		findings = append(findings, Finding{ID: "frontend-api-boundary", Severity: "review", Summary: "Frontend HTTP calls were found; confirm they load backend-owned aggregates and do not compose domain writes.", Evidence: sample(signals["frontendCalls"], 5)})
	}
	if len(signals["data"]) > 0 {
		findings = append(findings, Finding{ID: "data-boundary", Severity: "review", Summary: "Database scripts were found; treat schema and write migration as L3 until ownership and rollback are explicit.", Evidence: sample(signals["data"], 5)})
	}
	if len(signals["governance"]) == 0 {
		findings = append(findings, Finding{ID: "delivery-governance", Severity: "suggestion", Summary: "No common CI/container marker was found; record the project's actual build and release entrypoint in the Project Map."})
	}
	return findings
}

func recommendedGate(signals map[string][]string) string {
	if len(signals["data"]) > 0 {
		return "L3"
	}
	if len(signals["backend"]) > 0 {
		return "L2"
	}
	return "L1"
}

func appendUnique(values []string, value string) []string {
	for _, item := range values {
		if item == value {
			return values
		}
	}
	return append(values, value)
}

func sample(values []string, limit int) []string {
	if len(values) <= limit {
		return append([]string(nil), values...)
	}
	return append([]string(nil), values[:limit]...)
}

func slug(value string) string {
	value = strings.ToLower(value)
	var result strings.Builder
	for _, char := range value {
		if (char >= 'a' && char <= 'z') || (char >= '0' && char <= '9') {
			result.WriteRune(char)
		} else {
			result.WriteByte('-')
		}
	}
	return strings.Trim(result.String(), "-")
}

func isSourceFile(extension string) bool {
	switch extension {
	case ".go", ".java", ".py", ".js", ".mjs", ".cjs", ".ts", ".tsx", ".jsx", ".vue", ".html", ".c", ".cc", ".cpp", ".cxx", ".h", ".hpp", ".cs":
		return true
	default:
		return false
	}
}

func inspectSourceSignals(path string, relative string, extension string, signals map[string][]string) {
	info, err := os.Stat(path)
	if err != nil || info.Size() > 512*1024 {
		return
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return
	}
	text := strings.ToLower(string(content))
	if strings.Contains(text, "/api/") || strings.Contains(text, "@requestmapping") ||
		strings.Contains(text, "@getmapping") || strings.Contains(text, "app.get(") ||
		strings.Contains(text, "router.") || strings.Contains(text, "http.handlefunc(") {
		signals["api"] = appendUnique(signals["api"], relative)
	}
	if strings.Contains(text, "fetch(") || strings.Contains(text, "axios.") ||
		strings.Contains(text, "xmlhttprequest") {
		signals["frontendCalls"] = appendUnique(signals["frontendCalls"], relative)
	}
	if isBackendSource(extension) && (strings.Contains(text, "select ") || strings.Contains(text, "insert ") ||
		strings.Contains(text, "update ") || strings.Contains(text, "delete ") ||
		strings.Contains(text, "create table") || strings.Contains(text, "database/sql") ||
		strings.Contains(text, "jdbc:") || strings.Contains(text, "sqlite")) {
		signals["data"] = appendUnique(signals["data"], relative)
	}
}

func isBackendSource(extension string) bool {
	switch extension {
	case ".go", ".java", ".py", ".c", ".cc", ".cpp", ".cxx", ".cs":
		return true
	default:
		return false
	}
}
