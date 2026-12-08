package openai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/leoninew/pomelo-orbit/internal/application/dialogue/port"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/config"
)

type Client struct {
	baseUrl string
	apiKey  string
	model   string
	http    *http.Client
}

func New(cfg config.LLMConfig) Client {
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = config.DefaultLLMTimeout
	}
	return Client{
		baseUrl: strings.TrimRight(strings.TrimSpace(cfg.BaseUrl), "/"),
		apiKey:  strings.TrimSpace(cfg.ApiKey),
		model:   strings.TrimSpace(cfg.Model),
		http:    &http.Client{Timeout: timeout},
	}
}

func (c Client) IsConfigured() bool {
	return c.baseUrl != "" && c.apiKey != "" && c.model != ""
}

func (c Client) CompleteStream(ctx context.Context, request port.CompletionRequest, onDelta func(string)) (port.CompletionResponse, error) {
	body, err := c.openStreamCompletion(ctx, request)
	if err != nil {
		return port.CompletionResponse{}, err
	}
	defer func() { _ = body.Close() }()

	reader := bufio.NewReader(body)
	var content strings.Builder
	calls := make(map[int]*streamToolCall)
	for {
		line, err := reader.ReadString('\n')
		if ctxErr := ctx.Err(); ctxErr != nil {
			return port.CompletionResponse{}, ctxErr
		}
		if err != nil && err != io.EOF {
			return port.CompletionResponse{}, providerError(ctx, "read AI assistant stream", err)
		}
		data, isData := strings.CutPrefix(line, "data:")
		data = strings.TrimSpace(data)
		if isData && data == "[DONE]" {
			break
		}
		if err == io.EOF {
			return port.CompletionResponse{}, providerError(ctx, "AI assistant stream ended before [DONE]", io.ErrUnexpectedEOF)
		}
		if !isData || data == "" {
			continue
		}
		var chunk completionChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			return port.CompletionResponse{}, providerError(ctx, "decode AI assistant stream chunk", err)
		}
		if chunk.Error != nil {
			msg := strings.TrimSpace(chunk.Error.Message)
			if msg == "" {
				msg = "AI assistant provider reported a stream error"
			} else {
				msg = "AI assistant provider reported a stream error: " + msg
			}
			return port.CompletionResponse{}, providerError(ctx, msg, nil)
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		delta := chunk.Choices[0].Delta
		if delta.Content != "" {
			content.WriteString(delta.Content)
			if onDelta != nil {
				onDelta(delta.Content)
			}
		}
		for _, update := range delta.ToolCalls {
			call := calls[update.Index]
			if call == nil {
				call = &streamToolCall{}
				calls[update.Index] = call
			}
			if update.Id != "" {
				call.id = update.Id
			}
			if update.Function.Name != "" {
				call.name += update.Function.Name
			}
			call.arguments.WriteString(update.Function.Arguments)
		}
	}

	result := port.CompletionResponse{Content: content.String(), ToolCalls: make([]port.ToolCall, 0, len(calls))}
	for _, index := range slices.Sorted(maps.Keys(calls)) {
		call := calls[index]
		toolCall, err := decodeToolCall(call.id, call.name, call.arguments.String())
		if err != nil {
			return port.CompletionResponse{}, err
		}
		result.ToolCalls = append(result.ToolCalls, toolCall)
	}
	return result, nil
}

func (c Client) openStreamCompletion(ctx context.Context, request port.CompletionRequest) (io.ReadCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !c.IsConfigured() {
		return nil, apperror.New(apperror.KindUnavailable, "AI assistant is not configured")
	}
	payload, err := json.Marshal(completionRequest{
		Model: c.model, Messages: openAIMessages(request.Messages), Tools: openAITools(request.Tools), ToolChoice: "auto", Stream: true,
	})
	if err != nil {
		return nil, apperror.Wrap(apperror.KindInternal, "encode AI assistant request", err)
	}
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseUrl+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return nil, apperror.Wrap(apperror.KindInternal, "create AI assistant request", err)
	}
	httpRequest.Header.Set("Authorization", "Bearer "+c.apiKey)
	httpRequest.Header.Set("Content-Type", "application/json")
	httpRequest.Header.Set("Accept", "text/event-stream")
	response, err := c.http.Do(httpRequest)
	if err != nil {
		return nil, providerError(ctx, "AI assistant provider is unavailable", err)
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		_, err := io.Copy(io.Discard, response.Body)
		_ = response.Body.Close()
		return nil, providerError(ctx, "AI assistant provider rejected the request", err)
	}
	return response.Body, nil
}

func providerError(ctx context.Context, message string, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	if errors.Is(err, context.Canceled) {
		return context.Canceled
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return context.DeadlineExceeded
	}
	if err == nil {
		return apperror.New(apperror.KindUnavailable, message)
	}
	return apperror.Wrap(apperror.KindUnavailable, message, err)
}

func decodeToolCall(id, name, value string) (port.ToolCall, error) {
	arguments := json.RawMessage(value)
	if !json.Valid(arguments) {
		return port.ToolCall{}, apperror.New(apperror.KindUnavailable, fmt.Sprintf("AI assistant provider returned invalid arguments for %s", name))
	}
	return port.ToolCall{Id: id, Name: name, Arguments: arguments}, nil
}

type completionRequest struct {
	Model      string          `json:"model"`
	Messages   []openAIMessage `json:"messages"`
	Tools      []openAITool    `json:"tools"`
	ToolChoice string          `json:"tool_choice"`
	Stream     bool            `json:"stream,omitempty"`
}

type openAIMessage struct {
	Role       string           `json:"role"`
	Content    string           `json:"content,omitempty"`
	ToolCallId string           `json:"tool_call_id,omitempty"`
	ToolCalls  []openAIToolCall `json:"tool_calls,omitempty"`
}

type openAITool struct {
	Type     string         `json:"type"`
	Function openAIFunction `json:"function"`
}

type openAIFunction struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  json.RawMessage `json:"parameters"`
}

type openAIToolCall struct {
	Id       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type completionChunk struct {
	Choices []struct {
		Delta struct {
			Content   string `json:"content"`
			ToolCalls []struct {
				Index int `json:"index"`
				openAIToolCall
			} `json:"tool_calls"`
		} `json:"delta"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

type streamToolCall struct {
	id        string
	name      string
	arguments strings.Builder
}

func openAIMessages(messages []port.Message) []openAIMessage {
	result := make([]openAIMessage, 0, len(messages))
	for _, message := range messages {
		item := openAIMessage{Role: message.Role, Content: message.Content, ToolCallId: message.ToolCallId}
		for _, call := range message.ToolCalls {
			toolCall := openAIToolCall{Id: call.Id, Type: "function"}
			toolCall.Function.Name = call.Name
			toolCall.Function.Arguments = string(call.Arguments)
			item.ToolCalls = append(item.ToolCalls, toolCall)
		}
		result = append(result, item)
	}
	return result
}

func openAITools(tools []port.ToolDefinition) []openAITool {
	result := make([]openAITool, 0, len(tools))
	for _, tool := range tools {
		result = append(result, openAITool{Type: "function", Function: openAIFunction{Name: tool.Name, Description: tool.Description, Parameters: tool.InputSchema}})
	}
	return result
}
