package dialogueusecase

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	dialoguedto "github.com/leoninew/pomelo-orbit/internal/application/dialogue/dto"
	"github.com/leoninew/pomelo-orbit/internal/application/dialogue/port"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func TestCompleteTurnRunsMCPToolCallsUntilAssistantReply(t *testing.T) {
	mcp := &fakeMCPClient{tools: []port.ToolDefinition{{Name: "orbit_list_applications", InputSchema: json.RawMessage(`{"type":"object"}`)}}}
	factory := &fakeMCPFactory{client: mcp}
	store := newFakeDialogueStore()
	llm := &fakeLLM{configured: true, responses: []port.CompletionResponse{
		{ToolCalls: []port.ToolCall{{Id: "call-1", Name: "orbit_list_applications", Arguments: json.RawMessage(`{"project_id":"project-1"}`)}}},
		{Content: "项目中有两个应用。"},
	}}
	service := New(fakeDialogueProject{}, store, fakeDialogueTransaction{}, 32, llm, factory)

	result, err := service.CompleteTurnWithProgress(t.Context(), "user-1", "project-1", dialoguedto.TurnInput{
		Messages: []dialoguedto.Message{{Role: "user", Content: "列出应用"}},
	}, nil)
	if err != nil {
		t.Fatalf("turn error = %v", err)
	}
	if result.Message != "项目中有两个应用。" {
		t.Fatalf("Message = %q", result.Message)
	}
	if result.Conversation.Id == "" || result.Conversation.Title != "列出应用" {
		t.Fatalf("Conversation = %#v", result.Conversation)
	}
	if len(result.ToolCalls) != 1 || result.ToolCalls[0].Name != "orbit_list_applications" {
		t.Fatalf("ToolCalls = %#v", result.ToolCalls)
	}
	if factory.actorUserId != "user-1" {
		t.Fatalf("actor user Id = %q", factory.actorUserId)
	}
	if len(mcp.calls) != 1 || mcp.calls[0].name != "orbit_list_applications" {
		t.Fatalf("MCP calls = %#v", mcp.calls)
	}
	if len(llm.requests) != 2 || len(llm.requests[1].Messages) != 4 {
		t.Fatalf("LLM requests = %#v", llm.requests)
	}
	persisted := store.messages[result.Conversation.Id]
	if len(persisted) != 2 || persisted[0].Role != "user" || persisted[0].Content != "列出应用" || persisted[1].Role != "assistant" || persisted[1].Content != result.Message {
		t.Fatalf("persisted messages = %#v", persisted)
	}
	if persisted[0].CreatedAt.IsZero() || persisted[0].CreatedAt.After(llm.firstCompletionAt) || !persisted[1].CreatedAt.After(persisted[0].CreatedAt) {
		t.Fatalf("message timestamps = %v, %v; model first called at %v", persisted[0].CreatedAt, persisted[1].CreatedAt, llm.firstCompletionAt)
	}
	var calls []dialoguedto.ToolCall
	if persisted[0].ToolCallsJSON != "" || json.Unmarshal([]byte(persisted[1].ToolCallsJSON), &calls) != nil || !slices.Equal(calls, result.ToolCalls) {
		t.Fatalf("persisted tool calls = %#v", persisted)
	}
	detail, err := service.Conversation(t.Context(), "user-1", "project-1", result.Conversation.Id)
	if err != nil || len(detail.Messages) != 2 || !slices.Equal(detail.Messages[1].ToolCalls, result.ToolCalls) {
		t.Fatalf("Conversation() = %#v, %v", detail, err)
	}
}

func TestCompleteTurnDoesNotPersistWithoutFinalAssistantReply(t *testing.T) {
	store := newFakeDialogueStore()
	mcp := &fakeMCPClient{tools: []port.ToolDefinition{{Name: "orbit_list_applications"}}}
	service := New(
		fakeDialogueProject{},
		store,
		fakeDialogueTransaction{},
		32,
		&fakeLLM{configured: true, responses: []port.CompletionResponse{
			{ToolCalls: []port.ToolCall{{Id: "call-1", Name: "orbit_list_applications", Arguments: json.RawMessage(`{}`)}}},
		}},
		&fakeMCPFactory{client: mcp},
	)

	result, err := service.CompleteTurnWithProgress(t.Context(), "user-1", "project-1", dialoguedto.TurnInput{
		Messages: []dialoguedto.Message{{Role: "user", Content: "列出应用"}},
	}, nil)
	if err != nil {
		t.Fatalf("turn error = %v", err)
	}
	if result.Conversation.Id != "" {
		t.Fatalf("Conversation = %#v, want no persisted conversation", result.Conversation)
	}
	if len(store.conversations) != 0 || len(store.messages) != 0 {
		t.Fatalf("store = %#v, want no persistence", store)
	}
}

func TestCompleteTurnCreatesConversationWithClientConversationId(t *testing.T) {
	store := newFakeDialogueStore()
	service := New(
		fakeDialogueProject{},
		store,
		fakeDialogueTransaction{},
		32,
		&fakeLLM{configured: true, responses: []port.CompletionResponse{{Content: "回答"}}},
		&fakeMCPFactory{client: &fakeMCPClient{}},
	)

	result, err := service.CompleteTurnWithProgress(t.Context(), "user-1", "project-1", dialoguedto.TurnInput{
		ConversationId: "  client-created-conv-01  ",
		Messages:       []dialoguedto.Message{{Role: "user", Content: "问题"}},
	}, nil)
	if err != nil {
		t.Fatalf("turn error = %v", err)
	}
	if result.Conversation.Id != "client-created-conv-01" {
		t.Fatalf("Conversation = %#v", result.Conversation)
	}
	if _, ok := store.conversations[result.Conversation.Id]; !ok {
		t.Fatalf("store = %#v", store.conversations)
	}
	if persisted := store.messages[result.Conversation.Id]; len(persisted) != 2 || persisted[1].ToolCallsJSON != "" {
		t.Fatalf("persisted messages without tool calls = %#v", persisted)
	}
}

func TestCompleteTurnAppendsToExistingConversationAfterFinalAssistantReply(t *testing.T) {
	store := newFakeDialogueStore()
	conversation := model.DeploymentDialogueConversation{
		Id: "conversation-1", ProjectId: "project-1", CreatedByUserId: "user-1", Title: "旧问题",
		CreatedAt: time.Date(2026, 8, 15, 10, 0, 0, 0, time.UTC), UpdatedAt: time.Date(2026, 8, 15, 10, 0, 0, 0, time.UTC),
	}
	store.conversations[conversation.Id] = conversation
	store.messages[conversation.Id] = []model.DeploymentDialogueMessage{
		{Id: "message-1", ConversationId: conversation.Id, Role: "user", Content: "旧问题", CreatedAt: conversation.CreatedAt},
		{Id: "message-2", ConversationId: conversation.Id, Role: "assistant", Content: "旧回答", CreatedAt: conversation.CreatedAt.Add(time.Nanosecond)},
	}
	service := New(
		fakeDialogueProject{},
		store,
		fakeDialogueTransaction{},
		32,
		&fakeLLM{configured: true, responses: []port.CompletionResponse{{Content: "新回答"}}},
		&fakeMCPFactory{client: &fakeMCPClient{}},
	)

	result, err := service.CompleteTurnWithProgress(t.Context(), "user-1", "project-1", dialoguedto.TurnInput{
		ConversationId: conversation.Id,
		Messages: []dialoguedto.Message{
			{Role: "user", Content: "旧问题"},
			{Role: "assistant", Content: "旧回答"},
			{Role: "user", Content: "新问题"},
		},
	}, nil)
	if err != nil {
		t.Fatalf("turn error = %v", err)
	}
	if result.Conversation.Id != conversation.Id || len(store.conversations) != 1 {
		t.Fatalf("conversations = %#v", store.conversations)
	}
	persisted := store.messages[conversation.Id]
	if len(persisted) != 4 || persisted[2].Content != "新问题" || persisted[3].Content != "新回答" {
		t.Fatalf("persisted messages = %#v", persisted)
	}
}

func TestConversationHistoryCanBeReadAndDeleted(t *testing.T) {
	store := newFakeDialogueStore()
	sentAt := time.Date(2026, 10, 31, 2, 20, 0, 0, time.UTC)
	repliedAt := sentAt.Add(45 * time.Second)
	conversation := model.DeploymentDialogueConversation{Id: "conversation-1", ProjectId: "project-1", Title: "问题"}
	store.conversations[conversation.Id] = conversation
	store.messages[conversation.Id] = []model.DeploymentDialogueMessage{
		{Id: "message-1", ConversationId: conversation.Id, Role: "user", Content: "问题", CreatedAt: sentAt},
		{Id: "message-2", ConversationId: conversation.Id, Role: "assistant", Content: "回答", CreatedAt: repliedAt},
	}
	service := New(fakeDialogueProject{}, store, fakeDialogueTransaction{}, 32, &fakeLLM{}, &fakeMCPFactory{})

	items, err := service.ListConversations(context.Background(), "user-1", "project-1")
	if err != nil || len(items) != 1 || items[0].Id != conversation.Id {
		t.Fatalf("ListConversations() = %#v, %v", items, err)
	}
	detail, err := service.Conversation(context.Background(), "user-1", "project-1", conversation.Id)
	if err != nil || len(detail.Messages) != 2 || detail.Messages[0].Content != "问题" || detail.Messages[1].Content != "回答" {
		t.Fatalf("Conversation() = %#v, %v", detail, err)
	}
	if !detail.Messages[0].CreatedAt.Equal(sentAt) || !detail.Messages[1].CreatedAt.Equal(repliedAt) {
		t.Fatalf("history timestamps = %v, %v", detail.Messages[0].CreatedAt, detail.Messages[1].CreatedAt)
	}
	if err := service.DeleteConversation(context.Background(), "user-1", "project-1", conversation.Id); err != nil {
		t.Fatalf("DeleteConversation() error = %v", err)
	}
	if len(store.conversations) != 0 || len(store.messages) != 0 {
		t.Fatalf("store = %#v, want empty", store)
	}
}

func TestCompleteTurnWithProgressReportsToolLifecycle(t *testing.T) {
	mcp := &fakeMCPClient{tools: []port.ToolDefinition{{Name: "orbit_list_applications", InputSchema: json.RawMessage(`{"type":"object"}`)}}}
	llm := &fakeLLM{configured: true, responses: []port.CompletionResponse{
		{ToolCalls: []port.ToolCall{{Id: "call-1", Name: "orbit_list_applications", Arguments: json.RawMessage(`{"project_id":"project-1"}`)}}},
		{Content: "项目中有两个应用。"},
	}}
	factory := &fakeMCPFactory{client: mcp}
	service := newDialogueService(llm, factory)
	var events []dialoguedto.StreamEvent

	_, err := service.CompleteTurnWithProgress(context.Background(), "user-1", "project-1", dialoguedto.TurnInput{
		Messages: []dialoguedto.Message{{Role: "user", Content: "列出应用"}},
		Toolsets: []string{" core ", "ci_run"},
		ReadOnly: true,
	}, func(event dialoguedto.StreamEvent) {
		events = append(events, event)
	})
	if err != nil {
		t.Fatalf("CompleteTurnWithProgress() error = %v", err)
	}
	if !factory.options.ReadOnly || !slices.Equal(factory.options.Toolsets, []string{"core", "ci_run"}) {
		t.Fatalf("MCP session options = %#v", factory.options)
	}
	if len(events) != 4 {
		t.Fatalf("progress events = %#v", events)
	}
	if events[0].Type != dialoguedto.StreamEventReady {
		t.Fatalf("first event = %#v", events[0])
	}
	if events[1].Type != dialoguedto.StreamEventToolCallStarted || events[1].ToolCall == nil || events[1].ToolCall.Name != "orbit_list_applications" {
		t.Fatalf("tool started event = %#v", events[1])
	}
	if events[2].Type != dialoguedto.StreamEventToolCallCompleted || events[2].ToolCall == nil || events[2].ToolCall.ResultJSON == "" {
		t.Fatalf("tool completed event = %#v", events[2])
	}
	if events[3].Type != dialoguedto.StreamEventContentDelta || events[3].Delta != "项目中有两个应用。" {
		t.Fatalf("content delta event = %#v", events[3])
	}
}

func TestCompleteTurnRejectsInvalidToolsetsBeforeMCPConnect(t *testing.T) {
	for _, toolset := range []string{"unknown", " "} {
		factory := &fakeMCPFactory{client: &fakeMCPClient{}}
		service := newDialogueService(&fakeLLM{configured: true}, factory)
		_, err := service.CompleteTurnWithProgress(t.Context(), "user-1", "project-1", dialoguedto.TurnInput{
			Messages: []dialoguedto.Message{{Role: "user", Content: "列出应用"}},
			Toolsets: []string{"core", toolset},
		}, nil)
		if !apperror.IsKind(err, apperror.KindValidation) || factory.actorUserId != "" {
			t.Fatalf("toolset %q returned %v and connected with %q", toolset, err, factory.actorUserId)
		}
	}
}

func TestCompleteTurnCancellationAfterToolCallDoesNotPersist(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	store := newFakeDialogueStore()
	mcp := &fakeMCPClient{}
	llm := &fakeLLM{configured: true, responses: []port.CompletionResponse{
		{ToolCalls: []port.ToolCall{{Id: "list", Name: "orbit_list_applications"}}},
		{Content: "部分回答"},
	}}
	service := New(fakeDialogueProject{}, store, fakeDialogueTransaction{}, 32, llm, &fakeMCPFactory{client: mcp})
	result, err := service.CompleteTurnWithProgress(ctx, "user-1", "project-1", dialoguedto.TurnInput{
		Messages: []dialoguedto.Message{{Role: "user", Content: "列出应用"}},
	}, func(event dialoguedto.StreamEvent) {
		if event.Type == dialoguedto.StreamEventContentDelta {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) || len(mcp.calls) != 1 || result.Message != "" || len(store.conversations) != 0 || len(store.messages) != 0 {
		t.Fatalf("canceled turn = %#v, %v; calls = %#v; store = %#v", result, err, mcp.calls, store)
	}
}

func TestCompleteTurnRequiresUserAsLastMessage(t *testing.T) {
	service := newDialogueService(&fakeLLM{}, &fakeMCPFactory{client: &fakeMCPClient{}})
	_, err := service.CompleteTurnWithProgress(t.Context(), "user-1", "project-1", dialoguedto.TurnInput{
		Messages: []dialoguedto.Message{{Role: "assistant", Content: "hello"}},
	}, nil)
	if err == nil {
		t.Fatal("turn error = nil, want validation error")
	}
}

func TestCompleteTurnReturnsConfigurationPromptBeforeMCPConnect(t *testing.T) {
	factory := &fakeMCPFactory{client: &fakeMCPClient{}}
	service := newDialogueService(&fakeLLM{}, factory)

	_, err := service.CompleteTurnWithProgress(t.Context(), "user-1", "project-1", dialoguedto.TurnInput{
		Messages: []dialoguedto.Message{{Role: "user", Content: "列出应用"}},
	}, nil)
	if err == nil {
		t.Fatal("turn error = nil, want unavailable error")
	}
	appErr, ok := apperror.As(err)
	if !ok || appErr.Kind != apperror.KindUnavailable || appErr.Code != "assistant_not_configured" {
		t.Fatalf("error = %#v", err)
	}
	if factory.actorUserId != "" {
		t.Fatalf("MCP Connect() was called with actor user Id %q", factory.actorUserId)
	}
}

func TestCompleteTurnRequiresVersionReadBeforeDeploy(t *testing.T) {
	mcp := &fakeMCPClient{tools: []port.ToolDefinition{{Name: "orbit_update_version_component_mounts"}, {Name: "orbit_get_version"}, {Name: "orbit_deploy"}}}
	llm := &fakeLLM{configured: true, responses: []port.CompletionResponse{
		{ToolCalls: []port.ToolCall{{Id: "write", Name: "orbit_update_version_component_mounts", Arguments: json.RawMessage(`{"version_id":"version-1","component_id":"component-1","mounts":[]}`)}}},
		{ToolCalls: []port.ToolCall{{Id: "early-deploy", Name: "orbit_deploy", Arguments: json.RawMessage(`{"service_id":"service-1"}`)}}},
		{ToolCalls: []port.ToolCall{{Id: "read", Name: "orbit_get_version", Arguments: json.RawMessage(`{"version_id":"version-1"}`)}}},
		{ToolCalls: []port.ToolCall{{Id: "deploy", Name: "orbit_deploy", Arguments: json.RawMessage(`{"service_id":"service-1"}`)}}},
		{Content: "已完成。"},
	}}

	result, err := newDialogueService(llm, &fakeMCPFactory{client: mcp}).CompleteTurnWithProgress(t.Context(), "user-1", "project-1", dialoguedto.TurnInput{Messages: []dialoguedto.Message{{Role: "user", Content: "更新并部署"}}}, nil)
	if err != nil {
		t.Fatalf("turn error = %v", err)
	}
	if len(result.ToolCalls) != 4 || !result.ToolCalls[1].IsError {
		t.Fatalf("ToolCalls = %#v", result.ToolCalls)
	}
	if !strings.Contains(result.ToolCalls[1].ResultJSON, "orbit_get_version") {
		t.Fatalf("guard result = %s", result.ToolCalls[1].ResultJSON)
	}
	if len(mcp.calls) != 3 || mcp.calls[0].name != "orbit_update_version_component_mounts" || mcp.calls[1].name != "orbit_get_version" || mcp.calls[2].name != "orbit_deploy" {
		t.Fatalf("MCP calls = %#v", mcp.calls)
	}
}

func TestCompleteTurnRejectsDuplicateDeploymentForService(t *testing.T) {
	mcp := &fakeMCPClient{tools: []port.ToolDefinition{{Name: "orbit_deploy"}}}
	llm := &fakeLLM{configured: true, responses: []port.CompletionResponse{
		{ToolCalls: []port.ToolCall{{Id: "first", Name: "orbit_deploy", Arguments: json.RawMessage(`{"service_id":"service-1"}`)}}},
		{ToolCalls: []port.ToolCall{{Id: "second", Name: "orbit_deploy", Arguments: json.RawMessage(`{"service_id":"service-1"}`)}}},
		{Content: "已提交一次部署。"},
	}}

	result, err := newDialogueService(llm, &fakeMCPFactory{client: mcp}).CompleteTurnWithProgress(t.Context(), "user-1", "project-1", dialoguedto.TurnInput{Messages: []dialoguedto.Message{{Role: "user", Content: "部署"}}}, nil)
	if err != nil {
		t.Fatalf("turn error = %v", err)
	}
	if len(result.ToolCalls) != 2 || !result.ToolCalls[1].IsError {
		t.Fatalf("ToolCalls = %#v", result.ToolCalls)
	}
	if len(mcp.calls) != 1 || mcp.calls[0].name != "orbit_deploy" {
		t.Fatalf("MCP calls = %#v", mcp.calls)
	}
}

func TestCompleteTurnRequiresPipelineAndDeploymentWaitsBeforeFinalReply(t *testing.T) {
	mcp := &fakeMCPClient{results: map[string]json.RawMessage{
		"orbit_retry_pipeline_run": json.RawMessage(`{"resource_ids":{"source_run_id":"source-1","run_id":"run-2","pipeline_id":"pipeline-1"}}`),
		"orbit_wait_pipeline_run":  json.RawMessage(`{"run_id":"run-2","status":"running","timed_out":true}`),
		"orbit_deploy":             json.RawMessage(`{"resource_ids":{"service_id":"service-1","deployment_id":"deployment-1"}}`),
		"orbit_wait_deployment":    json.RawMessage(`{"deployment_id":"deployment-1","status":"succeeded","timed_out":false}`),
	}}
	call := func(id, name, arguments string) port.ToolCall {
		return port.ToolCall{Id: id, Name: name, Arguments: json.RawMessage(arguments)}
	}
	const finalReply = "运行 run-2 等待超时，目前仍在运行。部署 deployment-1 已成功。"
	llm := &fakeLLM{configured: true, responses: []port.CompletionResponse{
		{ToolCalls: []port.ToolCall{
			call("retry", "orbit_retry_pipeline_run", `{"run_id":"source-1"}`),
			call("update", "orbit_update_service_basic", `{"service_id":"service-1"}`),
		}},
		{ToolCalls: []port.ToolCall{
			call("early-deploy", "orbit_deploy", `{"service_id":"service-1"}`),
			call("preview", "orbit_preview_service", `{"service_id":"service-1"}`),
			call("deploy", "orbit_deploy", `{"service_id":"service-1"}`),
		}},
		{Content: "已提交构建和部署。"},
		{ToolCalls: []port.ToolCall{call("ci-wait", "orbit_wait_pipeline_run", `{"run_id":"run-2","timeout_seconds":1}`)}},
		{Content: "构建仍在运行。"},
		{ToolCalls: []port.ToolCall{call("cd-wait", "orbit_wait_deployment", `{"deployment_id":"deployment-1"}`)}},
		{Content: finalReply},
	}}
	store := newFakeDialogueStore()
	service := New(fakeDialogueProject{}, store, fakeDialogueTransaction{}, 7, llm, &fakeMCPFactory{client: mcp})
	result, err := service.CompleteTurnWithProgress(t.Context(), "user-1", "project-1", dialoguedto.TurnInput{
		Messages: []dialoguedto.Message{{Role: "user", Content: "重试前端构建，并独立部署已发布的数据库版本。"}},
	}, nil)
	if err != nil || result.Message != finalReply || result.Conversation.Id == "" {
		t.Fatalf("turn = %#v, %v", result, err)
	}
	if len(result.ToolCalls) != 7 || !result.ToolCalls[2].IsError || !strings.Contains(result.ToolCalls[2].ResultJSON, "orbit_preview_service") {
		t.Fatalf("expected the early deployment to require a preview, got %#v", result.ToolCalls)
	}
	persisted := store.messages[result.Conversation.Id]
	if len(persisted) != 2 || persisted[1].Content != finalReply {
		t.Fatalf("persisted messages = %#v", persisted)
	}
	if len(llm.requests) != 7 {
		t.Fatalf("LLM request count = %d, want 7", len(llm.requests))
	}
	bothWaits := llm.requests[3].Messages[len(llm.requests[3].Messages)-1]
	prevAssistant := llm.requests[3].Messages[len(llm.requests[3].Messages)-2]
	if prevAssistant.Role != "assistant" || prevAssistant.Content != "已提交构建和部署。" {
		t.Fatalf("expected assistant message before wait reminder, got %#v", prevAssistant)
	}
	for _, expected := range []string{"orbit_wait_pipeline_run", "run-2", "current status", "orbit_wait_deployment", "deployment-1"} {
		if !strings.Contains(bothWaits.Content, expected) {
			t.Fatalf("wait reminder %q is missing %q", bothWaits.Content, expected)
		}
	}
	deploymentWait := llm.requests[5].Messages[len(llm.requests[5].Messages)-1]
	prevDeploymentAssistant := llm.requests[5].Messages[len(llm.requests[5].Messages)-2]
	if prevDeploymentAssistant.Role != "assistant" || prevDeploymentAssistant.Content != "构建仍在运行。" {
		t.Fatalf("expected assistant message before deployment wait reminder, got %#v", prevDeploymentAssistant)
	}
	if !strings.Contains(deploymentWait.Content, "orbit_wait_deployment") || strings.Contains(deploymentWait.Content, "orbit_wait_pipeline_run") {
		t.Fatalf("reminder after CI wait timed out = %q", deploymentWait.Content)
	}
}

func TestCompleteTurnValidatesConversationIdAndMapsDuplicateConflict(t *testing.T) {
	for _, badId := range []string{
		strings.Repeat("a", 27),
		"bad/id",
		"bad id",
		"bad.id!",
	} {
		factory := &fakeMCPFactory{client: &fakeMCPClient{}}
		service := newDialogueService(&fakeLLM{configured: true}, factory)
		_, err := service.CompleteTurnWithProgress(t.Context(), "user-1", "project-1", dialoguedto.TurnInput{
			ConversationId: badId,
			Messages:       []dialoguedto.Message{{Role: "user", Content: "列出应用"}},
		}, nil)
		if !apperror.IsKind(err, apperror.KindValidation) || factory.actorUserId != "" {
			t.Fatalf("conversation_id %q returned err=%v actor=%q, want validation before MCP connect", badId, err, factory.actorUserId)
		}
	}

	store := newFakeDialogueStore()
	store.createConvErr = repository.ErrDuplicate
	service := New(
		fakeDialogueProject{},
		store,
		fakeDialogueTransaction{},
		8,
		&fakeLLM{configured: true, responses: []port.CompletionResponse{{Content: "ok"}}},
		&fakeMCPFactory{client: &fakeMCPClient{}},
	)
	_, err := service.CompleteTurnWithProgress(t.Context(), "user-1", "project-1", dialoguedto.TurnInput{
		ConversationId: "conv-dup-1",
		Messages:       []dialoguedto.Message{{Role: "user", Content: "hello"}},
	}, nil)
	if !apperror.IsKind(err, apperror.KindConflict) {
		t.Fatalf("duplicate conversation err = %v, want conflict", err)
	}
}

func TestMembershipDeleteAndPersistenceErrorPaths(t *testing.T) {
	t.Run("membership checks", func(t *testing.T) {
		svc := New(fakeDialogueProject{}, newFakeDialogueStore(), fakeDialogueTransaction{}, 8, &fakeLLM{}, &fakeMCPFactory{})
		if _, err := svc.ListConversations(t.Context(), "user-1", ""); !apperror.IsKind(err, apperror.KindValidation) {
			t.Fatalf("empty project_id err = %v, want validation", err)
		}

		missingProject := New(configurableProjectReader{projectErr: repository.ErrNotFound}, newFakeDialogueStore(), fakeDialogueTransaction{}, 8, &fakeLLM{}, &fakeMCPFactory{})
		if _, err := missingProject.ListConversations(t.Context(), "user-1", "project-404"); !apperror.IsKind(err, apperror.KindNotFound) {
			t.Fatalf("missing project err = %v, want not found", err)
		}

		nonMember := New(configurableProjectReader{member: false}, newFakeDialogueStore(), fakeDialogueTransaction{}, 8, &fakeLLM{}, &fakeMCPFactory{})
		if _, err := nonMember.ListConversations(t.Context(), "user-2", "project-1"); !apperror.IsKind(err, apperror.KindForbidden) {
			t.Fatalf("non-member err = %v, want forbidden", err)
		}
	})

	t.Run("delete skips preload and maps not found", func(t *testing.T) {
		store := newFakeDialogueStore()
		svc := New(fakeDialogueProject{}, store, fakeDialogueTransaction{}, 8, &fakeLLM{}, &fakeMCPFactory{})
		err := svc.DeleteConversation(t.Context(), "user-1", "project-1", "missing-conv")
		if !apperror.IsKind(err, apperror.KindNotFound) {
			t.Fatalf("delete missing err = %v, want not found", err)
		}
		if store.loadCalls != 0 {
			t.Fatalf("DeleteConversation should not preload conversation, loadCalls = %d", store.loadCalls)
		}
	})

	t.Run("corrupted tool calls JSON", func(t *testing.T) {
		store := newFakeDialogueStore()
		store.conversations["conv-1"] = model.DeploymentDialogueConversation{Id: "conv-1", ProjectId: "project-1"}
		store.messages["conv-1"] = []model.DeploymentDialogueMessage{{Id: "m-1", ConversationId: "conv-1", Role: "assistant", Content: "hi", ToolCallsJSON: "{bad-json"}}
		svc := New(fakeDialogueProject{}, store, fakeDialogueTransaction{}, 8, &fakeLLM{}, &fakeMCPFactory{})
		if _, err := svc.Conversation(t.Context(), "user-1", "project-1", "conv-1"); !apperror.IsKind(err, apperror.KindInternal) {
			t.Fatalf("corrupted tool calls err = %v, want internal", err)
		}
	})

	t.Run("MCP connect, list tools, and persist transaction failures", func(t *testing.T) {
		connectFail := New(fakeDialogueProject{}, newFakeDialogueStore(), fakeDialogueTransaction{}, 8, &fakeLLM{configured: true}, &fakeMCPFactory{connectErr: errors.New("boom")})
		if _, err := connectFail.CompleteTurnWithProgress(t.Context(), "user-1", "project-1", dialoguedto.TurnInput{Messages: []dialoguedto.Message{{Role: "user", Content: "hi"}}}, nil); !apperror.IsKind(err, apperror.KindUnavailable) {
			t.Fatalf("connect fail err = %v, want unavailable", err)
		}

		listFail := New(fakeDialogueProject{}, newFakeDialogueStore(), fakeDialogueTransaction{}, 8, &fakeLLM{configured: true}, &fakeMCPFactory{client: &fakeMCPClient{listErr: errors.New("boom")}})
		if _, err := listFail.CompleteTurnWithProgress(t.Context(), "user-1", "project-1", dialoguedto.TurnInput{Messages: []dialoguedto.Message{{Role: "user", Content: "hi"}}}, nil); !apperror.IsKind(err, apperror.KindUnavailable) {
			t.Fatalf("list tools fail err = %v, want unavailable", err)
		}

		txFail := New(fakeDialogueProject{}, newFakeDialogueStore(), failingTransaction{err: errors.New("tx failed")}, 8, &fakeLLM{configured: true, responses: []port.CompletionResponse{{Content: "ok"}}}, &fakeMCPFactory{client: &fakeMCPClient{}})
		if _, err := txFail.CompleteTurnWithProgress(t.Context(), "user-1", "project-1", dialoguedto.TurnInput{Messages: []dialoguedto.Message{{Role: "user", Content: "hi"}}}, nil); !apperror.IsKind(err, apperror.KindInternal) {
			t.Fatalf("tx fail err = %v, want internal", err)
		}
	})
}

func TestCompleteTurnSanitizesRawToolCallErrors(t *testing.T) {
	mcp := &fakeMCPClient{
		callErrs: map[string]error{
			"orbit_raw_fail":    errors.New("dial tcp 10.0.0.5:3306: secret password rejected"),
			"orbit_public_fail": apperror.New(apperror.KindValidation, "invalid version id"),
		},
	}
	llm := &fakeLLM{configured: true, responses: []port.CompletionResponse{
		{ToolCalls: []port.ToolCall{
			{Id: "c1", Name: "orbit_raw_fail", Arguments: json.RawMessage(`{}`)},
			{Id: "c2", Name: "orbit_public_fail", Arguments: json.RawMessage(`{}`)},
		}},
		{Content: "done"},
	}}
	service := newDialogueService(llm, &fakeMCPFactory{client: mcp})
	result, err := service.CompleteTurnWithProgress(t.Context(), "user-1", "project-1", dialoguedto.TurnInput{
		Messages: []dialoguedto.Message{{Role: "user", Content: "check"}},
	}, nil)
	if err != nil {
		t.Fatalf("turn error = %v", err)
	}
	if len(result.ToolCalls) != 2 {
		t.Fatalf("tool calls = %#v", result.ToolCalls)
	}
	if strings.Contains(result.ToolCalls[0].ResultJSON, "secret password") || !strings.Contains(result.ToolCalls[0].ResultJSON, "Internal server error.") {
		t.Fatalf("raw tool error leaked: %s", result.ToolCalls[0].ResultJSON)
	}
	if !strings.Contains(result.ToolCalls[1].ResultJSON, "invalid version id") {
		t.Fatalf("public apperror message was not preserved: %s", result.ToolCalls[1].ResultJSON)
	}
}

func TestCompleteTurnStopsAfterConfiguredToolCallRounds(t *testing.T) {
	mcp := &fakeMCPClient{tools: []port.ToolDefinition{{Name: "orbit_list_applications"}}}
	service := New(
		fakeDialogueProject{},
		newFakeDialogueStore(),
		fakeDialogueTransaction{},
		1,
		&fakeLLM{configured: true, responses: []port.CompletionResponse{
			{ToolCalls: []port.ToolCall{{Id: "call-1", Name: "orbit_list_applications", Arguments: json.RawMessage(`{}`)}}},
		}},
		&fakeMCPFactory{client: mcp},
	)

	result, err := service.CompleteTurnWithProgress(t.Context(), "user-1", "project-1", dialoguedto.TurnInput{Messages: []dialoguedto.Message{{Role: "user", Content: "列出应用"}}}, nil)
	if err != nil {
		t.Fatalf("turn error = %v", err)
	}
	if !strings.Contains(result.Message, "exceeded 1 tool-call rounds") {
		t.Fatalf("Message = %q", result.Message)
	}
	if len(mcp.calls) != 1 {
		t.Fatalf("MCP calls = %#v", mcp.calls)
	}
}

type fakeLLM struct {
	configured        bool
	requests          []port.CompletionRequest
	responses         []port.CompletionResponse
	firstCompletionAt time.Time
}

func (f *fakeLLM) IsConfigured() bool { return f.configured }

func (f *fakeLLM) CompleteStream(ctx context.Context, request port.CompletionRequest, onDelta func(string)) (port.CompletionResponse, error) {
	if len(f.requests) == 0 {
		f.firstCompletionAt = time.Now().UTC()
	}
	f.requests = append(f.requests, request)
	if len(f.responses) == 0 {
		return port.CompletionResponse{}, nil
	}
	response := f.responses[0]
	f.responses = f.responses[1:]
	onDelta(response.Content)
	return response, ctx.Err()
}

type fakeMCPFactory struct {
	actorUserId string
	client      port.MCPClient
	options     port.SessionOptions
	connectErr  error
}

func (f *fakeMCPFactory) Connect(_ context.Context, actorUserId string, _ string, options port.SessionOptions) (port.MCPClient, error) {
	f.actorUserId = actorUserId
	f.options = options
	if f.connectErr != nil {
		return nil, f.connectErr
	}
	return f.client, nil
}

type fakeMCPClient struct {
	tools    []port.ToolDefinition
	calls    []fakeMCPCall
	results  map[string]json.RawMessage
	callErrs map[string]error
	listErr  error
}

type fakeMCPCall struct {
	name string
}

func (f *fakeMCPClient) ListTools(context.Context) ([]port.ToolDefinition, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.tools, nil
}

func (f *fakeMCPClient) CallTool(_ context.Context, name string, _ json.RawMessage) (json.RawMessage, bool, error) {
	f.calls = append(f.calls, fakeMCPCall{name: name})
	if err, ok := f.callErrs[name]; ok {
		return nil, true, err
	}
	if result, ok := f.results[name]; ok {
		return result, false, nil
	}
	return json.RawMessage(`{"applications":[]}`), false, nil
}

func (*fakeMCPClient) Close() error { return nil }

func newDialogueService(llm port.LLMClient, factory port.MCPClientFactory) Service {
	return New(fakeDialogueProject{}, newFakeDialogueStore(), fakeDialogueTransaction{}, 32, llm, factory)
}

type fakeDialogueProject struct{}

func (fakeDialogueProject) Project(_ context.Context, id string) (model.Project, error) {
	return model.Project{Id: id}, nil
}

func (fakeDialogueProject) IsProjectMember(context.Context, string, string) (bool, error) {
	return true, nil
}

type fakeDialogueStore struct {
	conversations map[string]model.DeploymentDialogueConversation
	messages      map[string][]model.DeploymentDialogueMessage
	loadCalls     int
	createConvErr error
}

func newFakeDialogueStore() *fakeDialogueStore {
	return &fakeDialogueStore{
		conversations: make(map[string]model.DeploymentDialogueConversation),
		messages:      make(map[string][]model.DeploymentDialogueMessage),
	}
}

func (s *fakeDialogueStore) ListDeploymentDialogueConversations(_ context.Context, projectId string) ([]model.DeploymentDialogueConversation, error) {
	items := make([]model.DeploymentDialogueConversation, 0)
	for _, conversation := range s.conversations {
		if conversation.ProjectId == projectId {
			items = append(items, conversation)
		}
	}
	return items, nil
}

func (s *fakeDialogueStore) DeploymentDialogueConversation(_ context.Context, projectId, id string) (model.DeploymentDialogueConversation, error) {
	s.loadCalls++
	conversation, ok := s.conversations[id]
	if !ok || conversation.ProjectId != projectId {
		return model.DeploymentDialogueConversation{}, repository.ErrNotFound
	}
	return conversation, nil
}

func (s *fakeDialogueStore) ListDeploymentDialogueMessages(_ context.Context, projectId, conversationId string) ([]model.DeploymentDialogueMessage, error) {
	conversation, ok := s.conversations[conversationId]
	if !ok || conversation.ProjectId != projectId {
		return nil, repository.ErrNotFound
	}
	return append([]model.DeploymentDialogueMessage(nil), s.messages[conversationId]...), nil
}

func (s *fakeDialogueStore) CreateDeploymentDialogueConversation(_ context.Context, conversation model.DeploymentDialogueConversation) error {
	if s.createConvErr != nil {
		return s.createConvErr
	}
	s.conversations[conversation.Id] = conversation
	return nil
}

func (s *fakeDialogueStore) CreateDeploymentDialogueMessage(_ context.Context, projectId string, message model.DeploymentDialogueMessage) error {
	conversation, ok := s.conversations[message.ConversationId]
	if !ok || conversation.ProjectId != projectId {
		return repository.ErrNotFound
	}
	s.messages[message.ConversationId] = append(s.messages[message.ConversationId], message)
	return nil
}

func (s *fakeDialogueStore) TouchDeploymentDialogueConversation(_ context.Context, projectId, id string, updatedAt time.Time) error {
	conversation, ok := s.conversations[id]
	if !ok || conversation.ProjectId != projectId {
		return repository.ErrNotFound
	}
	conversation.UpdatedAt = updatedAt
	s.conversations[id] = conversation
	return nil
}

func (s *fakeDialogueStore) DeleteDeploymentDialogueConversation(_ context.Context, projectId, id string) error {
	conversation, ok := s.conversations[id]
	if !ok || conversation.ProjectId != projectId {
		return repository.ErrNotFound
	}
	delete(s.conversations, id)
	delete(s.messages, id)
	return nil
}

type fakeDialogueTransaction struct{}

func (fakeDialogueTransaction) RunInTransaction(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

type failingTransaction struct {
	err error
}

func (f failingTransaction) RunInTransaction(context.Context, func(context.Context) error) error {
	return f.err
}

type configurableProjectReader struct {
	projectErr error
	member     bool
}

func (r configurableProjectReader) Project(_ context.Context, id string) (model.Project, error) {
	if r.projectErr != nil {
		return model.Project{}, r.projectErr
	}
	return model.Project{Id: id}, nil
}

func (r configurableProjectReader) IsProjectMember(context.Context, string, string) (bool, error) {
	return r.member, nil
}
