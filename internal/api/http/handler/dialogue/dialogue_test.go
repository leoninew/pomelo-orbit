package dialoguehandler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/leoninew/pomelo-orbit/internal/api/http/routes"
	"github.com/leoninew/pomelo-orbit/internal/api/http/security"
	"github.com/leoninew/pomelo-orbit/internal/api/http/transport"
	authsvc "github.com/leoninew/pomelo-orbit/internal/application/auth/usecase"
	dialoguedto "github.com/leoninew/pomelo-orbit/internal/application/dialogue/dto"
	dialogueusecase "github.com/leoninew/pomelo-orbit/internal/application/dialogue/usecase"
	jwt "github.com/leoninew/pomelo-orbit/internal/auth/jwt"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/config"
	assistantv1 "github.com/leoninew/pomelo-orbit/internal/gen/proto/orbit/v1/assistant"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

const assistantStreamPath = "/api/assistant/turn/stream?project_id=project"
const assistantTurnBody = `{"conversation_id":"conversation","messages":[{"role":"user","content":"列出运行"}],"toolsets":["core","ci_run"],"read_only":true}`

func TestAssistantStreamContract(t *testing.T) {
	service := assistantService{stream: func(_ context.Context, actor, project string, input dialoguedto.TurnInput, emit func(dialoguedto.StreamEvent)) (dialoguedto.TurnResult, error) {
		if actor != "user" || project != "project" || input.ConversationId != "conversation" || !input.ReadOnly || !slices.Equal(input.Toolsets, []string{"core", "ci_run"}) || len(input.Messages) != 1 || input.Messages[0].Content != "列出运行" {
			t.Fatalf("actor/project = %q/%q, turn input = %#v", actor, project, input)
		}
		emit(dialoguedto.StreamEvent{Type: dialoguedto.StreamEventReady})
		emit(dialoguedto.StreamEvent{Type: dialoguedto.StreamEventContentDelta, Delta: "运行"})
		emit(dialoguedto.StreamEvent{Type: dialoguedto.StreamEventToolCallStarted, ToolCall: &dialoguedto.ToolCall{Name: "orbit_list_pipeline_runs", ArgumentsJSON: `{}`}})
		emit(dialoguedto.StreamEvent{Type: dialoguedto.StreamEventToolCallCompleted, ToolCall: &dialoguedto.ToolCall{Name: "orbit_list_pipeline_runs", ArgumentsJSON: `{}`, ResultJSON: `{"runs":[]}`}})
		return dialoguedto.TurnResult{Message: "运行列表为空。"}, nil
	}}
	router, token, _ := newAssistantHTTP(t, service, "dialogue:write")
	response := assistantRequest(t.Context(), router, token, http.MethodPost, assistantStreamPath, assistantTurnBody)
	if response.Code != http.StatusOK || !response.Flushed || !strings.HasPrefix(response.Header().Get("Content-Type"), "text/event-stream") {
		t.Fatalf("stream response = %d, %v, %s", response.Code, response.Header(), response.Body)
	}
	events := assistantEvents(t, response)
	if len(events) != 5 || events[0].Type != "ready" || events[1].Type != "content_delta" || events[1].Delta != "运行" || events[4].Type != "complete" || events[4].Message != "运行列表为空。" {
		t.Fatalf("SSE events = %v", events)
	}
	started, completed := events[2], events[3]
	if started.Type != "tool_call_started" || started.GetToolCall().GetName() != "orbit_list_pipeline_runs" || started.GetToolCall().GetArgumentsJson() != `{}` || started.GetToolCall().GetResultJson() != "" || completed.Type != "tool_call_completed" || completed.GetToolCall().GetName() != started.GetToolCall().GetName() || completed.GetToolCall().GetResultJson() != `{"runs":[]}` {
		t.Fatalf("tool events = %v, %v", started, completed)
	}
}

func TestAssistantConversationDetailIncludesToolCalls(t *testing.T) {
	createdAt := time.Date(2026, 12, 8, 5, 0, 0, 0, time.UTC)
	service := assistantService{detail: func(_ context.Context, actor, project, id string) (dialoguedto.ConversationDetail, error) {
		if actor != "user" || project != "project" || id != "conversation" {
			t.Fatalf("conversation scope = %q/%q/%q", actor, project, id)
		}
		return dialoguedto.ConversationDetail{
			Conversation: dialoguedto.Conversation{Id: id, ProjectId: project, Title: "运行详情", CreatedAt: createdAt, UpdatedAt: createdAt},
			Messages: []dialoguedto.Message{{Role: "assistant", Content: "查询失败。", CreatedAt: createdAt, ToolCalls: []dialoguedto.ToolCall{
				{Name: "orbit_get_pipeline_run", ArgumentsJSON: `{"run_id":"run"}`, ResultJSON: `{"error":"Not found"}`, IsError: true},
			}}},
		}, nil
	}}
	router, token, _ := newAssistantHTTP(t, service, "dialogue:read")
	response := assistantRequest(t.Context(), router, token, http.MethodGet, "/api/assistant/conversation/conversation?project_id=project", "")
	var detail assistantv1.AssistantConversationDetailResp
	if err := transport.UnmarshalProtoJSON(response.Body.Bytes(), &detail); err != nil || response.Code != http.StatusOK || detail.GetConversation().GetId() != "conversation" || len(detail.Messages) != 1 {
		t.Fatalf("detail response = %d, %s, %v", response.Code, response.Body, err)
	}
	message := detail.Messages[0]
	if message.GetCreatedAt() != "2026-12-08T05:00:00Z" || len(message.ToolCalls) != 1 {
		t.Fatalf("message = %v", message)
	}
	call := message.ToolCalls[0]
	if call.Name != "orbit_get_pipeline_run" || call.ArgumentsJson != `{"run_id":"run"}` || call.ResultJson != `{"error":"Not found"}` || !call.IsError {
		t.Fatalf("tool call = %v", call)
	}
}

func TestAssistantRejectsInvalidToolsetBeforeSSE(t *testing.T) {
	service := dialogueusecase.New(assistantProject{}, nil, nil, 0, nil, nil)
	router, token, _ := newAssistantHTTP(t, service, "dialogue:write")
	for _, test := range []struct {
		toolset string
		status  int
		code    string
	}{
		{toolset: "invalid", status: http.StatusBadRequest, code: "validation_failed"},
		{toolset: "core", status: http.StatusServiceUnavailable, code: "assistant_not_configured"},
	} {
		t.Run(test.toolset, func(t *testing.T) {
			body := `{"messages":[{"role":"user","content":"列出运行"}],"toolsets":["` + test.toolset + `"]}`
			response := assistantRequest(t.Context(), router, token, http.MethodPost, assistantStreamPath, body)
			var failure transport.ErrorResp
			if err := json.Unmarshal(response.Body.Bytes(), &failure); err != nil || response.Code != test.status || response.Flushed || failure.Code != test.code || failure.RequestId == "" {
				t.Fatalf("pre-stream error = %d, %s, %v", response.Code, response.Body, err)
			}
		})
	}
}

func TestAssistantStreamStopsQuietlyOnClientCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	service := assistantService{stream: func(ctx context.Context, _, _ string, _ dialoguedto.TurnInput, emit func(dialoguedto.StreamEvent)) (dialoguedto.TurnResult, error) {
		emit(dialoguedto.StreamEvent{Type: dialoguedto.StreamEventReady})
		cancel()
		emit(dialoguedto.StreamEvent{Type: dialoguedto.StreamEventContentDelta, Delta: "late event"})
		return dialoguedto.TurnResult{}, ctx.Err()
	}}
	router, token, logs := newAssistantHTTP(t, service, "dialogue:write")
	response := assistantRequest(ctx, router, token, http.MethodPost, assistantStreamPath, assistantTurnBody)
	if events := assistantEvents(t, response); len(events) != 1 || events[0].Type != "ready" || logs.Len() != 0 {
		t.Fatalf("canceled stream events = %v, logs = %s", events, logs)
	}
}

func TestAssistantStreamErrorIncludesRequestId(t *testing.T) {
	service := assistantService{stream: func(_ context.Context, _, _ string, _ dialoguedto.TurnInput, emit func(dialoguedto.StreamEvent)) (dialoguedto.TurnResult, error) {
		emit(dialoguedto.StreamEvent{Type: dialoguedto.StreamEventReady})
		return dialoguedto.TurnResult{}, errors.New("internal detail")
	}}
	router, token, _ := newAssistantHTTP(t, service, "dialogue:write")
	response := assistantRequest(t.Context(), router, token, http.MethodPost, assistantStreamPath, assistantTurnBody)
	events := assistantEvents(t, response)
	if len(events) != 2 || events[1].Type != "error" || events[1].Code != "internal_error" || events[1].RequestId == "" || events[1].RequestId != response.Header().Get("X-Request-Id") || strings.Contains(events[1].Message, "internal detail") {
		t.Fatalf("stream error events = %v", events)
	}
}

func TestAssistantListAndDeleteConversationTrimScope(t *testing.T) {
	createdAt := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	var deletedScope string
	service := assistantService{
		list: func(_ context.Context, actor, project string) ([]dialoguedto.Conversation, error) {
			if actor != "user" || project != "project" {
				t.Fatalf("list scope = %q/%q", actor, project)
			}
			return []dialoguedto.Conversation{{Id: "conv-1", ProjectId: project, Title: "Deploy", CreatedAt: createdAt, UpdatedAt: createdAt}}, nil
		},
		delete: func(_ context.Context, actor, project, id string) error {
			deletedScope = actor + "/" + project + "/" + id
			if id == "missing" {
				return apperror.New(apperror.KindNotFound, "Assistant conversation not found")
			}
			return nil
		},
	}

	readRouter, readToken, _ := newAssistantHTTP(t, service, "dialogue:read")
	resp := assistantRequest(t.Context(), readRouter, readToken, http.MethodGet, "/api/assistant/conversation?project_id=%20project%20", "")
	var listResp assistantv1.AssistantConversationListResp
	if resp.Code != http.StatusOK || transport.UnmarshalProtoJSON(resp.Body.Bytes(), &listResp) != nil || len(listResp.Items) != 1 || listResp.Items[0].Id != "conv-1" {
		t.Fatalf("list response = %d, %s", resp.Code, resp.Body.String())
	}

	writeRouter, writeToken, _ := newAssistantHTTP(t, service, "dialogue:write")
	resp = assistantRequest(t.Context(), writeRouter, writeToken, http.MethodDelete, "/api/assistant/conversation/%20conv-1%20?project_id=%20project%20", "")
	if resp.Code != http.StatusNoContent || deletedScope != "user/project/conv-1" {
		t.Fatalf("delete response = %d, scope = %q", resp.Code, deletedScope)
	}

	resp = assistantRequest(t.Context(), writeRouter, writeToken, http.MethodDelete, "/api/assistant/conversation/missing?project_id=project", "")
	if resp.Code != http.StatusNotFound {
		t.Fatalf("delete missing status = %d, want 404", resp.Code)
	}
}

func TestAssistantStreamValidationLimitsAndDeadlineQuietExit(t *testing.T) {
	t.Run("invalid JSON returns 400", func(t *testing.T) {
		router, token, _ := newAssistantHTTP(t, assistantService{}, "dialogue:write")
		resp := assistantRequest(t.Context(), router, token, http.MethodPost, assistantStreamPath, "{invalid")
		if resp.Code != http.StatusBadRequest {
			t.Fatalf("invalid json status = %d, want 400", resp.Code)
		}
	})

	t.Run("oversized body returns 413 payload_too_large", func(t *testing.T) {
		router, token, _ := newAssistantHTTP(t, assistantService{}, "dialogue:write")
		oversized := `{"messages":[{"role":"user","content":"` + strings.Repeat("a", (2<<20)+1024) + `"}]}`
		resp := assistantRequest(t.Context(), router, token, http.MethodPost, assistantStreamPath, oversized)
		var failure transport.ErrorResp
		if resp.Code != http.StatusRequestEntityTooLarge || json.Unmarshal(resp.Body.Bytes(), &failure) != nil || failure.Code != "payload_too_large" || failure.RequestId == "" {
			t.Fatalf("oversized response = %d, %s", resp.Code, resp.Body.String())
		}
	})

	t.Run("whitespace project_id trimmed to empty and rejected with 400", func(t *testing.T) {
		svc := dialogueusecase.New(assistantProject{}, nil, nil, 0, nil, nil)
		router, token, _ := newAssistantHTTP(t, svc, "dialogue:write")
		resp := assistantRequest(t.Context(), router, token, http.MethodPost, "/api/assistant/turn/stream?project_id=%20%20", assistantTurnBody)
		if resp.Code != http.StatusBadRequest {
			t.Fatalf("whitespace project_id status = %d, want 400, body = %s", resp.Code, resp.Body.String())
		}
	})

	t.Run("partialTurnResult emits complete frame", func(t *testing.T) {
		svc := assistantService{stream: func(_ context.Context, _, _ string, _ dialoguedto.TurnInput, emit func(dialoguedto.StreamEvent)) (dialoguedto.TurnResult, error) {
			emit(dialoguedto.StreamEvent{Type: dialoguedto.StreamEventReady})
			emit(dialoguedto.StreamEvent{Type: dialoguedto.StreamEventToolCallCompleted, ToolCall: &dialoguedto.ToolCall{Name: "orbit_deploy", ArgumentsJSON: `{}`, ResultJSON: `{"ok":true}`}})
			return dialoguedto.TurnResult{Message: "The AI assistant stopped before a final model response: Service unavailable."}, nil
		}}
		router, token, _ := newAssistantHTTP(t, svc, "dialogue:write")
		resp := assistantRequest(t.Context(), router, token, http.MethodPost, assistantStreamPath, assistantTurnBody)
		events := assistantEvents(t, resp)
		if len(events) != 3 || events[2].Type != "complete" || !strings.Contains(events[2].Message, "stopped before a final model response") {
			t.Fatalf("partial result SSE events = %v", events)
		}
	})

	t.Run("caller deadline exceeded stops quietly without error log", func(t *testing.T) {
		ctx, cancel := context.WithDeadline(t.Context(), time.Now().Add(time.Hour))
		defer cancel()
		deadlineCtx, deadlineCancel := context.WithTimeout(ctx, 10*time.Millisecond)
		defer deadlineCancel()
		svc := assistantService{stream: func(callCtx context.Context, _, _ string, _ dialoguedto.TurnInput, emit func(dialoguedto.StreamEvent)) (dialoguedto.TurnResult, error) {
			emit(dialoguedto.StreamEvent{Type: dialoguedto.StreamEventReady})
			<-callCtx.Done()
			return dialoguedto.TurnResult{}, callCtx.Err()
		}}
		router, token, logs := newAssistantHTTP(t, svc, "dialogue:write")
		resp := assistantRequest(deadlineCtx, router, token, http.MethodPost, assistantStreamPath, assistantTurnBody)
		if events := assistantEvents(t, resp); len(events) != 1 || events[0].Type != "ready" || logs.Len() != 0 {
			t.Fatalf("deadline stream events = %v, logs = %s", events, logs.String())
		}
	})
}

type assistantService struct {
	dialogueusecase.Service
	list   func(context.Context, string, string) ([]dialoguedto.Conversation, error)
	stream func(context.Context, string, string, dialoguedto.TurnInput, func(dialoguedto.StreamEvent)) (dialoguedto.TurnResult, error)
	detail func(context.Context, string, string, string) (dialoguedto.ConversationDetail, error)
	delete func(context.Context, string, string, string) error
}

func (s assistantService) ListConversations(ctx context.Context, actor, project string) ([]dialoguedto.Conversation, error) {
	return s.list(ctx, actor, project)
}

func (s assistantService) CompleteTurnWithProgress(ctx context.Context, actor, project string, input dialoguedto.TurnInput, emit func(dialoguedto.StreamEvent)) (dialoguedto.TurnResult, error) {
	return s.stream(ctx, actor, project, input, emit)
}

func (s assistantService) Conversation(ctx context.Context, actor, project, id string) (dialoguedto.ConversationDetail, error) {
	return s.detail(ctx, actor, project, id)
}

func (s assistantService) DeleteConversation(ctx context.Context, actor, project, id string) error {
	return s.delete(ctx, actor, project, id)
}

type assistantProject struct{ repository.ProjectReader }

func (assistantProject) Project(_ context.Context, id string) (model.Project, error) {
	return model.Project{Id: id}, nil
}

func (assistantProject) IsProjectMember(context.Context, string, string) (bool, error) {
	return true, nil
}

func TestAssistantRoutesRequireReadOrWritePermission(t *testing.T) {
	const conversation = "/api/assistant/conversation"
	for _, test := range []struct{ method, path, permission string }{
		{http.MethodGet, conversation, "dialogue:write"},
		{http.MethodGet, conversation + "/conversation", "dialogue:write"},
		{http.MethodDelete, conversation + "/conversation", "dialogue:read"},
		{http.MethodPost, assistantStreamPath, "dialogue:read"},
	} {
		t.Run(test.method+" "+test.path, func(t *testing.T) {
			router, token, _ := newAssistantHTTP(t, nil, test.permission)
			response := assistantRequest(t.Context(), router, token, test.method, test.path, assistantTurnBody)
			var failure transport.ErrorResp
			if err := json.Unmarshal(response.Body.Bytes(), &failure); err != nil || response.Code != http.StatusForbidden || failure.Code != "forbidden" || response.Flushed {
				t.Fatalf("permission response = %d, %s, %v", response.Code, response.Body, err)
			}
		})
	}
}

type assistantAuthStore struct {
	repository.UserStore
	permission string
}

func (assistantAuthStore) UserById(context.Context, string) (model.User, error) {
	return model.User{Id: "user", Status: "enabled"}, nil
}

func (assistantAuthStore) UserRoles(context.Context, string) ([]string, error) {
	return nil, nil
}

func (s assistantAuthStore) UserPermissions(context.Context, string) ([]string, error) {
	return []string{s.permission}, nil
}

func newAssistantHTTP(t *testing.T, service dialogueusecase.Service, permission string) (http.Handler, string, *bytes.Buffer) {
	t.Helper()
	logs := new(bytes.Buffer)
	logger := slog.New(slog.NewTextHandler(logs, nil))
	tokens := jwt.NewTokenService("assistant-route-test")
	token, err := tokens.Sign("user", "user")
	if err != nil {
		t.Fatal(err)
	}
	authenticator := security.New(logger, authsvc.New(assistantAuthStore{permission: permission}, nil, tokens, logger, ""))
	router := routes.New(config.Config{}, logger, routes.Dependencies{Authenticator: authenticator, DialogueService: service}, func(*gin.Engine) {})
	return router.Handler(), token, logs
}

func assistantRequest(ctx context.Context, router http.Handler, token, method, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequestWithContext(ctx, method, path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

func assistantEvents(t *testing.T, response *httptest.ResponseRecorder) []*assistantv1.AssistantStreamEvent {
	t.Helper()
	var events []*assistantv1.AssistantStreamEvent
	for _, frame := range strings.Split(strings.TrimSpace(response.Body.String()), "\n\n") {
		payload, ok := strings.CutPrefix(frame, "data: ")
		if !ok {
			t.Fatalf("invalid SSE frame %q", frame)
		}
		event := new(assistantv1.AssistantStreamEvent)
		if err := transport.UnmarshalProtoJSON([]byte(payload), event); err != nil {
			t.Fatal(err)
		}
		events = append(events, event)
	}
	return events
}
