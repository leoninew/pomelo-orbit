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

func TestCompleteStreamOmitsEmptyToolsAndNormalizesEmptyToolArguments(t *testing.T) {
	var rawRequest map[string]any
	client := completionTestClient(t, func(writer http.ResponseWriter, request *http.Request) {
		if err := json.NewDecoder(request.Body).Decode(&rawRequest); err != nil {
			t.Errorf("decode request: %v", err)
		}
		writer.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(writer, "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"call_0\",\"function\":{\"name\":\"ping\",\"arguments\":\"   \"}}]}}]}\n\ndata: [DONE]\n\n")
	})

	result, err := client.CompleteStream(t.Context(), port.CompletionRequest{
		Messages: []port.Message{{Role: "user", Content: "ping"}},
	}, nil)
	if err != nil {
		t.Fatalf("CompleteStream() error = %v", err)
	}
	if _, exists := rawRequest["tools"]; exists {
		t.Fatalf("empty tools must be omitted from request payload: %#v", rawRequest)
	}
	if _, exists := rawRequest["tool_choice"]; exists {
		t.Fatalf("tool_choice must be omitted when tools are empty: %#v", rawRequest)
	}
	if len(result.ToolCalls) != 1 || string(result.ToolCalls[0].Arguments) != "{}" {
		t.Fatalf("normalized tool call = %+v, want {}", result.ToolCalls)
	}
}

func TestCompleteStreamHeaderTimeoutMapsToRequestTimeoutAndAllowsLongHealthyStream(t *testing.T) {
	t.Run("response header timeout maps to request_timeout", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
			select {
			case <-time.After(500 * time.Millisecond):
			case <-request.Context().Done():
			}
		}))
		defer server.Close()

		client := New(config.LLMConfig{BaseUrl: server.URL + "/v1", ApiKey: "key", Model: "model", Timeout: 80 * time.Millisecond})
		_, err := client.CompleteStream(t.Context(), port.CompletionRequest{Messages: []port.Message{{Role: "user", Content: "hi"}}}, nil)
		if !apperror.IsKind(err, apperror.KindUnavailable) {
			t.Fatalf("err = %v, want unavailable", err)
		}
		if classification := apperror.Classify(err); classification.Code != "request_timeout" {
			t.Fatalf("classification = %+v, want request_timeout", classification)
		}
	})

	t.Run("long healthy stream exceeding Timeout still completes", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
			writer.Header().Set("Content-Type", "text/event-stream")
			writer.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(writer, "data: {\"choices\":[{\"delta\":{\"content\":\"part1 \"}}]}\n\n")
			_ = http.NewResponseController(writer).Flush()
			time.Sleep(160 * time.Millisecond)
			_, _ = io.WriteString(writer, "data: {\"choices\":[{\"delta\":{\"content\":\"part2\"}}]}\n\ndata: [DONE]\n\n")
		}))
		defer server.Close()

		client := New(config.LLMConfig{BaseUrl: server.URL + "/v1", ApiKey: "key", Model: "model", Timeout: 80 * time.Millisecond})
		result, err := client.CompleteStream(t.Context(), port.CompletionRequest{Messages: []port.Message{{Role: "user", Content: "hi"}}}, nil)
		if err != nil || result.Content != "part1 part2" {
			t.Fatalf("long stream result = %+v, err = %v", result, err)
		}
	})
}

func TestCompleteStreamSanitizesUpstreamErrorsAndEnforcesSizeLimits(t *testing.T) {
	t.Run("stream error event hides upstream details in public message", func(t *testing.T) {
		client := completionTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
			writer.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(writer, "data: {\"error\":{\"message\":\"secret internal upstream trace\"}}\n\ndata: [DONE]\n\n")
		})
		_, err := client.CompleteStream(t.Context(), port.CompletionRequest{}, nil)
		if !apperror.IsKind(err, apperror.KindUnavailable) {
			t.Fatalf("err = %v, want unavailable", err)
		}
		if classification := apperror.Classify(err); strings.Contains(classification.Message, "secret internal upstream trace") || classification.Message != "AI assistant provider reported a stream error" {
			t.Fatalf("classification leaked upstream message: %+v", classification)
		}
		if !strings.Contains(err.Error(), "secret internal upstream trace") {
			t.Fatalf("expected server-side cause to preserve diagnostic detail: %v", err)
		}
	})

	t.Run("non 2xx error hides upstream body in public message", func(t *testing.T) {
		client := completionTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
			writer.WriteHeader(http.StatusBadGateway)
			_, _ = io.WriteString(writer, `{"error":{"message":"upstream key invalid"}}`)
		})
		_, err := client.CompleteStream(t.Context(), port.CompletionRequest{}, nil)
		if !apperror.IsKind(err, apperror.KindUnavailable) {
			t.Fatalf("err = %v, want unavailable", err)
		}
		if classification := apperror.Classify(err); strings.Contains(classification.Message, "upstream key invalid") || classification.Message != "AI assistant provider rejected the request" {
			t.Fatalf("classification leaked upstream body: %+v", classification)
		}
		if !strings.Contains(err.Error(), "status 502") {
			t.Fatalf("expected server-side cause to retain status snippet: %v", err)
		}
	})

	t.Run("oversized SSE line rejected", func(t *testing.T) {
		client := completionTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
			writer.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(writer, "data: {\"choices\":[{\"delta\":{\"content\":\""+strings.Repeat("x", 2048)+"\"}}]}\n\ndata: [DONE]\n\n")
		})
		client.maxLineBytes = 512
		if _, err := client.CompleteStream(t.Context(), port.CompletionRequest{}, nil); !apperror.IsKind(err, apperror.KindUnavailable) {
			t.Fatalf("oversized line err = %v, want unavailable", err)
		}
	})

	t.Run("oversized total stream rejected", func(t *testing.T) {
		client := completionTestClient(t, func(writer http.ResponseWriter, _ *http.Request) {
			writer.Header().Set("Content-Type", "text/event-stream")
			for range 10 {
				_, _ = io.WriteString(writer, "data: {\"choices\":[{\"delta\":{\"content\":\"0123456789\"}}]}\n\n")
			}
			_, _ = io.WriteString(writer, "data: [DONE]\n\n")
		})
		client.maxStreamBytes = 128
		if _, err := client.CompleteStream(t.Context(), port.CompletionRequest{}, nil); !apperror.IsKind(err, apperror.KindUnavailable) {
			t.Fatalf("oversized stream err = %v, want unavailable", err)
		}
	})
}
