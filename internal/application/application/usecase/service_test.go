package applicationsvc

import (
	"context"
	"strings"
	"testing"

	applicationdto "github.com/leoninew/pomelo-orbit/internal/application/application/dto"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type spyProjectReader struct {
	projectCalls int
	memberCalls  int
}

func (r *spyProjectReader) Project(_ context.Context, id string) (model.Project, error) {
	r.projectCalls++
	return model.Project{Id: id}, nil
}

func (r *spyProjectReader) IsProjectMember(context.Context, string, string) (bool, error) {
	r.memberCalls++
	return true, nil
}

type spyApplicationStore struct {
	repository.ApplicationStore
	apps              map[string]model.Application
	versions          map[string]model.Version
	componentsByVer   map[string][]model.VersionComponent
	componentsById    map[string]model.VersionComponent
	createAppCalls    int
	updateAppCalls    int
	createVerCalls    int
	updateVerCalls    int
	deleteVerCalls    int
	versionCalls      int
	listCompCalls     int
	getCompCalls      int
	updateBasicCalls  int
	deleteCompCalls   int
	createVerErr      error
	updateVerErr      error
	deleteAppErr      error
	deleteVerErr      error
	lastUpdatedBasic  model.VersionComponent
	lastUpdatedOldNam string
}

func newSpyApplicationStore() *spyApplicationStore {
	return &spyApplicationStore{
		apps:            map[string]model.Application{},
		versions:        map[string]model.Version{},
		componentsByVer: map[string][]model.VersionComponent{},
		componentsById:  map[string]model.VersionComponent{},
	}
}

func (s *spyApplicationStore) Application(_ context.Context, _, id string) (model.Application, error) {
	app, ok := s.apps[id]
	if !ok {
		return model.Application{}, repository.ErrNotFound
	}
	return app, nil
}

func (s *spyApplicationStore) ApplicationByProjectAndName(_ context.Context, _, name string) (model.Application, error) {
	for _, app := range s.apps {
		if app.Name == name {
			return app, nil
		}
	}
	return model.Application{}, repository.ErrNotFound
}

func (s *spyApplicationStore) ApplicationByProjectAndCode(_ context.Context, _, code string) (model.Application, error) {
	for _, app := range s.apps {
		if app.Code == code {
			return app, nil
		}
	}
	return model.Application{}, repository.ErrNotFound
}

func (s *spyApplicationStore) CreateApplication(_ context.Context, app model.Application) error {
	s.createAppCalls++
	s.apps[app.Id] = app
	return nil
}

func (s *spyApplicationStore) UpdateApplication(_ context.Context, _ string, app model.Application) error {
	s.updateAppCalls++
	s.apps[app.Id] = app
	return nil
}

func (s *spyApplicationStore) DeleteApplication(context.Context, string, string) error {
	return s.deleteAppErr
}

func (s *spyApplicationStore) Version(_ context.Context, _, id string) (model.Version, error) {
	s.versionCalls++
	ver, ok := s.versions[id]
	if !ok {
		return model.Version{}, repository.ErrNotFound
	}
	return ver, nil
}

func (s *spyApplicationStore) CreateVersionWithVersionComponents(_ context.Context, _ string, version model.Version, components []model.VersionComponent) error {
	s.createVerCalls++
	if s.createVerErr != nil {
		return s.createVerErr
	}
	s.versions[version.Id] = version
	s.componentsByVer[version.Id] = append([]model.VersionComponent(nil), components...)
	for _, c := range components {
		s.componentsById[c.Id] = c
	}
	return nil
}

func (s *spyApplicationStore) UpdateVersion(_ context.Context, _ string, version model.Version) error {
	s.updateVerCalls++
	if s.updateVerErr != nil {
		return s.updateVerErr
	}
	s.versions[version.Id] = version
	return nil
}

func (s *spyApplicationStore) DeleteVersion(context.Context, string, string) error {
	s.deleteVerCalls++
	return s.deleteVerErr
}

func (s *spyApplicationStore) VersionComponentsByVersion(_ context.Context, _, versionId string) ([]model.VersionComponent, error) {
	s.listCompCalls++
	return append([]model.VersionComponent(nil), s.componentsByVer[versionId]...), nil
}

func (s *spyApplicationStore) VersionComponent(_ context.Context, _, id string) (model.VersionComponent, error) {
	s.getCompCalls++
	c, ok := s.componentsById[id]
	if !ok {
		return model.VersionComponent{}, repository.ErrNotFound
	}
	return c, nil
}

func (s *spyApplicationStore) UpdateVersionComponentBasic(_ context.Context, _ string, component model.VersionComponent, oldName string) error {
	s.updateBasicCalls++
	s.lastUpdatedBasic = component
	s.lastUpdatedOldNam = oldName
	s.componentsById[component.Id] = component
	return nil
}

func (s *spyApplicationStore) DeleteVersionComponent(_ context.Context, _ string, component model.VersionComponent) error {
	s.deleteCompCalls++
	delete(s.componentsById, component.Id)
	return nil
}

func TestUpdateApplicationRejectsDuplicateNameAndUnifiesCodePattern(t *testing.T) {
	projectId := "project-1"
	store := newSpyApplicationStore()
	store.apps["app-1"] = model.Application{Id: "app-1", ProjectId: &projectId, Name: "Alpha", Code: "alpha", Kind: status.ApplicationKindStandard}
	store.apps["app-2"] = model.Application{Id: "app-2", ProjectId: &projectId, Name: "Beta", Code: "beta", Kind: status.ApplicationKindStandard}
	svc := New(&spyProjectReader{}, store)

	dupName := "Beta"
	if _, err := svc.UpdateApplication(context.Background(), "user-1", projectId, "app-1", applicationdto.ApplicationUpdateInput{Name: &dupName}); !apperror.IsKind(err, apperror.KindValidation) || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("duplicate name update error = %v, want validation error", err)
	}
	if store.updateAppCalls != 0 {
		t.Fatalf("UpdateApplication calls = %d, want 0", store.updateAppCalls)
	}

	for _, badCode := range []string{"123-bad", "-bad", "BadCode"} {
		code := badCode
		if _, err := svc.UpdateApplication(context.Background(), "user-1", projectId, "app-1", applicationdto.ApplicationUpdateInput{Code: &code}); !apperror.IsKind(err, apperror.KindValidation) {
			t.Fatalf("code %q error = %v, want validation error", badCode, err)
		}
	}
	if store.updateAppCalls != 0 {
		t.Fatalf("UpdateApplication calls after invalid codes = %d, want 0", store.updateAppCalls)
	}

	sameName, validCode := "Alpha", "alpha-2"
	updated, err := svc.UpdateApplication(context.Background(), "user-1", projectId, "app-1", applicationdto.ApplicationUpdateInput{Name: &sameName, Code: &validCode})
	if err != nil {
		t.Fatalf("valid update error = %v", err)
	}
	if updated.Code != "alpha-2" || store.updateAppCalls != 1 {
		t.Fatalf("updated = %+v, calls = %d", updated, store.updateAppCalls)
	}
}

func TestCreateApplicationFromDefinitionValidatesVersionsBeforeWriting(t *testing.T) {
	unknownParent := "v-unknown"
	cycleA := "v-a"
	cycleB := "v-b"
	validComp := []model.VersionComponent{{Name: "api", Image: "app:v1", PullPolicy: "missing"}}

	for _, tc := range []struct {
		name     string
		versions []applicationdto.VersionDefinition
	}{
		{name: "no versions", versions: nil},
		{
			name: "duplicate version id",
			versions: []applicationdto.VersionDefinition{
				{Version: model.Version{Id: "v-1", Label: "v1", Status: status.VersionStatusUnpublished}, Components: validComp},
				{Version: model.Version{Id: "v-1", Label: "v2", Status: status.VersionStatusUnpublished}, Components: validComp},
			},
		},
		{
			name: "unknown parent version",
			versions: []applicationdto.VersionDefinition{
				{Version: model.Version{Id: "v-1", Label: "v1", Status: status.VersionStatusUnpublished, CreatedFromVersionId: &unknownParent}, Components: validComp},
			},
		},
		{
			name: "cyclic lineage",
			versions: []applicationdto.VersionDefinition{
				{Version: model.Version{Id: cycleA, Label: "v1", Status: status.VersionStatusUnpublished, CreatedFromVersionId: &cycleB}, Components: validComp},
				{Version: model.Version{Id: cycleB, Label: "v2", Status: status.VersionStatusUnpublished, CreatedFromVersionId: &cycleA}, Components: validComp},
			},
		},
		{
			name: "duplicate version label in definition",
			versions: []applicationdto.VersionDefinition{
				{Version: model.Version{Id: "v-1", Label: "same", Status: status.VersionStatusUnpublished}, Components: validComp},
				{Version: model.Version{Id: "v-2", Label: "same", Status: status.VersionStatusUnpublished}, Components: validComp},
			},
		},
		{
			name: "invalid version status",
			versions: []applicationdto.VersionDefinition{
				{Version: model.Version{Id: "v-1", Label: "v1", Status: "invalid"}, Components: validComp},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := newSpyApplicationStore()
			svc := New(&spyProjectReader{}, store)
			_, err := svc.CreateApplicationFromDefinition(context.Background(), "user-1", "project-1", applicationdto.ApplicationDefinition{
				Application: model.Application{Name: "Demo", Code: "demo", Kind: status.ApplicationKindStandard},
				Versions:    tc.versions,
			})
			if !apperror.IsKind(err, apperror.KindValidation) {
				t.Fatalf("error = %v, want KindValidation", err)
			}
			if store.createAppCalls != 0 || store.createVerCalls != 0 {
				t.Fatalf("writes occurred on invalid definition: app=%d version=%d", store.createAppCalls, store.createVerCalls)
			}
		})
	}
}

func TestDeleteVersionFailsClosedWithoutServiceReader(t *testing.T) {
	store := newSpyApplicationStore()
	store.versions["ver-1"] = model.Version{Id: "ver-1", ApplicationId: "app-1", Label: "v1", Status: status.VersionStatusUnpublished}
	svc := New(&spyProjectReader{}, store)

	err := svc.DeleteVersion(context.Background(), "user-1", "project-1", "ver-1")
	if !apperror.IsKind(err, apperror.KindInternal) || !strings.Contains(err.Error(), "service reader is not configured") {
		t.Fatalf("DeleteVersion() error = %v, want internal fail-closed error", err)
	}
	if store.deleteVerCalls != 0 {
		t.Fatalf("DeleteVersion store calls = %d, want 0", store.deleteVerCalls)
	}
}

func TestVersionWritePathsMapDuplicateLabelToValidation(t *testing.T) {
	projectId := "project-1"
	newFixture := func() (Service, *spyApplicationStore) {
		store := newSpyApplicationStore()
		store.apps["app-1"] = model.Application{Id: "app-1", ProjectId: &projectId, Name: "App", Code: "app", Kind: status.ApplicationKindStandard}
		store.versions["ver-1"] = model.Version{Id: "ver-1", ApplicationId: "app-1", Label: "v1", Status: status.VersionStatusUnpublished}
		store.createVerErr = repository.ErrDuplicate
		store.updateVerErr = repository.ErrDuplicate
		return New(&spyProjectReader{}, store), store
	}

	t.Run("CreateVersion", func(t *testing.T) {
		svc, _ := newFixture()
		_, err := svc.CreateVersion(context.Background(), "user-1", projectId, applicationdto.VersionCreateInput{ApplicationId: "app-1", Label: "v1"})
		if !apperror.IsKind(err, apperror.KindValidation) {
			t.Fatalf("CreateVersion() error = %v, want validation", err)
		}
	})

	t.Run("CreateVersionFromDefinition", func(t *testing.T) {
		svc, _ := newFixture()
		_, err := svc.CreateVersionFromDefinition(context.Background(), "user-1", projectId, "app-1", applicationdto.VersionDefinitionInput{Label: "v1"})
		if !apperror.IsKind(err, apperror.KindValidation) {
			t.Fatalf("CreateVersionFromDefinition() error = %v, want validation", err)
		}
	})

	t.Run("UpdateVersion", func(t *testing.T) {
		svc, _ := newFixture()
		dup := "v1"
		_, err := svc.UpdateVersion(context.Background(), "user-1", projectId, "ver-1", applicationdto.VersionUpdateInput{Label: &dup})
		if !apperror.IsKind(err, apperror.KindValidation) {
			t.Fatalf("UpdateVersion() error = %v, want validation", err)
		}
	})

	t.Run("ForkVersion", func(t *testing.T) {
		svc, _ := newFixture()
		_, err := svc.ForkVersion(context.Background(), "user-1", projectId, "ver-1", "v1")
		if !apperror.IsKind(err, apperror.KindValidation) {
			t.Fatalf("ForkVersion() error = %v, want validation", err)
		}
	})
}

func TestVersionAndComponentWritesAuthenticateOnce(t *testing.T) {
	projectId := "project-1"

	t.Run("UpdateVersionComponentBasic", func(t *testing.T) {
		projects := &spyProjectReader{}
		store := newSpyApplicationStore()
		store.versions["ver-1"] = model.Version{Id: "ver-1", ApplicationId: "app-1", Label: "v1", Status: status.VersionStatusUnpublished}
		comp := model.VersionComponent{Id: "comp-1", VersionId: "ver-1", Name: "web", Image: "nginx:1.25", PullPolicy: "missing"}
		store.componentsByVer["ver-1"] = []model.VersionComponent{comp}
		store.componentsById["comp-1"] = comp

		restartPolicy := "unless-stopped"
		svc := New(projects, store)
		updated, err := svc.UpdateVersionComponentBasic(context.Background(), "user-1", projectId, "ver-1", "comp-1", applicationdto.VersionComponentBasicUpdateInput{
			Name: "frontend", Image: "nginx:1.26", PullPolicy: "always", RestartPolicy: &restartPolicy,
		})
		if err != nil {
			t.Fatalf("UpdateVersionComponentBasic() error = %v", err)
		}
		if updated.Name != "frontend" || store.updateBasicCalls != 1 || store.lastUpdatedOldNam != "web" {
			t.Fatalf("updated = %+v, oldName = %q", updated, store.lastUpdatedOldNam)
		}
		if projects.projectCalls != 1 || projects.memberCalls != 1 || store.versionCalls != 1 || store.listCompCalls != 1 || store.getCompCalls != 1 {
			t.Fatalf("call counts = project:%d member:%d version:%d listComp:%d getComp:%d, want 1/1/1/1/1",
				projects.projectCalls, projects.memberCalls, store.versionCalls, store.listCompCalls, store.getCompCalls)
		}
	})

	t.Run("DeleteVersionComponent", func(t *testing.T) {
		projects := &spyProjectReader{}
		store := newSpyApplicationStore()
		store.versions["ver-1"] = model.Version{Id: "ver-1", ApplicationId: "app-1", Label: "v1", Status: status.VersionStatusUnpublished}
		comp := model.VersionComponent{Id: "comp-1", VersionId: "ver-1", Name: "web", Image: "nginx:1.25", PullPolicy: "missing"}
		store.componentsByVer["ver-1"] = []model.VersionComponent{comp}
		store.componentsById["comp-1"] = comp

		svc := New(projects, store)
		if err := svc.DeleteVersionComponent(context.Background(), "user-1", projectId, "ver-1", "comp-1"); err != nil {
			t.Fatalf("DeleteVersionComponent() error = %v", err)
		}
		if store.deleteCompCalls != 1 {
			t.Fatalf("DeleteVersionComponent calls = %d, want 1", store.deleteCompCalls)
		}
		if projects.projectCalls != 1 || projects.memberCalls != 1 || store.versionCalls != 1 || store.listCompCalls != 1 || store.getCompCalls != 0 {
			t.Fatalf("call counts = project:%d member:%d version:%d listComp:%d getComp:%d, want 1/1/1/1/0",
				projects.projectCalls, projects.memberCalls, store.versionCalls, store.listCompCalls, store.getCompCalls)
		}
	})

	t.Run("UpdateVersion", func(t *testing.T) {
		projects := &spyProjectReader{}
		store := newSpyApplicationStore()
		store.versions["ver-1"] = model.Version{Id: "ver-1", ApplicationId: "app-1", Label: "v1", Status: status.VersionStatusUnpublished}

		svc := New(projects, store)
		newLabel := "v1.1"
		if _, err := svc.UpdateVersion(context.Background(), "user-1", projectId, "ver-1", applicationdto.VersionUpdateInput{Label: &newLabel}); err != nil {
			t.Fatalf("UpdateVersion() error = %v", err)
		}
		if projects.projectCalls != 1 || projects.memberCalls != 1 {
			t.Fatalf("UpdateVersion auth calls = project:%d member:%d, want 1/1", projects.projectCalls, projects.memberCalls)
		}
	})
}
