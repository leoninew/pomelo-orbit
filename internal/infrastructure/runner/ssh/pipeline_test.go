package sshrunner

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	pipelinerunport "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/port"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

type failureAtEndReader struct{ *bytes.Reader }

func TestSSHPublishImageCommandsAndCleanup(t *testing.T) {
	for _, platform := range []string{model.EnvironmentPlatformLinux, model.EnvironmentPlatformWindows} {
		t.Run(platform, func(t *testing.T) {
			target, server := startSessionServer(t)
			target.Environment.SSH.Platform = platform
			runner := &pipelineDockerRunner{target: target, root: "workspace", runtime: NewRuntime()}
			client, closeClient, err := runner.runtime.openSFTP(t.Context(), target)
			if err != nil {
				t.Fatal(err)
			}
			defer closeClient()
			const runPath = "workspace/runs/run-1"
			if err := client.MkdirAll(runPath); err != nil {
				t.Fatal(err)
			}
			var logs bytes.Buffer
			input := pipelinerunport.PublishImageInput{RunId: "run-1", ImageId: "sha256:local", TargetRef: "reg.example/api:run-1", RegistryHost: "reg.example", Username: "tester", Password: "private-input", LogWriter: &logs}
			if err := runner.PublishImage(t.Context(), input); err != nil {
				t.Fatal(err)
			}
			for _, parts := range [][]string{
				{"--config", runPath + "/docker-config-", "login", "--username", "tester", "--password-stdin", input.RegistryHost},
				{"tag", input.ImageId, input.TargetRef},
				{"--config", runPath + "/docker-config-", "push", input.TargetRef},
			} {
				command := <-server.commands
				if platform == model.EnvironmentPlatformWindows {
					command = decodePowerShellEncodedCommand(t, command)
				}
				if strings.Contains(command, input.Password) {
					t.Fatal("password in remote command")
				}
				for _, part := range parts {
					if !strings.Contains(command, part) {
						t.Fatalf("missing %q in %s", part, command)
					}
				}
			}
			if logs.String() != "okokok" {
				t.Fatalf("stage log: %q", logs.String())
			}
			if entries, err := client.ReadDir(runPath); err != nil || len(entries) != 0 {
				t.Fatalf("temporary configs after push: %v, %v", entries, err)
			}
			if platform == model.EnvironmentPlatformLinux {
				ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
				defer cancel()
				input.Username = "block"
				done := make(chan error, 1)
				go func() { done <- runner.PublishImage(ctx, input) }()
				select {
				case <-server.blocked:
					cancel()
				case err := <-done:
					t.Fatalf("login returned before cancellation: %v", err)
				case <-ctx.Done():
					t.Fatal("timed out waiting for remote login")
				}
				if err := <-done; err == nil {
					t.Fatal("expected canceled SSH publish to fail")
				}
				if entries, err := client.ReadDir(runPath); err != nil || len(entries) != 0 {
					t.Fatalf("temporary configs after cancellation: %v, %v", entries, err)
				}
			}
		})
	}
}

func (reader failureAtEndReader) Read(content []byte) (int, error) {
	count, err := reader.Reader.Read(content)
	if errors.Is(err, io.EOF) {
		return count, errors.New("sftp: Failure")
	}
	return count, err
}

func TestRemoteStageLogStopsAtSnapshotEnd(t *testing.T) {
	content := []byte("remote-stage-ready\n")
	reader := failureAtEndReader{bytes.NewReader(content)}
	logs, next, err := readRemoteStageLog(reader, int64(len(content)), 0)
	if err != nil || !bytes.Equal(logs, content) || next != len(content) {
		t.Fatalf("read remote log: logs=%q offset=%d err=%v", logs, next, err)
	}
	logs, next, err = readRemoteStageLog(reader, int64(len(content)), next)
	if err != nil || len(logs) != 0 || next != len(content) {
		t.Fatalf("read completed remote log: logs=%q offset=%d err=%v", logs, next, err)
	}
}

func TestWindowsPipelineWorkspacePathsAndSafety(t *testing.T) {
	workspace := &pipelineWorkspace{root: "D:/Orbit Workspace/pipeline"}
	mounts, err := workspace.DockerStageMounts(context.Background(), "repository", "run-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(mounts) != 2 || mounts[0].HostPath != "D:/Orbit Workspace/pipeline/repository/workspace" ||
		mounts[1].HostPath != "D:/Orbit Workspace/pipeline/runs/run-1/artifacts" ||
		mounts[0].ContainerPath != "/workspace" || mounts[1].ContainerPath != "/artifacts" {
		t.Fatalf("remote mounts = %+v", mounts)
	}
	location, err := workspace.ArtifactLocation("run-1", "nested/report.json")
	if err != nil || location != "D:/Orbit Workspace/pipeline/runs/run-1/artifacts/nested/report.json" {
		t.Fatalf("remote artifact location = %q, err = %v", location, err)
	}
	if path := workspace.StageLogPath("run-1", "stage-1"); path != "D:/Orbit Workspace/pipeline/runs/run-1/stages/stage-1.log" {
		t.Fatalf("remote log path = %q", path)
	}
	logs := &pipelineLogs{workspace: workspace}
	if !logs.validLogPath(workspace.StageLogPath("run-1", "stage-1")) {
		t.Fatal("expected valid stage log")
	}
	for _, logPath := range []string{"D:/Orbit Workspace/pipeline/runs/../secret.log", "D:/Orbit Workspace/pipeline/runs/run-1/artifacts/stage-1.log"} {
		if logs.validLogPath(logPath) {
			t.Fatalf("accepted invalid stage log path %q", logPath)
		}
	}
	for _, artifact := range []string{"../secret", "nested/../../secret", "/absolute", "C:/other"} {
		if _, err := workspace.ArtifactLocation("run-1", artifact); err == nil {
			t.Fatalf("accepted invalid artifact %q", artifact)
		}
	}
	if _, err := workspace.DockerStageMounts(context.Background(), "../other-project", "run-1"); err == nil {
		t.Fatal("accepted repository traversal")
	}
}

func TestWindowsPipelineDockerArgsKeepScriptOutOfShellCommand(t *testing.T) {
	runner := &pipelineDockerRunner{root: "D:/Orbit Workspace/pipeline", target: environmentport.Target{Environment: model.Environment{SSH: &model.EnvironmentSSHTarget{Platform: model.EnvironmentPlatformWindows}}}}
	options := pipelinerunport.RunOptions{
		ContainerName: "pomelo-orbit-stage-stage-1", Image: "alpine:latest", Script: "echo secret value",
		Volumes: []pipelinerunport.VolumeMount{
			{HostPath: "D:/Orbit Workspace/pipeline/repository/workspace", ContainerPath: "/workspace"},
			{HostPath: "D:/Orbit Workspace/pipeline/runs/run-1/artifacts", ContainerPath: "/artifacts"},
		},
		Environment: []string{"SECRET=redacted"},
	}
	args, err := runner.dockerArgs(options, options.ContainerName)
	if err != nil {
		t.Fatal(err)
	}
	command, _, err := remoteCommand("windows", runner.root, "docker", args...)
	if err != nil {
		t.Fatal(err)
	}
	script := decodePowerShellEncodedCommand(t, command)
	for _, expected := range []string{"docker.exe", "'-i'", "'-s'", "D:/Orbit Workspace/pipeline/repository/workspace", "/var/run/docker.sock"} {
		if !strings.Contains(script, expected) {
			t.Fatalf("Windows command missing %q: %q", expected, script)
		}
	}
	if strings.Contains(script, options.Script) {
		t.Fatal("stage script must be passed on SSH stdin, not embedded in the PowerShell command")
	}
	options.Volumes[0].HostPath = "/local/control-plane/path"
	if _, err := runner.dockerArgs(options, options.ContainerName); err == nil {
		t.Fatal("accepted a control-plane Linux bind mount")
	}
}

func TestWindowsPipelineRejectsNonWindowsTargetBeforeConnection(t *testing.T) {
	runtime := NewPipelineRuntime()
	if _, _, _, err := runtime.RuntimeForTarget(context.Background(), environmentport.Target{}); err == nil {
		t.Fatal("non-Windows or missing credential target must be rejected")
	}
}
