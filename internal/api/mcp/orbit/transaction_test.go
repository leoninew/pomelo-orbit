package orbit

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestWriteToolDoesNotExposeSuccessBeforeCommit(t *testing.T) {
	server := mcp.NewServer(&mcp.Implementation{Name: "transaction-test", Version: "1"}, nil)
	addWriteTool(toolRegistry{server: server, runner: failingToolCommit{}}, "write", "write", func(context.Context, struct{}) (map[string]any, error) {
		return map[string]any{"saved": "uncommitted-result"}, nil
	})
	result, err := connectInMemory(t, server).CallTool(context.Background(), &mcp.CallToolParams{Name: "write"})
	if err != nil || !result.IsError {
		t.Fatalf("expected commit failure, result=%+v err=%v", result, err)
	}
	for _, content := range result.Content {
		if text, ok := content.(*mcp.TextContent); ok && strings.Contains(text.Text, "uncommitted-result") {
			t.Fatal("commit failure exposed uncommitted success")
		}
	}
}

type failingToolCommit struct{}

func (failingToolCommit) RunInTransaction(ctx context.Context, fn func(context.Context) error) error {
	if err := fn(ctx); err != nil {
		return err
	}
	return errors.New("commit failed")
}

func TestRegisterToolRecoversPanicAndRollsBackWriteTransaction(t *testing.T) {
	server := mcp.NewServer(&mcp.Implementation{Name: "panic-test", Version: "1"}, nil)
	addReadTool(toolRegistry{server: server}, "panic_read", "panic read", func(context.Context, struct{}) (map[string]any, error) {
		panic("secret read crash detail")
	})
	runner := &rollbackObservingRunner{}
	addWriteTool(toolRegistry{server: server, runner: runner}, "panic_write", "panic write", func(context.Context, struct{}) (map[string]any, error) {
		panic("secret write crash detail")
	})

	session := connectInMemory(t, server)
	for _, toolName := range []string{"panic_read", "panic_write"} {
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
	}
	if !runner.rolledBack {
		t.Fatal("expected write transaction to roll back before registerTool recovered panic")
	}
}

type rollbackObservingRunner struct {
	rolledBack bool
}

func (r *rollbackObservingRunner) RunInTransaction(ctx context.Context, fn func(context.Context) error) error {
	committed := false
	defer func() {
		if !committed {
			r.rolledBack = true
		}
	}()
	if err := fn(ctx); err != nil {
		return err
	}
	committed = true
	return nil
}
