package sshrunner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
	"sync"
	"time"

	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	pipelinerunport "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/port"
	"github.com/leoninew/pomelo-orbit/internal/common/workspacepath"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/pkg/sftp"
)

var _ pipelinerunport.RemoteRuntimeFactory = (*PipelineRuntime)(nil)

type PipelineRuntime struct{ ssh *Runtime }

func NewPipelineRuntime() *PipelineRuntime { return &PipelineRuntime{ssh: NewRuntime()} }

func (runtime *PipelineRuntime) RuntimeForTarget(ctx context.Context, target environmentport.Target) (pipelinerunport.Workspace, pipelinerunport.ContainerRunner, pipelinerunport.ExecutionLogStore, error) {
	if !target.IsSSH() || target.PrivateKey == nil ||
		(target.Environment.Platform != model.EnvironmentPlatformWindows && target.Environment.Platform != model.EnvironmentPlatformLinux) {
		return nil, nil, nil, errors.New("SSH pipeline target requires a supported platform and managed credential")
	}
	client, closeClient, err := openCancelableSFTP(ctx, runtime.ssh, target)
	if err != nil {
		return nil, nil, nil, err
	}
	root, err := newSFTPPathResolver(client, target.Environment.Platform).resolve(target.Environment.WorkspaceRoot)
	closeClient()
	if err != nil {
		return nil, nil, nil, err
	}
	if target.Environment.Platform == model.EnvironmentPlatformWindows && !windowsDrivePath.MatchString(root) {
		return nil, nil, nil, errors.New("windows SSH pipeline workspace must resolve to a drive-absolute path")
	}
	if target.Environment.Platform == model.EnvironmentPlatformLinux && !path.IsAbs(root) {
		return nil, nil, nil, errors.New("linux SSH pipeline workspace must resolve to an absolute path")
	}
	root = path.Join(root, workspacepath.PipelineDirName)
	workspace := &pipelineWorkspace{runtime: runtime.ssh, target: target, ctx: ctx, root: root}
	return workspace, &pipelineDockerRunner{runtime: runtime.ssh, target: target, root: root}, &pipelineLogs{workspace: workspace}, nil
}

type pipelineWorkspace struct {
	runtime *Runtime
	target  environmentport.Target
	ctx     context.Context
	root    string
}

func (workspace *pipelineWorkspace) runPath(runId string) (string, error) {
	if !safePathSegment(runId) {
		return "", errors.New("invalid pipeline run ID")
	}
	return path.Join(workspace.root, "runs", runId), nil
}

func (workspace *pipelineWorkspace) CreateRunDirectories(projectCode string, runId string) error {
	if !safePathSegment(projectCode) {
		return errors.New("invalid repository code")
	}
	runPath, err := workspace.runPath(runId)
	if err != nil {
		return err
	}
	client, closeClient, err := openCancelableSFTP(workspace.ctx, workspace.runtime, workspace.target)
	if err != nil {
		return err
	}
	defer closeClient()
	for _, directory := range []string{path.Join(workspace.root, projectCode, "workspace"), path.Join(runPath, "artifacts"), path.Join(runPath, "stages")} {
		if err := client.MkdirAll(directory); err != nil {
			return fmt.Errorf("create remote pipeline directory %s: %w", directory, err)
		}
	}
	return nil
}

func (workspace *pipelineWorkspace) ArtifactsPath(runId string) string {
	return path.Join(workspace.root, "runs", runId, "artifacts")
}

func (workspace *pipelineWorkspace) ArtifactLocation(runId string, artifactPath string) (string, error) {
	if _, err := workspace.runPath(runId); err != nil {
		return "", err
	}
	reference := normalizeRemotePath(artifactPath)
	if reference == "." || reference == ".." || strings.HasPrefix(reference, "../") || strings.HasPrefix(reference, "/") || strings.Contains(reference, ":") {
		return "", errors.New("invalid remote artifact path")
	}
	return path.Join(workspace.ArtifactsPath(runId), reference), nil
}

func (workspace *pipelineWorkspace) ArtifactExists(runId string, artifactPath string) (bool, error) {
	location, err := workspace.ArtifactLocation(runId, artifactPath)
	if err != nil {
		return false, err
	}
	client, closeClient, err := openCancelableSFTP(workspace.ctx, workspace.runtime, workspace.target)
	if err != nil {
		return false, err
	}
	defer closeClient()
	_, err = client.Stat(location)
	if os.IsNotExist(err) {
		return false, nil
	}
	return err == nil, err
}

func (workspace *pipelineWorkspace) StageLogPath(runId string, stageRunId string) string {
	return path.Join(workspace.root, "runs", runId, "stages", stageRunId+".log")
}

func (workspace *pipelineWorkspace) RemoveRunFiles(runId string) error {
	runPath, err := workspace.runPath(runId)
	if err != nil {
		return err
	}
	client, closeClient, err := openCancelableSFTP(workspace.ctx, workspace.runtime, workspace.target)
	if err != nil {
		return err
	}
	defer closeClient()
	if _, err := client.Stat(runPath); err != nil {
		return err
	}
	var files, directories []string
	walker := client.Walk(runPath)
	for walker.Step() {
		if err := walker.Err(); err != nil {
			return err
		}
		entryPath := normalizeRemotePath(walker.Path())
		if entryPath != runPath && !strings.HasPrefix(entryPath, runPath+"/") {
			return errors.New("remote pipeline cleanup escaped run directory")
		}
		if walker.Stat().IsDir() {
			directories = append(directories, entryPath)
		} else {
			files = append(files, entryPath)
		}
	}
	for _, file := range files {
		if err := client.Remove(file); err != nil {
			return fmt.Errorf("remove remote run file: %w", err)
		}
	}
	for index := len(directories) - 1; index >= 0; index-- {
		if err := client.RemoveDirectory(directories[index]); err != nil {
			return fmt.Errorf("remove remote run directory: %w", err)
		}
	}
	return nil
}

func (workspace *pipelineWorkspace) DockerStageMounts(_ context.Context, projectCode string, runId string) ([]pipelinerunport.VolumeMount, error) {
	if !safePathSegment(projectCode) {
		return nil, errors.New("invalid repository code")
	}
	if _, err := workspace.runPath(runId); err != nil {
		return nil, err
	}
	return []pipelinerunport.VolumeMount{
		{HostPath: path.Join(workspace.root, projectCode, "workspace"), ContainerPath: "/workspace", Mode: "rw"},
		{HostPath: workspace.ArtifactsPath(runId), ContainerPath: "/artifacts", Mode: "rw"},
	}, nil
}

type pipelineLogs struct{ workspace *pipelineWorkspace }

func (logs *pipelineLogs) validLogPath(logPath string) bool {
	logPath = normalizeRemotePath(logPath)
	if !strings.HasPrefix(logPath, logs.workspace.root+"/runs/") || path.Ext(logPath) != ".log" {
		return false
	}
	relative := strings.TrimPrefix(logPath, logs.workspace.root+"/runs/")
	parts := strings.Split(relative, "/")
	return len(parts) == 3 && safePathSegment(parts[0]) && parts[1] == "stages" && safePathSegment(strings.TrimSuffix(parts[2], ".log"))
}

func (logs *pipelineLogs) Writer(logPath string) (io.WriteCloser, error) {
	if !logs.validLogPath(logPath) {
		return nil, errors.New("invalid remote stage log path")
	}
	client, closeClient, err := openCancelableSFTP(logs.workspace.ctx, logs.workspace.runtime, logs.workspace.target)
	if err != nil {
		return nil, err
	}
	file, err := client.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY)
	if err != nil {
		closeClient()
		return nil, fmt.Errorf("open remote stage log: %w", err)
	}
	if logs.workspace.target.Environment.Platform == model.EnvironmentPlatformWindows {
		if err := file.Close(); err != nil {
			closeClient()
			return nil, fmt.Errorf("close remote stage log: %w", err)
		}
		return &remoteLogWriter{client: client, path: logPath, ctx: logs.workspace.ctx, closeClient: closeClient}, nil
	}
	return &remoteLogWriter{file: file, closeClient: closeClient}, nil
}

func openCancelableSFTP(ctx context.Context, runtime *Runtime, target environmentport.Target) (*sftp.Client, func(), error) {
	client, rawClose, err := runtime.openSFTP(ctx, target)
	if err != nil {
		return nil, nil, err
	}
	closeOnce := sync.OnceFunc(rawClose)
	stop := context.AfterFunc(ctx, closeOnce)
	if err := ctx.Err(); err != nil {
		stop()
		closeOnce()
		return nil, nil, err
	}
	return client, func() {
		stop()
		closeOnce()
	}, nil
}

func openStageLogFile(ctx context.Context, platform string, open func() (*sftp.File, error)) (*sftp.File, error) {
	file, err := open()
	if platform != model.EnvironmentPlatformWindows || !isSFTPSharingFailure(err) {
		return file, err
	}
	timer := time.NewTimer(50 * time.Millisecond)
	defer timer.Stop()
	for attempts := 0; attempts < 40 && isSFTPSharingFailure(err); attempts++ {
		if attempts > 0 {
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(50 * time.Millisecond)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-timer.C:
		}
		file, err = open()
	}
	return file, err
}

func isSFTPSharingFailure(err error) bool {
	var statusError *sftp.StatusError
	return errors.As(err, &statusError) && statusError.FxCode() == sftp.ErrSSHFxFailure
}

type remoteLogWriter struct {
	mu          sync.Mutex
	file        *sftp.File
	client      *sftp.Client
	path        string
	ctx         context.Context
	closeClient func()
	closed      bool
}

func (writer *remoteLogWriter) Write(content []byte) (int, error) {
	writer.mu.Lock()
	defer writer.mu.Unlock()
	if writer.closed {
		return 0, os.ErrClosed
	}
	if writer.file != nil {
		return writer.file.Write(content)
	}
	if len(content) == 0 {
		return 0, nil
	}
	file, err := openStageLogFile(writer.ctx, model.EnvironmentPlatformWindows, func() (*sftp.File, error) {
		return writer.client.OpenFile(writer.path, os.O_APPEND|os.O_WRONLY)
	})
	if err != nil {
		return 0, fmt.Errorf("open remote stage log append: %w", err)
	}
	count, writeErr := file.Write(content)
	closeErr := file.Close()
	if writeErr != nil {
		return count, fmt.Errorf("write remote stage log: %w", errors.Join(writeErr, closeErr))
	}
	if closeErr != nil {
		return count, fmt.Errorf("close remote stage log append: %w", closeErr)
	}
	return count, nil
}

func (writer *remoteLogWriter) Close() error {
	writer.mu.Lock()
	defer writer.mu.Unlock()
	if writer.closed {
		return nil
	}
	writer.closed = true
	var err error
	if writer.file != nil {
		err = writer.file.Close()
	}
	writer.closeClient()
	return err
}
