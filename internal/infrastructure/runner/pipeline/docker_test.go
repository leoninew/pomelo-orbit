package pipelinerunner

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	pipelinerunport "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/port"
)

func TestPublishImageUsesIsolatedConfigAndCleansUp(t *testing.T) {
	bin, temp := t.TempDir(), t.TempDir()
	name := "docker"
	script := `#!/bin/sh
if [ "$3" = login ]; then
  test -f "$2/config.json" || exit 2
  read -r password
  test "$password" = 'pass:word' || exit 3
fi
echo "$*"
echo docker-stderr >&2
if [ "$3" = push ]; then exit "$PUSH_EXIT"; fi
`
	if runtime.GOOS == "windows" {
		name = "docker.cmd"
		script = `@echo off
if not "%~3"=="login" goto log
if not exist "%~2\config.json" exit /b 2
set /p received=
if not "%received%"=="pass:word" exit /b 3
:log
echo %*
echo docker-stderr 1>&2
if "%~3"=="push" exit /b %PUSH_EXIT%
exit /b 0
`
	}
	if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	for _, key := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(key, temp)
	}
	for _, exit := range []string{"0", "1"} {
		t.Setenv("PUSH_EXIT", exit)
		var logs bytes.Buffer
		input := pipelinerunport.PublishImageInput{ImageId: "sha256:local", TargetRef: "reg.example/api:run-1", RegistryHost: "reg.example", Username: "tester", Password: "pass:word", LogWriter: &logs}
		err := (DockerRunner{}).PublishImage(t.Context(), input)
		if (err == nil) != (exit == "0") {
			t.Fatalf("push exit %s: %v, output=%q", exit, err, logs.String())
		}
		output := logs.String()
		login := strings.Index(output, "login --username tester --password-stdin reg.example")
		tag := strings.Index(output, "tag sha256:local reg.example/api:run-1")
		push := strings.Index(output, "push reg.example/api:run-1")
		if login < 0 || tag <= login || push <= tag || strings.Count(output, "--config") != 2 || !strings.Contains(output, "docker-stderr") || strings.Contains(output, input.Password) {
			t.Fatalf("unexpected Docker output: %q", output)
		}
		if entries, err := os.ReadDir(temp); err != nil || len(entries) != 0 {
			t.Fatalf("temporary Docker configs: %v, %v", entries, err)
		}
	}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if err := (DockerRunner{}).PublishImage(cancelled, pipelinerunport.PublishImageInput{}); err == nil {
		t.Fatal("expected cancelled publish to fail")
	}
	if entries, err := os.ReadDir(temp); err != nil || len(entries) != 0 {
		t.Fatalf("cancelled Docker configs: %v, %v", entries, err)
	}
}

func TestRunArgsUseBindMountSyntax(t *testing.T) {
	hostPath := filepath.Join(t.TempDir(), "workspace")
	args, err := runArgs(pipelinerunport.RunOptions{
		ContainerName: "pipeline-stage-1",
		Image:         "alpine",
		Script:        "echo ok",
		Volumes: []pipelinerunport.VolumeMount{
			{HostPath: hostPath, ContainerPath: "/workspace", Mode: "rw"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(args, " ")
	if strings.Contains(joined, " -v ") {
		t.Fatalf("expected --mount syntax instead of -v: %s", joined)
	}
	want := "type=bind,source=" + hostPath + ",target=/workspace"
	if !containsArg(args, "--mount", want) {
		t.Fatalf("expected bind mount %q in args %+v", want, args)
	}
	if !containsArg(args, "--name", "pipeline-stage-1") {
		t.Fatalf("expected container name in args %+v", args)
	}
}

func TestRunArgsRejectRelativeHostPath(t *testing.T) {
	_, err := runArgs(pipelinerunport.RunOptions{
		Image:  "alpine",
		Script: "echo ok",
		Volumes: []pipelinerunport.VolumeMount{
			{HostPath: filepath.Join("data", "workspace"), ContainerPath: "/workspace", Mode: "rw"},
		},
	})
	if err == nil {
		t.Fatal("expected relative Docker host path to be rejected")
	}
}

func TestCommandArgsUseStageWorkspaceWithoutContainerName(t *testing.T) {
	hostPath := filepath.Join(t.TempDir(), "workspace")
	args, err := commandArgs(pipelinerunport.RunOptions{
		ContainerName: "pipeline-stage-1",
		Image:         "alpine/git",
		Volumes: []pipelinerunport.VolumeMount{
			{HostPath: hostPath, ContainerPath: "/workspace", Mode: "rw"},
		},
	}, "git rev-parse HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if containsArg(args, "--name", "pipeline-stage-1") {
		t.Fatalf("command collector must not reuse the stage container name: %+v", args)
	}
	if !containsArg(args, "--entrypoint", "sh") {
		t.Fatalf("expected shell entrypoint in command collector args: %+v", args)
	}
	if args[len(args)-2] != "-c" || args[len(args)-1] != "git rev-parse HEAD" {
		t.Fatalf("unexpected command collector args: %+v", args)
	}
}

func containsArg(args []string, flag string, value string) bool {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == flag && args[i+1] == value {
			return true
		}
	}
	return false
}
