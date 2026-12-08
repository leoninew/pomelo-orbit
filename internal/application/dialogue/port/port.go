package port

import (
	"context"
	"encoding/json"
)

type ToolDefinition struct {
	Name        string
	Description string
	InputSchema json.RawMessage
}

type ToolCall struct {
	Id        string
	Name      string
	Arguments json.RawMessage
}

type Message struct {
	Role       string
	Content    string
	ToolCallId string
	ToolCalls  []ToolCall
}

type CompletionRequest struct {
	Messages []Message
	Tools    []ToolDefinition
}

type CompletionResponse struct {
	Content   string
	ToolCalls []ToolCall
}

type LLMClient interface {
	IsConfigured() bool
	CompleteStream(context.Context, CompletionRequest, func(string)) (CompletionResponse, error)
}

type MCPClient interface {
	ListTools(context.Context) ([]ToolDefinition, error)
	CallTool(context.Context, string, json.RawMessage) (json.RawMessage, bool, error)
	Close() error
}

type SessionOptions struct {
	Toolsets []string
	ReadOnly bool
}

type MCPClientFactory interface {
	Connect(context.Context, string, string, SessionOptions) (MCPClient, error)
}

type TransactionRunner interface {
	RunInTransaction(context.Context, func(context.Context) error) error
}
