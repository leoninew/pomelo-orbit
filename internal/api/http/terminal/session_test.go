package terminal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/gin-gonic/gin"
	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	environmentsvc "github.com/leoninew/pomelo-orbit/internal/application/environment/usecase"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

type stubTerminalSession struct {
	reader     *io.PipeReader
	writer     *io.PipeWriter
	done       chan struct{}
	closeCalls atomic.Int32
	resized    chan [2]int
	once       sync.Once
}

func newStubTerminalSession() *stubTerminalSession {
	r, w := io.Pipe()
	return &stubTerminalSession{reader: r, writer: w, done: make(chan struct{}), resized: make(chan [2]int, 4)}
}

func (s *stubTerminalSession) Input() io.WriteCloser { return s.writer }
func (s *stubTerminalSession) Output() io.Reader     { return s.reader }
func (s *stubTerminalSession) Resize(cols, rows int) error {
	s.resized <- [2]int{cols, rows}
	return nil
}
func (s *stubTerminalSession) Wait() (int, error) {
	<-s.done
	return 0, nil
}
func (s *stubTerminalSession) Close() error {
	s.closeCalls.Add(1)
	s.once.Do(func() {
		_ = s.writer.Close()
		_ = s.reader.Close()
		close(s.done)
	})
	return nil
}

type stubRunner struct {
	start func(context.Context, environmentport.Target, int, int) (environmentport.TerminalSession, error)
}

func (r stubRunner) StartTerminal(ctx context.Context, target environmentport.Target, cols, rows int) (environmentport.TerminalSession, error) {
	return r.start(ctx, target, cols, rows)
}

type stubApplication struct {
	confirm  func(context.Context, environmentsvc.TerminalGrant, string) (environmentsvc.TerminalGrant, error)
	validate func(context.Context, environmentsvc.TerminalGrant) error
	monitor  func(context.Context, environmentsvc.TerminalGrant, func() time.Time) string
}

func (a stubApplication) ConfirmConnection(ctx context.Context, grant environmentsvc.TerminalGrant, fp string) (environmentsvc.TerminalGrant, error) {
	if a.confirm != nil {
		return a.confirm(ctx, grant, fp)
	}
	return grant, nil
}

func (a stubApplication) ValidateSession(ctx context.Context, grant environmentsvc.TerminalGrant) error {
	if a.validate != nil {
		return a.validate(ctx, grant)
	}
	return nil
}

func (a stubApplication) MonitorSession(ctx context.Context, grant environmentsvc.TerminalGrant, lastActivity func() time.Time) string {
	if a.monitor != nil {
		return a.monitor(ctx, grant, lastActivity)
	}
	<-ctx.Done()
	return ""
}

func (a stubApplication) RuntimeUsername(environmentsvc.TerminalGrant) string { return "orbit" }

func testGrant() environmentsvc.TerminalGrant {
	return environmentsvc.TerminalGrant{
		ActorId:   "actor-1",
		ProjectId: "project-1",
		Target: environmentport.Target{
			Environment: model.Environment{Id: "env-1"},
			Access:      model.EnvironmentAccess{Id: "acc-1", TargetType: model.EnvironmentTargetTypeLocal},
		},
	}
}

func startWSServer(t *testing.T, app Application, runner environmentport.TerminalRunner, logger *slog.Logger) (*httptest.Server, <-chan struct{}) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	finished := make(chan struct{})
	engine := gin.New()
	engine.GET("/ws", func(c *gin.Context) {
		defer close(finished)
		Serve(c, testGrant(), app, runner, logger, nil)
	})
	server := httptest.NewServer(engine)
	t.Cleanup(server.Close)
	return server, finished
}

func readControlFrame(t *testing.T, ctx context.Context, conn *websocket.Conn) Control {
	t.Helper()
	typ, data, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("conn.Read error = %v", err)
	}
	var ctrl Control
	if typ != websocket.MessageText || json.Unmarshal(data, &ctrl) != nil {
		t.Fatalf("unexpected frame type=%v data=%q", typ, data)
	}
	return ctrl
}

func TestServeGuardsNilDependencies(t *testing.T) {
	gin.SetMode(gin.TestMode)
	Serve(nil, testGrant(), nil, nil, nil, nil)

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/ws", nil)
	Serve(c, testGrant(), nil, stubRunner{}, nil, nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("nil application status = %d, want 500", rec.Code)
	}

	rec = httptest.NewRecorder()
	c, _ = gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, "/ws", nil)
	Serve(c, testGrant(), stubApplication{}, nil, nil, nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("nil runner status = %d, want 500", rec.Code)
	}
}

func TestServeConnectTimeoutSendsConnectionFailedAndLogsError(t *testing.T) {
	origLimit := terminalConnectLimit
	terminalConnectLimit = 80 * time.Millisecond
	t.Cleanup(func() { terminalConnectLimit = origLimit })

	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, nil))
	server, finished := startWSServer(t, stubApplication{}, stubRunner{
		start: func(ctx context.Context, _ environmentport.Target, _, _ int) (environmentport.TerminalSession, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		},
	}, logger)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, server.URL+"/ws", &websocket.DialOptions{Subprotocols: []string{Protocol}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.CloseNow() }()

	ctrl := readControlFrame(t, ctx, conn)
	if ctrl.Type != "connection_failed" {
		t.Fatalf("control = %+v, want connection_failed", ctrl)
	}
	_, _, _ = conn.Read(ctx)
	select {
	case <-finished:
	case <-time.After(3 * time.Second):
		t.Fatal("Serve did not finish after connect timeout")
	}
	if !strings.Contains(logBuf.String(), "environment terminal connection failed") {
		t.Fatalf("expected structured connection failure log, got %q", logBuf.String())
	}
}

func TestServeRecoversFromGoroutinePanicAndClosesSessionOnce(t *testing.T) {
	session := newStubTerminalSession()
	var logBuf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logBuf, nil))
	server, finished := startWSServer(t, stubApplication{
		monitor: func(context.Context, environmentsvc.TerminalGrant, func() time.Time) string {
			panic("monitor exploded")
		},
	}, stubRunner{
		start: func(context.Context, environmentport.Target, int, int) (environmentport.TerminalSession, error) {
			return session, nil
		},
	}, logger)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, server.URL+"/ws", &websocket.DialOptions{Subprotocols: []string{Protocol}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.CloseNow() }()

	if ctrl := readControlFrame(t, ctx, conn); ctrl.Type != "ready" {
		t.Fatalf("first control = %+v, want ready", ctrl)
	}
	if ctrl := readControlFrame(t, ctx, conn); ctrl.Type != "internal_error" {
		t.Fatalf("panic control = %+v, want internal_error", ctrl)
	}
	_, _, _ = conn.Read(ctx)
	select {
	case <-finished:
	case <-time.After(3 * time.Second):
		t.Fatal("Serve did not finish after worker panic")
	}
	if got := session.closeCalls.Load(); got != 1 {
		t.Fatalf("session.Close() calls = %d, want 1", got)
	}
	if !strings.Contains(logBuf.String(), "environment terminal goroutine panicked") {
		t.Fatalf("expected panic log, got %q", logBuf.String())
	}
}

func TestServeResizeValidatesSessionBeforeResizingOrUpdatingActivity(t *testing.T) {
	session := newStubTerminalSession()
	var activityGetter func() time.Time
	monitorStarted := make(chan struct{})
	var validateErr atomic.Bool
	server, finished := startWSServer(t, stubApplication{
		validate: func(context.Context, environmentsvc.TerminalGrant) error {
			if validateErr.Load() {
				return errors.New("revoked")
			}
			return nil
		},
		monitor: func(ctx context.Context, _ environmentsvc.TerminalGrant, last func() time.Time) string {
			activityGetter = last
			close(monitorStarted)
			<-ctx.Done()
			return ""
		},
	}, stubRunner{
		start: func(context.Context, environmentport.Target, int, int) (environmentport.TerminalSession, error) {
			return session, nil
		},
	}, nil)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, server.URL+"/ws", &websocket.DialOptions{Subprotocols: []string{Protocol}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.CloseNow() }()

	if ctrl := readControlFrame(t, ctx, conn); ctrl.Type != "ready" {
		t.Fatalf("first control = %+v, want ready", ctrl)
	}
	<-monitorStarted
	initialActivity := activityGetter()
	time.Sleep(15 * time.Millisecond)

	validateErr.Store(true)
	if err := conn.Write(ctx, websocket.MessageText, []byte(`{"type":"resize","cols":120,"rows":40}`)); err != nil {
		t.Fatal(err)
	}
	if ctrl := readControlFrame(t, ctx, conn); ctrl.Type != "access_or_target_changed" {
		t.Fatalf("revoked resize control = %+v, want access_or_target_changed", ctrl)
	}
	_, _, _ = conn.Read(ctx)
	select {
	case <-finished:
	case <-time.After(3 * time.Second):
		t.Fatal("Serve did not exit after revoked resize")
	}
	select {
	case size := <-session.resized:
		t.Fatalf("revoked resize was forwarded: %v", size)
	default:
	}
	if !activityGetter().Equal(initialActivity) {
		t.Fatalf("rejected resize updated lastActivity: initial=%v got=%v", initialActivity, activityGetter())
	}
	if got := session.closeCalls.Load(); got != 1 {
		t.Fatalf("session.Close() calls = %d, want 1", got)
	}
}
