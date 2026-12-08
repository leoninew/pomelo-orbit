package dto

import "time"

type Message struct {
	Role      string
	Content   string
	CreatedAt time.Time
	ToolCalls []ToolCall
}

type TurnInput struct {
	ConversationId string
	Messages       []Message
	Toolsets       []string
	ReadOnly       bool
}

type ToolCall struct {
	Name          string `json:"name"`
	ArgumentsJSON string `json:"arguments_json"`
	ResultJSON    string `json:"result_json"`
	IsError       bool   `json:"is_error"`
}

type TurnResult struct {
	Message      string
	ToolCalls    []ToolCall
	Conversation Conversation
}

type Conversation struct {
	Id        string
	ProjectId string
	Title     string
	CreatedAt time.Time
	UpdatedAt time.Time
}

type ConversationDetail struct {
	Conversation Conversation
	Messages     []Message
}

const (
	StreamEventReady             = "ready"
	StreamEventContentDelta      = "content_delta"
	StreamEventToolCallStarted   = "tool_call_started"
	StreamEventToolCallCompleted = "tool_call_completed"
)

// StreamEvent reports a non-terminal step while a dialogue turn is running.
type StreamEvent struct {
	Type     string
	Delta    string
	ToolCall *ToolCall
}
