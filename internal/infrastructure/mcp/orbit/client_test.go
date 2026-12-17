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
