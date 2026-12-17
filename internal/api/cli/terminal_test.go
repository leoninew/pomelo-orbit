package cli

import (
	"context"
	"errors"
	"io"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	environmentsvc "github.com/leoninew/pomelo-orbit/internal/application/environment/usecase"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

type cliTerminalSessionFake struct {
	reader     *io.PipeReader
	writer     *io.PipeWriter
	done       chan struct{}
	once       sync.Once
	exitCode   int
	onClose    func()
	closeCalls atomic.Int32
}

func newCLITerminalSessionFake(exitCode int) *cliTerminalSessionFake {
	r, w := io.Pipe()
	return &cliTerminalSessionFake{reader: r, writer: w, done: make(chan struct{}), exitCode: exitCode}
}

func (s *cliTerminalSessionFake) Input() io.WriteCloser { return s.writer }
func (s *cliTerminalSessionFake) Output() io.Reader     { return s.reader }
func (s *cliTerminalSessionFake) Resize(int, int) error { return nil }
func (s *cliTerminalSessionFake) Wait() (int, error) {
	<-s.done
	return s.exitCode, nil
}
func (s *cliTerminalSessionFake) Close() error {
	s.closeCalls.Add(1)
	if s.onClose != nil {
		s.onClose()
	}
	s.once.Do(func() {
		_ = s.writer.Close()
		_ = s.reader.Close()
		close(s.done)
	})
	return nil
}

type cliRunnerFake struct {
	start func(context.Context, environmentport.Target, int, int) (environmentport.TerminalSession, error)
}

func (r cliRunnerFake) StartTerminal(ctx context.Context, target environmentport.Target, cols, rows int) (environmentport.TerminalSession, error) {
	return r.start(ctx, target, cols, rows)
}

type cliTerminalAppFake struct {
	confirm  func(context.Context, environmentsvc.TerminalGrant, string) (environmentsvc.TerminalGrant, error)
	validate func(context.Context, environmentsvc.TerminalGrant) error
	monitor  func(context.Context, environmentsvc.TerminalGrant, func() time.Time) string
}

func (a cliTerminalAppFake) ConfirmConnection(ctx context.Context, grant environmentsvc.TerminalGrant, fp string) (environmentsvc.TerminalGrant, error) {
	if a.confirm != nil {
		return a.confirm(ctx, grant, fp)
	}
	return grant, nil
}

func (a cliTerminalAppFake) ValidateSession(ctx context.Context, grant environmentsvc.TerminalGrant) error {
	if a.validate != nil {
		return a.validate(ctx, grant)
	}
	return nil
}

func (a cliTerminalAppFake) MonitorSession(ctx context.Context, grant environmentsvc.TerminalGrant, last func() time.Time) string {
	if a.monitor != nil {
		return a.monitor(ctx, grant, last)
	}
	<-ctx.Done()
	return ""
}

func TestClampTerminalSize(t *testing.T) {
	for _, tc := range []struct {
		inCols, inRows     int
		wantCols, wantRows int
	}{
		{0, 0, 1, 1},
		{-10, -5, 1, 1},
		{80, 24, 80, 24},
		{600, 300, 500, 200},
		{500, 200, 500, 200},
	} {
		cols, rows := clampTerminalSize(tc.inCols, tc.inRows)
		if cols != tc.wantCols || rows != tc.wantRows {
			t.Fatalf("clampTerminalSize(%d,%d) = (%d,%d), want (%d,%d)", tc.inCols, tc.inRows, cols, rows, tc.wantCols, tc.wantRows)
		}
	}
}

func TestRunTerminalRejectsNilDependencies(t *testing.T) {
	err := runTerminal(context.Background(), Services{}, "prod", "", nil, nil)
	var exitErr *ExitError
	if !errors.As(err, &exitErr) || exitErr.Code != 255 {
		t.Fatalf("nil deps err = %v, want ExitError(255)", err)
	}
}

func withStubbedTermHooks(t *testing.T, cols, rows int, onRestore func()) {
	t.Helper()
	origGetSize := cliGetTermSize
	origMakeRaw := cliMakeTermRaw
	origRestore := cliRestoreTerm
	origEnableOut := cliEnableTermOutput
	cliGetTermSize = func(int) (int, int, error) { return cols, rows, nil }
	cliMakeTermRaw = func(int) (*term.State, error) { return &term.State{}, nil }
	cliRestoreTerm = func(int, *term.State) error {
		if onRestore != nil {
			onRestore()
		}
		return nil
	}
	cliEnableTermOutput = func(*os.File) (func(), error) {
		return func() {}, nil
	}
	t.Cleanup(func() {
		cliGetTermSize = origGetSize
		cliMakeTermRaw = origMakeRaw
		cliRestoreTerm = origRestore
		cliEnableTermOutput = origEnableOut
	})
}

func TestRunTerminalClampsSizeAndRestoresTerminalBeforeSessionClose(t *testing.T) {
	inR, inW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = inR.Close(); _ = inW.Close() }()
	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = outR.Close(); _ = outW.Close() }()

	var order []string
	var mu sync.Mutex
	record := func(step string) {
		mu.Lock()
		order = append(order, step)
		mu.Unlock()
	}

	withStubbedTermHooks(t, 999, 444, func() { record("restore") })

	session := newCLITerminalSessionFake(7)
	session.onClose = func() { record("close") }
	var startCols, startRows int
	runner := cliRunnerFake{
		start: func(_ context.Context, _ environmentport.Target, cols, rows int) (environmentport.TerminalSession, error) {
			startCols, startRows = cols, rows
			go func() {
				time.Sleep(15 * time.Millisecond)
				_ = session.writer.Close()
				session.once.Do(func() { close(session.done) })
			}()
			return session, nil
		},
	}

	err = runTerminalWithApp(context.Background(), "actor", &accessServiceFake{}, cliTerminalAppFake{}, runner, "prod", "", inR, outW)
	var exitErr *ExitError
	if !errors.As(err, &exitErr) || exitErr.Code != 7 {
		t.Fatalf("err = %v, want ExitError(7)", err)
	}
	if startCols != 500 || startRows != 200 {
		t.Fatalf("start size = %dx%d, want 500x200", startCols, startRows)
	}
	if len(order) < 2 || order[0] != "restore" || order[1] != "close" {
		t.Fatalf("cleanup order = %v, want restore before close", order)
	}
	if session.closeCalls.Load() != 1 {
		t.Fatalf("closeCalls = %d, want 1", session.closeCalls.Load())
	}
}

func TestRunTerminalConnectTimeoutCancelExit130AndPanicRecovery(t *testing.T) {
	inR, inW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = inR.Close(); _ = inW.Close() }()
	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = outR.Close(); _ = outW.Close() }()

	t.Run("connect timeout", func(t *testing.T) {
		origLimit := cliTerminalConnectLimit
		cliTerminalConnectLimit = 50 * time.Millisecond
		t.Cleanup(func() { cliTerminalConnectLimit = origLimit })
		withStubbedTermHooks(t, 80, 24, nil)

		runner := cliRunnerFake{
			start: func(ctx context.Context, _ environmentport.Target, _, _ int) (environmentport.TerminalSession, error) {
				<-ctx.Done()
				return nil, ctx.Err()
			},
		}
		err := runTerminalWithApp(context.Background(), "actor", &accessServiceFake{}, cliTerminalAppFake{}, runner, "prod", "", inR, outW)
		var exitErr *ExitError
		if !errors.As(err, &exitErr) || exitErr.Code != 255 {
			t.Fatalf("timeout err = %v, want ExitError(255)", err)
		}
	})

	t.Run("parent cancel maps to exit 130 via failure", func(t *testing.T) {
		withStubbedTermHooks(t, 80, 24, nil)
		ctx, cancel := context.WithCancel(context.Background())
		runner := cliRunnerFake{
			start: func(ctx context.Context, _ environmentport.Target, _, _ int) (environmentport.TerminalSession, error) {
				cancel()
				<-ctx.Done()
				return nil, ctx.Err()
			},
		}
		err := runTerminalWithApp(ctx, "actor", &accessServiceFake{}, cliTerminalAppFake{}, runner, "prod", "", inR, outW)
		mapped := failure(&cobra.Command{}, err, false)
		var exitErr *ExitError
		if !errors.As(mapped, &exitErr) || exitErr.Code != 130 {
			t.Fatalf("cancel mapped err = %v, want ExitError(130)", mapped)
		}
	})

	t.Run("worker panic recovered and terminal restored", func(t *testing.T) {
		var restored atomic.Bool
		withStubbedTermHooks(t, 80, 24, func() { restored.Store(true) })
		session := newCLITerminalSessionFake(0)
		runner := cliRunnerFake{
			start: func(context.Context, environmentport.Target, int, int) (environmentport.TerminalSession, error) {
				return session, nil
			},
		}
		app := cliTerminalAppFake{
			monitor: func(context.Context, environmentsvc.TerminalGrant, func() time.Time) string {
				panic("cli monitor panic")
			},
		}
		err := runTerminalWithApp(context.Background(), "actor", &accessServiceFake{}, app, runner, "prod", "", inR, outW)
		if err == nil || !restored.Load() {
			t.Fatalf("panic recovery err=%v restored=%v", err, restored.Load())
		}
		mapped := failure(&cobra.Command{}, err, false)
		var exitErr *ExitError
		if !errors.As(mapped, &exitErr) || exitErr.Code != 255 {
			t.Fatalf("panic mapped err = %v, want ExitError(255)", mapped)
		}
	})
}
