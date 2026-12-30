package dto

import (
	"github.com/leoninew/pomelo-orbit/internal/application/variableview"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

type PipelineRunDispatchInput struct {
	PipelineRunId string
	ProjectId     string
}

type ExecutePipelineRunInput struct {
	Attempt       int
	PipelineRunId string
	ProjectId     string
}

type PipelineRunListInput struct {
	ProjectId    string
	RepositoryId string
	PipelineId   string
	DateFrom     string
	DateTo       string
	Search       string
	Page         int
	PerPage      int
}

type PipelineRunDetail struct {
	Run               model.PipelineRun
	Variables         []variableview.View
	PipelineStageRuns []model.PipelineStageRun
	VersionBinding    *model.PipelineRunVersionBinding
}

type StageLog struct {
	Logs       string
	Offset     int64
	Truncated  bool
	IsComplete bool
	Status     string
}

type PipelineRunWaitResult struct {
	Run      PipelineRunDetail
	TimedOut bool
}

type ArtifactListInput struct {
	ProjectId          string
	Scope              string
	StorageType        string
	ArtifactRegistryId string
	RepositoryId       string
	PipelineId         string
	ImageName          string
	Search             string
	Page               int
	PerPage            int
}

type PipelineRunOutputs struct {
	Outputs   []model.PipelineRunOutput
	Artifacts []model.RegistryArtifact
}
