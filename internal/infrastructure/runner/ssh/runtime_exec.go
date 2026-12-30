package sshrunner

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"unicode/utf16"

	deploymentport "github.com/leoninew/pomelo-orbit/internal/application/deployment/port"
	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

func (r *Runtime) Run(ctx context.Context, target environmentport.Target, location deploymentport.ServiceLocation, log io.Writer, name string, args ...string) error {
	serviceDir, err := r.ServiceDir(target, location)
	if err != nil {
		return err
	}
	command, display, err := remoteCommand(target.Environment.Platform, serviceDir, name, args...)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(log, "Running: %s\n", display); err != nil {
		return err
	}
	client, cleanup, err := r.openSSH(ctx, target)
	if err != nil {
		return err
	}
	defer cleanup()
	session, err := client.NewSession()
	if err != nil {
		return fmt.Errorf("create SSH session: %w", err)
	}
	defer func() { _ = session.Close() }()
	var output bytes.Buffer
	writer := &synchronizedWriter{writer: io.MultiWriter(&output, log)}
	session.Stdout = writer
	session.Stderr = writer
	if err := session.Run(command); err != nil {
		if detail := boundedRemoteOutput(output.String()); detail != "" {
			return fmt.Errorf("run remote %s: %w\n%s", display, err, detail)
		}
		return fmt.Errorf("run remote %s: %w", display, err)
	}
	return nil
}

func (r *Runtime) Query(ctx context.Context, target environmentport.Target, location deploymentport.ServiceLocation, name string, args ...string) (string, error) {
	serviceDir, err := r.ServiceDir(target, location)
	if err != nil {
		return "", err
	}
	return r.queryAt(ctx, target, serviceDir, nil, name, args...)
}

func (r *Runtime) QueryAtEnvironmentRoot(ctx context.Context, target environmentport.Target, name string, args ...string) (string, error) {
	return r.QueryAtEnvironmentRootInput(ctx, target, nil, name, args...)
}

func (r *Runtime) QueryAtEnvironmentRootInput(ctx context.Context, target environmentport.Target, stdin []byte, name string, args ...string) (string, error) {
	if !target.IsSSH() {
		return "", errors.New("SSH deployment runtime received a non-SSH environment")
	}
	root := normalizeRemotePath(target.Environment.WorkspaceRoot)
	if root == "" {
		return "", errors.New("environment workspace root is required")
	}
	return r.queryAt(ctx, target, root, stdin, name, args...)
}

func (r *Runtime) queryAt(ctx context.Context, target environmentport.Target, workingDirectory string, stdin []byte, name string, args ...string) (string, error) {
	if !target.IsSSH() {
		return "", errors.New("SSH deployment runtime received a non-SSH environment")
	}
	command, _, err := remoteCommand(target.Environment.Platform, workingDirectory, name, args...)
	if err != nil {
		return "", err
	}
	client, cleanup, err := r.openSSH(ctx, target)
	if err != nil {
		return "", err
	}
	defer cleanup()
	session, err := client.NewSession()
	if err != nil {
		return "", fmt.Errorf("create SSH session: %w", err)
	}
	defer func() { _ = session.Close() }()
	var stdout, stderr bytes.Buffer
	session.Stdout = &stdout
	session.Stderr = &stderr
	if len(stdin) > 0 {
		session.Stdin = bytes.NewReader(stdin)
	}
	if err := session.Run(command); err != nil {
		return remoteQueryDiagnostic(stdout.String(), stderr.String()), err
	}
	return stdout.String(), nil
}

func remoteCommand(platform string, workingDirectory string, name string, args ...string) (string, string, error) {
	name = strings.TrimSpace(name)
	if name == "" || strings.ContainsAny(name, "\r\n") {
		return "", "", errors.New("remote command is required")
	}
	displayParts := append([]string{name}, args...)
	display := strings.Join(displayParts, " ")
	switch platform {
	case model.EnvironmentPlatformLinux:
		parts := make([]string, 0, len(args)+1)
		parts = append(parts, posixQuote(name))
		for _, arg := range args {
			parts = append(parts, posixRemoteArgument(arg))
		}
		script := "cd " + posixRemotePath(workingDirectory) + " && exec " + strings.Join(parts, " ")
		return "sh -lc " + posixQuote(script), display, nil
	case model.EnvironmentPlatformWindows:
		psArgs := make([]string, 0, len(args))
		for _, arg := range args {
			psArgs = append(psArgs, powerShellRemoteArgument(arg))
		}
		commandName := name
		switch {
		case strings.EqualFold(name, "docker"):
			commandName = "docker.exe"
		case strings.EqualFold(name, "curl"):
			commandName = "curl.exe"
		}
		script := "$ErrorActionPreference = 'Stop'; Set-Location -LiteralPath " + powerShellRemotePath(workingDirectory) + "; & " + powerShellQuote(commandName)
		if len(psArgs) > 0 {
			script += " @(" + strings.Join(psArgs, ",") + ")"
		}
		script += "; if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }"
		return powerShellEncodedCommand(script), display, nil
	default:
		return "", "", errors.New("unsupported environment platform")
	}
}

func posixRemotePath(value string) string {
	value = normalizeRemotePath(value)
	if !isRemoteHomePath(value) {
		return posixQuote(value)
	}
	if value == "~" {
		return `"$HOME"`
	}
	return `"$HOME"` + posixQuote(strings.TrimPrefix(value, "~"))
}

func posixRemoteArgument(value string) string {
	if strings.HasPrefix(value, "@") && isRemoteHomePath(strings.TrimPrefix(value, "@")) {
		return posixQuote("@") + posixRemotePath(strings.TrimPrefix(value, "@"))
	}
	if isRemoteHomePath(value) {
		return posixRemotePath(value)
	}
	return posixQuote(value)
}

func powerShellRemotePath(value string) string {
	value = normalizeRemotePath(value)
	if !isRemoteHomePath(value) {
		return powerShellQuote(value)
	}
	if value == "~" {
		return "$HOME"
	}
	return "(Join-Path -Path $HOME -ChildPath " + powerShellQuote(strings.TrimPrefix(value, "~/")) + ")"
}

func powerShellRemoteArgument(value string) string {
	if strings.HasPrefix(value, "@") && isRemoteHomePath(strings.TrimPrefix(value, "@")) {
		return "('@' + " + powerShellRemotePath(strings.TrimPrefix(value, "@")) + ")"
	}
	if isRemoteHomePath(value) {
		return powerShellRemotePath(value)
	}
	return powerShellQuote(value)
}

func posixQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}

func powerShellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}

const powerShellEncodedCommandPrefix = "powershell.exe -NoProfile -NonInteractive -OutputFormat Text -EncodedCommand "

func powerShellEncodedCommand(script string) string {
	script = "$ProgressPreference = 'SilentlyContinue'; " + script
	codeUnits := utf16.Encode([]rune(script))
	bytes := make([]byte, len(codeUnits)*2)
	for index, codeUnit := range codeUnits {
		bytes[index*2] = byte(codeUnit)
		bytes[index*2+1] = byte(codeUnit >> 8)
	}
	return powerShellEncodedCommandPrefix + base64.StdEncoding.EncodeToString(bytes)
}

func remoteQueryDiagnostic(stdout string, stderr string) string {
	stderr = strings.TrimSpace(stderr)
	if stderr == "" {
		return stdout
	}
	if strings.TrimSpace(stdout) == "" {
		return stderr
	}
	return stdout + "\n" + stderr
}

func formatRemoteCommandError(prefix string, err error, stderr string, stdout string) error {
	detail := boundedRemoteOutput(stderr)
	if detail == "" {
		detail = boundedRemoteOutput(stdout)
	}
	if detail != "" {
		return fmt.Errorf("%s: %w: %s", prefix, err, detail)
	}
	return fmt.Errorf("%s: %w", prefix, err)
}

type synchronizedWriter struct {
	mu     sync.Mutex
	writer io.Writer
}

func (w *synchronizedWriter) Write(content []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.writer.Write(content)
}

func boundedRemoteOutput(output string) string {
	output = strings.TrimSpace(output)
	if len(output) <= maxRemoteErrorOutputBytes {
		return output
	}
	return "...\n" + output[len(output)-maxRemoteErrorOutputBytes:]
}
