package pipelinerunsvc

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	applicationport "github.com/leoninew/pomelo-orbit/internal/application/application/port"
	pipelinevariable "github.com/leoninew/pomelo-orbit/internal/application/pipeline/rule/pipelinevariable"
	pipelinerunport "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/port"
	repositoryport "github.com/leoninew/pomelo-orbit/internal/application/repository/port"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	security "github.com/leoninew/pomelo-orbit/internal/common/crypto"
	idutil "github.com/leoninew/pomelo-orbit/internal/common/util"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

var gitObjectIdPattern = regexp.MustCompile(`^(?:[0-9a-fA-F]{40}|[0-9a-fA-F]{64})$`)

type Executor struct {
	archiveTargets    map[stageOutput]*model.RunArchiveTarget
	store             pipelineExecutionStore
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
		e.logger.Error("cyclic dependency", "run", run.Id, "error", err)
		return false, fmt.Sprintf("Cyclic dependency detected: %v", err)
	}
	stageById := map[string]model.StageDefinition{}
	for _, stage := range stages {
		stageById[stage.Id] = stage
	}

	for layerIndex, layer := range layers {
		e.logger.Info("executing layer", "index", layerIndex+1, "total", len(layers), "run", run.Id, "stages", layer)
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
	if err := e.forkBuildVersion(ctx, projectId, run, stages, fmt.Sprint(runtime.Global["runtime_datetime"])); err != nil {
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
		e.logger.Error("pipeline stage run is missing", "run", run.Id, "stage", stage.Name)
		return false
	}
	begun, err := e.store.BeginPipelineStageRun(ctx, projectId, pipelineStageRun.Id)
	if err != nil {
		e.logger.Error("pipeline stage run begin failed", "run", run.Id, "stage", stage.Name, "error", err)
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

	runOptions := pipelinerunport.RunOptions{
		ContainerName: "pomelo-orbit-stage-" + pipelineStageRun.Id,
		Image:         stage.Image,
		Script:        safeCommand(script),
		Environment:   environment,
		Volumes:       volumes,
		LogWriter:     logWriter,
	}
	exitCode, _, err := e.runner.Run(executionCtx, runOptions)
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
		content, _, readErr := e.logStore.Read(logPath, 0)
		errMsg := lastLines(string(content), 3)
		if errMsg == "" {
			if readErr != nil {
				errMsg = fmt.Sprintf("stage exited with code %d (read stage log: %v)", exitCode, readErr)
			} else {
				errMsg = fmt.Sprintf("stage exited with code %d", exitCode)
			}
		}
		return e.completeStageFailed(ctx, projectId, pipelineStageRun, exitCode, errMsg)
	}

	finished := now()
	pipelineStageRun.FinishedAt = &finished
	pipelineStageRun.Status = status.WorkStatusRanToCompletion
	pipelineStageRun.ExitCode = &exitCode
	if err := e.saveArtifacts(executionCtx, projectId, run, stage, stages, runOptions); err != nil {
		return failStage(err.Error())
	}
	if err := logWriter.Close(); err != nil {
		return e.failStage(ctx, projectId, pipelineStageRun, fmt.Sprintf("close stage log: %v", err))
	}
	if err := e.completeStage(ctx, projectId, pipelineStageRun); err != nil {
		e.logger.Error("pipeline stage run update failed", "run", run.Id, "stage", stage.Name, "error", err)
		return false
	}
	e.logger.Info("stage succeeded", "run", run.Id, "stage", stage.Name)
	return true
}

func (e Executor) executionErrorMessage(err error) string {
	if err == context.DeadlineExceeded {
		return fmt.Sprintf("pipeline execution timed out after %s", e.executionTimeout)
	}
	return fmt.Sprintf("pipeline execution canceled: %v", err)
}

func (e Executor) pipelineStageRunConfig(ctx context.Context, repo model.Repository, runtime pipelinevariable.RuntimeVariables, stage model.StageDefinition) (string, []string, error) {
	script := commandLines(stage.Script)
	environment := envMap(runtime.ValuesForStage(stage))
	if repo.RepositoryType == model.RepositoryTypeLocalDirectory || repo.GitCredentialId == nil || !stageUsesRepositoryUrl(stage.Script, repo.RepositoryUrl) {
		return script, environment, nil
	}
	credential, err := e.store.GitCredential(ctx, *repo.GitCredentialId)
	if err != nil {
		return "", nil, fmt.Errorf("load git credential: %w", err)
	}
	authenticatedUrl, err := e.authenticatedRepositoryUrl(repo.RepositoryUrl, credential)
	if err != nil {
		return "", nil, err
	}
	environment = append(environment, gitCredentialEnvironment(repo.RepositoryUrl, authenticatedUrl)...)
	return script, environment, nil
}

func stageUsesRepositoryUrl(script string, repositoryUrl string) bool {
	return strings.TrimSpace(repositoryUrl) != "" && strings.Contains(script, repositoryUrl)
}

func (e Executor) authenticatedRepositoryUrl(repositoryUrl string, credential model.Credential) (string, error) {
	if credential.Type != model.CredentialTypeGit {
		return "", fmt.Errorf("unsupported credential type for git repository: %s", credential.Type)
	}
	credentialData, err := security.DecryptString(e.secretKey, credential.EncryptedData)
	if err != nil {
		return "", fmt.Errorf("decrypt git credential: %w", err)
	}
	switch credential.Subtype {
	case model.CredentialSubtypeGitHubToken:
		return buildAuthenticatedRepositoryUrl(repositoryUrl, credentialData)
	case model.CredentialSubtypeGiteeToken, model.CredentialSubtypeGiteaToken:
		username, token, err := splitUsernameTokenCredential(credential.Subtype, credentialData)
		if err != nil {
			return "", err
		}
		return buildAuthenticatedRepositoryUrl(repositoryUrl, username+":"+token)
	case model.CredentialSubtypeGitSSH:
		return "", fmt.Errorf("git_ssh credentials are not supported by pomelo-orbit pipeline execution")
	default:
		return "", fmt.Errorf("unsupported git credential subtype: %s", credential.Subtype)
	}
}

func splitUsernameTokenCredential(credentialType, value string) (string, string, error) {
	username, token, ok := strings.Cut(value, ":")
	username = strings.TrimSpace(username)
	if !ok || username == "" || token == "" {
		return "", "", fmt.Errorf("%s credential must be username:token", credentialType)
	}
	return username, token, nil
}

func buildAuthenticatedRepositoryUrl(repositoryUrl string, authPart string) (string, error) {
	if strings.TrimSpace(authPart) == "" {
		return "", fmt.Errorf("git credential data is empty")
	}
	parsed, err := url.Parse(repositoryUrl)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
		return "", fmt.Errorf("unsupported repository URL format: %s", repositoryUrl)
	}
	if strings.Contains(authPart, ":") {
		username, password, _ := strings.Cut(authPart, ":")
		parsed.User = url.UserPassword(username, password)
	} else {
		parsed.User = url.User(authPart)
	}
	return parsed.String(), nil
}

func gitCredentialEnvironment(repositoryUrl string, authenticatedUrl string) []string {
	return []string{
		"GIT_TERMINAL_PROMPT=0",
		"GIT_CONFIG_COUNT=1",
		"GIT_CONFIG_KEY_0=url." + authenticatedUrl + ".insteadOf",
		"GIT_CONFIG_VALUE_0=" + repositoryUrl,
	}
}

func (e Executor) completeStageFailed(ctx context.Context, projectId string, pipelineStageRun model.PipelineStageRun, exitCode int, message string) bool {
	finished := now()
	pipelineStageRun.FinishedAt = &finished
	pipelineStageRun.Status = status.WorkStatusFaulted
	pipelineStageRun.ExitCode = &exitCode
	pipelineStageRun.ErrorMessage = &message
	if err := e.completeStage(ctx, projectId, pipelineStageRun); err != nil {
		e.logger.Error("pipeline stage run update failed", "run", pipelineStageRun.PipelineRunId, "error", err)
	}
	e.logger.Warn("stage failed", "run", pipelineStageRun.PipelineRunId, "stage", pipelineStageRun.StageName, "exit_code", exitCode)
	return false
}

func (e Executor) failStage(ctx context.Context, projectId string, pipelineStageRun model.PipelineStageRun, message string) bool {
	finished := now()
	pipelineStageRun.FinishedAt = &finished
	pipelineStageRun.Status = status.WorkStatusFaulted
	pipelineStageRun.ErrorMessage = &message
	if err := e.completeStage(ctx, projectId, pipelineStageRun); err != nil {
		e.logger.Error("pipeline stage run update failed", "run", pipelineStageRun.PipelineRunId, "error", err)
	}
	e.logger.Error("stage faulted", "run", pipelineStageRun.PipelineRunId, "stage", pipelineStageRun.StageName, "error", message)
	return false
}

func (e Executor) completeStage(ctx context.Context, projectId string, stage model.PipelineStageRun) error {
	cleanupCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), pipelineRunCompletionTimeout)
	defer stop()
	_, err := e.store.CompletePipelineStageRun(cleanupCtx, projectId, stage)
	return err
}

func (e Executor) saveArtifacts(ctx context.Context, projectId string, run model.PipelineRun, stage model.StageDefinition, stages map[string]model.StageDefinition, runOptions pipelinerunport.RunOptions) error {
	for index, artifact := range stage.Artifacts {
		switch artifact.Collector {
		case "file":
			exists, err := e.workspace.ArtifactExists(run.Id, artifact.Reference)
			if err != nil {
				return fmt.Errorf("check file artifact %s: %w", artifact.Reference, err)
			}
			location := filepath.Join(e.workspace.ArtifactsPath(run.Id), artifact.Reference)
			if locator, ok := e.workspace.(pipelinerunport.ArtifactLocator); ok {
				location, err = locator.ArtifactLocation(run.Id, artifact.Reference)
				if err != nil {
					return fmt.Errorf("resolve file artifact %s: %w", artifact.Reference, err)
				}
			}
			if !exists {
				e.logger.Warn("artifact file not found, skipping", "run", run.Id, "stage", stage.Name, "location", location)
				continue
			}
			created := outputForRun(run, stage, artifact)
			created.Location = &location
			if err := e.createPipelineRunOutput(ctx, created); err != nil {
				return err
			}
		case "command":
			if err := e.archiveCommandArtifact(ctx, run, stage, artifact, runOptions); err != nil {
				return err
			}
		case "docker_image":
			target := e.archiveTargets[stageOutput{stage.Id, index}]
			if err := e.archiveContainerImageArtifact(ctx, run, stage, stages, artifact, projectId, target, runOptions.LogWriter); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unsupported artifact collector %s", artifact.Collector)
		}
	}
	return nil
}

func (e Executor) archiveCommandArtifact(ctx context.Context, run model.PipelineRun, stage model.StageDefinition, artifact model.ArtifactConfig, runOptions pipelinerunport.RunOptions) error {
	runner, ok := e.runner.(pipelinerunport.CommandOutputRunner)
	if !ok {
		return fmt.Errorf("command artifact execution is unavailable")
	}
	output, err := runner.RunCommand(ctx, runOptions, artifact.Command)
	if err != nil {
		return fmt.Errorf("collect command artifact %s: %w", artifact.Name, err)
	}
	value := strings.TrimSpace(output)
	if artifact.Format == "git_object_id" && !gitObjectIdPattern.MatchString(value) {
		return fmt.Errorf("command artifact %s must be a 40 or 64 character hexadecimal Git object Id", artifact.Name)
	}
	created := outputForRun(run, stage, artifact)
	created.Value = &value
	created.ValueFormat = &artifact.Format
	if err := e.createPipelineRunOutput(ctx, created); err != nil {
		return err
	}
	return nil
}

func (e Executor) archiveContainerImageArtifact(ctx context.Context, run model.PipelineRun, stage model.StageDefinition, stages map[string]model.StageDefinition, artifact model.ArtifactConfig, projectId string, target *model.RunArchiveTarget, logWriter io.Writer) error {
	inspector, ok := e.runner.(pipelinerunport.ImageInspector)
	if !ok {
		return fmt.Errorf("local image inspection is unavailable")
	}
	imageId, err := inspector.ImageId(ctx, artifact.Reference)
	if err != nil {
		return fmt.Errorf("inspect local image %s: %w", artifact.Reference, err)
	}
	sourceOutputId, sourceCommitSha, err := e.resolveSourceCommit(ctx, projectId, run.Id, stage, stages, artifact.ComponentName != nil)
	if err != nil {
		return err
	}
	if target == nil {
		created := outputForRun(run, stage, artifact)
		created.ImageRef = &artifact.Reference
		created.LocalImageSha256 = &imageId
		created.SourceOutputId = sourceOutputId
		created.SourceCommitSha = sourceCommitSha
		return e.createPipelineRunOutput(ctx, created)
	}
	ref := ArchiveImageRef(*target)
	publishResult, err := e.publishImage(ctx, run.Id, imageId, ref, target, logWriter)
	if err != nil {
		return fmt.Errorf("publish image %s: %w", ref, err)
	}
	resolvedProjectId := projectId
	if resolvedProjectId == "" && run.ProjectId != nil {
		resolvedProjectId = *run.ProjectId
	}
	created := model.RegistryArtifact{
		Id:                   idutil.NewId(),
		ProjectId:            resolvedProjectId,
		ArtifactRegistryId:   optionalNonEmptyString(target.RegistryId),
		ArtifactRegistryName: target.RegistryName,
		RegistryHost:         target.Host,
		RegistryNamespace:    target.Namespace,
		ImageName:            target.ImageName,
		Tag:                  target.Tag,
		ImageRef:             ref,
		RemoteDigest:         optionalNonEmptyString(publishResult.RemoteDigest),
		LocalImageSha256:     imageId,
		Name:                 artifact.Name,
		PipelineRunId:        run.Id,
		RepositoryId:         run.RepositoryId,
		RepositoryName:       run.RepositoryName,
		PipelineId:           run.PipelineId,
		PipelineName:         run.PipelineName,
		PipelineStageId:      stage.Id,
		StageName:            stage.Name,
		SourceCommitSha:      sourceCommitSha,
		CreatedAt:            now(),
	}
	return e.store.CreateRegistryArtifact(ctx, created)
}

func (e Executor) resolveSourceCommit(ctx context.Context, projectId, runId string, stage model.StageDefinition, stages map[string]model.StageDefinition, required bool) (*string, *string, error) {
	source, err := sourceCommitArtifactForStage(stage, stages)
	if err != nil {
		if required {
			return nil, nil, err
		}
		return nil, nil, nil
	}
	sourceOutput, err := e.store.CommandOutputByRunStageAndName(ctx, projectId, runId, source.ProducerStageId, source.Artifact.Name)
	if err != nil {
		if required {
			return nil, nil, fmt.Errorf("load source command output: %w", err)
		}
		return nil, nil, nil
	}
	if sourceOutput.Value == nil || sourceOutput.ValueFormat == nil || *sourceOutput.ValueFormat != "git_object_id" || !gitObjectIdPattern.MatchString(*sourceOutput.Value) {
		if required {
			return nil, nil, fmt.Errorf("source command output %s is not a valid Git object Id", source.Artifact.Name)
		}
		return nil, nil, nil
	}
	return &sourceOutput.Id, sourceOutput.Value, nil
}

func (e Executor) publishImage(ctx context.Context, runId, imageId, targetRef string, target *model.RunArchiveTarget, logWriter io.Writer) (pipelinerunport.PublishImageResult, error) {
	publisher, ok := e.runner.(pipelinerunport.ImagePublisher)
	if !ok {
		return pipelinerunport.PublishImageResult{}, errors.New("image publishing is unavailable")
	}
	credential, err := e.store.RegistryCredential(ctx, target.CredentialId)
	if err != nil {
		return pipelinerunport.PublishImageResult{}, fmt.Errorf("load registry credential: %w", err)
	}
	data, err := security.DecryptString(e.secretKey, credential.EncryptedData)
	if err != nil {
		return pipelinerunport.PublishImageResult{}, fmt.Errorf("decrypt registry credential: %w", err)
	}
	username, password, err := splitUsernameTokenCredential(model.CredentialTypeRegistry, data)
	if err != nil {
		return pipelinerunport.PublishImageResult{}, err
	}
	return publisher.PublishImage(ctx, pipelinerunport.PublishImageInput{
		RunId: runId, ImageId: imageId, TargetRef: targetRef, RegistryHost: archiveRegistryHost(target.Host),
		Username: username, Password: password, LogWriter: logWriter,
	})
}

type forkBuildVersionStore interface {
	PipelineRunVersionBinding(ctx context.Context, projectId string, pipelineRunId string) (model.PipelineRunVersionBinding, error)
	ListRegistryArtifactsByRun(ctx context.Context, projectId string, runId string) ([]model.RegistryArtifact, error)
	ListPipelineRunOutputsByRun(ctx context.Context, projectId string, runId string) ([]model.PipelineRunOutput, error)
	CompletePipelineRunVersionBinding(ctx context.Context, projectId string, pipelineRunId string, generatedVersionId string, generatedVersionLabel string) error
}

func (e Executor) forkBuildVersion(ctx context.Context, projectId string, run model.PipelineRun, stages []model.StageDefinition, runtimeDatetime string) error {
	return forkBuildVersion(ctx, e.store, e.transactionRunner, e.versionForker, projectId, run, stages, runtimeDatetime)
}

type buildImageCandidate struct {
	artifactId       *string
	name             string
	imageRef         string
	localImageSha256 string
	sourceCommitSha  string
}

func forkBuildVersion(ctx context.Context, store forkBuildVersionStore, transactionRunner pipelinerunport.TransactionRunner, versionForker applicationport.BuildVersionForker, projectId string, run model.PipelineRun, stages []model.StageDefinition, runtimeDatetime string) error {
	binding, err := store.PipelineRunVersionBinding(ctx, projectId, run.Id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil
		}
		return fmt.Errorf("load run version binding: %w", err)
	}
	if binding.GeneratedVersionId != nil {
		return nil
	}
	if versionForker == nil {
		return fmt.Errorf("application version forker is unavailable")
	}
	outputs, err := store.ListPipelineRunOutputsByRun(ctx, projectId, run.Id)
	if err != nil {
		return fmt.Errorf("load pipeline run outputs: %w", err)
	}
	artifacts, err := store.ListRegistryArtifactsByRun(ctx, projectId, run.Id)
	if err != nil {
		return fmt.Errorf("load pipeline registry artifacts: %w", err)
	}
	byStageOutput := make(map[string]buildImageCandidate, len(outputs)+len(artifacts))
	for _, output := range outputs {
		if output.Collector != "docker_image" || output.ImageRef == nil || output.LocalImageSha256 == nil || output.SourceCommitSha == nil {
			continue
		}
		byStageOutput[output.PipelineStageId+"\x00"+output.Name] = buildImageCandidate{
			name:             output.Name,
			imageRef:         *output.ImageRef,
			localImageSha256: *output.LocalImageSha256,
			sourceCommitSha:  *output.SourceCommitSha,
		}
	}
	for _, artifact := range artifacts {
		if artifact.ImageRef == "" || artifact.LocalImageSha256 == "" || artifact.SourceCommitSha == nil {
			continue
		}
		artifactId := artifact.Id
		byStageOutput[artifact.PipelineStageId+"\x00"+artifact.Name] = buildImageCandidate{
			artifactId:       &artifactId,
			name:             artifact.Name,
			imageRef:         artifact.ImageRef,
			localImageSha256: artifact.LocalImageSha256,
			sourceCommitSha:  *artifact.SourceCommitSha,
		}
	}
	updates := make([]applicationport.BuildVersionComponentUpdate, 0)
	for _, mapping := range componentMappings(stages) {
		candidate, exists := byStageOutput[mapping.Stage.Id+"\x00"+mapping.Artifact.Name]
		if !exists {
			return fmt.Errorf("component-bound artifact %s from stage %s was not collected", mapping.Artifact.Name, mapping.Stage.Name)
		}
		updates = append(updates, applicationport.BuildVersionComponentUpdate{
			ComponentName:    mapping.ComponentName,
			Image:            candidate.imageRef,
			ArtifactId:       candidate.artifactId,
			ArtifactName:     candidate.name,
			LocalImageSha256: candidate.localImageSha256,
			SourceCommitSha:  candidate.sourceCommitSha,
		})
	}
	if len(updates) == 0 {
		return nil
	}
	if transactionRunner == nil {
		return fmt.Errorf("transaction runner is unavailable")
	}
	return transactionRunner.RunInTransaction(ctx, func(txCtx context.Context) error {
		version, err := versionForker.ForkVersionForBuild(txCtx, applicationport.BuildVersionForkInput{
			ProjectId:       projectId,
			SourceVersionId: binding.SourceVersionId,
			Label:           buildVersionLabel(runtimeDatetime),
			Components:      updates,
		})
		if err != nil {
			return fmt.Errorf("fork source version: %w", err)
		}
		return store.CompletePipelineRunVersionBinding(txCtx, projectId, run.Id, version.Id, version.Label)
	})
}

func buildVersionLabel(runtimeDatetime string) string {
	return "build-" + runtimeDatetime
}

type sourceCommitArtifact struct {
	ProducerStageId string
	Artifact        model.ArtifactConfig
}

func sourceCommitArtifactForStage(stage model.StageDefinition, stages map[string]model.StageDefinition) (sourceCommitArtifact, error) {
	seen := map[string]bool{}
	candidates := make([]sourceCommitArtifact, 0, 1)
	var visit func(string) error
	visit = func(stageId string) error {
		if seen[stageId] {
			return nil
		}
		seen[stageId] = true
		ancestor, exists := stages[stageId]
		if !exists {
			return fmt.Errorf("dependency %s does not exist", stageId)
		}
		for _, artifact := range ancestor.Artifacts {
			if artifact.Collector == "command" && artifact.Format == "git_object_id" {
				candidates = append(candidates, sourceCommitArtifact{ProducerStageId: ancestor.Id, Artifact: artifact})
			}
		}
		for _, dependency := range ancestor.DependsOn {
			if err := visit(dependency); err != nil {
				return err
			}
		}
		return nil
	}
	for _, dependency := range stage.DependsOn {
		if err := visit(dependency); err != nil {
			return sourceCommitArtifact{}, err
		}
	}
	if len(candidates) != 1 {
		return sourceCommitArtifact{}, fmt.Errorf("requires exactly one transitive git_object_id artifact, found %d", len(candidates))
	}
	return candidates[0], nil
}

func outputForRun(run model.PipelineRun, stage model.StageDefinition, config model.ArtifactConfig) model.PipelineRunOutput {
	return model.PipelineRunOutput{
		Id: idutil.NewId(), ProjectId: run.ProjectId, PipelineRunId: run.Id, RepositoryId: run.RepositoryId, RepositoryName: run.RepositoryName,
		PipelineId: run.PipelineId, PipelineName: run.PipelineName, PipelineStageId: stage.Id, StageName: stage.Name,
		Collector: config.Collector, Name: config.Name, CreatedAt: now(),
	}
}

func optionalNonEmptyString(value string) *string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return &value
}

func (e Executor) createPipelineRunOutput(ctx context.Context, output model.PipelineRunOutput) error {
	if err := validatePipelineRunOutputPayload(output); err != nil {
		return err
	}
	return e.store.CreatePipelineRunOutput(ctx, output)
}

func validatePipelineRunOutputPayload(output model.PipelineRunOutput) error {
	switch output.Collector {
	case "file":
		if output.Location == nil || output.Value != nil || output.ValueFormat != nil || output.ImageRef != nil || output.LocalImageSha256 != nil {
			return fmt.Errorf("invalid file output payload")
		}
	case "command":
		if output.Location != nil || output.Value == nil || output.ImageRef != nil || output.LocalImageSha256 != nil || output.ValueFormat == nil || (*output.ValueFormat != "text" && *output.ValueFormat != "git_object_id") {
			return fmt.Errorf("invalid command output payload")
		}
	case "docker_image":
		if output.Location != nil || output.Value != nil || output.ValueFormat != nil || output.ImageRef == nil || output.LocalImageSha256 == nil {
			return fmt.Errorf("invalid docker image output payload")
		}
	default:
		return fmt.Errorf("unsupported output collector %s", output.Collector)
	}
	return nil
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
