package terminal

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/gin-gonic/gin"
	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	environmentsvc "github.com/leoninew/pomelo-orbit/internal/application/environment/usecase"
)

const Protocol = "orbit-terminal-v1"
const terminalProtocol = Protocol

var (
	terminalWriteTimeout        = 10 * time.Second
	terminalControlCloseTimeout = time.Second
	terminalPingInterval        = 30 * time.Second
	terminalPingTimeout         = 10 * time.Second
	terminalConnectLimit        = environmentsvc.TerminalConnectLimit
)

type Application interface {
	ConfirmConnection(context.Context, environmentsvc.TerminalGrant, string) (environmentsvc.TerminalGrant, error)
	ValidateSession(context.Context, environmentsvc.TerminalGrant) error
	MonitorSession(context.Context, environmentsvc.TerminalGrant, func() time.Time) string
	RuntimeUsername(environmentsvc.TerminalGrant) string
}

type Control struct {
	Type string `json:"type"`
	Cols int    `json:"cols,omitempty"`
	Rows int    `json:"rows,omitempty"`
	Code int    `json:"code,omitempty"`
}

type terminalMessage struct {
	typeOf websocket.MessageType
	data   []byte
}

func Serve(c *gin.Context, grant environmentsvc.TerminalGrant, application Application, runner environmentport.TerminalRunner, logger *slog.Logger, origins []string) {
	if logger == nil {
		logger = slog.Default()
	}
	if c == nil || application == nil || runner == nil {
		if c != nil {
			c.AbortWithStatus(http.StatusInternalServerError)
		}
		return
	}
	conn, err := websocket.Accept(c.Writer, c.Request, &websocket.AcceptOptions{
		Subprotocols: []string{terminalProtocol}, OriginPatterns: origins,
	})
	if err != nil {
		return
	}
	defer func() { _ = conn.CloseNow() }()
	conn.SetReadLimit(64 * 1024)

	connCtx, cancelConn := context.WithCancel(c.Request.Context())
	defer cancelConn()
	ioCtx, cancelIO := context.WithCancel(connCtx)
	defer cancelIO()

	events := make(chan string, 16)
	emitEvent := func(reason string) {
		select {
		case events <- reason:
		default:
		}
	}
	sessionTimer := time.AfterFunc(environmentsvc.TerminalSessionLimit, func() { emitEvent("session_limit") })
	defer sessionTimer.Stop()

	messages := make(chan terminalMessage, 64)
	var wg sync.WaitGroup
	runWorker := func(name string, fn func()) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() {
				if recovered := recover(); recovered != nil {
					logger.Error("environment terminal goroutine panicked", "worker", name, "panic", recovered, "stack", string(debug.Stack()))
					emitEvent("internal_error")
					cancelIO()
				}
			}()
			fn()
		}()
	}

	// Keep reading while SSH connects or waits for input, so closing the browser
	// also cancels a blocked SSH handshake or write.
	runWorker("reader", func() {
		for {
			messageType, data, readErr := conn.Read(connCtx)
			if readErr != nil {
				emitEvent("connection_closed")
				cancelConn()
				return
			}
			select {
			case messages <- terminalMessage{typeOf: messageType, data: data}:
			case <-ioCtx.Done():
				return
			default:
				emitEvent("input_overflow")
				cancelIO()
				return
			}
		}
	})

	sessionCtx, cancelSession := context.WithCancel(connCtx)
	defer cancelSession()
	connectCtx, connectCancel := context.WithTimeout(connCtx, terminalConnectLimit)
	stopConnectTimeout := context.AfterFunc(connectCtx, cancelSession)

	failConnect := func(connectErr error) {
		stopConnectTimeout()
		connectCancel()
		logger.Error("environment terminal connection failed", "actor_id", grant.ActorId, "project_id", grant.ProjectId,
			"environment_id", grant.Target.Environment.Id, "access_id", grant.Target.Access.Id, "target_type", grant.Target.Access.TargetType,
			"error", connectErr)
		if connCtx.Err() == nil {
			notifyCtx, notifyCancel := context.WithTimeout(connCtx, terminalControlCloseTimeout)
			_ = writeTerminalControl(notifyCtx, conn, Control{Type: "connection_failed"})
			notifyCancel()
			_ = conn.Close(websocket.StatusInternalError, "connection_failed")
		}
		cancelIO()
		cancelConn()
		cancelSession()
		wg.Wait()
	}

	session, err := runner.StartTerminal(sessionCtx, grant.Target, 80, 24)
	if err != nil {
		failConnect(err)
		return
	}
	var closeSessionOnce sync.Once
	closeSession := func() {
		closeSessionOnce.Do(func() {
			_ = session.Close()
		})
	}
	defer closeSession()

	fingerprint := ""
	if metadata, ok := session.(environmentport.TerminalHostKey); ok {
		fingerprint = metadata.HostKeyFingerprint()
	}
	grant, err = application.ConfirmConnection(connectCtx, grant, fingerprint)
	if err != nil || !stopConnectTimeout() {
		if err == nil {
			err = context.DeadlineExceeded
		}
		closeSession()
		failConnect(err)
		return
	}
	connectCancel()

	if err := writeTerminalControl(connCtx, conn, Control{Type: "ready"}); err != nil {
		cancelIO()
		cancelConn()
		cancelSession()
		closeSession()
		wg.Wait()
		return
	}

	started := time.Now()
	logger.Info("environment terminal connected", "actor_id", grant.ActorId, "project_id", grant.ProjectId,
		"environment_id", grant.Target.Environment.Id, "access_id", grant.Target.Access.Id, "target_type", grant.Target.Access.TargetType,
		"runtime_username", application.RuntimeUsername(grant))

	var lastActivity atomic.Int64
	lastActivity.Store(started.UnixNano())
	outputDone := make(chan struct{})

	runWorker("ping", func() {
		ticker := time.NewTicker(terminalPingInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ioCtx.Done():
				return
			case <-ticker.C:
				pingCtx, pingCancel := context.WithTimeout(ioCtx, terminalPingTimeout)
				pingErr := conn.Ping(pingCtx)
				pingCancel()
				if pingErr != nil {
					if ioCtx.Err() == nil {
						emitEvent("connection_closed")
					}
					return
				}
			}
		}
	})

	runWorker("output", func() {
		defer close(outputDone)
		buffer := make([]byte, 16*1024)
		for {
			n, readErr := session.Output().Read(buffer)
			if n > 0 {
				if ioCtx.Err() != nil {
					return
				}
				if err := writeTerminalBinary(ioCtx, conn, buffer[:n]); err != nil {
					emitEvent("connection_closed")
					return
				}
				lastActivity.Store(time.Now().UnixNano())
			}
			if readErr != nil {
				if !errors.Is(readErr, io.EOF) && ioCtx.Err() == nil {
					emitEvent("output_failed")
				}
				return
			}
		}
	})

	runWorker("wait", func() {
		code, waitErr := session.Wait()
		<-outputDone
		if waitErr != nil {
			code = 1
		}
		if ioCtx.Err() == nil {
			_ = writeTerminalControl(ioCtx, conn, Control{Type: "exit", Code: code})
			emitEvent("remote_exit")
		}
	})

	runWorker("input", func() {
		for {
			var message terminalMessage
			select {
			case message = <-messages:
			case <-ioCtx.Done():
				return
			}
			if message.typeOf == websocket.MessageBinary {
				checkCtx, checkCancel := context.WithTimeout(ioCtx, 5*time.Second)
				checkErr := application.ValidateSession(checkCtx, grant)
				checkCancel()
				if checkErr != nil {
					emitEvent("access_or_target_changed")
					return
				}
				lastActivity.Store(time.Now().UnixNano())
				if _, err := session.Input().Write(message.data); err != nil {
					emitEvent("input_failed")
					return
				}
				continue
			}
			var control Control
			if message.typeOf != websocket.MessageText || json.Unmarshal(message.data, &control) != nil ||
				control.Type != "resize" || control.Cols < 1 || control.Cols > 500 || control.Rows < 1 || control.Rows > 200 {
				emitEvent("invalid_message")
				return
			}
			checkCtx, checkCancel := context.WithTimeout(ioCtx, 5*time.Second)
			checkErr := application.ValidateSession(checkCtx, grant)
			checkCancel()
			if checkErr != nil {
				emitEvent("access_or_target_changed")
				return
			}
			lastActivity.Store(time.Now().UnixNano())
			if err := session.Resize(control.Cols, control.Rows); err != nil {
				emitEvent("resize_failed")
				return
			}
		}
	})

	runWorker("monitor", func() {
		reason := application.MonitorSession(ioCtx, grant, func() time.Time {
			return time.Unix(0, lastActivity.Load())
		})
		if reason != "" {
			emitEvent(reason)
		}
	})

	reason := "session_limit"
	select {
	case reason = <-events:
	case <-connCtx.Done():
		if errors.Is(connCtx.Err(), context.Canceled) {
			reason = "server_shutdown"
			select {
			case reason = <-events:
			default:
			}
		}
	}

	cancelIO()
	if reason == "idle_timeout" || reason == "access_or_target_changed" || reason == "session_limit" || reason == "internal_error" {
		if connCtx.Err() == nil {
			notifyCtx, notifyCancel := context.WithTimeout(connCtx, terminalControlCloseTimeout)
			_ = writeTerminalControl(notifyCtx, conn, Control{Type: reason})
			notifyCancel()
		}
	}
	if connCtx.Err() == nil {
		closeStatus := websocket.StatusNormalClosure
		if reason == "internal_error" {
			closeStatus = websocket.StatusInternalError
		}
		_ = conn.Close(closeStatus, reason)
	}
	cancelConn()
	cancelSession()
	closeSession()
	wg.Wait()

	logger.Info("environment terminal disconnected", "actor_id", grant.ActorId, "project_id", grant.ProjectId,
		"environment_id", grant.Target.Environment.Id, "access_id", grant.Target.Access.Id, "target_type", grant.Target.Access.TargetType,
		"runtime_username", application.RuntimeUsername(grant),
		"duration_ms", time.Since(started).Milliseconds(), "reason", reason)
}

func writeTerminalControl(ctx context.Context, conn *websocket.Conn, control Control) error {
	data, err := json.Marshal(control)
	if err != nil {
		return err
	}
	writeCtx, cancel := context.WithTimeout(ctx, terminalWriteTimeout)
	defer cancel()
	return conn.Write(writeCtx, websocket.MessageText, data)
}

func writeTerminalBinary(ctx context.Context, conn *websocket.Conn, data []byte) error {
	writeCtx, cancel := context.WithTimeout(ctx, terminalWriteTimeout)
	defer cancel()
	return conn.Write(writeCtx, websocket.MessageBinary, data)
}
