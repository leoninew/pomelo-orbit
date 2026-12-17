package dialogueusecase

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	dialoguedto "github.com/leoninew/pomelo-orbit/internal/application/dialogue/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func (s service) ListConversations(ctx context.Context, userId, projectId string) ([]dialoguedto.Conversation, error) {
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return nil, err
	}
	items, err := s.dialogue.ListDeploymentDialogueConversations(ctx, projectId)
	if err != nil {
		return nil, apperror.Wrap(apperror.KindInternal, "Failed to list assistant conversations", err)
	}
	result := make([]dialoguedto.Conversation, 0, len(items))
	for _, item := range items {
		result = append(result, dialogueConversation(item))
	}
	return result, nil
}

func (s service) Conversation(ctx context.Context, userId, projectId, conversationId string) (dialoguedto.ConversationDetail, error) {
	conversation, err := s.loadConversationForUser(ctx, userId, projectId, conversationId)
	if err != nil {
		return dialoguedto.ConversationDetail{}, err
	}
	messages, err := s.dialogue.ListDeploymentDialogueMessages(ctx, projectId, conversation.Id)
	if err != nil {
		return dialoguedto.ConversationDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to load assistant messages", err)
	}
	result := dialoguedto.ConversationDetail{
		Conversation: dialogueConversation(conversation),
		Messages:     make([]dialoguedto.Message, 0, len(messages)),
	}
	for _, message := range messages {
		item := dialoguedto.Message{Role: message.Role, Content: message.Content, CreatedAt: message.CreatedAt}
		if message.ToolCallsJSON != "" {
			if err := json.Unmarshal([]byte(message.ToolCallsJSON), &item.ToolCalls); err != nil {
				return dialoguedto.ConversationDetail{}, apperror.Wrap(apperror.KindInternal, "Failed to decode assistant tool calls", err)
			}
		}
		result.Messages = append(result.Messages, item)
	}
	return result, nil
}

func (s service) DeleteConversation(ctx context.Context, userId, projectId, conversationId string) error {
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return err
	}
	if err := s.dialogue.DeleteDeploymentDialogueConversation(ctx, projectId, conversationId); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return apperror.New(apperror.KindNotFound, "Assistant conversation not found")
		}
		return apperror.Wrap(apperror.KindInternal, "Failed to delete assistant conversation", err)
	}
	return nil
}

func (s service) loadConversationForUser(ctx context.Context, userId, projectId, conversationId string) (model.DeploymentDialogueConversation, error) {
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return model.DeploymentDialogueConversation{}, err
	}
	conversation, err := s.dialogue.DeploymentDialogueConversation(ctx, projectId, conversationId)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.DeploymentDialogueConversation{}, apperror.New(apperror.KindNotFound, "Assistant conversation not found")
		}
		return model.DeploymentDialogueConversation{}, apperror.Wrap(apperror.KindInternal, "Failed to load assistant conversation", err)
	}
	return conversation, nil
}

func dialogueConversation(conversation model.DeploymentDialogueConversation) dialoguedto.Conversation {
	return dialoguedto.Conversation{
		Id:        conversation.Id,
		ProjectId: conversation.ProjectId,
		Title:     conversation.Title,
		CreatedAt: conversation.CreatedAt,
		UpdatedAt: conversation.UpdatedAt,
	}
}

func conversationTitle(content string) string {
	title := []rune(strings.TrimSpace(content))
	if len(title) > 80 {
		title = title[:80]
	}
	return string(title)
}
