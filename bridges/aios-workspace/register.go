package aiosworkspace

import (
	"net/http"

	"github.com/ai-development-kernel/ai-development-kernel/kernel/gateway"
)

// Command identifiers governed by this bridge.
const (
	ProjectsListCommand          = "aios.workspace.projects.list"
	ProjectFilesListCommand      = "aios.workspace.project.files.list"
	ConversationsListCommand     = "aios.workspace.conversations.list"
	ProjectCreateCommand         = "aios.workspace.project.create"
	ConversationCreateCommand    = "aios.workspace.conversation.create"
	ProjectDeleteCommand         = "aios.workspace.project.delete"
	ConversationDeleteCommand    = "aios.workspace.conversation.delete"
)

// AdapterConfig is the built-in default adapter configuration. The AI-OS
// workspace surface is local and unauthenticated, so no credential is held;
// the base URL is injected from the process environment.
type AdapterConfig struct {
	BaseURL    string
	HTTPClient *http.Client
}

// RegisterTargets returns the command-ID to target map the gateway owns. The
// AI-OS workspace endpoints require no credential, so every command is
// registered. A missing endpoint is surfaced at execution time, not startup.
func RegisterTargets(config AdapterConfig) (map[string]gateway.Target, string, error) {
	client, err := NewClient(ClientConfig{BaseURL: config.BaseURL, HTTPClient: config.HTTPClient})
	if err != nil {
		return nil, "", err
	}
	return map[string]gateway.Target{
		ProjectsListCommand:       NewProjectsListTarget(client),
		ProjectFilesListCommand:   NewProjectFilesListTarget(client),
		ConversationsListCommand:  NewConversationsListTarget(client),
		ProjectCreateCommand:      NewProjectCreateTarget(client),
		ConversationCreateCommand: NewConversationCreateTarget(client),
		ProjectDeleteCommand:      NewProjectDeleteTarget(client),
		ConversationDeleteCommand: NewConversationDeleteTarget(client),
	}, "", nil
}
