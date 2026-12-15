package pipelinerunsvc

import (
	"context"
	"errors"
	"testing"

	pipelinerundto "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/dto"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type artifactQueryStoreStub struct {
	repository.RegistryArtifactStore
	lastFilter  repository.RegistryArtifactFilter
	page        repository.Page[model.RegistryArtifact]
	byRun       []model.RegistryArtifact
	detail      model.RegistryArtifact
	detailError error
}

func (s *artifactQueryStoreStub) ListRegistryArtifacts(_ context.Context, filter repository.RegistryArtifactFilter, page, perPage int) (repository.Page[model.RegistryArtifact], error) {
	s.lastFilter = filter
	result := s.page
	result.Page, result.PerPage = page, perPage
	return result, nil
}

func (s *artifactQueryStoreStub) ListRegistryArtifactsByRun(context.Context, string, string) ([]model.RegistryArtifact, error) {
	return s.byRun, nil
}

func (s *artifactQueryStoreStub) RegistryArtifact(context.Context, string, string) (model.RegistryArtifact, error) {
	if s.detailError != nil {
		return model.RegistryArtifact{}, s.detailError
	}
	return s.detail, nil
}

type runOutputQueryStoreStub struct {
	repository.PipelineRunStore
	run     model.PipelineRun
	outputs []model.PipelineRunOutput
}

func (s *runOutputQueryStoreStub) PipelineRun(context.Context, string, string) (model.PipelineRun, error) {
	return s.run, nil
}

func (s *runOutputQueryStoreStub) ListPipelineRunOutputsByRun(context.Context, string, string) ([]model.PipelineRunOutput, error) {
	return s.outputs, nil
}

func TestServiceListArtifactsAndRunOutputs(t *testing.T) {
	regStore := &artifactQueryStoreStub{
		page:   repository.Page[model.RegistryArtifact]{Items: []model.RegistryArtifact{{Id: "art-1", ImageName: "api"}}, Total: 1},
		byRun:  []model.RegistryArtifact{{Id: "art-1", PipelineRunId: "run-1"}},
		detail: model.RegistryArtifact{Id: "art-1", ProjectId: "project-1", PipelineRunExists: false},
	}
	runStore := &runOutputQueryStoreStub{
		run:     model.PipelineRun{Id: "run-1"},
		outputs: []model.PipelineRunOutput{{Id: "out-1", PipelineRunId: "run-1", Collector: "file"}},
	}
	service := Service{
		store: stores{
			project:          pipelineRunDeletionProjectStore{},
			pipelineRun:      runStore,
			registryArtifact: regStore,
		},
	}

	page, err := service.ListArtifacts(t.Context(), "user-1", pipelinerundto.ArtifactListInput{
		ProjectId: "project-1", ArtifactRegistryId: "reg-1", ImageName: "api", Search: "run-1", Page: 2, PerPage: 15,
	})
	if err != nil {
		t.Fatal(err)
	}
	wantFilter := repository.RegistryArtifactFilter{ProjectId: "project-1", ArtifactRegistryId: "reg-1", ImageName: "api", Search: "run-1"}
	if regStore.lastFilter != wantFilter || page.Total != 1 || len(page.Items) != 1 || page.Items[0].Id != "art-1" {
		t.Fatalf("list artifacts: filter=%+v page=%+v", regStore.lastFilter, page)
	}

	detail, err := service.ArtifactForUser(t.Context(), "user-1", "project-1", "art-1")
	if err != nil || detail.Id != "art-1" || detail.PipelineRunExists {
		t.Fatalf("artifact detail = %+v, err=%v", detail, err)
	}

	regStore.detailError = repository.ErrNotFound
	if _, err := service.ArtifactForUser(t.Context(), "user-1", "project-1", "missing"); err == nil || errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("expected mapped not-found apperror, got %v", err)
	}

	runOutputs, err := service.ListPipelineRunOutputs(t.Context(), "user-1", "project-1", "run-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(runOutputs.Outputs) != 1 || runOutputs.Outputs[0].Id != "out-1" || len(runOutputs.Artifacts) != 1 || runOutputs.Artifacts[0].Id != "art-1" {
		t.Fatalf("run outputs = %+v", runOutputs)
	}
}
