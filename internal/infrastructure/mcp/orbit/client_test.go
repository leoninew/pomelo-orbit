package orbitmcp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/leoninew/pomelo-orbit/internal/application/dialogue/port"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestFactoryCreatesInMemoryActorBoundSession(t *testing.T) {
	client, err := NewFactory(func(actorUserId, projectId string, options port.SessionOptions) (*mcp.Server, error) {
		if !options.ReadOnly || len(options.Toolsets) != 1 || options.Toolsets[0] != "core" {
			t.Fatalf("session options = %+v", options)
		}
		server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1"}, nil)
		mcp.AddTool(server, &mcp.Tool{Name: "whoami"}, func(_ context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, map[string]any, error) {
			return nil, map[string]any{"actor_user_id": actorUserId, "project_id": projectId}, nil
		})
		return server, nil
	}).Connect(context.Background(), "actor-1", "project-1", port.SessionOptions{Toolsets: []string{"core"}, ReadOnly: true})
	if err != nil {
		t.Fatalf("Connect() error = %v", err)
	}
	defer func() { _ = client.Close() }()

	tools, err := client.ListTools(context.Background())
	if err != nil || len(tools) != 1 || tools[0].Name != "whoami" {
		t.Fatalf("ListTools() = %#v, %v", tools, err)
	}
	result, isError, err := client.CallTool(context.Background(), "whoami", json.RawMessage(`{}`))
	if err != nil || isError {
		t.Fatalf("CallTool() = %s, isError=%t, err=%v", result, isError, err)
	}
	if string(result) != `{"actor_user_id":"actor-1","project_id":"project-1"}` {
		t.Fatalf("CallTool() result = %s", result)
	}
}

func TestFactoryConnectValidationAndUnstructuredContentFallback(t *testing.T) {
	if _, err := NewFactory(nil).Connect(t.Context(), " ", "project-1", port.SessionOptions{}); err == nil || !strings.Contains(err.Error(), "actor user ID") {
		t.Fatalf("empty actor err = %v", err)
	}
	if _, err := NewFactory(nil).Connect(t.Context(), "actor-1", " ", port.SessionOptions{}); err == nil || !strings.Contains(err.Error(), "project ID") {
		t.Fatalf("empty project err = %v", err)
	}
	if _, err := NewFactory(nil).Connect(t.Context(), "actor-1", "project-1", port.SessionOptions{}); err == nil || !strings.Contains(err.Error(), "server factory") {
		t.Fatalf("nil factory err = %v", err)
	}
	if _, err := NewFactory(func(string, string, port.SessionOptions) (*mcp.Server, error) {
		return nil, errors.New("factory boom")
	}).Connect(t.Context(), "actor-1", "project-1", port.SessionOptions{}); err == nil || !strings.Contains(err.Error(), "factory boom") {
		t.Fatalf("factory err = %v", err)
	}

	client, err := NewFactory(func(string, string, port.SessionOptions) (*mcp.Server, error) {
		server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1"}, nil)
		server.AddTool(&mcp.Tool{Name: "plain_text", InputSchema: json.RawMessage(`{"type":"object"}`)}, func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return &mcp.CallToolResult{
				Content: []mcp.Content{&mcp.TextContent{Text: "plain unstructured output"}},
			}, nil
		})
		return server, nil
	}).Connect(t.Context(), "actor-1", "project-1", port.SessionOptions{})
	if err != nil {
		t.Fatalf("Connect() error = %v", err)
	}
	defer func() { _ = client.Close() }()

	if _, _, err := client.CallTool(t.Context(), "plain_text", json.RawMessage(`{invalid`)); err == nil {
		t.Fatal("expected invalid JSON arguments to fail")
	}
	result, isError, err := client.CallTool(t.Context(), "plain_text", json.RawMessage(`{}`))
	if err != nil || isError || !strings.Contains(string(result), "plain unstructured output") {
		t.Fatalf("unstructured result = %s, isError=%t, err=%v", result, isError, err)
	}
}

func TestClientNilGuardsArgumentNormalizationErrorFlagAndPagination(t *testing.T) {
	if _, err := NewFactory(func(string, string, port.SessionOptions) (*mcp.Server, error) {
		return nil, nil
	}).Connect(t.Context(), "actor-1", "project-1", port.SessionOptions{}); err == nil || !strings.Contains(err.Error(), "nil MCP server") {
		t.Fatalf("nil server err = %v", err)
	}

	if err := (sessionClient{}).Close(); err != nil {
		t.Fatalf("zero-value sessionClient.Close() err = %v", err)
	}

	client, err := NewFactory(func(string, string, port.SessionOptions) (*mcp.Server, error) {
		server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1"}, nil)
		server.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
			return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
				if method == "tools/list" {
					listReq, ok := req.(*mcp.ServerRequest[*mcp.ListToolsParams])
					if ok && listReq.Params != nil && listReq.Params.Cursor == "page-2" {
						return &mcp.ListToolsResult{
							Tools: []*mcp.Tool{{Name: "tool_two", Description: "second", InputSchema: json.RawMessage(`{"type":"object"}`)}},
						}, nil
					}
					return &mcp.ListToolsResult{
						Tools:      []*mcp.Tool{{Name: "tool_one", Description: "first", InputSchema: json.RawMessage(`{"type":"object"}`)}},
						NextCursor: "page-2",
					}, nil
				}
				return next(ctx, method, req)
			}
		})
		mcp.AddTool(server, &mcp.Tool{Name: "echo_args"}, func(_ context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, map[string]any, error) {
			return nil, map[string]any{"ok": true}, nil
		})
		server.AddTool(&mcp.Tool{Name: "fail_tool", InputSchema: json.RawMessage(`{"type":"object"}`)}, func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return &mcp.CallToolResult{
				Content: []mcp.Content{&mcp.TextContent{Text: "validation_failed: bad input"}},
				IsError: true,
			}, nil
		})
		return server, nil
	}).Connect(t.Context(), "actor-1", "project-1", port.SessionOptions{})
	if err != nil {
		t.Fatalf("Connect() error = %v", err)
	}
	defer func() { _ = client.Close() }()

	tools, err := client.ListTools(t.Context())
	if err != nil {
		t.Fatalf("ListTools() error = %v", err)
	}
	if len(tools) != 2 || tools[0].Name != "tool_one" || tools[1].Name != "tool_two" {
		t.Fatalf("paginated ListTools() = %#v", tools)
	}

	for _, rawArgs := range []json.RawMessage{nil, json.RawMessage(``), json.RawMessage(`   `), json.RawMessage(`null`), json.RawMessage(` null `)} {
		result, isError, err := client.CallTool(t.Context(), "echo_args", rawArgs)
		if err != nil || isError || string(result) != `{"ok":true}` {
			t.Fatalf("CallTool(%q) = %s, isError=%t, err=%v", rawArgs, result, isError, err)
		}
	}

	errResult, isError, err := client.CallTool(t.Context(), "fail_tool", nil)
	if err != nil || !isError || !strings.Contains(string(errResult), "validation_failed: bad input") {
		t.Fatalf("CallTool(fail_tool) = %s, isError=%t, err=%v", errResult, isError, err)
	}
}
