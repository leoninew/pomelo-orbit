package servicerepo

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	servicesqlc "github.com/leoninew/pomelo-orbit/internal/gen/sqlc/service"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/database/tx"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/dbmodel"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlcommon"
)

var _ repository.ServiceStore = Repository{}

type Repository struct{ db *sql.DB }

func NewRepository(db *sql.DB) Repository { return Repository{db: db} }

func (r Repository) q(ctx context.Context) *servicesqlc.Queries {
	return dbmodel.Queries(ctx, r.db, func(dbtx tx.DbTX) *servicesqlc.Queries { return servicesqlc.New(dbtx) })
}

func (r Repository) ListServicesByApplication(ctx context.Context, projectId, applicationId string) ([]model.Service, error) {
	rows, err := r.q(ctx).ListServicesByApplication(ctx, servicesqlc.ListServicesByApplicationParams{ProjectId: projectId, ApplicationId: applicationId})
	if err != nil {
		return nil, fmt.Errorf("list services by application %s: %w", applicationId, sqlcommon.TranslateError(err))
	}
	items := make([]model.Service, 0, len(rows))
	for _, row := range rows {
		items = append(items, serviceFrom(row))
	}
	return items, nil
}

func (r Repository) ListServicesByVersion(ctx context.Context, projectId, versionId string) ([]model.Service, error) {
	rows, err := r.q(ctx).ListServicesByVersion(ctx, servicesqlc.ListServicesByVersionParams{ProjectId: projectId, VersionId: versionId})
	if err != nil {
		return nil, fmt.Errorf("list services by version %s: %w", versionId, sqlcommon.TranslateError(err))
	}
	items := make([]model.Service, 0, len(rows))
	for _, row := range rows {
		items = append(items, serviceFrom(row))
	}
	return items, nil
}

func (r Repository) ListServicesByProject(ctx context.Context, projectId, applicationId, statusFilter, search string, page, perPage int) (repository.Page[model.ServiceListItem], error) {
	page, perPage = repository.NormalizePage(page, perPage)
	searchRaw, searchValue := dbmodel.SearchPattern(search)
	applicationFilter := strings.TrimSpace(applicationId)
	serviceStatusFilter := strings.TrimSpace(statusFilter)
	applicationIdFilter := sql.NullString{String: applicationFilter, Valid: applicationFilter != ""}
	serviceStatus := sql.NullString{String: serviceStatusFilter, Valid: serviceStatusFilter != ""}
	searchPattern := sql.NullString{String: searchValue, Valid: searchRaw != ""}
	q := r.q(ctx)
	params := servicesqlc.CountServicesByProjectParams{
		ProjectId:     strings.TrimSpace(projectId),
		ApplicationId: applicationIdFilter,
		Status:        serviceStatus,
		SearchPattern: searchPattern,
	}
	total, err := q.CountServicesByProject(ctx, params)
	if err != nil {
		return repository.Page[model.ServiceListItem]{}, fmt.Errorf("count services by project: %w", sqlcommon.TranslateError(err))
	}
	offset, ok := dbmodel.BoundedPageOffset(page, perPage, total)
	if !ok {
		return repository.Page[model.ServiceListItem]{Items: []model.ServiceListItem{}, Total: int(total), Page: page, PerPage: perPage}, nil
	}
	rows, err := q.ListServicesByProject(ctx, servicesqlc.ListServicesByProjectParams{
		ProjectId:     params.ProjectId,
		ApplicationId: applicationIdFilter,
		Status:        serviceStatus,
		SearchPattern: searchPattern,
		Limit:         int32(perPage),
		Offset:        offset,
	})
	if err != nil {
		return repository.Page[model.ServiceListItem]{}, fmt.Errorf("list services by project: %w", sqlcommon.TranslateError(err))
	}
	items := make([]model.ServiceListItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, serviceListFrom(row.Service, row.ApplicationName, row.ApplicationCode, row.ApplicationKind, row.VersionLabel))
	}
	return repository.Page[model.ServiceListItem]{Items: items, Total: int(total), Page: page, PerPage: perPage}, nil
}

func (r Repository) ServiceListItem(ctx context.Context, projectId, id string) (model.ServiceListItem, error) {
	row, err := r.q(ctx).ServiceListItemById(ctx, servicesqlc.ServiceListItemByIdParams{Id: id, ProjectId: projectId})
	if err != nil {
		return model.ServiceListItem{}, fmt.Errorf("load service list item %s: %w", id, sqlcommon.TranslateError(err))
	}
	return serviceListFrom(row.Service, row.ApplicationName, row.ApplicationCode, row.ApplicationKind, row.VersionLabel), nil
}

func (r Repository) ServiceByProjectAndCode(ctx context.Context, projectId, code string) (model.Service, error) {
	row, err := r.q(ctx).ServiceByProjectAndCode(ctx, servicesqlc.ServiceByProjectAndCodeParams{ProjectId: projectId, Code: code})
	if err != nil {
		return model.Service{}, fmt.Errorf("load service by project and code: %w", sqlcommon.TranslateError(err))
	}
	return serviceFrom(row), nil
}

func (r Repository) Service(ctx context.Context, projectId, id string) (model.Service, error) {
	row, err := r.q(ctx).ServiceById(ctx, servicesqlc.ServiceByIdParams{Id: id, ProjectId: projectId})
	if err != nil {
		return model.Service{}, fmt.Errorf("load service %s: %w", id, sqlcommon.TranslateError(err))
	}
	return serviceFrom(row), nil
}

func (r Repository) ServiceEnvByService(ctx context.Context, projectId, serviceId string) ([]model.ServiceEnv, error) {
	rows, err := r.q(ctx).ServiceEnvByService(ctx, servicesqlc.ServiceEnvByServiceParams{ServiceId: serviceId, ProjectId: projectId})
	if err != nil {
		return nil, fmt.Errorf("list service environment %s: %w", serviceId, sqlcommon.TranslateError(err))
	}
	items := make([]model.ServiceEnv, 0, len(rows))
	for _, row := range rows {
		items = append(items, model.ServiceEnv{Key: row.EnvKey, Value: row.Value})
	}
	return items, nil
}

func (r Repository) ServiceEnvByServices(ctx context.Context, projectId string, serviceIds []string) (map[string][]model.ServiceEnv, error) {
	ids := dbmodel.UniqueIds(serviceIds)
	result := make(map[string][]model.ServiceEnv, len(ids))
	if len(ids) == 0 {
		return result, nil
	}
	rows, err := r.q(ctx).ServiceEnvByServices(ctx, servicesqlc.ServiceEnvByServicesParams{
		ServiceIds: ids,
		ProjectId:  projectId,
	})
	if err != nil {
		return nil, fmt.Errorf("list service environment by services: %w", sqlcommon.TranslateError(err))
	}
	for _, row := range rows {
		result[row.ServiceId] = append(result[row.ServiceId], model.ServiceEnv{Key: row.EnvKey, Value: row.Value})
	}
	return result, nil
}

func (r Repository) ListServicesByProjectAndKindAndStatus(ctx context.Context, projectId, applicationKind, state string) ([]model.ServiceListItem, error) {
	rows, err := r.q(ctx).ListServicesByProjectAndKindAndStatus(ctx, servicesqlc.ListServicesByProjectAndKindAndStatusParams{
		ProjectId:       projectId,
		ApplicationKind: applicationKind,
		Status:          state,
	})
	if err != nil {
		return nil, fmt.Errorf("list services by project, kind and status: %w", sqlcommon.TranslateError(err))
	}
	items := make([]model.ServiceListItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, serviceListFrom(row.Service, row.ApplicationName, row.ApplicationCode, row.ApplicationKind, row.VersionLabel))
	}
	return items, nil
}

func (r Repository) ServiceComponentsByService(ctx context.Context, projectId, serviceId string) ([]model.ServiceComponent, error) {
	q := r.q(ctx)
	rows, err := q.ServiceComponentsByService(ctx, servicesqlc.ServiceComponentsByServiceParams{ServiceId: serviceId, ProjectId: projectId})
	if err != nil {
		return nil, fmt.Errorf("list service components %s: %w", serviceId, sqlcommon.TranslateError(err))
	}
	return hydrateServiceComponents(ctx, q, rows)
}

func (r Repository) ServiceComponentsByServices(ctx context.Context, projectId string, serviceIds []string) (map[string][]model.ServiceComponent, error) {
	ids := dbmodel.UniqueIds(serviceIds)
	result := make(map[string][]model.ServiceComponent, len(ids))
	if len(ids) == 0 {
		return result, nil
	}
	q := r.q(ctx)
	rows, err := q.ServiceComponentsByServices(ctx, servicesqlc.ServiceComponentsByServicesParams{
		ServiceIds: ids,
		ProjectId:  projectId,
	})
	if err != nil {
		return nil, fmt.Errorf("list service components by services: %w", sqlcommon.TranslateError(err))
	}
	components, err := hydrateServiceComponents(ctx, q, rows)
	if err != nil {
		return nil, err
	}
	for _, component := range components {
		result[component.ServiceId] = append(result[component.ServiceId], component)
	}
	return result, nil
}

func (r Repository) ServiceComponent(ctx context.Context, projectId, id string) (model.ServiceComponent, error) {
	q := r.q(ctx)
	row, err := q.ServiceComponentById(ctx, servicesqlc.ServiceComponentByIdParams{Id: id, ProjectId: projectId})
	if err != nil {
		return model.ServiceComponent{}, fmt.Errorf("load service component %s: %w", id, sqlcommon.TranslateError(err))
	}
	items, err := hydrateServiceComponents(ctx, q, []servicesqlc.ServiceComponent{row})
	if err != nil {
		return model.ServiceComponent{}, err
	}
	return items[0], nil
}

func (r Repository) CreateServiceWithComponents(ctx context.Context, projectId string, svc model.Service, components []model.ServiceComponent) error {
	if strings.TrimSpace(svc.ProjectId) != strings.TrimSpace(projectId) {
		return fmt.Errorf("service project %s does not match scope %s", svc.ProjectId, projectId)
	}
	return tx.RunInTx(ctx, r.db, func(txCtx context.Context) error {
		if err := r.insertService(txCtx, projectId, svc); err != nil {
			return err
		}
		return r.replaceServiceComponents(txCtx, projectId, svc, components)
	})
}

func (r Repository) UpdateServiceConfiguration(ctx context.Context, projectId string, svc model.Service, components []model.ServiceComponent) error {
	return tx.RunInTx(ctx, r.db, func(txCtx context.Context) error {
		q := r.q(txCtx)
		if err := q.UpdateServiceConfiguration(txCtx, servicesqlc.UpdateServiceConfigurationParams{VersionId: svc.VersionId, UpdatedAt: time.Now().UTC(), Id: svc.Id, ProjectId: projectId}); err != nil {
			return fmt.Errorf("update service configuration %s: %w", svc.Id, sqlcommon.TranslateError(err))
		}
		return r.replaceServiceComponents(txCtx, projectId, svc, components)
	})
}

func (r Repository) ReplaceServiceEnv(ctx context.Context, projectId, serviceId string, env []model.ServiceEnv) error {
	return tx.RunInTx(ctx, r.db, func(txCtx context.Context) error {
		q := r.q(txCtx)
		if err := q.DeleteServiceEnv(txCtx, servicesqlc.DeleteServiceEnvParams{ServiceId: serviceId, ProjectId: projectId}); err != nil {
			return fmt.Errorf("delete service environment: %w", sqlcommon.TranslateError(err))
		}
		for _, item := range env {
			if err := q.InsertServiceEnv(txCtx, servicesqlc.InsertServiceEnvParams{ServiceId: serviceId, EnvKey: item.Key, Value: item.Value, ProjectId: projectId}); err != nil {
				return fmt.Errorf("insert service environment %s: %w", item.Key, sqlcommon.TranslateError(err))
			}
		}
		if err := q.TouchService(txCtx, servicesqlc.TouchServiceParams{UpdatedAt: time.Now().UTC(), Id: serviceId, ProjectId: projectId}); err != nil {
			return fmt.Errorf("touch service %s: %w", serviceId, sqlcommon.TranslateError(err))
		}
		return nil
	})
}

func (r Repository) DeleteService(ctx context.Context, projectId, id string) error {
	if err := r.q(ctx).DeleteService(ctx, servicesqlc.DeleteServiceParams{Id: id, ProjectId: projectId}); err != nil {
		return fmt.Errorf("delete service %s: %w", id, sqlcommon.TranslateDeleteError(err))
	}
	return nil
}

func (r Repository) insertService(ctx context.Context, projectId string, svc model.Service) error {
	now := time.Now().UTC()
	createdAt, updatedAt := svc.CreatedAt, svc.UpdatedAt
	if createdAt.IsZero() {
		createdAt = now
	}
	if updatedAt.IsZero() {
		updatedAt = now
	}
	if err := r.q(ctx).InsertService(ctx, servicesqlc.InsertServiceParams{Id: svc.Id, ProjectId: projectId, ApplicationId: svc.ApplicationId, Code: svc.Code, VersionId: svc.VersionId, Status: svc.Status, CreatedAt: createdAt, UpdatedAt: updatedAt}); err != nil {
		return fmt.Errorf("create service for application %s: %w", svc.ApplicationId, sqlcommon.TranslateError(err))
	}
	return nil
}

func (r Repository) replaceServiceComponents(ctx context.Context, projectId string, svc model.Service, components []model.ServiceComponent) error {
	q := r.q(ctx)
	if err := q.DeleteServiceComponents(ctx, servicesqlc.DeleteServiceComponentsParams{ServiceId: svc.Id, ProjectId: projectId}); err != nil {
		return fmt.Errorf("delete service components %s: %w", svc.Id, sqlcommon.TranslateError(err))
	}
	for _, component := range components {
		if component.ServiceId == "" {
			component.ServiceId = svc.Id
		}
		if err := insertServiceComponent(ctx, q, projectId, component); err != nil {
			return err
		}
	}
	return nil
}
