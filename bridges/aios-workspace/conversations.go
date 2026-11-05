package aiosworkspace

import (
	"context"
	"net/url"

	"github.com/ai-development-kernel/ai-development-kernel/kernel/gateway"
)

// ConversationsListTarget reads the conversations of one project.
type ConversationsListTarget struct{ client *Client }

// NewConversationsListTarget builds the target.
func NewConversationsListTarget(client *Client) *ConversationsListTarget {
	return &ConversationsListTarget{client: client}
}

// Execute implements gateway.Target.
func (t *ConversationsListTarget) Execute(ctx context.Context, envelope gateway.Envelope) (gateway.TargetResult, error) {
	if err := rejectUnknownFields(envelope.Payload, map[string]struct{}{"projectId": {}}); err != nil {
		return gateway.TargetResult{}, err
	}
	projectID, err := stringField(envelope.Payload, "projectId", true, 128)
	if err != nil {
		return gateway.TargetResult{}, err
	}
	path := "/api/v1/projects/" + url.PathEscape(projectID) + "/conversations"
	result, err := t.client.do(ctx, "GET", path, nil, envelope)
	if err != nil {
		return gateway.TargetResult{}, err
	}
	return gateway.TargetResult{
		Reference: "aios://project/" + url.PathEscape(projectID) + "/conversations",
		Output: map[string]any{
			"source": "aios.workspace.conversations",
			"projectId": projectID,
			"conversations": result["conversations"],
			"sidebar": result["sidebar"],
		},
	}, nil
}

// ConversationCreateTarget opens a new conversation under a project. This is a
// mutating command and is gated by external human confirmation.
type ConversationCreateTarget struct{ client *Client }

// NewConversationCreateTarget builds the target.
func NewConversationCreateTarget(client *Client) *ConversationCreateTarget {
	return &ConversationCreateTarget{client: client}
}

// Execute implements gateway.Target.
func (t *ConversationCreateTarget) Execute(ctx context.Context, envelope gateway.Envelope) (gateway.TargetResult, error) {
	if err := rejectUnknownFields(envelope.Payload, map[string]struct{}{"projectId": {}, "title": {}}); err != nil {
		return gateway.TargetResult{}, err
	}
	projectID, err := stringField(envelope.Payload, "projectId", true, 128)
	if err != nil {
		return gateway.TargetResult{}, err
	}
	title, err := stringField(envelope.Payload, "title", false, 255)
	if err != nil {
		return gateway.TargetResult{}, err
	}
	if title == "" {
		title = "Kernel 治理会话"
	}
	path := "/api/v1/projects/" + url.PathEscape(projectID) + "/conversations"
	result, err := t.client.do(ctx, "POST", path, map[string]string{"title": title}, envelope)
	if err != nil {
		return gateway.TargetResult{}, err
	}
	conversation, _ := result["conversation"].(map[string]any)
	reference := "aios://conversation/created"
	if conversation != nil {
		if id, ok := conversation["id"].(string); ok {
			reference = "aios://conversation/" + url.PathEscape(id)
		}
	}
	return gateway.TargetResult{
		Reference: reference,
		Output: map[string]any{
			"source": "aios.workspace.conversation.create",
			"success": result["success"],
			"conversation": result["conversation"],
		},
	}, nil
}

// ConversationDeleteTarget removes one conversation. This is a high-impact
// command and is gated by external human confirmation.
type ConversationDeleteTarget struct{ client *Client }

// NewConversationDeleteTarget builds the target.
func NewConversationDeleteTarget(client *Client) *ConversationDeleteTarget {
	return &ConversationDeleteTarget{client: client}
}

// Execute implements gateway.Target.
func (t *ConversationDeleteTarget) Execute(ctx context.Context, envelope gateway.Envelope) (gateway.TargetResult, error) {
	if err := rejectUnknownFields(envelope.Payload, map[string]struct{}{"projectId": {}, "conversationId": {}}); err != nil {
		return gateway.TargetResult{}, err
	}
	projectID, err := stringField(envelope.Payload, "projectId", true, 128)
	if err != nil {
		return gateway.TargetResult{}, err
	}
	conversationID, err := stringField(envelope.Payload, "conversationId", true, 128)
	if err != nil {
		return gateway.TargetResult{}, err
	}
	path := "/api/v1/projects/" + url.PathEscape(projectID) + "/conversations/" + url.PathEscape(conversationID)
	result, err := t.client.do(ctx, "DELETE", path, nil, envelope)
	if err != nil {
		return gateway.TargetResult{}, err
	}
	return gateway.TargetResult{
		Reference: "aios://conversation/" + url.PathEscape(conversationID) + "/deleted",
		Output: map[string]any{
			"source": "aios.workspace.conversation.delete",
			"success": result["success"],
			"projectId": projectID,
			"conversationId": conversationID,
		},
	}, nil
}
