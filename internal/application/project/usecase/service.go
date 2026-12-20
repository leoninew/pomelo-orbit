package projectsvc

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	projectdto "github.com/leoninew/pomelo-orbit/internal/application/project/dto"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	idutil "github.com/leoninew/pomelo-orbit/internal/common/util"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

var (
	projectCodePattern      = regexp.MustCompile(`^[a-z][a-z0-9+.-]*$`)
	errInvalidProjectFields = apperror.New(apperror.KindValidation, "Invalid project fields")
)

type Service struct {
	repo  repository.ProjectStore
	users repository.UserStore
}

func New(
	repo repository.ProjectStore,
	users repository.UserStore,
) Service {
	return Service{repo: repo, users: users}
}

func (s Service) ListByMember(ctx context.Context, userId string) ([]model.Project, error) {
	return s.repo.ListProjectsByMember(ctx, userId)
}

func (s Service) Create(ctx context.Context, userId string, input projectdto.CreateInput) (model.Project, error) {
	return s.createProject(ctx, userId, input.Name, input.Code, true)
}

// CreateFromDefinition creates a Project and assigns the initiating user as
// its initial member.
func (s Service) CreateFromDefinition(ctx context.Context, userId string, input projectdto.ProjectDefinition) (model.Project, error) {
	return s.createProject(ctx, userId, input.Name, input.Code, input.IsActive)
}

func (s Service) createProject(ctx context.Context, userId string, rawName string, rawCode string, isActive bool) (model.Project, error) {
	name, code, err := normalizeAndValidateCreate(projectdto.CreateInput{Name: rawName, Code: rawCode})
	if err != nil {
		return model.Project{}, err
	}
	if err := s.ensureCodeAvailable(ctx, code); err != nil {
		return model.Project{}, err
	}
	now := time.Now().UTC()
	project := model.Project{Id: idutil.NewId(), Name: name, Code: code, IsActive: isActive, CreatedAt: now, UpdatedAt: now}
	if err := s.repo.CreateProject(ctx, project, userId); err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			return model.Project{}, apperror.New(apperror.KindConflict, "Project code "+code+" already exists")
		}
		return model.Project{}, err
	}
	return project, nil
}

func (s Service) LoadForUser(ctx context.Context, projectId string, userId string) (model.Project, error) {
	project, err := s.repo.Project(ctx, projectId)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.Project{}, apperror.New(apperror.KindNotFound, "Project "+projectId+" not found")
		}
		return model.Project{}, err
	}
	member, err := s.repo.IsProjectMember(ctx, project.Id, userId)
	if err != nil {
		return model.Project{}, apperror.Wrap(apperror.KindInternal, "Failed to check project member", err)
	}
	if !member {
		return model.Project{}, apperror.New(apperror.KindForbidden, "Permission denied")
	}
	return project, nil
}

func (s Service) Update(ctx context.Context, project model.Project, input projectdto.SaveInput) (model.Project, error) {
	name, err := normalizeAndValidateUpdate(input)
	if err != nil {
		return model.Project{}, err
	}
	project.Name = name
	if err := s.repo.UpdateProject(ctx, project); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.Project{}, apperror.New(apperror.KindNotFound, "Project "+project.Id+" not found")
		}
		return model.Project{}, err
	}
	updated, err := s.repo.Project(ctx, project.Id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.Project{}, apperror.New(apperror.KindNotFound, "Project "+project.Id+" not found")
		}
		return model.Project{}, err
	}
	return updated, nil
}

func (s Service) Deprecate(ctx context.Context, project model.Project, userId string) error {
	if !project.IsActive {
		return nil
	}
	activeProjects, err := s.repo.ListActiveProjectsByMember(ctx, userId)
	if err != nil {
		return fmt.Errorf("list active projects for %s: %w", userId, err)
	}
	if len(activeProjects) <= 1 {
		return apperror.New(apperror.KindValidation, "Cannot deprecate the last active project")
	}
	return s.repo.DeprecateProject(ctx, project.Id)
}

func (s Service) Restore(ctx context.Context, project model.Project) error {
	if project.IsActive {
		return nil
	}
	return s.repo.RestoreProject(ctx, project.Id)
}

func (s Service) Delete(ctx context.Context, project model.Project) error {
	if project.IsActive {
		return apperror.New(apperror.KindValidation, "Cannot delete an active project")
	}
	hasResources, err := s.repo.HasApplicationsOrServices(ctx, project.Id)
	if err != nil {
		return fmt.Errorf("check project applications and services %s: %w", project.Id, err)
	}
	if hasResources {
		return apperror.New(apperror.KindValidation, "Cannot delete project with existing applications or services")
	}
	if err := s.repo.DeleteProject(ctx, project.Id); err != nil {
		if errors.Is(err, repository.ErrReferenced) {
			return apperror.Wrap(apperror.KindConflict, "Cannot delete project because it is still referenced by other resources", err)
		}
		return err
	}
	return nil
}

func (s Service) Members(ctx context.Context, projectId string) ([]model.User, error) {
	return s.repo.ProjectMembers(ctx, projectId)
}

func (s Service) AddMember(ctx context.Context, projectId string, userId string) ([]model.User, error) {
	userId = strings.TrimSpace(userId)
	if userId == "" {
		return nil, apperror.New(apperror.KindValidation, "user_id is required")
	}
	if _, err := s.users.UserById(ctx, userId); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, apperror.New(apperror.KindNotFound, "User "+userId+" not found")
		}
		return nil, fmt.Errorf("load member user %s: %w", userId, err)
	}
	if err := s.repo.AddProjectMember(ctx, projectId, userId); err != nil {
		return nil, err
	}
	return s.repo.ProjectMembers(ctx, projectId)
}

func (s Service) RemoveMember(ctx context.Context, projectId string, userId string) ([]model.User, error) {
	userId = strings.TrimSpace(userId)
	if userId == "" {
		return nil, apperror.New(apperror.KindValidation, "user_id is required")
	}
	members, err := s.repo.ProjectMembers(ctx, projectId)
	if err != nil {
		return nil, err
	}
	isMember := false
	for _, member := range members {
		if member.Id == userId {
			isMember = true
			break
		}
	}
	if isMember && len(members) <= 1 {
		return nil, apperror.New(apperror.KindValidation, "Cannot remove the last project member")
	}
	if err := s.repo.RemoveProjectMember(ctx, projectId, userId); err != nil {
		return nil, err
	}
	return s.repo.ProjectMembers(ctx, projectId)
}

// RemoveUserFromAllProjects removes Project-owned memberships before the User
// domain deletes the account itself.
func (s Service) RemoveUserFromAllProjects(ctx context.Context, userId string) error {
	projects, err := s.repo.ListProjectsByMember(ctx, userId)
	if err != nil {
		return err
	}
	for _, project := range projects {
		members, err := s.repo.ProjectMembers(ctx, project.Id)
		if err != nil {
			return err
		}
		if len(members) <= 1 {
			return apperror.New(apperror.KindConflict, "Cannot remove user who is the last member of a project")
		}
	}
	return s.repo.RemoveUserFromAllProjects(ctx, userId)
}

func (s Service) ensureCodeAvailable(ctx context.Context, code string) error {
	_, err := s.repo.ProjectByCode(ctx, code)
	if err == nil {
		return apperror.New(apperror.KindConflict, "Project code "+code+" already exists")
	}
	if !errors.Is(err, repository.ErrNotFound) {
		return fmt.Errorf("check project code %s: %w", code, err)
	}
	return nil
}

func normalizeAndValidateCreate(input projectdto.CreateInput) (string, string, error) {
	name := strings.TrimSpace(input.Name)
	code := strings.TrimSpace(input.Code)
	if name == "" || utf8.RuneCountInString(name) > 100 || code == "" || len(code) > 32 || !projectCodePattern.MatchString(code) {
		return "", "", errInvalidProjectFields
	}
	return name, code, nil
}

func normalizeAndValidateUpdate(input projectdto.SaveInput) (string, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" || utf8.RuneCountInString(name) > 100 {
		return "", errInvalidProjectFields
	}
	return name, nil
}
