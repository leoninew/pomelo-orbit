package projectrepo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	projectsqlc "github.com/leoninew/pomelo-orbit/internal/gen/sqlc/project"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/database/tx"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/dbmodel"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlcommon"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

var _ repository.ProjectStore = Repository{}

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) Repository {
	return Repository{db: db}
}

func (r Repository) q(ctx context.Context) *projectsqlc.Queries {
	return dbmodel.Queries(ctx, r.db, func(dbtx tx.DbTX) *projectsqlc.Queries {
		return projectsqlc.New(dbtx)
	})
}

func (r Repository) Project(ctx context.Context, id string) (model.Project, error) {
	project, err := r.q(ctx).ProjectById(ctx, id)
	if err != nil {
		return model.Project{}, fmt.Errorf("load project %s: %w", id, sqlcommon.TranslateError(err))
	}
	return projectModel(project.Id, project.Name, project.Code, project.IsActive, project.CreatedAt, project.UpdatedAt), nil
}

func (r Repository) ListProjectsByMember(ctx context.Context, userId string) ([]model.Project, error) {
	rows, err := r.q(ctx).ListProjectsByMember(ctx, userId)
	if err != nil {
		return nil, fmt.Errorf("list projects by member %s: %w", userId, err)
	}
	projects := make([]model.Project, 0, len(rows))
	for _, row := range rows {
		projects = append(projects, projectModel(row.Id, row.Name, row.Code, row.IsActive, row.CreatedAt, row.UpdatedAt))
	}
	return projects, nil
}

func (r Repository) ListActiveProjectsByMember(ctx context.Context, userId string) ([]model.Project, error) {
	rows, err := r.q(ctx).ListActiveProjectsByMember(ctx, userId)
	if err != nil {
		return nil, fmt.Errorf("list active projects by member %s: %w", userId, err)
	}
	projects := make([]model.Project, 0, len(rows))
	for _, row := range rows {
		projects = append(projects, projectModel(row.Id, row.Name, row.Code, row.IsActive, row.CreatedAt, row.UpdatedAt))
	}
	return projects, nil
}

func (r Repository) ProjectByCode(ctx context.Context, code string) (model.Project, error) {
	project, err := r.q(ctx).ProjectByCode(ctx, code)
	if err != nil {
		return model.Project{}, fmt.Errorf("load project by code %s: %w", code, sqlcommon.TranslateError(err))
	}
	return projectModel(project.Id, project.Name, project.Code, project.IsActive, project.CreatedAt, project.UpdatedAt), nil
}

func (r Repository) IsProjectMember(ctx context.Context, projectId string, userId string) (bool, error) {
	count, err := r.q(ctx).IsProjectMember(ctx, projectsqlc.IsProjectMemberParams{
		ProjectId: projectId,
		UserId:    userId,
	})
	if err != nil {
		return false, fmt.Errorf("check project member %s/%s: %w", projectId, userId, err)
	}
	return count > 0, nil
}

func (r Repository) CreateProject(ctx context.Context, project model.Project, userId string) error {
	return tx.RunInTx(ctx, r.db, func(txCtx context.Context) error {
		q := r.q(txCtx)
		if err := q.CreateProject(txCtx, projectsqlc.CreateProjectParams{
			Id:        project.Id,
			Name:      project.Name,
			Code:      project.Code,
			IsActive:  project.IsActive,
			CreatedAt: project.CreatedAt,
			UpdatedAt: project.UpdatedAt,
		}); err != nil {
			return fmt.Errorf("create project %s: %w", project.Code, translateWriteError(err))
		}
		if err := q.AddProjectMember(txCtx, projectsqlc.AddProjectMemberParams{
			ProjectId: project.Id,
			UserId:    userId,
			CreatedAt: time.Now().UTC(),
		}); err != nil {
			return fmt.Errorf("add project creator %s/%s: %w", project.Id, userId, translateWriteError(err))
		}
		return nil
	})
}

func (r Repository) UpdateProject(ctx context.Context, project model.Project) error {
	err := r.q(ctx).UpdateProject(ctx, projectsqlc.UpdateProjectParams{
		Name:      project.Name,
		UpdatedAt: time.Now().UTC(),
		Id:        project.Id,
	})
	if err != nil {
		return fmt.Errorf("update project %s: %w", project.Id, translateWriteError(err))
	}
	return nil
}

func (r Repository) DeprecateProject(ctx context.Context, projectId string) error {
	err := r.q(ctx).DeprecateProject(ctx, projectsqlc.DeprecateProjectParams{
		UpdatedAt: time.Now().UTC(),
		Id:        projectId,
	})
	if err != nil {
		return fmt.Errorf("deprecate project %s: %w", projectId, err)
	}
	return nil
}

func (r Repository) RestoreProject(ctx context.Context, projectId string) error {
	err := r.q(ctx).RestoreProject(ctx, projectsqlc.RestoreProjectParams{
		UpdatedAt: time.Now().UTC(),
		Id:        projectId,
	})
	if err != nil {
		return fmt.Errorf("restore project %s: %w", projectId, err)
	}
	return nil
}

func (r Repository) HasApplicationsOrServices(ctx context.Context, projectId string) (bool, error) {
	q := r.q(ctx)
	appCount, err := q.CountProjectApplications(ctx, sql.NullString{String: projectId, Valid: projectId != ""})
	if err != nil {
		return false, fmt.Errorf("count project applications %s: %w", projectId, err)
	}
	if appCount > 0 {
		return true, nil
	}
	serviceCount, err := q.CountProjectServices(ctx, projectId)
	if err != nil {
		return false, fmt.Errorf("count project services %s: %w", projectId, err)
	}
	return serviceCount > 0, nil
}

func (r Repository) DeleteProject(ctx context.Context, projectId string) error {
	scopedProjectId := sql.NullString{String: projectId, Valid: projectId != ""}
	return tx.RunInTx(ctx, r.db, func(txCtx context.Context) error {
		q := r.q(txCtx)
		steps := []struct {
			name string
			run  func() error
		}{
			{"pipeline stage runs", func() error { return q.DeleteProjectPipelineStageRuns(txCtx, scopedProjectId) }},
			{"pipeline run version bindings", func() error { return q.DeleteProjectPipelineRunVersionBindings(txCtx, scopedProjectId) }},
			{"pipeline runs", func() error { return q.DeleteProjectPipelineRuns(txCtx, scopedProjectId) }},
			{"pipeline snapshots", func() error { return q.DeleteProjectPipelineSnapshots(txCtx, scopedProjectId) }},
			{"pipelines", func() error { return q.DeleteProjectPipelines(txCtx, scopedProjectId) }},
			{"pipeline run output source references", func() error { return q.ClearProjectPipelineRunOutputSourceReferences(txCtx, scopedProjectId) }},
			{"pipeline run outputs", func() error { return q.DeleteProjectPipelineRunOutputs(txCtx, scopedProjectId) }},
			{"registry artifacts", func() error { return q.DeleteProjectRegistryArtifacts(txCtx, projectId) }},
			{"deployment rollback references", func() error { return q.ClearProjectDeploymentRollbackReferences(txCtx, scopedProjectId) }},
			{"deployments", func() error { return q.DeleteProjectDeployments(txCtx, scopedProjectId) }},
			{"routes", func() error { return q.DeleteProjectRoutes(txCtx, scopedProjectId) }},
			{"repositories", func() error { return q.DeleteProjectRepositories(txCtx, scopedProjectId) }},
			{"repository credentials", func() error { return q.DeleteProjectRepositoryCredentials(txCtx, scopedProjectId) }},
			{"environment node accesses", func() error { return q.DeleteProjectEnvironmentNodeAccesses(txCtx, projectId) }},
			{"environment credentials", func() error { return q.DeleteProjectEnvironmentCredentials(txCtx, projectId) }},
			{"environment accesses", func() error { return q.DeleteProjectEnvironmentAccesses(txCtx, projectId) }},
			{"environments", func() error { return q.DeleteProjectEnvironments(txCtx, projectId) }},
			{"project", func() error { return q.DeleteProject(txCtx, projectId) }},
		}
		for _, step := range steps {
			if err := step.run(); err != nil {
				return fmt.Errorf("delete project %s (%s): %w", projectId, step.name, sqlcommon.TranslateError(err))
			}
		}
		return nil
	})
}

func (r Repository) ProjectMembers(ctx context.Context, projectId string) ([]model.User, error) {
	rows, err := r.q(ctx).ProjectMembers(ctx, projectId)
	if err != nil {
		return nil, fmt.Errorf("list project members %s: %w", projectId, err)
	}
	users := make([]model.User, 0, len(rows))
	for _, row := range rows {
		users = append(users, model.User{
			Id:              row.Id,
			Username:        row.Username,
			PasswordHash:    row.PasswordHash,
			Status:          row.Status,
			OAuthProvider:   row.OauthProvider,
			OAuthProviderId: row.OAuthProviderId,
			Email:           row.Email,
			AuthSource:      row.AuthSource,
			CreatedAt:       row.CreatedAt,
			UpdatedAt:       row.UpdatedAt,
			LastLoginAt:     dbmodel.TimePtr(row.LastLoginAt),
		})
	}
	return users, nil
}

func (r Repository) AddProjectMember(ctx context.Context, projectId string, userId string) error {
	return tx.RunInTx(ctx, r.db, func(txCtx context.Context) error {
		q := r.q(txCtx)
		count, err := q.IsProjectMember(txCtx, projectsqlc.IsProjectMemberParams{
			ProjectId: projectId,
			UserId:    userId,
		})
		if err != nil {
			return fmt.Errorf("check project member %s/%s: %w", projectId, userId, err)
		}
		if count > 0 {
			return nil
		}
		if err := q.AddProjectMember(txCtx, projectsqlc.AddProjectMemberParams{
			ProjectId: projectId,
			UserId:    userId,
			CreatedAt: time.Now().UTC(),
		}); err != nil {
			if isDuplicateViolation(err) {
				return nil
			}
			return fmt.Errorf("add project member %s/%s: %w", projectId, userId, translateWriteError(err))
		}
		return nil
	})
}

func (r Repository) RemoveProjectMember(ctx context.Context, projectId string, userId string) error {
	err := r.q(ctx).RemoveProjectMember(ctx, projectsqlc.RemoveProjectMemberParams{
		ProjectId: projectId,
		UserId:    userId,
	})
	if err != nil {
		return fmt.Errorf("remove project member %s/%s: %w", projectId, userId, err)
	}
	return nil
}

func (r Repository) RemoveUserFromAllProjects(ctx context.Context, userId string) error {
	if err := r.q(ctx).RemoveUserFromAllProjects(ctx, userId); err != nil {
		return fmt.Errorf("remove user %s from all projects: %w", userId, err)
	}
	return nil
}

func projectModel(id, name, code string, isActive bool, createdAt, updatedAt time.Time) model.Project {
	return model.Project{
		Id:        id,
		Name:      name,
		Code:      code,
		IsActive:  isActive,
		CreatedAt: createdAt,
		UpdatedAt: updatedAt,
	}
}

func translateWriteError(err error) error {
	if err == nil {
		return nil
	}
	if isDuplicateViolation(err) {
		return errors.Join(repository.ErrDuplicate, err)
	}
	if sqlcommon.IsForeignKeyViolation(err) {
		return errors.Join(repository.ErrMissingReference, err)
	}
	return sqlcommon.TranslateError(err)
}

func isDuplicateViolation(err error) bool {
	if sqlcommon.IsUniqueViolation(err) {
		return true
	}
	var sqliteErr *sqlite.Error
	return errors.As(err, &sqliteErr) && sqliteErr.Code() == sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY
}
