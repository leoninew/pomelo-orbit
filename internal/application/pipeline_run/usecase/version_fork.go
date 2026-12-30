package pipelinerunsvc

import (
	"context"
	"errors"
	"fmt"

	applicationport "github.com/leoninew/pomelo-orbit/internal/application/application/port"
	pipelinerunport "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/port"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type versionBindingStore interface {
	PipelineRunVersionBinding(ctx context.Context, projectId string, pipelineRunId string) (model.PipelineRunVersionBinding, error)
	CompletePipelineRunVersionBinding(ctx context.Context, projectId string, pipelineRunId string, generatedVersionId string, generatedVersionLabel string) error
}

type registryArtifactReader interface {
	ListRegistryArtifactsByRun(ctx context.Context, projectId string, runId string) ([]model.RegistryArtifact, error)
}

func (e Executor) forkBuildVersion(ctx context.Context, projectId string, run model.PipelineRun, stages []model.StageDefinition, runtimeDatetime string) error {
	return forkBuildVersion(ctx, e.pipelineRuns, e.registryArtifacts, e.transactionRunner, e.versionForker, projectId, run, stages, runtimeDatetime)
}

func forkBuildVersion(ctx context.Context, bindings versionBindingStore, artifactsReader registryArtifactReader, transactionRunner pipelinerunport.TransactionRunner, versionForker applicationport.BuildVersionForker, projectId string, run model.PipelineRun, stages []model.StageDefinition, runtimeDatetime string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	binding, err := bindings.PipelineRunVersionBinding(ctx, projectId, run.Id)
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
	artifacts, err := artifactsReader.ListRegistryArtifactsByRun(ctx, projectId, run.Id)
	if err != nil {
		return fmt.Errorf("load pipeline registry artifacts: %w", err)
	}
	byStageOutput := make(map[string]model.RegistryArtifact, len(artifacts))
	for _, artifact := range artifacts {
		if artifact.ImageRef == "" || artifact.LocalImageSha256 == "" || artifact.SourceCommitSha == nil {
			continue
		}
		byStageOutput[artifact.PipelineStageId+"\x00"+artifact.Name] = artifact
	}
	updates := make([]applicationport.BuildVersionComponentUpdate, 0)
	for _, mapping := range componentMappings(stages) {
		artifact, exists := byStageOutput[mapping.Stage.Id+"\x00"+mapping.Artifact.Name]
		if !exists {
			return fmt.Errorf("component-bound artifact %s from stage %s was not collected", mapping.Artifact.Name, mapping.Stage.Name)
		}
		updates = append(updates, applicationport.BuildVersionComponentUpdate{
			ComponentName:      mapping.ComponentName,
			Image:              artifact.ImageRef,
			ArtifactRegistryId: artifact.ArtifactRegistryId,
			ArtifactId:         artifact.Id,
			ArtifactName:       artifact.Name,
			LocalImageSha256:   artifact.LocalImageSha256,
			SourceCommitSha:    *artifact.SourceCommitSha,
		})
	}
	if len(updates) == 0 {
		return nil
	}
	if transactionRunner == nil {
		return fmt.Errorf("transaction runner is unavailable")
	}
	if err := ctx.Err(); err != nil {
		return err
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
		return bindings.CompletePipelineRunVersionBinding(txCtx, projectId, run.Id, version.Id, version.Label)
	})
}

func buildVersionLabel(runtimeDatetime string) string {
	return "build-" + runtimeDatetime
}
