package orbit

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestRegisterToolRecoversPanic(t *testing.T) {
	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, nil))
	server := mcp.NewServer(&mcp.Implementation{Name: "panic-test", Version: "1"}, nil)
	reg := toolRegistry{server: server, logger: logger}
	addReadTool(reg, "panic_read", "panic read", func(context.Context, struct{}) (map[string]any, error) {
		panic("secret read crash detail")
	})
	addWriteTool(reg, "panic_write", "panic write", func(context.Context, struct{}) (map[string]any, error) {
		panic("secret write crash detail")
	})

	session := connectInMemory(t, server)
	for _, toolName := range []string{"panic_read", "panic_write"} {
		logBuf.Reset()
		result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: toolName})
		if err != nil {
			t.Fatalf("%s CallTool error = %v", toolName, err)
		}
		if !result.IsError || len(result.Content) != 1 {
			t.Fatalf("%s expected error result, got %#v", toolName, result)
		}
		text, ok := result.Content[0].(*mcp.TextContent)
		if !ok || text.Text != "internal_error: Internal server error." {
			t.Fatalf("%s text = %#v, want sanitized internal_error", toolName, result.Content[0])
		}
		if strings.Contains(text.Text, "secret") {
			t.Fatalf("%s leaked panic message: %q", toolName, text.Text)
		}
		var entry map[string]any
		if err := json.Unmarshal(bytes.TrimSpace(logBuf.Bytes()), &entry); err != nil {
			t.Fatalf("%s unmarshal panic log %q: %v", toolName, logBuf.String(), err)
		}
		if entry["level"] != "ERROR" || entry["msg"] != "MCP tool handler panicked" || entry["tool"] != toolName {
			t.Fatalf("%s unexpected panic log entry: %#v", toolName, entry)
		}
	}
}
