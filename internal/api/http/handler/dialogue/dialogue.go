package dialoguehandler

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/leoninew/pomelo-orbit/internal/api/http/requestid"
	"github.com/leoninew/pomelo-orbit/internal/api/http/transport"
	dialoguedto "github.com/leoninew/pomelo-orbit/internal/application/dialogue/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	assistantv1 "github.com/leoninew/pomelo-orbit/internal/gen/proto/orbit/v1/assistant"
)

const maxAssistantTurnBodyBytes = 2 << 20

func (h Handler) StreamTurn(c *gin.Context) {
	current, ok := h.authenticator.RequirePermission(c, "dialogue:write")
	if !ok {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxAssistantTurnBodyBytes)
	var req assistantv1.AssistantTurnReq
	if err := transport.DecodeJSON(c, &req); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, transport.ErrorResp{
				Code:      "payload_too_large",
				Error:     "Assistant request body is too large",
				RequestId: requestid.FromGinContext(c),
			})
			return
		}
		transport.WriteStatusError(c, http.StatusBadRequest, "Invalid JSON body")
		return
	}

	streamStarted := false
	startStream := func() {
		if streamStarted {
			return
		}
		streamStarted = true
		c.Header("Cache-Control", "no-cache")
		c.Header("Connection", "keep-alive")
		c.Header("X-Accel-Buffering", "no")
		c.Header("Content-Type", "text/event-stream; charset=utf-8")
		c.Status(http.StatusOK)
		c.Writer.Flush()
	}
	ctx := c.Request.Context()
	emit := func(event *assistantv1.AssistantStreamEvent) {
		if ctx.Err() != nil {
			return
		}
		startStream()
		if err := writeStreamEvent(c, event); err != nil && ctx.Err() == nil {
			h.logger.Error("write assistant stream event failed", "request_id", requestid.FromGinContext(c), "error", err)
		}
	}

	result, err := h.service.CompleteTurnWithProgress(ctx, current.User.Id, strings.TrimSpace(c.Request.URL.Query().Get("project_id")), dialogueTurnInput(&req), func(event dialoguedto.StreamEvent) {
		emit(dialogueStreamEvent(event))
	})
	if err != nil {
		if (errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)) && ctx.Err() != nil {
			return
		}
		if !streamStarted {
			transport.WriteError(c, err)
			return
		}
		classification := apperror.Classify(err)
		h.logger.Error("assistant stream failed", "request_id", requestid.FromGinContext(c), "code", classification.Code, "error", err)
		emit(&assistantv1.AssistantStreamEvent{
			Type:      "error",
			Message:   classification.Message,
			Code:      classification.Code,
			RequestId: requestid.FromGinContext(c),
		})
		return
	}

	emit(&assistantv1.AssistantStreamEvent{Type: "complete", Message: result.Message})
}

func (h Handler) ListConversations(c *gin.Context) {
	current, ok := h.authenticator.RequirePermission(c, "dialogue:read")
	if !ok {
		return
	}
	items, err := h.service.ListConversations(c.Request.Context(), current.User.Id, strings.TrimSpace(c.Request.URL.Query().Get("project_id")))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	result := make([]*assistantv1.AssistantConversation, 0, len(items))
	for _, item := range items {
		result = append(result, dialogueConversationResponse(item))
	}
	transport.WriteProtoJSON(c, http.StatusOK, &assistantv1.AssistantConversationListResp{Items: result})
}

func (h Handler) Conversation(c *gin.Context) {
	current, ok := h.authenticator.RequirePermission(c, "dialogue:read")
	if !ok {
		return
	}
	detail, err := h.service.Conversation(c.Request.Context(), current.User.Id, strings.TrimSpace(c.Request.URL.Query().Get("project_id")), strings.TrimSpace(c.Param("conversation_id")))
	if err != nil {
		transport.WriteError(c, err)
		return
	}
	messages := make([]*assistantv1.AssistantMessage, 0, len(detail.Messages))
	for _, message := range detail.Messages {
		messages = append(messages, dialogueMessageResponse(message))
	}
	transport.WriteProtoJSON(c, http.StatusOK, &assistantv1.AssistantConversationDetailResp{Conversation: dialogueConversationResponse(detail.Conversation), Messages: messages})
}

func (h Handler) DeleteConversation(c *gin.Context) {
	current, ok := h.authenticator.RequirePermission(c, "dialogue:write")
	if !ok {
		return
	}
	if err := h.service.DeleteConversation(c.Request.Context(), current.User.Id, strings.TrimSpace(c.Request.URL.Query().Get("project_id")), strings.TrimSpace(c.Param("conversation_id"))); err != nil {
		transport.WriteError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func writeStreamEvent(c *gin.Context, event *assistantv1.AssistantStreamEvent) error {
	encoded, err := transport.MarshalProtoJSON(event)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(c.Writer, "data: %s\n\n", encoded); err != nil {
		return err
	}
	c.Writer.Flush()
	return nil
}

func dialogueStreamEvent(event dialoguedto.StreamEvent) *assistantv1.AssistantStreamEvent {
	result := &assistantv1.AssistantStreamEvent{Type: event.Type, Delta: event.Delta}
	if event.ToolCall != nil {
		result.ToolCall = dialogueToolCallResponse(*event.ToolCall)
	}
	return result
}

func dialogueTurnInput(req *assistantv1.AssistantTurnReq) dialoguedto.TurnInput {
	result := dialoguedto.TurnInput{
		ConversationId: req.GetConversationId(),
		Messages:       make([]dialoguedto.Message, 0, len(req.Messages)),
		Toolsets:       req.Toolsets,
		ReadOnly:       req.ReadOnly,
	}
	for _, message := range req.Messages {
		if message != nil {
			result.Messages = append(result.Messages, dialoguedto.Message{Role: message.Role, Content: message.Content})
		}
	}
	return result
}

func dialogueToolCallResponse(call dialoguedto.ToolCall) *assistantv1.AssistantToolCall {
	return &assistantv1.AssistantToolCall{
		Name:          call.Name,
		ArgumentsJson: call.ArgumentsJSON,
		ResultJson:    call.ResultJSON,
		IsError:       call.IsError,
	}
}

func dialogueConversationResponse(conversation dialoguedto.Conversation) *assistantv1.AssistantConversation {
	return &assistantv1.AssistantConversation{
		Id:        conversation.Id,
		ProjectId: conversation.ProjectId,
		Title:     conversation.Title,
		CreatedAt: transport.FormatTime(conversation.CreatedAt),
		UpdatedAt: transport.FormatTime(conversation.UpdatedAt),
	}
}

func dialogueMessageResponse(message dialoguedto.Message) *assistantv1.AssistantMessage {
	toolCalls := make([]*assistantv1.AssistantToolCall, 0, len(message.ToolCalls))
	for _, call := range message.ToolCalls {
		toolCalls = append(toolCalls, dialogueToolCallResponse(call))
	}
	createdAt := transport.FormatTime(message.CreatedAt)
	return &assistantv1.AssistantMessage{Role: message.Role, Content: message.Content, CreatedAt: &createdAt, ToolCalls: toolCalls}
}
