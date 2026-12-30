package pipelinerunsvc

import (
	"context"
	"errors"
	"testing"

	pipelinerundto "github.com/leoninew/pomelo-orbit/internal/application/pipeline_run/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type artifactQueryStoreStub struct {
	repository.RegistryArtifactStore
	lastFilter       repository.RegistryArtifactFilter
	lastSharedFilter repository.SharedRegistryArtifactFilter
	page             repository.Page[model.RegistryArtifact]
	byRun            []model.RegistryArtifact
	detail           model.RegistryArtifact
	detailError      error
}

func (s *artifactQueryStoreStub) ListSharedRegistryArtifacts(_ context.Context, filter repository.SharedRegistryArtifactFilter, page, perPage int) (repository.Page[model.RegistryArtifact], error) {
	s.lastSharedFilter = filter
	result := s.page
	result.Page, result.PerPage = page, perPage
	return result, nil
}

func (s *artifactQueryStoreStub) SharedRegistryArtifact(context.Context, string, string) (model.RegistryArtifact, error) {
	if s.detailError != nil {
		return model.RegistryArtifact{}, s.detailError
	}
	return s.detail, nil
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
	service := New(nil, regStore, pipelineRunDeletionProjectStore{}, nil, nil, runStore, nil, nil, nil, nil, nil, nil, nil, nil)

	page, err := service.ListArtifacts(t.Context(), "user-1", pipelinerundto.ArtifactListInput{
		ProjectId: "project-1", StorageType: model.ArtifactStorageTypeRegistry, ArtifactRegistryId: "reg-1", ImageName: "api", Search: "run-1", Page: 2, PerPage: 15,
	})
	if err != nil {
		t.Fatal(err)
	}
	wantFilter := repository.RegistryArtifactFilter{ProjectId: "project-1", StorageType: model.ArtifactStorageTypeRegistry, ArtifactRegistryId: "reg-1", ImageName: "api", Search: "run-1"}
	if regStore.lastFilter != wantFilter || page.Total != 1 || len(page.Items) != 1 || page.Items[0].Id != "art-1" {
		t.Fatalf("list artifacts: filter=%+v page=%+v", regStore.lastFilter, page)
	}

	for _, valid := range []struct {
		input string
		want  string
	}{
		{input: "", want: ""},
		{input: model.ArtifactStorageTypeRegistry, want: model.ArtifactStorageTypeRegistry},
		{input: " local ", want: model.ArtifactStorageTypeLocal},
	} {
		if _, err := service.ListArtifacts(t.Context(), "user-1", pipelinerundto.ArtifactListInput{
			ProjectId: "project-1", StorageType: valid.input,
		}); err != nil {
			t.Fatalf("storage_type %q: %v", valid.input, err)
		}
		if regStore.lastFilter.StorageType != valid.want {
			t.Fatalf("storage_type %q: filter=%q want %q", valid.input, regStore.lastFilter.StorageType, valid.want)
		}
	}

	if _, err := service.ListArtifacts(t.Context(), "user-1", pipelinerundto.ArtifactListInput{
		ProjectId: "project-1", StorageType: "invalid",
	}); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("invalid storage_type err = %v, want KindValidation", err)
	}

	if _, err := service.ListArtifacts(t.Context(), "user-1", pipelinerundto.ArtifactListInput{
		ProjectId: "project-1", StorageType: " local ", ArtifactRegistryId: " reg-1 ",
	}); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("local storage_type with artifact_registry_id err = %v, want KindValidation", err)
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

	// Shared scope does not require project_id and forbids local storage_type.
	sharedPage, err := service.ListArtifacts(t.Context(), "user-1", pipelinerundto.ArtifactListInput{
		Scope: "shared", ArtifactRegistryId: "reg-1", Search: "api", Page: 1, PerPage: 10,
	})
	if err != nil || sharedPage.Total != 1 || regStore.lastSharedFilter.UserId != "user-1" || regStore.lastSharedFilter.ArtifactRegistryId != "reg-1" {
		t.Fatalf("shared list: filter=%+v page=%+v err=%v", regStore.lastSharedFilter, sharedPage, err)
	}
	if _, err := service.ListArtifacts(t.Context(), "user-1", pipelinerundto.ArtifactListInput{
		Scope: "shared", StorageType: model.ArtifactStorageTypeLocal,
	}); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("shared local err = %v, want KindValidation", err)
	}
	if _, err := service.ListArtifacts(t.Context(), "user-1", pipelinerundto.ArtifactListInput{
		Scope: "invalid",
	}); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("invalid scope err = %v, want KindValidation", err)
	}
}
