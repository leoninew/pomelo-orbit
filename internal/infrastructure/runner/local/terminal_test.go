package localrunner

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

type terminalCapture struct {
	mu   sync.Mutex
	text strings.Builder
	done chan struct{}
}

func captureTerminal(session environmentport.TerminalSession) *terminalCapture {
	capture := &terminalCapture{done: make(chan struct{})}
	go func() {
		defer close(capture.done)
		buffer := make([]byte, 4096)
		for {
			n, err := session.Output().Read(buffer)
			if n > 0 {
				capture.mu.Lock()
				_, _ = capture.text.Write(buffer[:n])
				capture.mu.Unlock()
				if strings.Contains(string(buffer[:n]), "\x1b[6n") {
					_, _ = session.Input().Write([]byte("\x1b[1;1R"))
				}
			}
			if err != nil {
				return
			}
		}
	}()
	return capture
}

func (c *terminalCapture) output() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.text.String()
}

func awaitLocalTerminal(t *testing.T, condition func() bool, failure func() string) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal(failure())
}

func startTestLocalTerminal(t *testing.T, directory string) environmentport.TerminalSession {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	t.Cleanup(cancel)
	runner := NewRuntime(func(context.Context, string) (string, error) {
		t.Error("terminal invoked Docker path resolution")
		return "", fmt.Errorf("Docker unavailable")
	})
	session, err := runner.StartTerminal(ctx, environmentport.Target{
		Environment: model.Environment{WorkspaceRoot: directory},
		Access:      model.EnvironmentAccess{TargetType: model.EnvironmentTargetTypeLocal},
	}, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func writeTerminalCommand(t *testing.T, session environmentport.TerminalSession, command string) {
	t.Helper()
	if _, err := session.Input().Write([]byte(command + "\r")); err != nil {
		t.Fatal(err)
	}
}

func TestLocalTerminalWorkspaceResizeExitAndTailWithoutDocker(t *testing.T) {
	t.Setenv("DOCKER_HOST", "tcp://127.0.0.1:1")
	directory := filepath.Join(t.TempDir(), "new-workspace")
	session := startTestLocalTerminal(t, directory)
	capture := captureTerminal(session)
	if err := session.Resize(110, 35); err != nil {
		t.Fatal(err)
	}
	command := `printf 'ORBIT-%s:%s\n' CWD "$PWD"; printf 'ORBIT-%s:%s\n' SIZE "$(stty size)"; printf 'ORBIT-%s:%s\n' HOST "$(hostname)"; printf 'ORBIT-%s\n' TAIL; exit 7`
	if runtime.GOOS == "windows" {
		command = `Write-Output ('ORBIT'+'-CWD:'+(Get-Location).Path); Write-Output ('ORBIT'+'-SIZE:'+ [Console]::WindowWidth+':'+[Console]::WindowHeight); Write-Output ('ORBIT'+'-HOST:'+ [Environment]::MachineName); Write-Output ('ORBIT'+'-TAIL'); exit 7`
	}
	writeTerminalCommand(t, session, command)
	exit := make(chan int, 1)
	go func() { code, _ := session.Wait(); exit <- code }()
	select {
	case code := <-exit:
		if code != 7 {
			t.Fatalf("exit code=%d output=%q", code, capture.output())
		}
	case <-time.After(20 * time.Second):
		t.Fatalf("shell did not exit: %q", capture.output())
	}
	<-capture.done
	output := capture.output()
	if !strings.Contains(output, "ORBIT-CWD:"+directory) || !strings.Contains(output, "ORBIT-TAIL") {
		t.Fatalf("workspace or tail output missing: %q", output)
	}
	size := "ORBIT-SIZE:35 110"
	if runtime.GOOS == "windows" {
		size = "ORBIT-SIZE:110:35"
	}
	if !strings.Contains(output, size) {
		t.Fatalf("actual terminal size missing: %q", output)
	}
	host, err := os.Hostname()
	if err != nil || !strings.Contains(strings.ToLower(output), strings.ToLower("ORBIT-HOST:"+host)) {
		t.Fatalf("terminal did not run where Orbit runs: %q err=%v", output, err)
	}
}

func TestLocalTerminalExpandsHomeWorkspace(t *testing.T) {
	directory := t.TempDir()
	if runtime.GOOS == "windows" {
		t.Setenv("USERPROFILE", directory)
	} else {
		t.Setenv("HOME", directory)
	}
	session := startTestLocalTerminal(t, "~/workspace")
	if info, err := os.Stat(filepath.Join(directory, "workspace")); err != nil || !info.IsDir() {
		t.Fatalf("home workspace missing: %v", err)
	}
	_ = session.Close()
}

func TestLocalTerminalDooDSocket(t *testing.T) {
	if os.Getenv("ORBIT_TEST_DOO_D") != "1" {
		t.Skip("requires an isolated Linux container with Docker CLI and socket")
	}
	session := startTestLocalTerminal(t, t.TempDir())
	capture := captureTerminal(session)
	writeTerminalCommand(t, session, `[ -S /var/run/docker.sock ] && docker version --format '{{.Server.Version}}' >/dev/null && printf 'ORBIT-%s\n' DOOD`)
	awaitLocalTerminal(t, func() bool { return strings.Contains(capture.output(), "ORBIT-DOOD") }, func() string {
		return "container terminal could not use inherited Docker socket: " + capture.output()
	})
}

func TestSanitizedTerminalEnvStripsOrbitSecretsAndPreservesRuntimeVars(t *testing.T) {
	input := []string{
		"PATH=/usr/bin",
		"HOME=/home/orbit",
		"USERPROFILE=C:\\Users\\orbit",
		"DOCKER_HOST=unix:///var/run/docker.sock",
		"SYSTEMROOT=C:\\Windows",
		"COMSPEC=C:\\Windows\\System32\\cmd.exe",
		"TEMP=/tmp",
		"TMP=/tmp",
		"POMELO_ORBIT_JWT__SECRET_KEY=top-secret-jwt",
		"pomelo_orbit_database__url=postgres://secret",
		"ORBIT_MCP_ACCESS_TOKEN=pat-secret",
		"orbit_custom=hidden",
	}
	got := sanitizedTerminalEnv(input)
	joined := strings.Join(got, "\n")
	for _, removed := range []string{"POMELO_ORBIT_JWT__SECRET_KEY", "pomelo_orbit_database__url", "ORBIT_MCP_ACCESS_TOKEN", "orbit_custom"} {
		if strings.Contains(joined, removed) {
			t.Fatalf("sanitizedTerminalEnv did not strip %q: %v", removed, got)
		}
	}
	for _, kept := range []string{"PATH=/usr/bin", "HOME=/home/orbit", "USERPROFILE=C:\\Users\\orbit", "DOCKER_HOST=unix:///var/run/docker.sock", "SYSTEMROOT=C:\\Windows", "COMSPEC=C:\\Windows\\System32\\cmd.exe", "TEMP=/tmp", "TMP=/tmp"} {
		if !strings.Contains(joined, kept) {
			t.Fatalf("sanitizedTerminalEnv dropped required var %q: %v", kept, got)
		}
	}
}

func TestLocalTerminalChildShellDoesNotInheritOrbitSecrets(t *testing.T) {
	t.Setenv("POMELO_ORBIT_JWT__SECRET_KEY", "secret-jwt-should-not-leak")
	t.Setenv("ORBIT_INTERNAL_TOKEN", "secret-orbit-should-not-leak")

	session := startTestLocalTerminal(t, t.TempDir())
	capture := captureTerminal(session)
	command := `printf 'CHECK-JWT=%s;CHECK-ORB=%s;CHECK-PATH=%s\n' "${POMELO_ORBIT_JWT__SECRET_KEY:-}" "${ORBIT_INTERNAL_TOKEN:-}" "${PATH:+present}"; exit 0`
	if runtime.GOOS == "windows" {
		command = `Write-Output ('CHECK-JWT='+$env:POMELO_ORBIT_JWT__SECRET_KEY+';CHECK-ORB='+$env:ORBIT_INTERNAL_TOKEN+';CHECK-PATH='+($(if ($env:PATH) {'present'} else {'missing'}))); exit 0`
	}
	writeTerminalCommand(t, session, command)
	exit := make(chan int, 1)
	go func() { code, _ := session.Wait(); exit <- code }()
	select {
	case <-exit:
	case <-time.After(20 * time.Second):
		t.Fatalf("shell did not exit: %q", capture.output())
	}
	<-capture.done
	output := capture.output()
	if strings.Contains(output, "secret-jwt-should-not-leak") || strings.Contains(output, "secret-orbit-should-not-leak") {
		t.Fatalf("child shell leaked Orbit secrets: %q", output)
	}
	if !strings.Contains(output, "CHECK-JWT=;CHECK-ORB=;CHECK-PATH=present") {
		t.Fatalf("unexpected child shell env check output: %q", output)
	}
}
