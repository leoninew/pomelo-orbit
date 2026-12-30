package repository

import (
	"context"

	"github.com/leoninew/pomelo-orbit/internal/model"
)

type PipelineSnapshotVersionKey struct {
	PipelineId      string
	PipelineVersion int
}

// PipelineStore persists Pipeline aggregates, global stage templates, unified
// pipeline stage nodes, and immutable snapshots.
type PipelineStore interface {
	Pipeline(ctx context.Context, projectId string, id string) (model.Pipeline, error)
	PipelineByName(ctx context.Context, projectId string, kind string, name string) (model.Pipeline, error)
	ListPipelines(ctx context.Context, projectId string, kind string, page int, perPage int, search string) (Page[model.Pipeline], error)
	CreatePipeline(ctx context.Context, pipeline model.Pipeline) error
	UpdatePipeline(ctx context.Context, projectId string, pipeline model.Pipeline) error
	DeletePipeline(ctx context.Context, projectId string, id string) error
	LockApplicationPipeline(ctx context.Context, projectId string, id string) error

	ListPipelineStageTemplates(ctx context.Context, page int, perPage int, search string) (Page[model.PipelineStageTemplate], error)
	PipelineStageTemplate(ctx context.Context, id string) (model.PipelineStageTemplate, error)
	PipelineStageTemplatesByIds(ctx context.Context, ids []string) (map[string]model.PipelineStageTemplate, error)
	PipelineStageTemplateByName(ctx context.Context, name string) (model.PipelineStageTemplate, error)
	CreatePipelineStageTemplate(ctx context.Context, template model.PipelineStageTemplate) error
	UpdatePipelineStageTemplate(ctx context.Context, template model.PipelineStageTemplate) error
	DeletePipelineStageTemplate(ctx context.Context, id string) error

	PipelineStageNodes(ctx context.Context, projectId string, pipelineId string) ([]model.PipelineStageNode, error)
	PipelineStageNodesByPipelineIds(ctx context.Context, projectId string, pipelineIds []string) (map[string][]model.PipelineStageNode, error)
	CreatePipelineWithStageNodes(ctx context.Context, pipeline model.Pipeline, nodes []model.PipelineStageNode) error
	UpdatePipelineWithStageNodes(ctx context.Context, projectId string, pipeline model.Pipeline, nodes []model.PipelineStageNode) error
	UpdateApplicationPipelineWithStageNodesIfVersion(ctx context.Context, projectId string, pipeline model.Pipeline, nodes []model.PipelineStageNode, expectedVersion int) error

	LatestPipelineSnapshot(ctx context.Context, projectId string, pipelineId string) (model.PipelineSnapshot, error)
	PipelineSnapshotAtVersion(ctx context.Context, projectId string, pipelineId string, pipelineVersion int) (model.PipelineSnapshot, error)
	PipelineSnapshotsByVersions(ctx context.Context, projectId string, keys []PipelineSnapshotVersionKey) (map[PipelineSnapshotVersionKey]model.PipelineSnapshot, error)
	PipelineSnapshot(ctx context.Context, projectId string, id string) (model.PipelineSnapshot, error)
	CreatePipelineSnapshot(ctx context.Context, snapshot model.PipelineSnapshot) error
	HasCDConfigurationReferences(ctx context.Context, projectId string) (bool, error)
}
