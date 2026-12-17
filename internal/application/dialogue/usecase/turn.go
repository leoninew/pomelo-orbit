package dialogueusecase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	dialoguedto "github.com/leoninew/pomelo-orbit/internal/application/dialogue/dto"
	"github.com/leoninew/pomelo-orbit/internal/application/dialogue/port"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	idutil "github.com/leoninew/pomelo-orbit/internal/common/util"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

var conversationIdPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,26}$`)

type turnGuardError struct {
	err error
}

func (e turnGuardError) Error() string { return e.err.Error() }
func (e turnGuardError) Unwrap() error { return e.err }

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
	input.ConversationId = strings.TrimSpace(input.ConversationId)
	if input.ConversationId != "" && !conversationIdPattern.MatchString(input.ConversationId) {
		return dialoguedto.TurnResult{}, apperror.New(apperror.KindValidation, "Invalid conversation_id")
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
				if strings.TrimSpace(completion.Content) != "" {
					messages = append(messages, port.Message{Role: "assistant", Content: completion.Content})
				}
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
				toolResult, _ = json.Marshal(map[string]string{"error": sanitizeToolCallError(callErr)})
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
		if errors.Is(err, repository.ErrDuplicate) {
			return model.DeploymentDialogueConversation{}, apperror.New(apperror.KindConflict, "Assistant conversation already exists")
		}
		return model.DeploymentDialogueConversation{}, apperror.Wrap(apperror.KindInternal, "Failed to save assistant turn", err)
	}
	conversation.UpdatedAt = assistantMessage.CreatedAt
	return conversation, nil
}

func notifyProgress(progress func(dialoguedto.StreamEvent), event dialoguedto.StreamEvent) {
	if progress != nil {
		progress(event)
	}
}

func guardedToolCall(ctx context.Context, client port.MCPClient, execution *turnExecution, name string, arguments json.RawMessage) (json.RawMessage, bool, error) {
	if err := execution.before(name, arguments); err != nil {
		return nil, true, turnGuardError{err: err}
	}
	return client.CallTool(ctx, name, arguments)
}

func sanitizeToolCallError(err error) string {
	var guardErr turnGuardError
	if errors.As(err, &guardErr) {
		return guardErr.Error()
	}
	return apperror.Classify(err).Message
}

func partialTurnResult(result dialoguedto.TurnResult, cause error) (dialoguedto.TurnResult, error) {
	if len(result.ToolCalls) == 0 {
		return dialoguedto.TurnResult{}, cause
	}
	result.Message = "The AI assistant stopped before a final model response: " + apperror.Classify(cause).Message + ". Review the completed tool calls and their resource identifiers before continuing."
	return result, nil
}
