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
	pipelinerunner "github.com/leoninew/pomelo-orbit/internal/infrastructure/runner/pipeline"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

func TestSSHPipelineWorkspaceHonorsCanceledContext(t *testing.T) {
	target, _ := startSessionServer(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	workspace := &pipelineWorkspace{runtime: NewRuntime(), target: target, ctx: ctx, root: "workspace/pipeline"}
	if err := workspace.CreateRunDirectories("repo", "run-1"); !errors.Is(err, context.Canceled) {
		t.Fatalf("CreateRunDirectories with canceled ctx = %v, want context.Canceled", err)
	}
	if _, err := workspace.ArtifactExists("run-1", "report.txt"); !errors.Is(err, context.Canceled) {
		t.Fatalf("ArtifactExists with canceled ctx = %v, want context.Canceled", err)
	}
	logs := &pipelineLogs{workspace: workspace}
	if _, err := logs.Writer(workspace.StageLogPath("run-1", "stage-1")); !errors.Is(err, context.Canceled) {
		t.Fatalf("Writer with canceled ctx = %v, want context.Canceled", err)
	}
}

func TestSSHPublishLoginKeepsCredentialOnStdin(t *testing.T) {
	input := pipelinerunport.PublishImageInput{RegistryHost: "reg.example", Username: "tester", Password: "private-input"}
	const directory = "workspace/runs/run-1/docker-config-test"
	for _, platform := range []string{model.EnvironmentPlatformLinux, model.EnvironmentPlatformWindows} {
		t.Run(platform, func(t *testing.T) {
			stopAfterLogin := errors.New("stop after inspecting login")
			_, err := pipelinerunner.PublishWithDocker(input, directory, func(args []string, stdin string, _, _ io.Writer) error {
				command, display, err := remoteCommand(platform, "workspace", "docker", args...)
				if err != nil {
					return err
				}
				if platform == model.EnvironmentPlatformWindows {
					command = decodePowerShellEncodedCommand(t, command)
				}
				if stdin != input.Password+"\n" || strings.Contains(command, input.Password) || strings.Contains(display, input.Password) {
					t.Fatal("login credential must be sent only on stdin")
				}
				for _, part := range []string{"--config", directory, "login", "--username", input.Username, "--password-stdin", input.RegistryHost} {
					if !strings.Contains(command, part) {
						t.Fatalf("missing %q in %s", part, command)
					}
				}
				return stopAfterLogin
			})
			if !errors.Is(err, stopAfterLogin) {
				t.Fatalf("inspect remote login: %v", err)
			}
		})
	}
}

func TestSSHPublishImageRemovesTemporaryConfig(t *testing.T) {
	target, _ := startSessionServer(t)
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
	input := pipelinerunport.PublishImageInput{RunId: "run-1", ImageId: "sha256:local", TargetRef: "reg.example/api:run-1", RegistryHost: "reg.example", Username: "tester", LogWriter: &logs}
	if _, err := runner.PublishImage(t.Context(), input); err != nil {
		t.Fatal(err)
	}
	if logs.String() != "okokok" {
		t.Fatalf("stage log: %q", logs.String())
	}
	if entries, err := client.ReadDir(runPath); err != nil || len(entries) != 0 {
		t.Fatalf("temporary configs after push: %v, %v", entries, err)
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
	runner := &pipelineDockerRunner{root: "D:/Orbit Workspace/pipeline", target: environmentport.Target{
		Environment: model.Environment{Platform: model.EnvironmentPlatformWindows},
		Access:      model.EnvironmentAccess{TargetType: model.EnvironmentTargetTypeSSH, SSH: &model.EnvironmentSSHTarget{}},
	}}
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
	for _, expected := range []string{"docker.exe", "'--init'", "'-i'", "'-s'", "D:/Orbit Workspace/pipeline/repository/workspace", "/var/run/docker.sock"} {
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

func TestFormatRemoteCommandErrorFallsBackWithoutTrailingColon(t *testing.T) {
	baseErr := errors.New("Process exited with status 1")
	if err := formatRemoteCommandError("inspect remote image", baseErr, "No such image\n", "ignored"); !errors.Is(err, baseErr) || err.Error() != "inspect remote image: Process exited with status 1: No such image" {
		t.Fatalf("unexpected stderr error: %v", err)
	}
	if err := formatRemoteCommandError("inspect remote image", baseErr, "  ", "stdout detail\n"); !errors.Is(err, baseErr) || err.Error() != "inspect remote image: Process exited with status 1: stdout detail" {
		t.Fatalf("unexpected stdout fallback error: %v", err)
	}
	if err := formatRemoteCommandError("inspect remote image", baseErr, "", ""); !errors.Is(err, baseErr) || err.Error() != "inspect remote image: Process exited with status 1" {
		t.Fatalf("unexpected empty detail error: %v", err)
	}
}

func TestSSHPipelineRunCancelStopsContainerBeforeForceRemove(t *testing.T) {
	target, server := startSessionServer(t)
	runner := &pipelineDockerRunner{target: target, root: "workspace", runtime: NewRuntime()}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	var logs bytes.Buffer
	done := make(chan error, 1)
	go func() {
		_, err := runner.Run(ctx, pipelinerunport.RunOptions{
			ContainerName: "pomelo-orbit-stage-cancel-1",
			Image:         "block-image:latest",
			Script:        "git checkout main",
			LogWriter:     &logs,
		})
		done <- err
	}()

	select {
	case <-server.blocked:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for SSH stage container command to start")
	}
	cancel()

	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("canceled Run returned %v, want context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for canceled SSH stage Run to return")
	}

	var commands []string
	for len(server.commands) > 0 {
		commands = append(commands, <-server.commands)
	}
	if len(commands) != 3 {
		t.Fatalf("expected run + stop + rm commands, got %d: %+v", len(commands), commands)
	}
	if !strings.Contains(commands[0], "'--init'") || !strings.Contains(commands[0], "pomelo-orbit-stage-cancel-1") {
		t.Fatalf("first command missing --init or container name: %s", commands[0])
	}
	if !strings.Contains(commands[1], "'stop'") || !strings.Contains(commands[1], "'--time'") || !strings.Contains(commands[1], "'5'") || !strings.Contains(commands[1], "pomelo-orbit-stage-cancel-1") {
		t.Fatalf("second command must gracefully stop container: %s", commands[1])
	}
	if !strings.Contains(commands[2], "'rm'") || !strings.Contains(commands[2], "'--force'") || !strings.Contains(commands[2], "pomelo-orbit-stage-cancel-1") {
		t.Fatalf("third command must force remove fallback: %s", commands[2])
	}
}
