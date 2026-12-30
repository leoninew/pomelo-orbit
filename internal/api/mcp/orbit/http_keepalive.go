package orbit

import (
	"context"
	"mime"
	"net/http"
	"strings"
	"sync"
	"time"
)

var sseKeepaliveFrame = []byte(": keepalive\n\n")

type sseKeepaliveResponseWriter struct {
	rw       http.ResponseWriter
	ctx      context.Context
	interval time.Duration

	mu          sync.Mutex
	wroteHeader bool
	disabled    bool
	closed      bool
	started     bool
	stopCh      chan struct{}
	wg          sync.WaitGroup
}

func newSSEKeepaliveResponseWriter(rw http.ResponseWriter, ctx context.Context, interval time.Duration) *sseKeepaliveResponseWriter {
	return &sseKeepaliveResponseWriter{
		rw:       rw,
		ctx:      ctx,
		interval: interval,
	}
}

func (w *sseKeepaliveResponseWriter) Header() http.Header {
	return w.rw.Header()
}

func (w *sseKeepaliveResponseWriter) Unwrap() http.ResponseWriter {
	return w.rw
}

func (w *sseKeepaliveResponseWriter) WriteHeader(statusCode int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.wroteHeader {
		return
	}
	w.wroteHeader = true
	w.rw.WriteHeader(statusCode)
	if statusCode == http.StatusOK && isSSEContentType(w.rw.Header().Get("Content-Type")) {
		w.startKeepaliveLocked()
	} else {
		w.disableLocked()
	}
}

func (w *sseKeepaliveResponseWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.wroteHeader {
		w.wroteHeader = true
		if isSSEContentType(w.rw.Header().Get("Content-Type")) {
			w.startKeepaliveLocked()
		} else {
			w.disableLocked()
		}
	}
	return w.rw.Write(p)
}

func (w *sseKeepaliveResponseWriter) Flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	_ = http.NewResponseController(w.rw).Flush()
}

// armKeepalive starts periodic SSE keepalive frames for an in-flight POST tool
// call. Callers invoke it only after go-sdk has finished setting response
// headers and dispatched the request over the session channel, guaranteeing
// happens-before visibility of Content-Type without concurrent Header mutation.
func (w *sseKeepaliveResponseWriter) armKeepalive() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed || w.disabled || w.started || w.ctx.Err() != nil {
		return
	}
	if !isSSEContentType(w.rw.Header().Get("Content-Type")) {
		w.disableLocked()
		return
	}
	w.startKeepaliveLocked()
}

func (w *sseKeepaliveResponseWriter) startKeepaliveLocked() {
	if w.started || w.disabled || w.closed || w.interval <= 0 || w.ctx.Err() != nil {
		return
	}
	w.started = true
	stopCh := make(chan struct{})
	w.stopCh = stopCh
	w.wg.Add(1)
	go w.runKeepalive(stopCh)
}

func (w *sseKeepaliveResponseWriter) disableLocked() {
	w.disabled = true
	if w.stopCh != nil {
		close(w.stopCh)
		w.stopCh = nil
	}
}

func (w *sseKeepaliveResponseWriter) close() {
	w.mu.Lock()
	w.closed = true
	if w.stopCh != nil {
		close(w.stopCh)
		w.stopCh = nil
	}
	w.mu.Unlock()
	w.wg.Wait()
}

func (w *sseKeepaliveResponseWriter) runKeepalive(stopCh <-chan struct{}) {
	defer w.wg.Done()
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		select {
		case <-stopCh:
			return
		case <-w.ctx.Done():
			return
		case <-ticker.C:
			if !w.writeKeepalive() {
				return
			}
		}
	}
}

func (w *sseKeepaliveResponseWriter) writeKeepalive() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed || w.disabled || w.ctx.Err() != nil {
		return false
	}
	if !w.wroteHeader {
		w.wroteHeader = true
		w.rw.WriteHeader(http.StatusOK)
	}
	if _, err := w.rw.Write(sseKeepaliveFrame); err != nil {
		w.disableLocked()
		return false
	}
	_ = http.NewResponseController(w.rw).Flush()
	return true
}

func isSSEContentType(contentType string) bool {
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return strings.HasPrefix(strings.ToLower(strings.TrimSpace(contentType)), "text/event-stream")
	}
	return strings.EqualFold(mediaType, "text/event-stream")
}
