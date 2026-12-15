package pipelinerunner

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	pipelinerunport "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/port"
)

func TestPublishImageUsesIsolatedConfigAndCleansUp(t *testing.T) {
	const wantDigest = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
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
if [ "$3" = push ]; then
  echo "run-1: digest: sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef size: 1234"
  exit "$PUSH_EXIT"
fi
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
if "%~3"=="push" (
  echo run-1: digest: sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef size: 1234
  exit /b %PUSH_EXIT%
)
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
		result, err := (DockerRunner{}).PublishImage(t.Context(), input)
		if (err == nil) != (exit == "0") {
			t.Fatalf("push exit %s: %v, output=%q", exit, err, logs.String())
		}
		if exit == "0" && result.RemoteDigest != wantDigest {
			t.Fatalf("remote digest = %q, want %q", result.RemoteDigest, wantDigest)
		}
		if exit == "1" && !strings.Contains(err.Error(), "docker-stderr") {
			t.Fatalf("push failure error missing stderr detail: %v", err)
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
	if _, err := (DockerRunner{}).PublishImage(cancelled, pipelinerunport.PublishImageInput{}); err == nil {
		t.Fatal("expected cancelled publish to fail")
	}
	if entries, err := os.ReadDir(temp); err != nil || len(entries) != 0 {
		t.Fatalf("cancelled Docker configs: %v, %v", entries, err)
	}
}

func TestPublishWithDockerExtractsDigestAndFallsBackToInspect(t *testing.T) {
	const digest = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const upperDigest = "sha256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	const altDigest = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

	t.Run("extracts from push output without running inspect", func(t *testing.T) {
		var logs bytes.Buffer
		inspectCalled := false
		input := pipelinerunport.PublishImageInput{ImageId: "sha256:local", TargetRef: "reg.example:5000/team/api:run-1", RegistryHost: "reg.example:5000", Username: "u", Password: "p", LogWriter: &logs}
		result, err := PublishWithDocker(input, "/tmp/cfg", func(args []string, _ string, stdout, _ io.Writer) error {
			if len(args) > 0 && args[0] == "image" {
				inspectCalled = true
				return nil
			}
			if len(args) >= 3 && args[2] == "push" {
				_, _ = io.WriteString(stdout, "run-1: digest: "+upperDigest+" size: 512\n")
			}
			return nil
		})
		if err != nil || result.RemoteDigest != digest || inspectCalled || !strings.Contains(logs.String(), upperDigest) {
			t.Fatalf("result=%+v err=%v inspectCalled=%t logs=%q", result, err, inspectCalled, logs.String())
		}
	})

	t.Run("falls back to repo digests inspect", func(t *testing.T) {
		var logs bytes.Buffer
		input := pipelinerunport.PublishImageInput{ImageId: "sha256:local", TargetRef: "docker.io/library/api:run-1", RegistryHost: "docker.io", Username: "u", Password: "p", LogWriter: &logs}
		result, err := PublishWithDocker(input, "/tmp/cfg", func(args []string, _ string, stdout, _ io.Writer) error {
			if len(args) > 0 && args[0] == "image" {
				_, _ = io.WriteString(stdout, `["other.example/api@`+altDigest+`","api@`+digest+`"]`)
				return nil
			}
			_, _ = io.WriteString(stdout, "pushed\n")
			return nil
		})
		if err != nil || result.RemoteDigest != digest || strings.Contains(logs.String(), digest) {
			t.Fatalf("fallback result=%+v err=%v logs=%q", result, err, logs.String())
		}
	})

	t.Run("inspect failure does not fail publish", func(t *testing.T) {
		input := pipelinerunport.PublishImageInput{ImageId: "sha256:local", TargetRef: "reg.example/api:run-1", RegistryHost: "reg.example", Username: "u", Password: "p"}
		result, err := PublishWithDocker(input, "/tmp/cfg", func(args []string, _ string, _, _ io.Writer) error {
			if len(args) > 0 && args[0] == "image" {
				return errors.New("inspect unavailable")
			}
			return nil
		})
		if err != nil || result.RemoteDigest != "" {
			t.Fatalf("non-blocking fallback result=%+v err=%v", result, err)
		}
	})
}

func TestPublishWithDockerIncludesFailureDetail(t *testing.T) {
	baseErr := errors.New("Process exited with status 1")
	input := pipelinerunport.PublishImageInput{ImageId: "sha256:local", TargetRef: "gitea.example/k12/app:run-1", RegistryHost: "gitea.example", Username: "u", Password: "p"}

	t.Run("prefers stderr on push failure", func(t *testing.T) {
		_, err := PublishWithDocker(input, "/tmp/cfg", func(args []string, _ string, stdout, stderr io.Writer) error {
			if len(args) >= 3 && args[2] == "push" {
				_, _ = io.WriteString(stdout, "The push refers to repository [gitea.example/k12/app]\n")
				_, _ = io.WriteString(stderr, "denied: requested access to the resource is denied\n")
				return baseErr
			}
			return nil
		})
		if !errors.Is(err, baseErr) || !strings.Contains(err.Error(), "docker push:") || !strings.Contains(err.Error(), "denied: requested access to the resource is denied") {
			t.Fatalf("unexpected push error: %v", err)
		}
	})

	t.Run("falls back to stdout tail and strips carriage return progress", func(t *testing.T) {
		_, err := PublishWithDocker(input, "/tmp/cfg", func(args []string, _ string, stdout, _ io.Writer) error {
			if len(args) >= 3 && args[2] == "push" {
				_, _ = io.WriteString(stdout, "123456: Preparing\r123456: Pushing [===>] 1MB/2MB\runauthorized: authentication required\n")
				return baseErr
			}
			return nil
		})
		if !errors.Is(err, baseErr) || !strings.Contains(err.Error(), "unauthorized: authentication required") || strings.Contains(err.Error(), "Preparing") {
			t.Fatalf("unexpected stdout fallback error: %v", err)
		}
	})

	t.Run("includes stderr on login failure", func(t *testing.T) {
		_, err := PublishWithDocker(input, "/tmp/cfg", func(args []string, _ string, _, stderr io.Writer) error {
			if len(args) >= 3 && args[2] == "login" {
				_, _ = io.WriteString(stderr, "Error response from daemon: login attempt failed with status: 401 Unauthorized\n")
				return baseErr
			}
			return nil
		})
		if !errors.Is(err, baseErr) || !strings.Contains(err.Error(), "docker login:") || !strings.Contains(err.Error(), "401 Unauthorized") {
			t.Fatalf("unexpected login error: %v", err)
		}
	})
}

func TestImageIdIncludesStderrOnFailure(t *testing.T) {
	bin := t.TempDir()
	name := "docker"
	script := "#!/bin/sh\necho 'Error response from daemon: No such image: missing:1' >&2\nexit 1\n"
	if runtime.GOOS == "windows" {
		name = "docker.cmd"
		script = "@echo off\r\necho Error response from daemon: No such image: missing:1 1>&2\r\nexit /b 1\r\n"
	}
	if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	_, err := (DockerRunner{}).ImageId(t.Context(), "missing:1")
	if err == nil || !strings.Contains(err.Error(), "No such image: missing:1") {
		t.Fatalf("expected stderr detail in ImageId error, got: %v", err)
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
