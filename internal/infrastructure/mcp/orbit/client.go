package orbitmcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/leoninew/pomelo-orbit/internal/application/dialogue/port"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const implementationVersion = "0.1.0"

type ServerForActor func(string, string, port.SessionOptions) (*mcp.Server, error)

// Factory creates a short-lived in-memory MCP session for one Dialogue turn.
// The Core is constructed by bootstrap so this infrastructure adapter never
// imports the MCP API package.
type Factory struct {
	serverForActor ServerForActor
}

func NewFactory(serverForActor ServerForActor) Factory {
	return Factory{serverForActor: serverForActor}
}

func (f Factory) Connect(ctx context.Context, actorUserId string, projectId string, options port.SessionOptions) (port.MCPClient, error) {
	actorUserId = strings.TrimSpace(actorUserId)
	if actorUserId == "" {
		return nil, errors.New("actor user ID is required for MCP")
	}
	projectId = strings.TrimSpace(projectId)
	if projectId == "" {
		return nil, errors.New("project ID is required for MCP")
	}
	if f.serverForActor == nil {
		return nil, errors.New("server factory is required for MCP")
	}
	server, err := f.serverForActor(actorUserId, projectId, options)
	if err != nil {
		return nil, err
	}
	if server == nil {
		return nil, errors.New("server factory returned a nil MCP server")
	}
	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		return nil, err
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "pomelo-orbit-mcp", Version: implementationVersion}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		return nil, errors.Join(err, serverSession.Close())
	}
	return sessionClient{session: session, serverSession: serverSession}, nil
}

type sessionClient struct {
	session       *mcp.ClientSession
	serverSession *mcp.ServerSession
}

func (c sessionClient) ListTools(ctx context.Context) ([]port.ToolDefinition, error) {
	tools := []port.ToolDefinition{}
	var cursor string
	for {
		var params *mcp.ListToolsParams
		if cursor != "" {
			params = &mcp.ListToolsParams{Cursor: cursor}
		}
		result, err := c.session.ListTools(ctx, params)
		if err != nil {
			return nil, err
		}
		if result == nil {
			return nil, errors.New("MCP ListTools returned a nil result")
		}
		for _, tool := range result.Tools {
			schema, err := json.Marshal(tool.InputSchema)
			if err != nil {
				return nil, fmt.Errorf("marshal MCP tool schema %q: %w", tool.Name, err)
			}
			tools = append(tools, port.ToolDefinition{Name: tool.Name, Description: tool.Description, InputSchema: schema})
		}
		if result.NextCursor == "" || result.NextCursor == cursor {
			break
		}
		cursor = result.NextCursor
	}
	return tools, nil
}

func (c sessionClient) CallTool(ctx context.Context, name string, arguments json.RawMessage) (json.RawMessage, bool, error) {
	trimmed := strings.TrimSpace(string(arguments))
	values := map[string]any{}
	if trimmed != "" && trimmed != "null" {
		if err := json.Unmarshal([]byte(trimmed), &values); err != nil {
			return nil, false, fmt.Errorf("decode MCP tool arguments for %q: %w", name, err)
		}
		if values == nil {
			values = map[string]any{}
		}
	}
	result, err := c.session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: values})
	if err != nil {
		return nil, false, err
	}
	if result == nil {
		return nil, false, fmt.Errorf("MCP tool %q returned a nil result", name)
	}
	if result.StructuredContent != nil {
		content, err := json.Marshal(result.StructuredContent)
		return content, result.IsError, err
	}
	content, err := json.Marshal(result.Content)
	return content, result.IsError, err
}

func (c sessionClient) Close() error {
	var errs []error
	if c.session != nil {
		errs = append(errs, c.session.Close())
	}
	if c.serverSession != nil {
		errs = append(errs, c.serverSession.Close())
	}
	return errors.Join(errs...)
}
