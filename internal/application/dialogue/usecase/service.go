package dialogueusecase

import (
	"context"

	dialoguedto "github.com/leoninew/pomelo-orbit/internal/application/dialogue/dto"
	"github.com/leoninew/pomelo-orbit/internal/application/dialogue/port"
	"github.com/leoninew/pomelo-orbit/internal/application/projectaccess"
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
	return projectaccess.EnsureMember(ctx, s.project, projectId, userId)
}
