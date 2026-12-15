package port

import (
	"context"
	"io"

	logport "github.com/leoninew/pomelo-orbit/internal/application/logstream/port"

	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	pipelinerundto "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/dto"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

type PipelineRunDispatcher interface {
	DispatchPipelineRun(ctx context.Context, input pipelinerundto.PipelineRunDispatchInput) error
}

// TransactionRunner groups a short application-level database write segment.
type TransactionRunner interface {
	RunInTransaction(ctx context.Context, fn func(context.Context) error) error
}

type LogReader interface {
	Read(logPath string, offset int) ([]byte, int, error)
	OpenReader(ctx context.Context, logPath string) (logport.Reader, error)
}

type ExecutionLogStore interface {
	LogReader
	Writer(logPath string) (io.WriteCloser, error)
}

type RemoteRuntimeFactory interface {
	RuntimeForTarget(ctx context.Context, target environmentport.Target) (Workspace, ContainerRunner, ExecutionLogStore, error)
}
type VolumeMount struct {
	HostPath      string
	ContainerPath string
	Mode          string
}

type Workspace interface {
	CreateRunDirectories(projectCode string, runId string) error
	ArtifactsPath(runId string) string
	ArtifactExists(runId string, artifactPath string) (bool, error)
	StageLogPath(runId string, pipelineStageRunId string) string
	RemoveRunFiles(runId string) error
	DockerStageMounts(ctx context.Context, projectCode string, runId string) ([]VolumeMount, error)
}

// ProjectWorkspaceResolver selects the control-plane pipeline workspace for a
// project. Production wiring resolves this from the project's Environment;
// tests and embedded callers may continue to provide a fixed Workspace.
type ArtifactLocator interface {
	ArtifactLocation(runId string, artifactPath string) (string, error)
}
type ProjectWorkspaceResolver interface {
	WorkspaceForProject(ctx context.Context, projectId string) (Workspace, error)
}

type TargetWorkspaceResolver interface {
	WorkspaceForTarget(ctx context.Context, environment model.Environment) (Workspace, error)
}
type RunOptions struct {
	ContainerName string
	Image         string
	Script        string
	Environment   []string
	Volumes       []VolumeMount
	LogWriter     io.Writer
}

type ContainerRunner interface {
	Run(ctx context.Context, opts RunOptions) (int, string, error)
}

// CommandOutputRunner runs a collector command in the same image, environment, and mounts as its stage.
type CommandOutputRunner interface {
	RunCommand(ctx context.Context, opts RunOptions, command string) (string, error)
}

type ImageInspector interface {
	ImageId(ctx context.Context, imageRef string) (string, error)
}

type PublishImageInput struct {
	RunId        string
	ImageId      string
	TargetRef    string
	RegistryHost string
	Username     string
	Password     string
	LogWriter    io.Writer
}

type PublishImageResult struct {
	RemoteDigest string
}

type ImagePublisher interface {
	PublishImage(ctx context.Context, input PublishImageInput) (PublishImageResult, error)
}
