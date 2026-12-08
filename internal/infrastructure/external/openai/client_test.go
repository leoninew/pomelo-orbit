package openai

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/leoninew/pomelo-orbit/internal/application/dialogue/port"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/config"
)

func completionTestClient(t *testing.T, handler http.HandlerFunc) Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return New(config.LLMConfig{BaseUrl: server.URL + "/v1/", ApiKey: "test-key", Model: "test-model", Timeout: 5 * time.Second})
}

func TestCompleteStreamEmitsDeltasBeforeStreamEnds(t *testing.T) {
	firstDelta := make(chan struct{}, 1)
	client := completionTestClient(t, func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost || request.URL.Path != "/v1/chat/completions" ||
			request.Header.Get("Authorization") != "Bearer test-key" || request.Header.Get("Content-Type") != "application/json" ||
			request.Header.Get("Accept") != "text/event-stream" {
			t.Error("unexpected completion request method, path or headers")
		}
		var payload completionRequest
		if err := json.NewDecoder(request.Body).Decode(&payload); err != nil || !payload.Stream || payload.Model != "test-model" || payload.ToolChoice != "auto" ||
			len(payload.Messages) != 1 || payload.Messages[0].Content != "Build status" || len(payload.Tools) != 1 || payload.Tools[0].Function.Name != "status" {
			t.Errorf("request payload = %+v, err = %v", payload, err)
		}
		writer.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(writer, ": heartbeat\r\nevent: message\r\nid: 1\r\n\r\ndata:{\"choices\":[{\"delta\":{\"content\":\"构建\"}}]}\r\n\r\n")
		if err := http.NewResponseController(writer).Flush(); err != nil {
			t.Errorf("flush first delta: %v", err)
			return
		}
		select {
		case <-firstDelta:
		case <-request.Context().Done():
			t.Error("request ended before receiving the first delta callback")
			return
		}
		_, _ = io.WriteString(writer, "data: {\"choices\":[{\"delta\":{\"content\":null}}]}\n\ndata: {\"choices\":[{\"delta\":{\"content\":\" 完成\"}}]}\n\ndata: [DONE]")
	})
	var deltas []string
	result, err := client.CompleteStream(t.Context(), port.CompletionRequest{
		Messages: []port.Message{{Role: "user", Content: "Build status"}},
		Tools:    []port.ToolDefinition{{Name: "status", InputSchema: json.RawMessage(`{"type":"object"}`)}},
	}, func(delta string) {
		deltas = append(deltas, delta)
		if len(deltas) == 1 {
			firstDelta <- struct{}{}
		}
	})
	if err != nil || result.Content != "构建 完成" || len(result.ToolCalls) != 0 || !slices.Equal(deltas, []string{"构建", " 完成"}) {
		t.Fatalf("result = %+v, deltas = %q, err = %v", result, deltas, err)
	}
}

func TestCompleteStreamAggregatesSparseToolCallsInIndexOrder(t *testing.T) {
	client := completionTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(writer, `data: {"choices":[{"delta":{"tool_calls":[{"index":8,"id":"call_8","function":{"name":"logs","arguments":"{\"offset\":"}}]}}]}

data: {"choices":[{"delta":{"tool_calls":[{"index":2,"id":"call_2","function":{"name":"sta","arguments":"{\"run_id\":\""}},{"index":8,"function":{"arguments":"42}"}}]}}]}

data: {"choices":[{"delta":{"tool_calls":[{"index":2,"function":{"name":"tus","arguments":"run\"}"}}]}}]}

data: {"choices":[],"usage":{"total_tokens":21}}

data: [DONE]

`)
	})
	result, err := client.CompleteStream(t.Context(), port.CompletionRequest{}, nil)
	want := []port.ToolCall{
		{Id: "call_2", Name: "status", Arguments: json.RawMessage(`{"run_id":"run"}`)},
		{Id: "call_8", Name: "logs", Arguments: json.RawMessage(`{"offset":42}`)},
	}
	if err != nil || !reflect.DeepEqual(result.ToolCalls, want) {
		t.Fatalf("tool calls = %+v, err = %v", result.ToolCalls, err)
	}
}

func TestCompleteStreamReadsLongToolArgumentsLine(t *testing.T) {
	arguments := `{"body":"` + strings.Repeat("a", 70*1024) + `"}`
	client := completionTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprintf(writer, "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"call\",\"function\":{\"name\":\"archive\",\"arguments\":%q}}]}}]}\n\ndata: [DONE]\n\n", arguments)
	})
	result, err := client.CompleteStream(t.Context(), port.CompletionRequest{}, nil)
	if err != nil || len(result.ToolCalls) != 1 || string(result.ToolCalls[0].Arguments) != arguments {
		t.Fatalf("long arguments round trip failed, calls = %d, err = %v", len(result.ToolCalls), err)
	}
}

func TestCompleteStreamCancelsOpenResponse(t *testing.T) {
	closed := make(chan struct{})
	client := completionTestClient(t, func(writer http.ResponseWriter, request *http.Request) {
		defer close(closed)
		writer.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(writer, "data: {\"choices\":[{\"delta\":{\"content\":\"partial\"}}]}\n\n")
		if err := http.NewResponseController(writer).Flush(); err != nil {
			t.Errorf("flush delta: %v", err)
			return
		}
		<-request.Context().Done()
	})
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	_, err := client.CompleteStream(ctx, port.CompletionRequest{}, func(delta string) {
		if delta != "partial" {
			t.Errorf("delta = %q", delta)
		}
		cancel()
	})
	if err != context.Canceled {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	select {
	case <-closed:
	case <-time.After(2 * time.Second):
		t.Fatal("server did not observe stream cancellation")
	}
}

func TestCompleteStreamPropagatesDeadline(t *testing.T) {
	client := completionTestClient(t, func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "text/event-stream")
		if err := http.NewResponseController(writer).Flush(); err != nil {
			t.Errorf("flush headers: %v", err)
			return
		}
		<-request.Context().Done()
	})
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	if _, err := client.CompleteStream(ctx, port.CompletionRequest{}, nil); err != context.DeadlineExceeded {
		t.Fatalf("error = %v, want context.DeadlineExceeded", err)
	}
}

func TestCompleteStreamReturnsUnavailableForProviderFailures(t *testing.T) {
	for _, test := range []struct {
		name   string
		status int
		body   string
	}{
		{"non 2xx", http.StatusBadGateway, `{"error":{"message":"provider failure"}}`},
		{"invalid chunk", http.StatusOK, "data: {\n\ndata: [DONE]\n\n"},
		{"invalid arguments", http.StatusOK, "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"function\":{\"name\":\"status\",\"arguments\":\"{\"}}]}}]}\n\ndata: [DONE]\n\n"},
		{"missing DONE", http.StatusOK, "data: {\"choices\":[{\"delta\":{\"content\":\"partial\"}}]}\n\n"},
		{"stream error event", http.StatusOK, "data: {\"error\":{\"message\":\"provider failure\"}}\n\ndata: [DONE]\n\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := completionTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
				writer.WriteHeader(test.status)
				_, _ = io.WriteString(writer, test.body)
			})
			if _, err := client.CompleteStream(t.Context(), port.CompletionRequest{}, nil); !apperror.IsKind(err, apperror.KindUnavailable) {
				t.Fatalf("error = %v, want unavailable", err)
			}
		})
	}
}

func TestCompleteStreamRequiresConfiguration(t *testing.T) {
	if _, err := (Client{}).CompleteStream(t.Context(), port.CompletionRequest{}, nil); !apperror.IsKind(err, apperror.KindUnavailable) {
		t.Fatalf("error = %v, want unavailable", err)
	}
}
