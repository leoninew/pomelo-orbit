package dockerrunner

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"

	deploymentport "github.com/leoninew/pomelo-orbit/internal/application/deployment/port"
	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
)

type LogRunner interface {
	QueryRunner
	StreamAtEnvironmentRoot(context.Context, environmentport.Target, io.Writer, string, ...string) error
}

type ContainerLogs struct{ runner LogRunner }

func NewContainerLogs(runner LogRunner) ContainerLogs { return ContainerLogs{runner: runner} }

func (l ContainerLogs) ContainerIds(ctx context.Context, target environmentport.Target, project, component string) ([]string, error) {
	ids, _, err := l.ContainerStates(ctx, target, project, component)
	return ids, err
}

func (l ContainerLogs) ContainerStates(ctx context.Context, target environmentport.Target, project, component string) ([]string, bool, error) {
	if l.runner == nil {
		return nil, false, apperror.New(apperror.KindInternal, "container log runner is not configured")
	}
	project = strings.TrimSpace(project)
	if project == "" {
		return nil, false, apperror.New(apperror.KindValidation, "container log project is required")
	}
	args := []string{"ps", "--all", "--filter", "label=com.docker.compose.project=" + project, "--format", "{{json .}}"}
	if component = strings.TrimSpace(component); component != "" {
		args = append(args, "--filter", "label=com.docker.compose.service="+component)
	}
	output, err := l.runner.QueryAtEnvironmentRoot(ctx, target, "docker", args...)
	if err != nil {
		return nil, false, apperror.Wrap(apperror.KindUnavailable, "Failed to inspect log containers", err)
	}
	ids := make([]string, 0)
	anyRunning := false
	decoder := json.NewDecoder(strings.NewReader(output))
	for {
		var container struct {
			Id    string
			State string
		}
		if err := decoder.Decode(&container); err != nil {
			if errors.Is(err, io.EOF) {
				return ids, anyRunning, nil
			}
			return nil, false, apperror.Wrap(apperror.KindInternal, "Invalid container observation", err)
		}
		ids = append(ids, container.Id)
		if strings.EqualFold(container.State, "running") || strings.EqualFold(container.State, "restarting") {
			anyRunning = true
		}
	}
}

func (l ContainerLogs) Follow(ctx context.Context, target environmentport.Target, request deploymentport.ContainerLogRequest, output io.Writer) error {
	if l.runner == nil {
		return apperror.New(apperror.KindInternal, "container log runner is not configured")
	}
	project := strings.TrimSpace(request.Project)
	if project == "" {
		return apperror.New(apperror.KindValidation, "container log project is required")
	}
	if request.Tail < 0 {
		return apperror.New(apperror.KindValidation, "container log tail must be non-negative")
	}
	// Existing containers can be read without a Compose file or service workspace.
	args := []string{"compose", "-p", project, "logs", "--follow", "--timestamps", "--no-color"}
	if request.Since != "" {
		args = append(args, "--since", request.Since)
	} else {
		args = append(args, "--tail", strconv.Itoa(request.Tail))
	}
	if component := strings.TrimSpace(request.Component); component != "" {
		args = append(args, "--", component)
	}
	return l.runner.StreamAtEnvironmentRoot(ctx, target, output, "docker", args...)
}
