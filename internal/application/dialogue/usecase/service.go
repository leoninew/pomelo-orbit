package dialogueusecase

import (
	"context"
	"errors"

	dialoguedto "github.com/leoninew/pomelo-orbit/internal/application/dialogue/dto"
	"github.com/leoninew/pomelo-orbit/internal/application/dialogue/port"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type Service interface {
	ListConversations(context.Context, string, string) ([]dialoguedto.Conversation, error)
	Conversation(context.Context, string, string, string) (dialoguedto.ConversationDetail, error)
	CompleteTurnWithProgress(context.Context, string, string, dialoguedto.TurnInput, func(dialoguedto.StreamEvent)) (dialoguedto.TurnResult, error)
	DeleteConversation(context.Context, string, string, string) error
}

type service struct {
	llm               port.LLMClient
	mcpFactory        port.MCPClientFactory
	project           repository.ProjectReader
	dialogue          repository.DeploymentDialogueStore
	transaction       port.TransactionRunner
	maxToolCallRounds int
}

func New(project repository.ProjectReader, dialogue repository.DeploymentDialogueStore, transaction port.TransactionRunner, maxToolCallRounds int, llm port.LLMClient, mcpFactory port.MCPClientFactory) Service {
	return service{
		project:           project,
		dialogue:          dialogue,
		transaction:       transaction,
		maxToolCallRounds: maxToolCallRounds,
		llm:               llm,
		mcpFactory:        mcpFactory,
	}
}

func (s service) ensureProjectMembership(ctx context.Context, projectId, userId string) error {
	if projectId == "" {
		return apperror.New(apperror.KindValidation, "project_id is required")
	}
	if _, err := s.project.Project(ctx, projectId); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return apperror.New(apperror.KindNotFound, "Project "+projectId+" not found")
		}
		return apperror.Wrap(apperror.KindInternal, "Failed to load project", err)
	}
	member, err := s.project.IsProjectMember(ctx, projectId, userId)
	if err != nil {
		return apperror.Wrap(apperror.KindInternal, "Failed to check project member", err)
	}
	if !member {
		return apperror.New(apperror.KindForbidden, "Permission denied")
	}
	return nil
}
