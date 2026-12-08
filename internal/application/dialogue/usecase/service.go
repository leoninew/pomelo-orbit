package dialogueusecase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	dialoguedto "github.com/leoninew/pomelo-orbit/internal/application/dialogue/dto"
	"github.com/leoninew/pomelo-orbit/internal/application/dialogue/port"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	idutil "github.com/leoninew/pomelo-orbit/internal/common/util"
	"github.com/leoninew/pomelo-orbit/internal/model"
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
	return service{project: project, dialogue: dialogue, transaction: transaction, maxToolCallRounds: maxToolCallRounds, llm: llm, mcpFactory: mcpFactory}
}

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
	result := dialoguedto.ConversationDetail{Conversation: dialogueConversation(conversation), Messages: make([]dialoguedto.Message, 0, len(messages))}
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
	conversation, err := s.loadConversationForUser(ctx, userId, projectId, conversationId)
	if err != nil {
		return err
	}
	if err := s.dialogue.DeleteDeploymentDialogueConversation(ctx, projectId, conversation.Id); err != nil {
		return apperror.Wrap(apperror.KindInternal, "Failed to delete assistant conversation", err)
	}
	return nil
}

func (s service) CompleteTurnWithProgress(ctx context.Context, userId, projectId string, input dialoguedto.TurnInput, progress func(dialoguedto.StreamEvent)) (dialoguedto.TurnResult, error) {
	userCreatedAt := time.Now().UTC()
	if err := ctx.Err(); err != nil {
		return dialoguedto.TurnResult{}, err
	}
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return dialoguedto.TurnResult{}, err
	}
	if len(input.Messages) == 0 {
		return dialoguedto.TurnResult{}, apperror.New(apperror.KindValidation, "at least one assistant message is required")
	}
	options := port.SessionOptions{ReadOnly: input.ReadOnly}
	for _, value := range input.Toolsets {
		toolset := strings.TrimSpace(value)
		switch toolset {
		case "core", "ci_config", "ci_run", "cd_config", "cd_deploy", "cd_ingress":
			options.Toolsets = append(options.Toolsets, toolset)
		default:
			return dialoguedto.TurnResult{}, apperror.New(apperror.KindValidation, fmt.Sprintf("unsupported assistant toolset %q", toolset))
		}
	}
	var conversation model.DeploymentDialogueConversation
	if input.ConversationId != "" {
		loaded, err := s.dialogue.DeploymentDialogueConversation(ctx, projectId, input.ConversationId)
		switch {
		case err == nil:
			conversation = loaded
		case errors.Is(err, repository.ErrNotFound):
			// A client-created Id lets the stream client continue the new conversation
			// without adding persistence data to the established SSE complete event.
			conversation.Id = input.ConversationId
		default:
			return dialoguedto.TurnResult{}, apperror.Wrap(apperror.KindInternal, "Failed to load assistant conversation", err)
		}
	}
	messages, err := dialogueMessages(input)
	if err != nil {
		return dialoguedto.TurnResult{}, err
	}
	if s.llm == nil || s.mcpFactory == nil || !s.llm.IsConfigured() {
		return dialoguedto.TurnResult{}, apperror.NewWithCode(
			apperror.KindUnavailable,
			"assistant_not_configured",
			"Assistant is not configured",
		)
	}

	mcpClient, err := s.mcpFactory.Connect(ctx, userId, projectId, options)
	if err != nil {
		return dialoguedto.TurnResult{}, apperror.Wrap(apperror.KindUnavailable, "Assistant MCP is unavailable", err)
	}
	defer func() { _ = mcpClient.Close() }()

	tools, err := mcpClient.ListTools(ctx)
	if err != nil {
		return dialoguedto.TurnResult{}, apperror.Wrap(apperror.KindUnavailable, "Assistant MCP is unavailable", err)
	}
	notifyProgress(progress, dialoguedto.StreamEvent{Type: dialoguedto.StreamEventReady})
	result := dialoguedto.TurnResult{}
	execution := newTurnExecution()
	for range s.maxToolCallRounds {
		if err := ctx.Err(); err != nil {
			return dialoguedto.TurnResult{}, err
		}
		completion, err := s.llm.CompleteStream(ctx, port.CompletionRequest{Messages: messages, Tools: tools}, func(delta string) {
			if delta != "" {
				notifyProgress(progress, dialoguedto.StreamEvent{Type: dialoguedto.StreamEventContentDelta, Delta: delta})
			}
		})
		if errors.Is(err, context.Canceled) {
			return dialoguedto.TurnResult{}, err
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return dialoguedto.TurnResult{}, ctxErr
		}
		if err != nil {
			return partialTurnResult(result, err)
		}
		if len(completion.ToolCalls) == 0 {
			if reminder := execution.waitReminder(); reminder != "" {
				messages = append(messages, port.Message{Role: "user", Content: reminder})
				continue
			}
			message := strings.TrimSpace(completion.Content)
			if message == "" {
				return partialTurnResult(result, apperror.New(apperror.KindUnavailable, "Assistant returned an empty response"))
			}
			result.Message = message
			conversation, err = s.persistTurn(ctx, userId, projectId, conversation, input.Messages[len(input.Messages)-1].Content, result, userCreatedAt)
			if err != nil {
				return dialoguedto.TurnResult{}, err
			}
			result.Conversation = dialogueConversation(conversation)
			return result, nil
		}

		messages = append(messages, port.Message{Role: "assistant", Content: completion.Content, ToolCalls: completion.ToolCalls})
		for _, call := range completion.ToolCalls {
			arguments := call.Arguments
			if len(arguments) == 0 {
				arguments = json.RawMessage(`{}`)
			}
			notifyProgress(progress, dialoguedto.StreamEvent{
				Type: dialoguedto.StreamEventToolCallStarted,
				ToolCall: &dialoguedto.ToolCall{
					Name:          call.Name,
					ArgumentsJSON: string(arguments),
				},
			})
			if err := ctx.Err(); err != nil {
				return dialoguedto.TurnResult{}, err
			}
			toolResult, isError, callErr := guardedToolCall(ctx, mcpClient, execution, call.Name, arguments)
			if ctxErr := ctx.Err(); ctxErr != nil {
				return dialoguedto.TurnResult{}, ctxErr
			}
			if callErr != nil {
				toolResult, _ = json.Marshal(map[string]string{"error": callErr.Error()})
				isError = true
			}
			toolCall := dialoguedto.ToolCall{
				Name:          call.Name,
				ArgumentsJSON: string(arguments),
				ResultJSON:    string(toolResult),
				IsError:       isError,
			}
			result.ToolCalls = append(result.ToolCalls, toolCall)
			execution.record(call.Name, arguments, toolResult, isError)
			notifyProgress(progress, dialoguedto.StreamEvent{
				Type:     dialoguedto.StreamEventToolCallCompleted,
				ToolCall: &toolCall,
			})
			messages = append(messages, port.Message{Role: "tool", Content: string(toolResult), ToolCallId: call.Id})
		}
	}

	if err := ctx.Err(); err != nil {
		return dialoguedto.TurnResult{}, err
	}
	return partialTurnResult(result, apperror.New(apperror.KindUnavailable, fmt.Sprintf("Assistant exceeded %d tool-call rounds", s.maxToolCallRounds)))
}

func (s service) persistTurn(ctx context.Context, userId, projectId string, conversation model.DeploymentDialogueConversation, userContent string, result dialoguedto.TurnResult, userCreatedAt time.Time) (model.DeploymentDialogueConversation, error) {
	now := time.Now().UTC()
	isNewConversation := conversation.ProjectId == ""
	userContent = strings.TrimSpace(userContent)
	var toolCallsJSON string
	if len(result.ToolCalls) > 0 {
		encoded, err := json.Marshal(result.ToolCalls)
		if err != nil {
			return model.DeploymentDialogueConversation{}, apperror.Wrap(apperror.KindInternal, "Failed to encode assistant tool calls", err)
		}
		toolCallsJSON = string(encoded)
	}
	if isNewConversation {
		if conversation.Id == "" {
			conversation.Id = idutil.NewId()
		}
		conversation = model.DeploymentDialogueConversation{
			Id: conversation.Id, ProjectId: projectId, CreatedByUserId: userId,
			Title: conversationTitle(userContent), CreatedAt: userCreatedAt, UpdatedAt: now.Add(time.Nanosecond),
		}
	}
	userMessage := model.DeploymentDialogueMessage{Id: idutil.NewId(), ConversationId: conversation.Id, Role: "user", Content: userContent, CreatedAt: userCreatedAt}
	assistantMessage := model.DeploymentDialogueMessage{Id: idutil.NewId(), ConversationId: conversation.Id, Role: "assistant", Content: result.Message, ToolCallsJSON: toolCallsJSON, CreatedAt: now.Add(time.Nanosecond)}
	if err := s.transaction.RunInTransaction(ctx, func(txCtx context.Context) error {
		if isNewConversation {
			if err := s.dialogue.CreateDeploymentDialogueConversation(txCtx, conversation); err != nil {
				return err
			}
		}
		if err := s.dialogue.CreateDeploymentDialogueMessage(txCtx, projectId, userMessage); err != nil {
			return err
		}
		if err := s.dialogue.CreateDeploymentDialogueMessage(txCtx, projectId, assistantMessage); err != nil {
			return err
		}
		if err := s.dialogue.TouchDeploymentDialogueConversation(txCtx, projectId, conversation.Id, assistantMessage.CreatedAt); err != nil {
			return err
		}
		return nil
	}); err != nil {
		return model.DeploymentDialogueConversation{}, apperror.Wrap(apperror.KindInternal, "Failed to save assistant turn", err)
	}
	conversation.UpdatedAt = assistantMessage.CreatedAt
	return conversation, nil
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

func dialogueConversation(conversation model.DeploymentDialogueConversation) dialoguedto.Conversation {
	return dialoguedto.Conversation{Id: conversation.Id, ProjectId: conversation.ProjectId, Title: conversation.Title, CreatedAt: conversation.CreatedAt, UpdatedAt: conversation.UpdatedAt}
}

func conversationTitle(content string) string {
	title := []rune(strings.TrimSpace(content))
	if len(title) > 80 {
		title = title[:80]
	}
	return string(title)
}

func notifyProgress(progress func(dialoguedto.StreamEvent), event dialoguedto.StreamEvent) {
	if progress != nil {
		progress(event)
	}
}

func dialogueMessages(input dialoguedto.TurnInput) ([]port.Message, error) {
	messages := []port.Message{{
		Role: "system",
		Content: `You are the Pomelo Orbit project-level CI+CD assistant. The tools are already scoped to the current Project. Do not pass project_id. Repositories, credential metadata, artifact registries, Pipeline templates, and Stage templates are shared globally. Application Pipelines, Pipeline Runs, Applications, Versions, Services, Deployments, Gateways, and Routes belong to the current Project.

Use the supplied MCP tools as the authoritative source of state and the only way to make changes. Inspect the relevant resource first, compare concrete fields against the user's requested state, then make the smallest necessary change and read back the result. Component collection writes replace the entire collection.

In this turn, trigger or retry a Pipeline at most once, and retry a source run at most once. Read the source run with orbit_get_pipeline_run before retrying to identify its Pipeline. For each new run, use orbit_wait_pipeline_run before the final answer. Report its run_id and terminal status, or report its current status and that the wait timed out. Never trigger or retry again because a wait timed out.

A successful CI build never authorizes orbit_deploy. When the user explicitly requests both build and deployment, verify CI success, identify the intended artifact and Version, then explicitly enter the CD preview and deployment workflow. For a CI-only request, report the run outcome without deploying.

After a Version Component write, call orbit_get_version for that Version. To change a Service's saved Version binding, use orbit_update_service_basic and preserve its instance key. Preview the intended Service configuration with orbit_preview_service before deploying a CI build or deploying after a Service write or creation. Call orbit_deploy at most once per Service in this turn. Call orbit_wait_deployment for each Deployment created by orbit_deploy before the final answer. Report completed operations, observed statuses, and concrete identifiers.`,
	}}
	for _, message := range input.Messages {
		role := strings.TrimSpace(message.Role)
		content := strings.TrimSpace(message.Content)
		if (role != "user" && role != "assistant") || content == "" {
			return nil, apperror.New(apperror.KindValidation, "messages must contain non-empty user or assistant entries")
		}
		messages = append(messages, port.Message{Role: role, Content: content})
	}
	if messages[len(messages)-1].Role != "user" {
		return nil, apperror.New(apperror.KindValidation, "the last assistant message must be from the user")
	}
	return messages, nil
}

func guardedToolCall(ctx context.Context, client port.MCPClient, execution *turnExecution, name string, arguments json.RawMessage) (json.RawMessage, bool, error) {
	if err := execution.before(name, arguments); err != nil {
		return nil, true, err
	}
	return client.CallTool(ctx, name, arguments)
}

func partialTurnResult(result dialoguedto.TurnResult, cause error) (dialoguedto.TurnResult, error) {
	if len(result.ToolCalls) == 0 {
		return dialoguedto.TurnResult{}, cause
	}
	result.Message = "The AI assistant stopped before a final model response: " + apperror.Classify(cause).Message + ". Review the completed tool calls and their resource identifiers before continuing."
	return result, nil
}
