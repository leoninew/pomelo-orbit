package transport

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	logdto "github.com/leoninew/pomelo-orbit/internal/application/logstream/dto"
	logstream "github.com/leoninew/pomelo-orbit/internal/application/logstream/usecase"
)

func TestLogStreamFlushesAndCancelsSourceWhenClientCloses(t *testing.T) {
	gin.SetMode(gin.TestMode)
	stopped := make(chan struct{})
	router := gin.New()
	router.GET("/stream", func(c *gin.Context) {
		WriteLogStream(c, logstream.Subscription{SourceId: "source", Close: func() error { return nil }, Run: func(ctx context.Context, emit logdto.Emit) error {
			defer close(stopped)
			if err := emit(logdto.Event{Type: "chunk", SourceId: "source", Data: []byte("live"), Cursor: "cursor"}); err != nil {
				return err
			}
			<-ctx.Done()
			return ctx.Err()
		}})
	})
	server := httptest.NewServer(router)
	defer server.Close()
	client := &http.Client{Timeout: 3 * time.Second}
	response, err := client.Get(server.URL + "/stream")
	if err != nil {
		t.Fatal(err)
	}
	if response.Header.Get("X-Accel-Buffering") != "no" {
		t.Fatal("proxy buffering was not disabled")
	}
	reader := bufio.NewReader(response.Body)
	first, err := reader.ReadString('\n')
	if err != nil || !strings.Contains(first, `"type":"ready"`) {
		t.Fatalf("first event = %s, %v", first, err)
	}
	_, _ = reader.ReadString('\n')
	chunk, err := reader.ReadString('\n')
	if err != nil || !strings.Contains(chunk, `"data_base64":"bGl2ZQ=="`) {
		t.Fatalf("chunk = %s, %v", chunk, err)
	}
	_ = response.Body.Close()
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("client close did not cancel source")
	}
}

func TestLogStreamEmitsStructuredReadError(t *testing.T) {
	router := gin.New()
	router.GET("/stream", func(c *gin.Context) {
		WriteLogStream(c, logstream.Subscription{Close: func() error { return nil }, Run: func(context.Context, logdto.Emit) error { return io.ErrUnexpectedEOF }})
	})
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/stream", nil))
	if !strings.Contains(recorder.Body.String(), `"type":"error"`) || !strings.Contains(recorder.Body.String(), `"retryable":true`) {
		t.Fatalf("error stream = %s", recorder.Body.String())
	}
}

func TestWriteLogStreamDeduplicatesCloseGuardsNilAndRecoversPanic(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("nil Run writes 500 JSON and closes once", func(t *testing.T) {
		closeCalls := 0
		router := gin.New()
		router.GET("/stream", func(c *gin.Context) {
			WriteLogStream(c, logstream.Subscription{Close: func() error { closeCalls++; return nil }})
		})
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/stream", nil))
		if rec.Code != http.StatusInternalServerError || closeCalls != 1 {
			t.Fatalf("status=%d closeCalls=%d body=%s", rec.Code, closeCalls, rec.Body.String())
		}
	})

	t.Run("nil Close and single Close invocation on normal completion", func(t *testing.T) {
		closeCalls := 0
		router := gin.New()
		router.GET("/nil-close", func(c *gin.Context) {
			WriteLogStream(c, logstream.Subscription{
				SourceId: "src",
				Run:      func(context.Context, logdto.Emit) error { return nil },
			})
		})
		router.GET("/once-close", func(c *gin.Context) {
			WriteLogStream(c, logstream.Subscription{
				SourceId: "src",
				Close:    func() error { closeCalls++; return nil },
				Run:      func(context.Context, logdto.Emit) error { return nil },
			})
		})
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/nil-close", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("nil-close status = %d", rec.Code)
		}
		rec = httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/once-close", nil))
		if rec.Code != http.StatusOK || closeCalls != 1 {
			t.Fatalf("once-close status=%d closeCalls=%d", rec.Code, closeCalls)
		}
	})

	t.Run("panic in Run is recovered, recorded in c.Errors, and emits 500 error event without deadlock", func(t *testing.T) {
		var recordedErr error
		closeCalls := 0
		router := gin.New()
		router.GET("/panic", func(c *gin.Context) {
			WriteLogStream(c, logstream.Subscription{
				SourceId: "src",
				Close:    func() error { closeCalls++; return nil },
				Run: func(context.Context, logdto.Emit) error {
					panic("boom in stream")
				},
			})
			if last := c.Errors.Last(); last != nil {
				recordedErr = last.Err
			}
		})
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/panic", nil))
		if closeCalls != 1 {
			t.Fatalf("closeCalls = %d, want 1", closeCalls)
		}
		if recordedErr == nil || !strings.Contains(recordedErr.Error(), "boom in stream") {
			t.Fatalf("expected panic error recorded in c.Errors, got %v", recordedErr)
		}
		if !strings.Contains(rec.Body.String(), `"type":"error"`) || !strings.Contains(rec.Body.String(), `"http_status":500`) {
			t.Fatalf("unexpected panic SSE body: %s", rec.Body.String())
		}
	})
}
