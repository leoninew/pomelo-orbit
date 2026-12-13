package projectsvc

import (
	"context"
	"testing"

	projectdto "github.com/leoninew/pomelo-orbit/internal/application/project/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type stubProjectStore struct {
	repository.ProjectStore
	activeProjects []model.Project
	deprecatedIds  []string
	restoredIds    []string
	hasResources   bool
	deletedIds     []string
}

func (s *stubProjectStore) ListActiveProjectsByMember(_ context.Context, _ string) ([]model.Project, error) {
	return s.activeProjects, nil
}

func (s *stubProjectStore) DeprecateProject(_ context.Context, projectId string) error {
	s.deprecatedIds = append(s.deprecatedIds, projectId)
	return nil
}

func (s *stubProjectStore) RestoreProject(_ context.Context, projectId string) error {
	s.restoredIds = append(s.restoredIds, projectId)
	return nil
}

func (s *stubProjectStore) HasApplicationsOrServices(_ context.Context, _ string) (bool, error) {
	return s.hasResources, nil
}

func (s *stubProjectStore) DeleteProject(_ context.Context, projectId string) error {
	s.deletedIds = append(s.deletedIds, projectId)
	return nil
}

func TestProjectCodeValidation(t *testing.T) {
	for _, test := range []struct {
		code  string
		valid bool
	}{
		{code: "a", valid: true},
		{code: "a+b.c-1", valid: true},
		{code: "orbit.preflite.cn", valid: true},
		{code: "abcdefghijklmnop", valid: true},
		{code: "abcdefghijklmnopqrstuvwxyz012345", valid: true},
		{code: "1project"},
		{code: "project_name"},
		{code: "abcdefghijklmnopqrstuvwxyz0123456"},
	} {
		t.Run(test.code, func(t *testing.T) {
			_, _, err := normalizeAndValidateCreate(projectdto.CreateInput{Name: "Project", Code: test.code})
			if (err == nil) != test.valid {
				t.Fatalf("code %q valid = %t, want %t (error: %v)", test.code, err == nil, test.valid, err)
			}
		})
	}
}

func TestDeprecateProject(t *testing.T) {
	ctx := context.Background()

	t.Run("deprecates active project when another active project remains", func(t *testing.T) {
		store := &stubProjectStore{
			activeProjects: []model.Project{
				{Id: "project-1", IsActive: true},
				{Id: "project-2", IsActive: true},
			},
		}
		service := New(store, nil)

		if err := service.Deprecate(ctx, model.Project{Id: "project-2", IsActive: true}, "user-1"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(store.deprecatedIds) != 1 || store.deprecatedIds[0] != "project-2" {
			t.Fatalf("deprecatedIds = %v, want [project-2]", store.deprecatedIds)
		}
	})

	t.Run("rejects deprecating the last active project", func(t *testing.T) {
		store := &stubProjectStore{
			activeProjects: []model.Project{{Id: "project-1", IsActive: true}},
		}
		service := New(store, nil)

		err := service.Deprecate(ctx, model.Project{Id: "project-1", IsActive: true}, "user-1")
		if err == nil || !apperror.IsKind(err, apperror.KindValidation) {
			t.Fatalf("expected validation error, got %v", err)
		}
		if len(store.deprecatedIds) != 0 {
			t.Fatalf("expected no deprecation call, got %v", store.deprecatedIds)
		}
	})

	t.Run("returns nil when project is already deprecated", func(t *testing.T) {
		store := &stubProjectStore{
			activeProjects: []model.Project{{Id: "project-1", IsActive: true}},
		}
		service := New(store, nil)

		if err := service.Deprecate(ctx, model.Project{Id: "project-2", IsActive: false}, "user-1"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(store.deprecatedIds) != 0 {
			t.Fatalf("expected no deprecation call, got %v", store.deprecatedIds)
		}
	})
}

func TestRestoreProject(t *testing.T) {
	ctx := context.Background()

	t.Run("restores deprecated project", func(t *testing.T) {
		store := &stubProjectStore{}
		service := New(store, nil)

		if err := service.Restore(ctx, model.Project{Id: "project-2", IsActive: false}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(store.restoredIds) != 1 || store.restoredIds[0] != "project-2" {
			t.Fatalf("restoredIds = %v, want [project-2]", store.restoredIds)
		}
	})

	t.Run("returns nil when project is already active", func(t *testing.T) {
		store := &stubProjectStore{}
		service := New(store, nil)

		if err := service.Restore(ctx, model.Project{Id: "project-2", IsActive: true}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(store.restoredIds) != 0 {
			t.Fatalf("expected no restore call, got %v", store.restoredIds)
		}
	})
}

func TestDeleteProject(t *testing.T) {
	ctx := context.Background()

	t.Run("rejects deleting an active project", func(t *testing.T) {
		store := &stubProjectStore{}
		service := New(store, nil)

		err := service.Delete(ctx, model.Project{Id: "project-2", IsActive: true})
		if err == nil || !apperror.IsKind(err, apperror.KindValidation) {
			t.Fatalf("expected validation error, got %v", err)
		}
		if len(store.deletedIds) != 0 {
			t.Fatalf("expected no delete call, got %v", store.deletedIds)
		}
	})

	t.Run("rejects deleting a deprecated project with applications or services", func(t *testing.T) {
		store := &stubProjectStore{hasResources: true}
		service := New(store, nil)

		err := service.Delete(ctx, model.Project{Id: "project-2", IsActive: false})
		if err == nil || !apperror.IsKind(err, apperror.KindValidation) {
			t.Fatalf("expected validation error, got %v", err)
		}
		if len(store.deletedIds) != 0 {
			t.Fatalf("expected no delete call, got %v", store.deletedIds)
		}
	})

	t.Run("deletes deprecated project without applications or services", func(t *testing.T) {
		store := &stubProjectStore{hasResources: false}
		service := New(store, nil)

		if err := service.Delete(ctx, model.Project{Id: "project-2", IsActive: false}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(store.deletedIds) != 1 || store.deletedIds[0] != "project-2" {
			t.Fatalf("deletedIds = %v, want [project-2]", store.deletedIds)
		}
	})
}
