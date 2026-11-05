package aiosworkspace

import (
	"context"
	"net/url"

	"github.com/ai-development-kernel/ai-development-kernel/kernel/gateway"
)

// ProjectsListTarget reads the registered project list.
type ProjectsListTarget struct{ client *Client }

// NewProjectsListTarget builds the target.
func NewProjectsListTarget(client *Client) *ProjectsListTarget {
	return &ProjectsListTarget{client: client}
}

// Execute implements gateway.Target.
func (t *ProjectsListTarget) Execute(ctx context.Context, envelope gateway.Envelope) (gateway.TargetResult, error) {
	if err := rejectUnknownFields(envelope.Payload, map[string]struct{}{}); err != nil {
		return gateway.TargetResult{}, err
	}
	result, err := t.client.do(ctx, "GET", "/api/v1/projects", nil, envelope)
	if err != nil {
		return gateway.TargetResult{}, err
	}
	return gateway.TargetResult{
		Reference: "aios://projects/list",
		Output:    map[string]any{"source": "aios.workspace.projects", "projects": result["projects"]},
	}, nil
}

// ProjectFilesListTarget reads the files of one registered project.
type ProjectFilesListTarget struct{ client *Client }

// NewProjectFilesListTarget builds the target.
func NewProjectFilesListTarget(client *Client) *ProjectFilesListTarget {
	return &ProjectFilesListTarget{client: client}
}

// Execute implements gateway.Target.
func (t *ProjectFilesListTarget) Execute(ctx context.Context, envelope gateway.Envelope) (gateway.TargetResult, error) {
	if err := rejectUnknownFields(envelope.Payload, map[string]struct{}{"projectId": {}, "subPath": {}}); err != nil {
		return gateway.TargetResult{}, err
	}
	projectID, err := stringField(envelope.Payload, "projectId", true, 128)
	if err != nil {
		return gateway.TargetResult{}, err
	}
	subPath, err := stringField(envelope.Payload, "subPath", false, 512)
	if err != nil {
		return gateway.TargetResult{}, err
	}
	path := "/api/v1/projects/" + url.PathEscape(projectID) + "/files"
	if subPath != "" {
		query := url.Values{}
		query.Set("path", subPath)
		path += "?" + query.Encode()
	}
	result, err := t.client.do(ctx, "GET", path, nil, envelope)
	if err != nil {
		return gateway.TargetResult{}, err
	}
	return gateway.TargetResult{
		Reference: "aios://project/" + url.PathEscape(projectID) + "/files",
		Output: map[string]any{
			"source": "aios.workspace.project.files", "projectId": projectID, "files": result["files"],
		},
	}, nil
}

// ProjectCreateTarget registers a workspace directory as a project. This is a
// mutating command and is gated by external human confirmation.
type ProjectCreateTarget struct{ client *Client }

// NewProjectCreateTarget builds the target.
func NewProjectCreateTarget(client *Client) *ProjectCreateTarget {
	return &ProjectCreateTarget{client: client}
}

// Execute implements gateway.Target.
func (t *ProjectCreateTarget) Execute(ctx context.Context, envelope gateway.Envelope) (gateway.TargetResult, error) {
	if err := rejectUnknownFields(envelope.Payload, map[string]struct{}{"path": {}}); err != nil {
		return gateway.TargetResult{}, err
	}
	dirPath, err := stringField(envelope.Payload, "path", true, 1024)
	if err != nil {
		return gateway.TargetResult{}, err
	}
	result, err := t.client.do(ctx, "POST", "/api/v1/projects", map[string]string{"path": dirPath}, envelope)
	if err != nil {
		return gateway.TargetResult{}, err
	}
	project, _ := result["project"].(map[string]any)
	reference := "aios://project/created"
	if project != nil {
		if id, ok := project["id"].(string); ok {
			reference = "aios://project/" + url.PathEscape(id)
		}
	}
	return gateway.TargetResult{
		Reference: reference,
		Output: map[string]any{
			"source": "aios.workspace.project.create", "success": result["success"], "project": result["project"],
		},
	}, nil
}

// ProjectDeleteTarget removes a project registration. It does not delete the
// underlying directory. This is a high-impact command and is gated by
// external human confirmation.
type ProjectDeleteTarget struct{ client *Client }

// NewProjectDeleteTarget builds the target.
func NewProjectDeleteTarget(client *Client) *ProjectDeleteTarget {
	return &ProjectDeleteTarget{client: client}
}

// Execute implements gateway.Target.
func (t *ProjectDeleteTarget) Execute(ctx context.Context, envelope gateway.Envelope) (gateway.TargetResult, error) {
	if err := rejectUnknownFields(envelope.Payload, map[string]struct{}{"projectId": {}}); err != nil {
		return gateway.TargetResult{}, err
	}
	projectID, err := stringField(envelope.Payload, "projectId", true, 128)
	if err != nil {
		return gateway.TargetResult{}, err
	}
	path := "/api/v1/projects/" + url.PathEscape(projectID)
	result, err := t.client.do(ctx, "DELETE", path, nil, envelope)
	if err != nil {
		return gateway.TargetResult{}, err
	}
	return gateway.TargetResult{
		Reference: "aios://project/" + url.PathEscape(projectID) + "/deleted",
		Output: map[string]any{
			"source": "aios.workspace.project.delete", "success": result["success"], "projectId": projectID,
		},
	}, nil
}
