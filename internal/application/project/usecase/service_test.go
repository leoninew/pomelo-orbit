package projectsvc

import (
	"context"
	"strings"
	"testing"

	projectdto "github.com/leoninew/pomelo-orbit/internal/application/project/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type stubProjectStore struct {
	repository.ProjectStore
	memberProjects   []model.Project
	membersByProject map[string][]model.User
	activeProjects   []model.Project
	deprecatedIds    []string
	restoredIds      []string
	hasResources     bool
	deletedIds       []string
	members          []model.User
	addedMembers     []string
	removedMembers   []string
	removedAllUsers  []string
	createErr        error
	updateErr        error
	projectErr       error
	projectByCode    map[string]model.Project
}

func (s *stubProjectStore) ProjectByCode(_ context.Context, code string) (model.Project, error) {
	if p, ok := s.projectByCode[code]; ok {
		return p, nil
	}
	return model.Project{}, repository.ErrNotFound
}

func (s *stubProjectStore) CreateProject(_ context.Context, _ model.Project, _ string) error {
	return s.createErr
}

func (s *stubProjectStore) UpdateProject(_ context.Context, _ model.Project) error {
	return s.updateErr
}

func (s *stubProjectStore) Project(_ context.Context, id string) (model.Project, error) {
	if s.projectErr != nil {
		return model.Project{}, s.projectErr
	}
	return model.Project{Id: id}, nil
}

func (s *stubProjectStore) ListProjectsByMember(_ context.Context, _ string) ([]model.Project, error) {
	return s.memberProjects, nil
}

func (s *stubProjectStore) ProjectMembers(_ context.Context, projectId string) ([]model.User, error) {
	if s.membersByProject != nil {
		return s.membersByProject[projectId], nil
	}
	return s.members, nil
}

func (s *stubProjectStore) CountSoleMemberProjectsByUser(_ context.Context, userId string) (int64, error) {
	if s.membersByProject == nil {
		return 0, nil
	}
	var count int64
	for _, project := range s.memberProjects {
		members := s.membersByProject[project.Id]
		hasUser := false
		for _, member := range members {
			if member.Id == userId {
				hasUser = true
				break
			}
		}
		if hasUser && len(members) <= 1 {
			count++
		}
	}
	return count, nil
}

func (s *stubProjectStore) RemoveUserFromAllProjects(_ context.Context, userId string) error {
	s.removedAllUsers = append(s.removedAllUsers, userId)
	return nil
}

func (s *stubProjectStore) AddProjectMember(_ context.Context, _ string, userId string) error {
	s.addedMembers = append(s.addedMembers, userId)
	return nil
}

func (s *stubProjectStore) RemoveProjectMember(_ context.Context, _ string, userId string) error {
	s.removedMembers = append(s.removedMembers, userId)
	return nil
}

type stubUserStore struct {
	repository.UserStore
	users map[string]model.User
}

func (s stubUserStore) UserById(_ context.Context, id string) (model.User, error) {
	if user, ok := s.users[id]; ok {
		return user, nil
	}
	return model.User{}, repository.ErrNotFound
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

func TestProjectNameRuneLimitUpdateNotFoundDuplicateConflictAndMemberGuards(t *testing.T) {
	ctx := context.Background()

	// 1. Unicode rune count validation: 100 CJK chars allowed, 101 rejected.
	if _, _, err := normalizeAndValidateCreate(projectdto.CreateInput{Name: strings.Repeat("项", 100), Code: "cjk-ok"}); err != nil {
		t.Fatalf("100 CJK runes should be valid, got %v", err)
	}
	if _, _, err := normalizeAndValidateCreate(projectdto.CreateInput{Name: strings.Repeat("项", 101), Code: "cjk-long"}); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("101 CJK runes err = %v, want KindValidation", err)
	}
	if _, err := normalizeAndValidateUpdate(projectdto.SaveInput{Name: strings.Repeat("项", 101)}); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("update 101 CJK runes err = %v, want KindValidation", err)
	}

	// 2. Create translates repository.ErrDuplicate to KindConflict.
	dupStore := &stubProjectStore{createErr: repository.ErrDuplicate}
	if _, err := New(dupStore, nil).Create(ctx, "user-1", projectdto.CreateInput{Name: "Demo", Code: "demo"}); !apperror.IsKind(err, apperror.KindConflict) {
		t.Fatalf("Create duplicate err = %v, want KindConflict", err)
	}

	// 3. Update translates repository.ErrNotFound to KindNotFound.
	missingStore := &stubProjectStore{projectErr: repository.ErrNotFound}
	if _, err := New(missingStore, nil).Update(ctx, model.Project{Id: "proj-missing"}, projectdto.SaveInput{Name: "New Name"}); !apperror.IsKind(err, apperror.KindNotFound) {
		t.Fatalf("Update missing project err = %v, want KindNotFound", err)
	}

	// 4. AddMember trims userId and rejects whitespace-only userId.
	memberStore := &stubProjectStore{members: []model.User{{Id: "user-1"}}}
	svc := New(memberStore, stubUserStore{users: map[string]model.User{"user-2": {Id: "user-2"}}})
	if _, err := svc.AddMember(ctx, "proj-1", "   "); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("AddMember blank userId err = %v, want KindValidation", err)
	}
	if _, err := svc.AddMember(ctx, "proj-1", "  user-2  "); err != nil {
		t.Fatalf("AddMember trimmed userId err = %v", err)
	}
	if len(memberStore.addedMembers) != 1 || memberStore.addedMembers[0] != "user-2" {
		t.Fatalf("addedMembers = %v, want [user-2]", memberStore.addedMembers)
	}

	// 5. RemoveMember forbids removing last project member and trims userId.
	if _, err := svc.RemoveMember(ctx, "proj-1", "   "); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("RemoveMember blank userId err = %v, want KindValidation", err)
	}
	if _, err := svc.RemoveMember(ctx, "proj-1", " user-1 "); !apperror.IsKind(err, apperror.KindValidation) {
		t.Fatalf("RemoveMember last member err = %v, want KindValidation", err)
	}
	if len(memberStore.removedMembers) != 0 {
		t.Fatalf("last member must not be removed, got %v", memberStore.removedMembers)
	}
	memberStore.members = []model.User{{Id: "user-1"}, {Id: "user-2"}}
	if _, err := svc.RemoveMember(ctx, "proj-1", " user-2 "); err != nil {
		t.Fatalf("RemoveMember with 2 members err = %v", err)
	}
	if len(memberStore.removedMembers) != 1 || memberStore.removedMembers[0] != "user-2" {
		t.Fatalf("removedMembers = %v, want [user-2]", memberStore.removedMembers)
	}
}

func TestRemoveUserFromAllProjectsBlocksLastProjectMember(t *testing.T) {
	ctx := context.Background()

	t.Run("rejects when user is the only member of a project", func(t *testing.T) {
		store := &stubProjectStore{
			memberProjects: []model.Project{{Id: "proj-1"}, {Id: "proj-2"}},
			membersByProject: map[string][]model.User{
				"proj-1": {{Id: "user-1"}, {Id: "user-2"}},
				"proj-2": {{Id: "user-1"}},
			},
		}
		err := New(store, nil).RemoveUserFromAllProjects(ctx, "user-1")
		if !apperror.IsKind(err, apperror.KindConflict) {
			t.Fatalf("err = %v, want KindConflict", err)
		}
		if len(store.removedAllUsers) != 0 {
			t.Fatalf("RemoveUserFromAllProjects must not delete memberships when user is sole member: %v", store.removedAllUsers)
		}
	})

	t.Run("removes memberships when all projects have other members", func(t *testing.T) {
		store := &stubProjectStore{
			memberProjects: []model.Project{{Id: "proj-1"}},
			membersByProject: map[string][]model.User{
				"proj-1": {{Id: "user-1"}, {Id: "user-2"}},
			},
		}
		if err := New(store, nil).RemoveUserFromAllProjects(ctx, "user-1"); err != nil {
			t.Fatalf("RemoveUserFromAllProjects err = %v", err)
		}
		if len(store.removedAllUsers) != 1 || store.removedAllUsers[0] != "user-1" {
			t.Fatalf("removedAllUsers = %v, want [user-1]", store.removedAllUsers)
		}
	})
}
