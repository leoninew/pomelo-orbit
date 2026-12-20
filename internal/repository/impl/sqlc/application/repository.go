package applicationrepo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	applicationsqlc "github.com/leoninew/pomelo-orbit/internal/gen/sqlc/application"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/database/tx"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/dbmodel"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlcommon"
)

var _ repository.ApplicationStore = Repository{}

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) Repository {
	return Repository{db: db}
}

func (r Repository) q(ctx context.Context) *applicationsqlc.Queries {
	return dbmodel.Queries(ctx, r.db, func(dbtx tx.DbTX) *applicationsqlc.Queries {
		return applicationsqlc.New(dbtx)
	})
}

func projectScopeId(projectId string) sql.NullString {
	return sql.NullString{String: strings.TrimSpace(projectId), Valid: true}
}

func translateWriteError(err error) error {
	switch {
	case sqlcommon.IsUniqueViolation(err):
		return errors.Join(repository.ErrDuplicate, err)
	case sqlcommon.IsForeignKeyViolation(err):
		return errors.Join(repository.ErrMissingReference, err)
	default:
		return sqlcommon.TranslateError(err)
	}
}

func translateDeleteError(err error) error {
	if sqlcommon.IsForeignKeyViolation(err) {
		return errors.Join(repository.ErrReferenced, err)
	}
	return sqlcommon.TranslateError(err)
}

func (r Repository) ListApplications(ctx context.Context, projectId string, page int, perPage int, search string, kind string) (repository.Page[model.Application], error) {
	page, perPage = repository.NormalizePage(page, perPage)
	raw, pattern := dbmodel.SearchPattern(search)
	kindFilter := strings.TrimSpace(kind)
	searchPattern := sql.NullString{String: pattern, Valid: raw != ""}
	kindValue := sql.NullString{String: kindFilter, Valid: kindFilter != ""}
	q := r.q(ctx)
	total, err := q.CountApplications(ctx, applicationsqlc.CountApplicationsParams{
		ProjectId:     projectScopeId(projectId),
		SearchPattern: searchPattern,
		Kind:          kindValue,
	})
	if err != nil {
		return repository.Page[model.Application]{}, fmt.Errorf("count applications: %w", sqlcommon.TranslateError(err))
	}
	rows, err := q.ListApplications(ctx, applicationsqlc.ListApplicationsParams{
		ProjectId:     projectScopeId(projectId),
		SearchPattern: searchPattern,
		Kind:          kindValue,
		Limit:         int32(perPage),
		Offset:        int32((page - 1) * perPage),
	})
	if err != nil {
		return repository.Page[model.Application]{}, fmt.Errorf("list applications: %w", sqlcommon.TranslateError(err))
	}
	items := make([]model.Application, 0, len(rows))
	for _, row := range rows {
		items = append(items, appFrom(row))
	}
	return repository.Page[model.Application]{Items: items, Total: int(total), Page: page, PerPage: perPage}, nil
}

func (r Repository) Application(ctx context.Context, projectId string, id string) (model.Application, error) {
	row, err := r.q(ctx).ApplicationById(ctx, applicationsqlc.ApplicationByIdParams{Id: id, ProjectId: projectScopeId(projectId)})
	if err != nil {
		return model.Application{}, fmt.Errorf("load application %s: %w", id, sqlcommon.TranslateError(err))
	}
	return appFrom(row), nil
}

func (r Repository) ApplicationByProjectAndName(ctx context.Context, projectId string, name string) (model.Application, error) {
	row, err := r.q(ctx).ApplicationByProjectAndName(ctx, applicationsqlc.ApplicationByProjectAndNameParams{
		ProjectId: projectScopeId(projectId),
		Name:      name,
	})
	if err != nil {
		return model.Application{}, fmt.Errorf("load application by project and name %s/%s: %w", projectId, name, sqlcommon.TranslateError(err))
	}
	return appFrom(row), nil
}

func (r Repository) ApplicationByProjectAndCode(ctx context.Context, projectId string, code string) (model.Application, error) {
	row, err := r.q(ctx).ApplicationByProjectAndCode(ctx, applicationsqlc.ApplicationByProjectAndCodeParams{ProjectId: projectScopeId(projectId), Code: code})
	if err != nil {
		return model.Application{}, fmt.Errorf("load application by project and code %s/%s: %w", projectId, code, sqlcommon.TranslateError(err))
	}
	return appFrom(row), nil
}

func (r Repository) CreateApplication(ctx context.Context, app model.Application) error {
	now := time.Now().UTC()
	createdAt, updatedAt := app.CreatedAt, app.UpdatedAt
	if createdAt.IsZero() {
		createdAt = now
	}
	if updatedAt.IsZero() {
		updatedAt = now
	}
	err := r.q(ctx).CreateApplication(ctx, applicationsqlc.CreateApplicationParams{
		Id:        app.Id,
		ProjectId: dbmodel.NullString(app.ProjectId),
		Name:      app.Name,
		Code:      app.Code,
		Kind:      app.Kind,
		CreatedAt: createdAt,
		UpdatedAt: updatedAt,
	})
	if err != nil {
		return fmt.Errorf("create application %s: %w", app.Name, translateWriteError(err))
	}
	return nil
}

func (r Repository) UpdateApplication(ctx context.Context, projectId string, app model.Application) error {
	err := r.q(ctx).UpdateApplication(ctx, applicationsqlc.UpdateApplicationParams{
		Name:      app.Name,
		Code:      app.Code,
		UpdatedAt: time.Now().UTC(),
		Id:        app.Id,
		ProjectId: projectScopeId(projectId),
	})
	if err != nil {
		return fmt.Errorf("update application %s: %w", app.Id, translateWriteError(err))
	}
	return nil
}

func (r Repository) DeleteApplication(ctx context.Context, projectId string, id string) error {
	return tx.RunInTx(ctx, r.db, func(txCtx context.Context) error {
		q := r.q(txCtx)
		versionIds, err := q.VersionIdsByApplication(txCtx, applicationsqlc.VersionIdsByApplicationParams{ApplicationId: id, ProjectId: projectScopeId(projectId)})
		if err != nil {
			return fmt.Errorf("list application version ids %s: %w", id, sqlcommon.TranslateError(err))
		}
		for _, versionId := range versionIds {
			if err := q.ClearVersionForkRefs(txCtx, applicationsqlc.ClearVersionForkRefsParams{VersionId: projectScopeId(versionId), ProjectId: projectScopeId(projectId)}); err != nil {
				return fmt.Errorf("clear version fork references %s: %w", versionId, translateWriteError(err))
			}
		}
		if err := q.DeleteVersionsByApplication(txCtx, applicationsqlc.DeleteVersionsByApplicationParams{ApplicationId: id, ProjectId: projectScopeId(projectId)}); err != nil {
			return fmt.Errorf("delete application versions %s: %w", id, translateDeleteError(err))
		}
		if err := q.DeleteApplication(txCtx, applicationsqlc.DeleteApplicationParams{Id: id, ProjectId: projectScopeId(projectId)}); err != nil {
			return fmt.Errorf("delete application %s: %w", id, translateDeleteError(err))
		}
		return nil
	})
}

func (r Repository) ListVersions(ctx context.Context, projectId string, applicationId string) ([]model.Version, error) {
	rows, err := r.q(ctx).ListVersions(ctx, applicationsqlc.ListVersionsParams{ApplicationId: applicationId, ProjectId: projectScopeId(projectId)})
	if err != nil {
		return nil, fmt.Errorf("list versions %s: %w", applicationId, sqlcommon.TranslateError(err))
	}
	items := make([]model.Version, 0, len(rows))
	for _, row := range rows {
		items = append(items, versionFrom(row))
	}
	return items, nil
}

func (r Repository) LatestVersionByApplication(ctx context.Context, projectId string, applicationId string) (model.Version, error) {
	row, err := r.q(ctx).LatestVersionByApplication(ctx, applicationsqlc.LatestVersionByApplicationParams{ApplicationId: applicationId, ProjectId: projectScopeId(projectId)})
	if err != nil {
		return model.Version{}, fmt.Errorf("load latest version for application %s: %w", applicationId, sqlcommon.TranslateError(err))
	}
	return versionFrom(row), nil
}

func (r Repository) ListVersionsPage(ctx context.Context, projectId string, applicationId string, page int, perPage int, search string) (repository.Page[model.Version], error) {
	page, perPage = repository.NormalizePage(page, perPage)
	raw, pattern := dbmodel.SearchPattern(search)
	searchPattern := sql.NullString{String: pattern, Valid: raw != ""}
	q := r.q(ctx)
	total, err := q.CountVersions(ctx, applicationsqlc.CountVersionsParams{
		ApplicationId: applicationId,
		ProjectId:     projectScopeId(projectId),
		SearchPattern: searchPattern,
	})
	if err != nil {
		return repository.Page[model.Version]{}, fmt.Errorf("count versions: %w", sqlcommon.TranslateError(err))
	}
	rows, err := q.ListVersionsPage(ctx, applicationsqlc.ListVersionsPageParams{
		ApplicationId: applicationId,
		ProjectId:     projectScopeId(projectId),
		SearchPattern: searchPattern,
		Limit:         int32(perPage),
		Offset:        int32((page - 1) * perPage),
	})
	if err != nil {
		return repository.Page[model.Version]{}, fmt.Errorf("list versions page: %w", sqlcommon.TranslateError(err))
	}
	items := make([]model.Version, 0, len(rows))
	for _, row := range rows {
		items = append(items, versionFrom(row))
	}
	return repository.Page[model.Version]{Items: items, Total: int(total), Page: page, PerPage: perPage}, nil
}

func (r Repository) Version(ctx context.Context, projectId string, id string) (model.Version, error) {
	row, err := r.q(ctx).VersionById(ctx, applicationsqlc.VersionByIdParams{Id: id, ProjectId: projectScopeId(projectId)})
	if err != nil {
		return model.Version{}, fmt.Errorf("load version %s: %w", id, sqlcommon.TranslateError(err))
	}
	return versionFrom(row), nil
}

func (r Repository) CreateVersion(ctx context.Context, projectId string, version model.Version) error {
	if _, err := r.Application(ctx, projectId, version.ApplicationId); err != nil {
		return err
	}
	now := time.Now().UTC()
	createdAt, updatedAt := version.CreatedAt, version.UpdatedAt
	if createdAt.IsZero() {
		createdAt = now
	}
	if updatedAt.IsZero() {
		updatedAt = now
	}
	err := r.q(ctx).CreateVersion(ctx, applicationsqlc.CreateVersionParams{
		Id:                   version.Id,
		ApplicationId:        version.ApplicationId,
		Label:                version.Label,
		Status:               version.Status,
		CreatedFromVersionId: dbmodel.NullString(version.CreatedFromVersionId),
		Note:                 dbmodel.NullString(version.Note),
		ComponentSummary:     version.ComponentSummary,
		CreatedAt:            createdAt,
		UpdatedAt:            updatedAt,
	})
	if err != nil {
		return fmt.Errorf("create version %s: %w", version.Id, translateWriteError(err))
	}
	return nil
}

func (r Repository) UpdateVersion(ctx context.Context, projectId string, version model.Version) error {
	err := r.q(ctx).UpdateVersion(ctx, applicationsqlc.UpdateVersionParams{
		Label:            version.Label,
		Status:           version.Status,
		Note:             dbmodel.NullString(version.Note),
		ComponentSummary: version.ComponentSummary,
		UpdatedAt:        time.Now().UTC(),
		Id:               version.Id,
		ProjectId:        projectScopeId(projectId),
	})
	if err != nil {
		return fmt.Errorf("update version %s: %w", version.Id, translateWriteError(err))
	}
	return nil
}

func (r Repository) DeleteVersion(ctx context.Context, projectId string, id string) error {
	return tx.RunInTx(ctx, r.db, func(txCtx context.Context) error {
		q := r.q(txCtx)
		if err := q.ClearVersionForkRefs(txCtx, applicationsqlc.ClearVersionForkRefsParams{VersionId: projectScopeId(id), ProjectId: projectScopeId(projectId)}); err != nil {
			return fmt.Errorf("clear version fork references %s: %w", id, translateWriteError(err))
		}
		if err := q.DeleteVersionComponents(txCtx, applicationsqlc.DeleteVersionComponentsParams{VersionId: id, ProjectId: projectScopeId(projectId)}); err != nil {
			return fmt.Errorf("delete version components %s: %w", id, translateDeleteError(err))
		}
		if err := q.DeleteVersion(txCtx, applicationsqlc.DeleteVersionParams{Id: id, ProjectId: projectScopeId(projectId)}); err != nil {
			return fmt.Errorf("delete version %s: %w", id, translateDeleteError(err))
		}
		return nil
	})
}

func (r Repository) CreateVersionWithVersionComponents(ctx context.Context, projectId string, version model.Version, components []model.VersionComponent) error {
	return tx.RunInTx(ctx, r.db, func(txCtx context.Context) error {
		if err := r.CreateVersion(txCtx, projectId, version); err != nil {
			return err
		}
		return r.replaceVersionComponents(txCtx, projectId, version.Id, components)
	})
}

func appFrom(row applicationsqlc.Application) model.Application {
	return model.Application{
		Id:        row.Id,
		ProjectId: dbmodel.StringPtr(row.ProjectId),
		Name:      row.Name,
		Code:      row.Code,
		Kind:      row.Kind,
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
	}
}

func versionFrom(row applicationsqlc.Version) model.Version {
	return model.Version{
		Id:                   row.Id,
		ApplicationId:        row.ApplicationId,
		Label:                row.Label,
		Status:               row.Status,
		CreatedFromVersionId: dbmodel.StringPtr(row.CreatedFromVersionId),
		Note:                 dbmodel.StringPtr(row.Note),
		ComponentSummary:     row.ComponentSummary,
		CreatedAt:            row.CreatedAt,
		UpdatedAt:            row.UpdatedAt,
	}
}
