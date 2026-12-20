package applicationsvc

import (
	"context"
	"testing"

	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type batchDefinitionAppStore struct {
	repository.ApplicationStore
	app           model.Application
	versions      []model.Version
	componentsMap map[string][]model.VersionComponent
	batchCalls    int
	singleCalls   int
	gotVersionIds []string
}

func (s *batchDefinitionAppStore) Application(context.Context, string, string) (model.Application, error) {
	return s.app, nil
}

func (s *batchDefinitionAppStore) ListVersions(context.Context, string, string) ([]model.Version, error) {
	return s.versions, nil
}

func (s *batchDefinitionAppStore) VersionComponentsByVersions(_ context.Context, _ string, versionIds []string) (map[string][]model.VersionComponent, error) {
	s.batchCalls++
	s.gotVersionIds = append([]string(nil), versionIds...)
	return s.componentsMap, nil
}

func (s *batchDefinitionAppStore) VersionComponentsByVersion(context.Context, string, string) ([]model.VersionComponent, error) {
	s.singleCalls++
	return nil, nil
}

func TestApplicationDefinitionForUserUsesSingleBatchComponentQuery(t *testing.T) {
	store := &batchDefinitionAppStore{
		app:      model.Application{Id: "app-1", Name: "Demo", Code: "demo"},
		versions: []model.Version{{Id: "ver-2", Label: "v2"}, {Id: "ver-1", Label: "v1"}},
		componentsMap: map[string][]model.VersionComponent{
			"ver-2": {{Id: "cmp-2", Name: "web"}},
		},
	}
	service := New(&spyProjectReader{}, store, nil)
	def, err := service.ApplicationDefinitionForUser(context.Background(), "user-1", "proj-1", "app-1")
	if err != nil {
		t.Fatalf("ApplicationDefinitionForUser() error = %v", err)
	}
	if store.batchCalls != 1 || store.singleCalls != 0 {
		t.Fatalf("batchCalls=%d singleCalls=%d, want 1 and 0", store.batchCalls, store.singleCalls)
	}
	if len(def.Versions) != 2 || def.Versions[0].Version.Id != "ver-2" || len(def.Versions[0].Components) != 1 || def.Versions[1].Version.Id != "ver-1" || def.Versions[1].Components == nil || len(def.Versions[1].Components) != 0 {
		t.Fatalf("unexpected version definitions: %+v", def.Versions)
	}
}
