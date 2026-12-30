package sshrunner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"time"

	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	pipelinerunport "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/port"
	idutil "github.com/leoninew/pomelo-orbit/internal/common/util"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/runner/dockerauth"
	pipelinerunner "github.com/leoninew/pomelo-orbit/internal/infrastructure/runner/pipeline"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"golang.org/x/crypto/ssh"
)

type pipelineDockerRunner struct {
	runtime *Runtime
	target  environmentport.Target
	root    string
}

func (runner *pipelineDockerRunner) PublishImage(ctx context.Context, input pipelinerunport.PublishImageInput) (result pipelinerunport.PublishImageResult, err error) {
	workspace := pipelineWorkspace{root: runner.root}
	runPath, err := workspace.runPath(input.RunId)
	if err != nil {
		return pipelinerunport.PublishImageResult{}, err
	}
	directory := path.Join(runPath, "docker-config-"+idutil.NewId())
	client, closeClient, err := openCancelableSFTP(ctx, runner.runtime, runner.target)
	if err != nil {
		return pipelinerunport.PublishImageResult{}, err
	}
	defer closeClient()
	if err := client.Mkdir(directory); err != nil {
		return pipelinerunport.PublishImageResult{}, fmt.Errorf("create remote Docker configuration: %w", err)
	}
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		err = errors.Join(err, runner.removeDockerConfig(cleanupCtx, directory))
	}()
	platform := runner.target.Environment.Platform
	if platform == model.EnvironmentPlatformLinux {
		if err := client.Chmod(directory, 0o700); err != nil {
			return pipelinerunport.PublishImageResult{}, fmt.Errorf("secure remote Docker configuration: %w", err)
		}
	}
	if err := writeWorkspaceFile(ctx, client, platform, path.Join(directory, "config.json"), dockerauth.FileStoreConfig(input.RegistryHost), 0o600, false, input.RunId); err != nil {
		return pipelinerunport.PublishImageResult{}, err
	}
	return pipelinerunner.PublishWithDocker(input, directory, func(args []string, stdin string, stdout, stderr io.Writer) error {
		return runner.runDocker(ctx, args, stdin, stdout, stderr)
	})
}

func (runner *pipelineDockerRunner) removeDockerConfig(ctx context.Context, directory string) error {
	client, closeClient, err := runner.runtime.openSFTP(ctx, runner.target)
	if err != nil {
		return fmt.Errorf("open SFTP to remove Docker configuration: %w", err)
	}
	defer closeClient()
	if err := client.RemoveAll(directory); err != nil {
		return fmt.Errorf("remove remote Docker configuration: %w", err)
	}
	return nil
}

func (runner *pipelineDockerRunner) dockerArgs(opts pipelinerunport.RunOptions, containerName string) ([]string, error) {
	if strings.TrimSpace(opts.Image) == "" || !safePathSegment(containerName) {
		return nil, errors.New("invalid remote stage image or container name")
	}
	args := []string{"run", "--rm", "--init", "-i", "-w", "/workspace", "--entrypoint", "sh", "--name", containerName}
	for _, value := range opts.Environment {
		args = append(args, "-e", value)
	}
	for _, volume := range opts.Volumes {
		host := normalizeRemotePath(volume.HostPath)
		validHost := windowsDrivePath.MatchString(host)
		if runner.target.Environment.Platform == model.EnvironmentPlatformLinux {
			validHost = path.IsAbs(host)
		}
		if !validHost || strings.Contains(host, ",") || !strings.HasPrefix(volume.ContainerPath, "/") || strings.Contains(volume.ContainerPath, ",") {
			return nil, errors.New("invalid remote Docker bind mount")
		}
		mount := "type=bind,source=" + host + ",target=" + volume.ContainerPath
		if volume.Mode == "ro" {
			mount += ",readonly"
		}
		args = append(args, "--mount", mount)
	}
	args = append(args, "--mount", "type=bind,source=/var/run/docker.sock,target=/var/run/docker.sock", opts.Image, "-x", "-s")
	return args, nil
}

func (runner *pipelineDockerRunner) runDocker(ctx context.Context, args []string, script string, stdout io.Writer, stderr io.Writer) error {
	command, _, err := remoteCommand(runner.target.Environment.Platform, runner.root, "docker", args...)
	if err != nil {
		return err
	}
	client, closeClient, err := runner.runtime.openSSH(ctx, runner.target)
	if err != nil {
		return err
	}
	defer closeClient()
	session, err := client.NewSession()
	if err != nil {
		return fmt.Errorf("create pipeline SSH session: %w", err)
	}
	defer func() { _ = session.Close() }()
	stopSession := context.AfterFunc(ctx, func() { _ = session.Close() })
	defer stopSession()
	if err := ctx.Err(); err != nil {
		return err
	}
	session.Stdin = strings.NewReader(script)
	session.Stdout, session.Stderr = stdout, stderr
	return session.Run(command)
}

func (runner *pipelineDockerRunner) Run(ctx context.Context, opts pipelinerunport.RunOptions) (int, error) {
	args, err := runner.dockerArgs(opts, opts.ContainerName)
	if err != nil {
		return 1, err
	}
	err = runner.runDocker(ctx, args, opts.Script, opts.LogWriter, opts.LogWriter)
	if ctx.Err() != nil {
		cleanupErr := runner.stopAndRemoveContainer(opts.ContainerName)
		if cleanupErr != nil {
			return 1, fmt.Errorf("%w; remove remote container: %v", ctx.Err(), cleanupErr)
		}
		return 1, ctx.Err()
	}
	if err == nil {
		return 0, nil
	}
	var exitError *ssh.ExitError
	if errors.As(err, &exitError) {
		return exitError.ExitStatus(), nil
	}
	return 1, fmt.Errorf("run SSH pipeline container: %w", err)
}

func (runner *pipelineDockerRunner) RunCommand(ctx context.Context, opts pipelinerunport.RunOptions, command string) (string, error) {
	if strings.TrimSpace(command) == "" {
		return "", errors.New("command artifact collector requires a command")
	}
	containerName := opts.ContainerName + "-collector"
	args, err := runner.dockerArgs(opts, containerName)
	if err != nil {
		return "", err
	}
	var stdout, stderr bytes.Buffer
	err = runner.runDocker(ctx, args, command, &stdout, &stderr)
	if ctx.Err() != nil {
		if cleanupErr := runner.stopAndRemoveContainer(containerName); cleanupErr != nil {
			return "", fmt.Errorf("%w; remove remote collector: %v", ctx.Err(), cleanupErr)
		}
		return "", ctx.Err()
	}
	if err != nil {
		return "", formatRemoteCommandError("run SSH command artifact", err, stderr.String(), stdout.String())
	}
	return stdout.String(), nil
}

func (runner *pipelineDockerRunner) ImageId(ctx context.Context, imageRef string) (string, error) {
	if strings.TrimSpace(imageRef) == "" {
		return "", errors.New("image reference is required")
	}
	command, _, err := remoteCommand(runner.target.Environment.Platform, runner.root, "docker", "image", "inspect", "--format", "{{.Id}}", imageRef)
	if err != nil {
		return "", err
	}
	client, closeClient, err := runner.runtime.openSSH(ctx, runner.target)
	if err != nil {
		return "", err
	}
	defer closeClient()
	session, err := client.NewSession()
	if err != nil {
		return "", err
	}
	defer func() { _ = session.Close() }()
	var stdout, stderr bytes.Buffer
	session.Stdout, session.Stderr = &stdout, &stderr
	if err := session.Run(command); err != nil {
		return "", formatRemoteCommandError("inspect remote image", err, stderr.String(), stdout.String())
	}
	imageId := strings.TrimSpace(stdout.String())
	if !strings.HasPrefix(imageId, "sha256:") || len(imageId) <= len("sha256:") {
		return "", errors.New("remote image inspect returned invalid image ID")
	}
	return imageId, nil
}

const remoteContainerStopGraceSeconds = "5"

func (runner *pipelineDockerRunner) stopAndRemoveContainer(containerName string) error {
	if containerName == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client, closeClient, err := runner.runtime.openSSH(ctx, runner.target)
	if err != nil {
		return err
	}
	defer closeClient()
	stopOut, stopErrOut, stopErr := runner.runCleanupDockerCommand(client, "stop", "--time", remoteContainerStopGraceSeconds, containerName)
	if stopErr != nil && isRemoteContainerGone(stopOut+stopErrOut) {
		return nil
	}
	rmOut, rmErrOut, rmErr := runner.runCleanupDockerCommand(client, "rm", "--force", containerName)
	if rmErr != nil && !isRemoteContainerGone(rmOut+rmErrOut) {
		return formatRemoteCommandError("clean up remote stage container", rmErr, rmErrOut, rmOut)
	}
	return nil
}

func (runner *pipelineDockerRunner) runCleanupDockerCommand(client *ssh.Client, args ...string) (string, string, error) {
	command, _, err := remoteCommand(runner.target.Environment.Platform, runner.root, "docker", args...)
	if err != nil {
		return "", "", err
	}
	session, err := client.NewSession()
	if err != nil {
		return "", "", err
	}
	defer func() { _ = session.Close() }()
	var stdout, stderr bytes.Buffer
	session.Stdout, session.Stderr = &stdout, &stderr
	err = session.Run(command)
	return stdout.String(), stderr.String(), err
}

func isRemoteContainerGone(output string) bool {
	return strings.Contains(output, "No such container") || strings.Contains(output, "already in progress")
}
