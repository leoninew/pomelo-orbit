package cli

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	environmentsvc "github.com/leoninew/pomelo-orbit/internal/application/environment/usecase"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

var (
	cliTerminalConnectLimit = environmentsvc.TerminalConnectLimit
	cliGetTermSize          = term.GetSize
	cliMakeTermRaw          = term.MakeRaw
	cliRestoreTerm          = term.Restore
	cliEnableTermOutput     = enableTerminalOutput
)

func sshCommand(deps Dependencies) *cobra.Command {
	var project, access string
	command := &cobra.Command{Use: "ssh", Short: "Open a remote shell (Ctrl+] detaches locally)", Args: cobra.NoArgs}
	command.Flags().StringVar(&project, "project", "", "Exact project code; omit to select interactively")
	command.Flags().StringVar(&access, "access", "", "Optional SSH access ID or name; default: active access on this node")
	command.RunE = func(command *cobra.Command, _ []string) error {
		input, inOK := command.InOrStdin().(*os.File)
		output, outOK := command.OutOrStdout().(*os.File)
		if !inOK || !outOK || !term.IsTerminal(int(input.Fd())) || !term.IsTerminal(int(output.Fd())) {
			return &ExitError{Code: 2, Err: errors.New("env ssh requires stdin and stdout TTYs")}
		}
		services, closeServices, err := deps.Open(command.Context())
		if err != nil {
			return failure(command, err, false)
		}
		defer closeServices()
		if project == "" {
			project, err = selectProject(command.Context(), services, input, output)
			if err != nil {
				return failure(command, err, false)
			}
		}
		if err := runTerminal(command.Context(), services, project, access, input, output); err != nil {
			return failure(command, err, false)
		}
		return nil
	}
	return command
}

func selectProject(ctx context.Context, services Services, input io.Reader, output io.Writer) (string, error) {
	if services.Access == nil {
		return "", errors.New("environment access service is not configured")
	}
	projects, err := services.Access.List(ctx, services.ActorId)
	if err != nil {
		return "", err
	}
	if len(projects) == 0 {
		return "", errors.New("no member-visible SSH environments")
	}
	for index, project := range projects {
		if _, err := fmt.Fprintf(output, "%d. %s (%s) %s@%s:%d\n", index+1, project.Code, project.Name, project.Username, project.Host, project.Port); err != nil {
			return "", err
		}
	}
	if _, err := io.WriteString(output, "Project: "); err != nil {
		return "", err
	}
	type selection struct {
		line string
		err  error
	}
	read := make(chan selection, 1)
	go func() {
		line, err := bufio.NewReader(input).ReadString('\n')
		read <- selection{line, err}
	}()
	var line string
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case result := <-read:
		if result.err != nil {
			return "", result.err
		}
		line = result.line
	}
	selected, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil || selected < 1 || selected > len(projects) {
		return "", &ExitError{Code: 2, Err: errors.New("invalid project selection")}
	}
	return projects[selected-1].Code, nil
}

func clampTerminalSize(columns, rows int) (int, int) {
	if columns < 1 {
		columns = 1
	} else if columns > 500 {
		columns = 500
	}
	if rows < 1 {
		rows = 1
	} else if rows > 200 {
		rows = 200
	}
	return columns, rows
}

type terminalSessionApp interface {
	ConfirmConnection(context.Context, environmentsvc.TerminalGrant, string) (environmentsvc.TerminalGrant, error)
	ValidateSession(context.Context, environmentsvc.TerminalGrant) error
	MonitorSession(context.Context, environmentsvc.TerminalGrant, func() time.Time) string
}

func runTerminal(ctx context.Context, services Services, project string, access string, input, output *os.File) error {
	if services.Terminal == nil {
		return &ExitError{Code: 255, Err: errors.New("terminal dependencies are not configured")}
	}
	return runTerminalWithApp(ctx, services.ActorId, services.Access, services.Terminal, services.TerminalRunner, project, access, input, output)
}

func runTerminalWithApp(ctx context.Context, actorId string, accessSvc EnvironmentAccess, terminalApp terminalSessionApp, runner environmentport.TerminalRunner, project string, access string, input, output *os.File) error {
	if accessSvc == nil || terminalApp == nil || runner == nil || input == nil || output == nil {
		return &ExitError{Code: 255, Err: errors.New("terminal dependencies are not configured")}
	}
	grant, release, err := accessSvc.AcquireTerminal(ctx, actorId, project, access)
	if err != nil {
		return err
	}
	defer release()

	ctx, cancel := context.WithTimeout(ctx, environmentsvc.TerminalSessionLimit)
	defer cancel()

	rawCols, rawRows, err := cliGetTermSize(int(output.Fd()))
	if err != nil {
		return err
	}
	columns, rows := clampTerminalSize(rawCols, rawRows)

	sessionCtx, cancelSession := context.WithCancel(ctx)
	defer cancelSession()
	connectCtx, connectCancel := context.WithTimeout(ctx, cliTerminalConnectLimit)
	stopConnectTimeout := context.AfterFunc(connectCtx, cancelSession)

	session, err := runner.StartTerminal(sessionCtx, grant.Target, columns, rows)
	if err != nil {
		stopConnectTimeout()
		connectCancel()
		if errors.Is(ctx.Err(), context.Canceled) {
			return context.Canceled
		}
		return &ExitError{Code: 255, Err: errors.New("SSH connection or authentication failed")}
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
	grant, err = terminalApp.ConfirmConnection(connectCtx, grant, fingerprint)
	if err != nil || !stopConnectTimeout() {
		connectCancel()
		closeSession()
		if errors.Is(ctx.Err(), context.Canceled) {
			return context.Canceled
		}
		if err == nil {
			err = errors.New("SSH connection timed out")
		}
		return &ExitError{Code: 255, Err: err}
	}
	connectCancel()

	restoreOutput, err := cliEnableTermOutput(output)
	if err != nil {
		return err
	}
	raw, err := cliMakeTermRaw(int(input.Fd()))
	if err != nil {
		restoreOutput()
		return err
	}

	var restoreOnce sync.Once
	restoreTerminal := func() {
		restoreOnce.Do(func() {
			_ = cliRestoreTerm(int(input.Fd()), raw)
			restoreOutput()
		})
	}

	var activity atomic.Int64
	activity.Store(time.Now().UnixNano())
	events := make(chan error, 8)
	report := func(err error) {
		select {
		case events <- err:
		default:
		}
	}

	var wg sync.WaitGroup
	runWorker := func(fn func()) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() {
				if recovered := recover(); recovered != nil {
					report(fmt.Errorf("terminal worker panicked: %v", recovered))
				}
			}()
			fn()
		}()
	}

	defer func() {
		restoreTerminal()
		cancel()
		cancelSession()
		closeSession()
		wg.Wait()
	}()

	outputDone := make(chan struct{})
	runWorker(func() {
		defer close(outputDone)
		_, err := io.Copy(activityWriter{output, &activity}, session.Output())
		if err != nil && ctx.Err() == nil {
			report(err)
		}
	})

	// This reads the process-owned TTY. The CLI process ends with this shell;
	// the remote streams and terminal mode are closed/restored before it exits.
	go func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				report(fmt.Errorf("terminal input panicked: %v", recovered))
			}
		}()
		buffer := make([]byte, 4096)
		for {
			n, readErr := input.Read(buffer)
			if ctx.Err() != nil {
				return
			}
			data := buffer[:n]
			detach := bytes.IndexByte(data, 0x1d)
			if detach >= 0 {
				data = data[:detach]
			}
			if len(data) != 0 {
				checkCtx, stop := context.WithTimeout(ctx, 5*time.Second)
				err := terminalApp.ValidateSession(checkCtx, grant)
				stop()
				if err == nil {
					_, err = session.Input().Write(data)
				}
				if err != nil {
					report(err)
					return
				}
				activity.Store(time.Now().UnixNano())
			}
			if detach >= 0 || readErr != nil {
				report(nil)
				return
			}
		}
	}()

	runWorker(func() {
		reason := terminalApp.MonitorSession(ctx, grant, func() time.Time { return time.Unix(0, activity.Load()) })
		if reason != "" {
			report(errors.New(reason))
		}
	})

	runWorker(func() {
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				cols, lines, err := cliGetTermSize(int(output.Fd()))
				if err == nil && cols > 0 && lines > 0 {
					cols, lines = clampTerminalSize(cols, lines)
					if cols != columns || lines != rows {
						if err := session.Resize(cols, lines); err != nil {
							report(err)
							return
						}
						columns, rows = cols, lines
					}
				}
			}
		}
	})

	completed := make(chan error, 1)
	runWorker(func() {
		code, err := session.Wait()
		<-outputDone
		if err != nil {
			completed <- &ExitError{Code: 255, Err: err}
		} else if code != 0 {
			completed <- &ExitError{Code: code}
		} else {
			completed <- nil
		}
	})

	select {
	case err := <-completed:
		return err
	case err := <-events:
		return err
	case <-ctx.Done():
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return &ExitError{Code: 255, Err: errors.New("terminal session limit reached")}
		}
		return context.Canceled
	}
}

type activityWriter struct {
	writer   io.Writer
	activity *atomic.Int64
}

func (w activityWriter) Write(data []byte) (int, error) {
	n, err := w.writer.Write(data)
	if n > 0 {
		w.activity.Store(time.Now().UnixNano())
	}
	return n, err
}
