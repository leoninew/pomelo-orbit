package pipelinerunsvc

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"strings"

	pipelinerunport "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/port"
	security "github.com/leoninew/pomelo-orbit/internal/common/crypto"
	idutil "github.com/leoninew/pomelo-orbit/internal/common/util"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

var gitObjectIdPattern = regexp.MustCompile(`^(?:[0-9a-fA-F]{40}|[0-9a-fA-F]{64})$`)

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
				e.logWarn("artifact file not found, skipping", "run", run.Id, "stage", stage.Name, "location", location)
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
	sourceCommitSha, err := e.resolveSourceCommit(ctx, projectId, run.Id, stage, stages, artifact.ComponentName != nil)
	if err != nil {
		return err
	}
	created := model.RegistryArtifact{
		Id:               idutil.NewId(),
		ProjectId:        projectId,
		LocalImageSha256: imageId,
		Name:             artifact.Name,
		PipelineRunId:    run.Id,
		RepositoryId:     run.RepositoryId,
		RepositoryName:   run.RepositoryName,
		PipelineId:       run.PipelineId,
		PipelineName:     run.PipelineName,
		PipelineStageId:  stage.Id,
		StageName:        stage.Name,
		SourceCommitSha:  sourceCommitSha,
	}
	if target == nil {
		imageName, tag := parseLocalImageRef(artifact.Reference, artifact.Name)
		created.StorageType = model.ArtifactStorageTypeLocal
		created.ImageName = imageName
		created.Tag = tag
		created.ImageRef = artifact.Reference
		created.CreatedAt = now()
		return e.registryArtifacts.CreateRegistryArtifact(ctx, created)
	}
	ref := ArchiveImageRef(*target)
	publishResult, err := e.publishImage(ctx, run.Id, imageId, ref, target, logWriter)
	if err != nil {
		return fmt.Errorf("publish image %s: %w", ref, err)
	}
	created.StorageType = model.ArtifactStorageTypeRegistry
	created.ArtifactRegistryId = optionalNonEmptyString(target.RegistryId)
	created.ArtifactRegistryName = target.RegistryName
	created.RegistryHost = target.Host
	created.RegistryNamespace = target.Namespace
	created.ImageName = target.ImageName
	created.Tag = target.Tag
	created.ImageRef = ref
	created.RemoteDigest = optionalNonEmptyString(publishResult.RemoteDigest)
	created.CreatedAt = now()
	return e.registryArtifacts.CreateRegistryArtifact(ctx, created)
}

func parseLocalImageRef(ref, fallbackName string) (imageName, tag string) {
	trimmed := strings.TrimSpace(ref)
	if digestIdx := strings.IndexByte(trimmed, '@'); digestIdx >= 0 {
		trimmed = trimmed[:digestIdx]
	}
	lastSlash := strings.LastIndexByte(trimmed, '/')
	lastColon := strings.LastIndexByte(trimmed, ':')
	if lastColon > lastSlash {
		imageName = trimmed[:lastColon]
		tag = trimmed[lastColon+1:]
	} else {
		imageName = trimmed
	}
	if imageName == "" {
		imageName = strings.TrimSpace(fallbackName)
	}
	return imageName, tag
}

func (e Executor) resolveSourceCommit(ctx context.Context, projectId, runId string, stage model.StageDefinition, stages map[string]model.StageDefinition, required bool) (*string, error) {
	source, err := sourceCommitArtifactForStage(stage, stages)
	if err != nil {
		if required {
			return nil, err
		}
		return nil, nil
	}
	sourceOutput, err := e.pipelineRuns.CommandOutputByRunStageAndName(ctx, projectId, runId, source.ProducerStageId, source.Artifact.Name)
	if err != nil {
		if required {
			return nil, fmt.Errorf("load source command output: %w", err)
		}
		return nil, nil
	}
	if sourceOutput.Value == nil || sourceOutput.ValueFormat == nil || *sourceOutput.ValueFormat != "git_object_id" || !gitObjectIdPattern.MatchString(*sourceOutput.Value) {
		if required {
			return nil, fmt.Errorf("source command output %s is not a valid Git object Id", source.Artifact.Name)
		}
		return nil, nil
	}
	return sourceOutput.Value, nil
}

func (e Executor) publishImage(ctx context.Context, runId, imageId, targetRef string, target *model.RunArchiveTarget, logWriter io.Writer) (pipelinerunport.PublishImageResult, error) {
	publisher, ok := e.runner.(pipelinerunport.ImagePublisher)
	if !ok {
		return pipelinerunport.PublishImageResult{}, errors.New("image publishing is unavailable")
	}
	credential, err := e.credentials.RegistryCredential(ctx, target.CredentialId)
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
	return e.pipelineRuns.CreatePipelineRunOutput(ctx, output)
}

func validatePipelineRunOutputPayload(output model.PipelineRunOutput) error {
	switch output.Collector {
	case "file":
		if output.Location == nil || output.Value != nil || output.ValueFormat != nil {
			return fmt.Errorf("invalid file output payload")
		}
	case "command":
		if output.Location != nil || output.Value == nil || output.ValueFormat == nil || (*output.ValueFormat != "text" && *output.ValueFormat != "git_object_id") {
			return fmt.Errorf("invalid command output payload")
		}
	default:
		return fmt.Errorf("unsupported output collector %s", output.Collector)
	}
	return nil
}
