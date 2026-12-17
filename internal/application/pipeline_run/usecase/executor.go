package pipelinerunsvc

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	applicationport "github.com/leoninew/pomelo-orbit/internal/application/application/port"
	pipelinevariable "github.com/leoninew/pomelo-orbit/internal/application/pipeline/rule/pipelinevariable"
	pipelinerunport "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/port"
	repositoryport "github.com/leoninew/pomelo-orbit/internal/application/repository/port"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

const (
	maxStageFailureTailBytes  = 16 * 1024
	maxStageErrorMessageBytes = 4096
)

type Executor struct {
	archiveTargets    map[stageOutput]*model.RunArchiveTarget
	credentials       repository.CredentialStore
	pipelineRuns      repository.PipelineRunStore
	registryArtifacts repository.RegistryArtifactStore
	versionForker     applicationport.BuildVersionForker
	transactionRunner pipelinerunport.TransactionRunner
	workspace         pipelinerunport.Workspace
	logStore          pipelinerunport.ExecutionLogStore
	secretKey         string
	logger            *slog.Logger
	executionTimeout  time.Duration
	runner            pipelinerunport.ContainerRunner
	localSource       repositoryport.LocalDirectorySource
}

func (e Executor) Execute(ctx context.Context, executionCtx context.Context, projectId string, run model.PipelineRun, repo model.Repository, runtime pipelinevariable.RuntimeVariables, stages []model.StageDefinition, stageRuns map[string]model.PipelineStageRun) (bool, string) {
	layers, err := topologicalLayers(stages)
	if err != nil {
		e.logError("cyclic dependency", "run", run.Id, "error", err)
		return false, fmt.Sprintf("Cyclic dependency detected: %v", err)
	}
	stageById := map[string]model.StageDefinition{}
	for _, stage := range stages {
		stageById[stage.Id] = stage
	}

	for layerIndex, layer := range layers {
		e.logInfo("executing layer", "index", layerIndex+1, "total", len(layers), "run", run.Id, "stages", layer)
		results := e.executeLayer(ctx, executionCtx, projectId, run, repo, runtime, layer, stageById, stageRuns)
		failed := make([]string, 0)
		for _, stageId := range layer {
			stage := stageById[stageId]
			if !results[stage.Name] {
				failed = append(failed, stage.Name)
			}
		}
		if len(failed) > 0 {
			return false, fmt.Sprintf("Stage(s) failed: %s", strings.Join(failed, ", "))
		}
	}
	if err := e.forkBuildVersion(executionCtx, projectId, run, stages, fmt.Sprint(runtime.Global["runtime_datetime"])); err != nil {
		return false, err.Error()
	}
	return true, ""
}

func (e Executor) executeLayer(ctx context.Context, executionCtx context.Context, projectId string, run model.PipelineRun, repo model.Repository, runtime pipelinevariable.RuntimeVariables, layer []string, stages map[string]model.StageDefinition, stageRuns map[string]model.PipelineStageRun) map[string]bool {
	results := make(map[string]bool, len(layer))
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, stageId := range layer {
		stage := stages[stageId]
		wg.Go(func() {
			ok := e.executeStage(ctx, executionCtx, projectId, run, repo, runtime, stage, stages, stageRuns[stage.Id])
			mu.Lock()
			results[stage.Name] = ok
			mu.Unlock()
		})
	}
	wg.Wait()
	return results
}

func (e Executor) executeStage(ctx context.Context, executionCtx context.Context, projectId string, run model.PipelineRun, repo model.Repository, runtime pipelinevariable.RuntimeVariables, stage model.StageDefinition, stages map[string]model.StageDefinition, pipelineStageRun model.PipelineStageRun) bool {
	if pipelineStageRun.Id == "" {
		e.logError("pipeline stage run is missing", "run", run.Id, "stage", stage.Name)
		return false
	}
	begun, err := e.pipelineRuns.BeginPipelineStageRun(ctx, projectId, pipelineStageRun.Id)
	if err != nil {
		e.logError("pipeline stage run begin failed", "run", run.Id, "stage", stage.Name, "error", err)
		return false
	}
	if !begun {
		return false
	}
	started := now()
	pipelineStageRun.StartedAt = &started
	pipelineStageRun.Status = status.WorkStatusRunning
	if err := executionCtx.Err(); err != nil {
		return e.failStage(ctx, projectId, pipelineStageRun, e.executionErrorMessage(err))
	}

	logPath := e.workspace.StageLogPath(run.Id, pipelineStageRun.Id)
	logWriter, err := e.logStore.Writer(logPath)
	if err != nil {
		return e.failStage(ctx, projectId, pipelineStageRun, fmt.Sprintf("create log writer: %v", err))
	}
	defer func() { _ = logWriter.Close() }()
	failStage := func(message string) bool {
		if err := logWriter.Close(); err != nil {
			message = fmt.Sprintf("%s; close stage log: %v", message, err)
		}
		return e.failStage(ctx, projectId, pipelineStageRun, message)
	}

	volumes, err := e.workspace.DockerStageMounts(ctx, repo.Code, run.Id)
	if err != nil {
		return failStage(err.Error())
	}
	if repo.RepositoryType == model.RepositoryTypeLocalDirectory {
		if e.localSource == nil {
			return failStage("local directory sources are disabled")
		}
		sourcePath, err := e.localSource.DockerHostPath(ctx, repo.RepositoryUrl)
		if err != nil {
			return failStage(err.Error())
		}
		volumes = append(volumes, pipelinerunport.VolumeMount{HostPath: sourcePath, ContainerPath: "/source", Mode: "ro"})
	}

	script, environment, err := e.pipelineStageRunConfig(ctx, repo, runtime, stage)
	if err != nil {
		return failStage(err.Error())
	}

	tail := newTailBuffer(maxStageFailureTailBytes)
	stageWriter := &stageLogTee{primary: logWriter, tail: tail}
	runOptions := pipelinerunport.RunOptions{
		ContainerName: "pomelo-orbit-stage-" + pipelineStageRun.Id,
		Image:         stage.Image,
		Script:        safeCommand(script),
		Environment:   environment,
		Volumes:       volumes,
		LogWriter:     stageWriter,
	}
	exitCode, err := e.runner.Run(executionCtx, runOptions)
	if err != nil {
		if executionErr := executionCtx.Err(); executionErr != nil {
			message := e.executionErrorMessage(executionErr)
			if err != executionErr {
				message = fmt.Sprintf("%s: %v", message, err)
			}
			return failStage(message)
		}
		return failStage(err.Error())
	}
	if err := executionCtx.Err(); err != nil {
		return failStage(e.executionErrorMessage(err))
	}
	if exitCode != 0 {
		if err := logWriter.Close(); err != nil {
			return e.failStage(ctx, projectId, pipelineStageRun, fmt.Sprintf("close stage log writer: %v", err))
		}
		errMsg := truncateUTF8(lastLines(tail.String(), 3), maxStageErrorMessageBytes)
		if errMsg == "" {
			errMsg = fmt.Sprintf("stage exited with code %d", exitCode)
		}
		return e.completeStageFailed(ctx, projectId, pipelineStageRun, exitCode, errMsg)
	}

	runOptions.LogWriter = logWriter
	if err := e.saveArtifacts(executionCtx, projectId, run, stage, stages, runOptions); err != nil {
		return failStage(err.Error())
	}
	if err := logWriter.Close(); err != nil {
		return e.failStage(ctx, projectId, pipelineStageRun, fmt.Sprintf("close stage log: %v", err))
	}
	finished := now()
	pipelineStageRun.FinishedAt = &finished
	pipelineStageRun.Status = status.WorkStatusRanToCompletion
	pipelineStageRun.ExitCode = &exitCode
	updated, err := e.completeStage(ctx, projectId, pipelineStageRun)
	if err != nil {
		e.logError("pipeline stage run update failed", "run", run.Id, "stage", stage.Name, "error", err)
		return false
	}
	if !updated {
		e.logWarn("pipeline stage run completion skipped", "run", run.Id, "stage", stage.Name)
		return false
	}
	e.logInfo("stage succeeded", "run", run.Id, "stage", stage.Name)
	return true
}

func (e Executor) executionErrorMessage(err error) string {
	if err == context.DeadlineExceeded {
		return fmt.Sprintf("pipeline execution timed out after %s", e.executionTimeout)
	}
	return fmt.Sprintf("pipeline execution canceled: %v", err)
}

func (e Executor) completeStageFailed(ctx context.Context, projectId string, pipelineStageRun model.PipelineStageRun, exitCode int, message string) bool {
	message = truncateUTF8(message, maxStageErrorMessageBytes)
	finished := now()
	pipelineStageRun.FinishedAt = &finished
	pipelineStageRun.Status = status.WorkStatusFaulted
	pipelineStageRun.ExitCode = &exitCode
	pipelineStageRun.ErrorMessage = &message
	if _, err := e.completeStage(ctx, projectId, pipelineStageRun); err != nil {
		e.logError("pipeline stage run update failed", "run", pipelineStageRun.PipelineRunId, "error", err)
	}
	e.logWarn("stage failed", "run", pipelineStageRun.PipelineRunId, "stage", pipelineStageRun.StageName, "exit_code", exitCode)
	return false
}

func (e Executor) failStage(ctx context.Context, projectId string, pipelineStageRun model.PipelineStageRun, message string) bool {
	message = truncateUTF8(message, maxStageErrorMessageBytes)
	finished := now()
	pipelineStageRun.FinishedAt = &finished
	pipelineStageRun.Status = status.WorkStatusFaulted
	pipelineStageRun.ErrorMessage = &message
	if _, err := e.completeStage(ctx, projectId, pipelineStageRun); err != nil {
		e.logError("pipeline stage run update failed", "run", pipelineStageRun.PipelineRunId, "error", err)
	}
	e.logError("stage faulted", "run", pipelineStageRun.PipelineRunId, "stage", pipelineStageRun.StageName, "error", message)
	return false
}

func (e Executor) completeStage(ctx context.Context, projectId string, stage model.PipelineStageRun) (bool, error) {
	cleanupCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), pipelineRunCompletionTimeout)
	defer stop()
	return e.pipelineRuns.CompletePipelineStageRun(cleanupCtx, projectId, stage)
}

func (e Executor) logInfo(msg string, args ...any) {
	if e.logger != nil {
		e.logger.Info(msg, args...)
	}
}

func (e Executor) logWarn(msg string, args ...any) {
	if e.logger != nil {
		e.logger.Warn(msg, args...)
	}
}

func (e Executor) logError(msg string, args ...any) {
	if e.logger != nil {
		e.logger.Error(msg, args...)
	}
}

type tailBuffer struct {
	mu   sync.Mutex
	max  int
	data []byte
}

func newTailBuffer(maxBytes int) *tailBuffer {
	return &tailBuffer{max: maxBytes}
}

func (b *tailBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.max <= 0 {
		return len(p), nil
	}
	if len(p) >= b.max {
		b.data = append(b.data[:0], p[len(p)-b.max:]...)
		return len(p), nil
	}
	b.data = append(b.data, p...)
	if len(b.data) > b.max {
		overflow := len(b.data) - b.max
		copy(b.data, b.data[overflow:])
		b.data = b.data[:b.max]
	}
	return len(p), nil
}

func (b *tailBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return string(b.data)
}

type stageLogTee struct {
	mu      sync.Mutex
	primary io.Writer
	tail    *tailBuffer
}

func (t *stageLogTee) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	_, _ = t.tail.Write(p)
	if t.primary == nil {
		return len(p), nil
	}
	return t.primary.Write(p)
}

func truncateUTF8(value string, maxBytes int) string {
	if maxBytes <= 0 || len(value) <= maxBytes {
		return value
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(value[cut]) {
		cut--
	}
	if cut == 0 {
		return ""
	}
	return value[:cut]
}

func topologicalLayers(stages []model.StageDefinition) ([][]string, error) {
	stageIds := map[string]bool{}
	inDegree := map[string]int{}
	children := map[string][]string{}
	for _, stage := range stages {
		stageIds[stage.Id] = true
		inDegree[stage.Id] = 0
	}
	for _, stage := range stages {
		for _, dep := range stage.DependsOn {
			if !stageIds[dep] {
				continue
			}
			inDegree[stage.Id]++
			children[dep] = append(children[dep], stage.Id)
		}
	}
	var layers [][]string
	processed := 0
	for processed < len(stages) {
		var layer []string
		for id, degree := range inDegree {
			if degree == 0 {
				layer = append(layer, id)
			}
		}
		if len(layer) == 0 {
			return nil, fmt.Errorf("pipeline stages contain a cycle")
		}
		sort.Strings(layer)
		layers = append(layers, layer)
		for _, id := range layer {
			delete(inDegree, id)
			processed++
			for _, child := range children[id] {
				inDegree[child]--
			}
		}
	}
	return layers, nil
}

func lastLines(output string, count int) string {
	parts := strings.Split(strings.TrimSpace(output), "\n")
	lines := make([]string, 0, count)
	for _, line := range parts {
		if strings.TrimSpace(line) != "" {
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		return ""
	}
	if len(lines) > count {
		lines = lines[len(lines)-count:]
	}
	return strings.Join(lines, "\n")
}

func now() time.Time {
	return time.Now().UTC().Truncate(time.Microsecond)
}

func safeCommand(script string) string {
	return strings.ReplaceAll(script, "\r\n", "\n")
}
