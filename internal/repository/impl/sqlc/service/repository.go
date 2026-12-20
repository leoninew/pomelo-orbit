package servicerepo

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	idutil "github.com/leoninew/pomelo-orbit/internal/common/util"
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
	rows, err := q.ListServicesByProject(ctx, servicesqlc.ListServicesByProjectParams{
		ProjectId:     params.ProjectId,
		ApplicationId: applicationIdFilter,
		Status:        serviceStatus,
		SearchPattern: searchPattern,
		Limit:         int32(perPage),
		Offset:        int32((page - 1) * perPage),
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
	ids := uniqueIds(serviceIds)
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
	ids := uniqueIds(serviceIds)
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

func (r Repository) UpdateServiceComponentOverlay(ctx context.Context, projectId string, component model.ServiceComponent) error {
	entrypointJSON, err := optionalCommandJSON(component.Entrypoint)
	if err != nil {
		return fmt.Errorf("encode service component entrypoint: %w", err)
	}
	commandJSON, err := optionalCommandJSON(component.Command)
	if err != nil {
		return fmt.Errorf("encode service component command: %w", err)
	}
	groupAddJSON, err := dbmodel.StringListJSON(component.GroupAdd)
	if err != nil {
		return fmt.Errorf("encode service component group_add: %w", err)
	}
	return tx.RunInTx(ctx, r.db, func(txCtx context.Context) error {
		q := r.q(txCtx)
		if err := q.UpdateServiceComponentOverlayFields(txCtx, servicesqlc.UpdateServiceComponentOverlayFieldsParams{
			EntrypointJson: entrypointJSON, CommandJson: commandJSON,
			PullPolicy: dbmodel.NullString(component.PullPolicy), RestartPolicy: dbmodel.NullString(component.RestartPolicy), ContainerUser: dbmodel.NullString(component.User), GroupAddJson: groupAddJSON,
			UpdatedAt: time.Now().UTC(), Id: component.Id, ProjectId: projectId,
		}); err != nil {
			return fmt.Errorf("update service component runtime overlay: %w", sqlcommon.TranslateError(err))
		}
		if err := q.DeleteServiceComponentEnv(txCtx, servicesqlc.DeleteServiceComponentEnvParams{ServiceComponentId: component.Id, ProjectId: projectId}); err != nil {
			return fmt.Errorf("delete service component env: %w", sqlcommon.TranslateError(err))
		}
		if err := q.DeleteServiceComponentMounts(txCtx, servicesqlc.DeleteServiceComponentMountsParams{ServiceComponentId: component.Id, ProjectId: projectId}); err != nil {
			return fmt.Errorf("delete service component mounts: %w", sqlcommon.TranslateError(err))
		}
		if err := q.DeleteServiceComponentResource(txCtx, servicesqlc.DeleteServiceComponentResourceParams{ServiceComponentId: component.Id, ProjectId: projectId}); err != nil {
			return fmt.Errorf("delete service component resource: %w", sqlcommon.TranslateError(err))
		}
		if err := q.DeleteServiceComponentEndpoints(txCtx, servicesqlc.DeleteServiceComponentEndpointsParams{ServiceComponentId: component.Id, ProjectId: projectId}); err != nil {
			return fmt.Errorf("delete service component endpoints: %w", sqlcommon.TranslateError(err))
		}
		return insertServiceComponentOverlay(txCtx, q, projectId, component)
	})
}

func (r Repository) DeleteService(ctx context.Context, projectId, id string) error {
	if err := r.q(ctx).DeleteService(ctx, servicesqlc.DeleteServiceParams{Id: id, ProjectId: projectId}); err != nil {
		return fmt.Errorf("delete service %s: %w", id, sqlcommon.TranslateError(err))
	}
	return nil
}

func (r Repository) UpdateServiceStatus(ctx context.Context, projectId, id, status string) error {
	if err := r.q(ctx).UpdateServiceStatus(ctx, servicesqlc.UpdateServiceStatusParams{Status: status, UpdatedAt: time.Now().UTC(), Id: id, ProjectId: projectId}); err != nil {
		return fmt.Errorf("update service status %s: %w", id, sqlcommon.TranslateError(err))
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

func hydrateServiceComponents(ctx context.Context, q *servicesqlc.Queries, rows []servicesqlc.ServiceComponent) ([]model.ServiceComponent, error) {
	if len(rows) == 0 {
		return []model.ServiceComponent{}, nil
	}
	items := make([]model.ServiceComponent, 0, len(rows))
	byId := make(map[string]*model.ServiceComponent, len(rows))
	rawIds := make([]string, 0, len(rows))
	for _, row := range rows {
		entrypoint, err := optionalCommandFromJSON(row.EntrypointJson)
		if err != nil {
			return nil, fmt.Errorf("decode service component entrypoint %s: %w", row.Id, err)
		}
		command, err := optionalCommandFromJSON(row.CommandJson)
		if err != nil {
			return nil, fmt.Errorf("decode service component command %s: %w", row.Id, err)
		}
		groupAdd, err := dbmodel.StringListFromJSON(row.GroupAddJson)
		if err != nil {
			return nil, fmt.Errorf("decode service component group_add %s: %w", row.Id, err)
		}
		items = append(items, model.ServiceComponent{
			Id: row.Id, ServiceId: row.ServiceId, SourceVersionComponentId: row.SourceVersionComponentId, ComponentName: row.ComponentName,
			Entrypoint: entrypoint, Command: command, PullPolicy: dbmodel.StringPtr(row.PullPolicy), RestartPolicy: dbmodel.StringPtr(row.RestartPolicy), User: dbmodel.StringPtr(row.ContainerUser), GroupAdd: groupAdd,
			Status: row.Status, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		})
		rawIds = append(rawIds, row.Id)
	}
	for index := range items {
		byId[items[index].Id] = &items[index]
	}
	componentIds := uniqueIds(rawIds)
	envRows, err := q.ServiceComponentEnvByComponents(ctx, componentIds)
	if err != nil {
		return nil, fmt.Errorf("load service component env: %w", sqlcommon.TranslateError(err))
	}
	for _, item := range envRows {
		if component := byId[item.ServiceComponentId]; component != nil {
			component.Env = append(component.Env, model.ServiceComponentEnv{Key: item.EnvKey, Value: dbmodel.StringPtr(item.Value), State: model.ServiceComponentOverlayState(item.State)})
		}
	}
	mountRows, err := q.ServiceComponentMountsByComponents(ctx, componentIds)
	if err != nil {
		return nil, fmt.Errorf("load service component mounts: %w", sqlcommon.TranslateError(err))
	}
	for _, item := range mountRows {
		if component := byId[item.ServiceComponentId]; component != nil {
			component.Mounts = append(component.Mounts, model.ServiceComponentMount{Target: item.Target, Source: dbmodel.StringPtr(item.Source), SourceIsHostPath: dbmodel.BoolPtrFromNullInt64(item.SourceIsHostPath), Content: dbmodel.StringPtr(item.Content), Mode: dbmodel.StringPtr(item.Mode), IgnoreIfExists: dbmodel.BoolPtrFromNullInt64(item.IgnoreIfExists), ReadOnly: dbmodel.BoolPtrFromNullInt64(item.ReadOnly), State: model.ServiceComponentOverlayState(item.State)})
		}
	}
	resourceRows, err := q.ServiceComponentResourcesByComponents(ctx, componentIds)
	if err != nil {
		return nil, fmt.Errorf("load service component resources: %w", sqlcommon.TranslateError(err))
	}
	for _, item := range resourceRows {
		if component := byId[item.ServiceComponentId]; component != nil {
			component.Resources = &model.ServiceComponentResources{LimitCPUs: dbmodel.StringPtr(item.LimitCpus), LimitMemory: dbmodel.StringPtr(item.LimitMemory), ReservationCPUs: dbmodel.StringPtr(item.ReservationCpus), ReservationMemory: dbmodel.StringPtr(item.ReservationMemory), State: model.ServiceComponentOverlayState(item.State)}
		}
	}
	endpointRows, err := q.ServiceComponentEndpointsByComponents(ctx, componentIds)
	if err != nil {
		return nil, fmt.Errorf("load service component endpoints: %w", sqlcommon.TranslateError(err))
	}
	for _, item := range endpointRows {
		if component := byId[item.ServiceComponentId]; component != nil {
			component.Endpoints = append(component.Endpoints, model.ServiceComponentEndpoint{Id: item.Id, Protocol: item.Protocol, ContainerPort: int(item.ContainerPort), Mode: dbmodel.StringPtr(item.Mode), BindAddress: dbmodel.StringPtr(item.BindAddress), ListenPort: dbmodel.IntPtrFromNullInt64(item.ListenPort), Entrypoint: dbmodel.StringPtr(item.Entrypoint), PathPrefix: dbmodel.StringPtr(item.PathPrefix), State: model.ServiceComponentOverlayState(item.State)})
		}
	}
	return items, nil
}

func uniqueIds(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

func insertServiceComponent(ctx context.Context, q *servicesqlc.Queries, projectId string, component model.ServiceComponent) error {
	now := time.Now().UTC()
	createdAt, updatedAt := component.CreatedAt, component.UpdatedAt
	if createdAt.IsZero() {
		createdAt = now
	}
	if updatedAt.IsZero() {
		updatedAt = now
	}
	entrypointJSON, err := optionalCommandJSON(component.Entrypoint)
	if err != nil {
		return fmt.Errorf("encode service component entrypoint %s: %w", component.ComponentName, err)
	}
	commandJSON, err := optionalCommandJSON(component.Command)
	if err != nil {
		return fmt.Errorf("encode service component command %s: %w", component.ComponentName, err)
	}
	groupAddJSON, err := dbmodel.StringListJSON(component.GroupAdd)
	if err != nil {
		return fmt.Errorf("encode service component group_add %s: %w", component.ComponentName, err)
	}
	if err := q.InsertServiceComponent(ctx, servicesqlc.InsertServiceComponentParams{
		Id: component.Id, ServiceId: component.ServiceId, SourceVersionComponentId: component.SourceVersionComponentId, ComponentName: component.ComponentName,
		EntrypointJson: entrypointJSON, CommandJson: commandJSON, PullPolicy: dbmodel.NullString(component.PullPolicy), RestartPolicy: dbmodel.NullString(component.RestartPolicy), ContainerUser: dbmodel.NullString(component.User), GroupAddJson: groupAddJSON,
		Status: component.Status, CreatedAt: createdAt, UpdatedAt: updatedAt, ProjectId: projectId,
	}); err != nil {
		return fmt.Errorf("insert service component %s: %w", component.ComponentName, sqlcommon.TranslateError(err))
	}
	return insertServiceComponentOverlay(ctx, q, projectId, component)
}

func optionalCommandFromJSON(value sql.NullString) ([]string, error) {
	if !value.Valid {
		return nil, nil
	}
	var command []string
	if err := json.Unmarshal([]byte(value.String), &command); err != nil {
		return nil, err
	}
	if command == nil {
		return nil, fmt.Errorf("must be a JSON array")
	}
	return command, nil
}

func optionalCommandJSON(command []string) (sql.NullString, error) {
	if command == nil {
		return sql.NullString{}, nil
	}
	encoded, err := json.Marshal(command)
	if err != nil {
		return sql.NullString{}, err
	}
	return sql.NullString{String: string(encoded), Valid: true}, nil
}

func insertServiceComponentOverlay(ctx context.Context, q *servicesqlc.Queries, projectId string, component model.ServiceComponent) error {
	for _, item := range component.Env {
		if err := q.InsertServiceComponentEnv(ctx, servicesqlc.InsertServiceComponentEnvParams{ServiceComponentId: component.Id, EnvKey: item.Key, Value: dbmodel.NullString(item.Value), State: string(item.State), ProjectId: projectId}); err != nil {
			return fmt.Errorf("insert service component env: %w", sqlcommon.TranslateError(err))
		}
	}
	for _, item := range component.Mounts {
		if err := q.InsertServiceComponentMount(ctx, servicesqlc.InsertServiceComponentMountParams{Id: idutil.NewId(), ServiceComponentId: component.Id, Target: item.Target, Source: dbmodel.NullString(item.Source), SourceIsHostPath: dbmodel.NullInt64FromBoolPtr(item.SourceIsHostPath), Content: dbmodel.NullString(item.Content), Mode: dbmodel.NullString(item.Mode), IgnoreIfExists: dbmodel.NullInt64FromBoolPtr(item.IgnoreIfExists), ReadOnly: dbmodel.NullInt64FromBoolPtr(item.ReadOnly), State: string(item.State), ProjectId: projectId}); err != nil {
			return fmt.Errorf("insert service component mount: %w", sqlcommon.TranslateError(err))
		}
	}
	if item := component.Resources; item != nil {
		if err := q.InsertServiceComponentResource(ctx, servicesqlc.InsertServiceComponentResourceParams{ServiceComponentId: component.Id, LimitCpus: dbmodel.NullString(item.LimitCPUs), LimitMemory: dbmodel.NullString(item.LimitMemory), ReservationCpus: dbmodel.NullString(item.ReservationCPUs), ReservationMemory: dbmodel.NullString(item.ReservationMemory), State: string(item.State), ProjectId: projectId}); err != nil {
			return fmt.Errorf("insert service component resources: %w", sqlcommon.TranslateError(err))
		}
	}
	for _, item := range component.Endpoints {
		if err := q.InsertServiceComponentEndpoint(ctx, servicesqlc.InsertServiceComponentEndpointParams{Id: idutil.NewId(), ServiceComponentId: component.Id, Protocol: item.Protocol, ContainerPort: int64(item.ContainerPort), Mode: dbmodel.NullString(item.Mode), BindAddress: dbmodel.NullString(item.BindAddress), ListenPort: dbmodel.NullInt64FromIntPtr(item.ListenPort), Entrypoint: dbmodel.NullString(item.Entrypoint), PathPrefix: dbmodel.NullString(item.PathPrefix), State: string(item.State), ProjectId: projectId}); err != nil {
			return fmt.Errorf("insert service component endpoint: %w", sqlcommon.TranslateError(err))
		}
	}
	return nil
}

func serviceFrom(row servicesqlc.Service) model.Service {
	return model.Service{
		CurrentDeploymentId:     dbmodel.StringPtr(row.CurrentDeploymentId),
		Id:                      row.Id,
		ProjectId:               row.ProjectId,
		ApplicationId:           row.ApplicationId,
		Code:                    row.Code,
		VersionId:               row.VersionId,
		Status:                  row.Status,
		CreatedAt:               row.CreatedAt,
		UpdatedAt:               row.UpdatedAt,
		DeploymentDirectory:     row.DeploymentDirectory,
		DirectoryTargetRevision: row.DirectoryTargetRevision,
		RuntimeDirectory:        row.RuntimeDirectory,
		RuntimeTargetRevision:   row.RuntimeTargetRevision,
	}
}

func serviceListFrom(row servicesqlc.Service, applicationName, applicationCode, applicationKind, versionLabel string) model.ServiceListItem {
	svc := serviceFrom(row)
	return model.ServiceListItem{
		CurrentDeploymentId:     svc.CurrentDeploymentId,
		Id:                      svc.Id,
		ProjectId:               svc.ProjectId,
		ApplicationId:           svc.ApplicationId,
		Code:                    svc.Code,
		VersionId:               svc.VersionId,
		Status:                  svc.Status,
		CreatedAt:               svc.CreatedAt,
		UpdatedAt:               svc.UpdatedAt,
		DeploymentDirectory:     svc.DeploymentDirectory,
		DirectoryTargetRevision: svc.DirectoryTargetRevision,
		RuntimeDirectory:        svc.RuntimeDirectory,
		RuntimeTargetRevision:   svc.RuntimeTargetRevision,
		ApplicationName:         applicationName,
		ApplicationCode:         applicationCode,
		ApplicationKind:         applicationKind,
		VersionLabel:            versionLabel,
	}
}

func (r Repository) UpdateServiceDeploymentDirectory(ctx context.Context, projectId, id, directory string, revision int64) error {
	if err := r.q(ctx).UpdateServiceDeploymentDirectory(ctx, servicesqlc.UpdateServiceDeploymentDirectoryParams{ProjectId: projectId, Id: id, Directory: directory, TargetRevision: revision, UpdatedAt: time.Now().UTC()}); err != nil {
		return fmt.Errorf("update service deployment directory %s: %w", id, sqlcommon.TranslateError(err))
	}
	return nil
}

func (r Repository) BindServiceRuntimeDirectory(ctx context.Context, projectId, id, deploymentId, directory string, revision int64) (bool, error) {
	rows, err := r.q(ctx).BindServiceRuntimeDirectory(ctx, servicesqlc.BindServiceRuntimeDirectoryParams{ProjectId: projectId, Id: id, DeploymentId: deploymentId, Directory: directory, TargetRevision: revision, UpdatedAt: time.Now().UTC()})
	if err != nil {
		return false, fmt.Errorf("bind service runtime directory %s: %w", id, sqlcommon.TranslateError(err))
	}
	return rows == 1, nil
}

func (r Repository) SetServiceCurrentDeployment(ctx context.Context, projectId, id, deploymentId string) error {
	rows, err := r.q(ctx).SetServiceCurrentDeployment(ctx, servicesqlc.SetServiceCurrentDeploymentParams{ProjectId: projectId, Id: id, DeploymentId: deploymentId, UpdatedAt: time.Now().UTC()})
	if err != nil {
		return fmt.Errorf("set current deployment for service %s: %w", id, sqlcommon.TranslateError(err))
	}
	if rows != 1 {
		return fmt.Errorf("service %s or waiting deployment %s not found", id, deploymentId)
	}
	return nil
}

func (r Repository) UpdateServiceDeploymentResult(ctx context.Context, projectId, id, deploymentId, state string, versionId *string) (bool, error) {
	fallbackStatus := status.WorkStatusRunning
	if state == status.ServiceStatusFaulted {
		fallbackStatus = status.WorkStatusWaitingToRun
	}
	rows, err := r.q(ctx).UpdateServiceDeploymentResult(ctx, servicesqlc.UpdateServiceDeploymentResultParams{
		ProjectId:      projectId,
		Id:             id,
		DeploymentId:   deploymentId,
		Status:         state,
		VersionId:      dbmodel.NullString(versionId),
		UpdatedAt:      time.Now().UTC(),
		RunningStatus:  status.WorkStatusRunning,
		FallbackStatus: fallbackStatus,
	})
	if err != nil {
		return false, fmt.Errorf("update service deployment result %s: %w", id, sqlcommon.TranslateError(err))
	}
	return rows == 1, nil
}

func (r Repository) ReconcileServiceAfterCancellation(ctx context.Context, projectId, id, deploymentId, state string) (bool, error) {
	rows, err := r.q(ctx).ReconcileServiceAfterCancellation(ctx, servicesqlc.ReconcileServiceAfterCancellationParams{ProjectId: projectId, Id: id, DeploymentId: deploymentId, Status: state, UpdatedAt: time.Now().UTC()})
	if err != nil {
		return false, fmt.Errorf("reconcile service after cancellation %s: %w", id, sqlcommon.TranslateError(err))
	}
	return rows == 1, nil
}

func (r Repository) DirectoryServices(ctx context.Context, projectId string) ([]model.Service, error) {
	rows, err := r.q(ctx).DirectoryServices(ctx, projectId)
	if err != nil {
		return nil, fmt.Errorf("list directory services for project %s: %w", projectId, sqlcommon.TranslateError(err))
	}
	result := make([]model.Service, 0, len(rows))
	for _, row := range rows {
		result = append(result, serviceFrom(row))
	}
	return result, nil
}

func (r Repository) UpdateServiceObservedStatus(ctx context.Context, baseline model.Service, environmentId string, targetRevision int64, state string) (bool, error) {
	rows, err := r.q(ctx).UpdateServiceObservedStatus(ctx, servicesqlc.UpdateServiceObservedStatusParams{
		Id: baseline.Id, ProjectId: baseline.ProjectId, Code: baseline.Code, VersionId: baseline.VersionId,
		DeploymentDirectory: baseline.DeploymentDirectory, DirectoryTargetRevision: baseline.DirectoryTargetRevision,
		RuntimeDirectory: baseline.RuntimeDirectory, RuntimeTargetRevision: baseline.RuntimeTargetRevision,
		PreviousStatus: baseline.Status, CurrentDeploymentId: dbmodel.NullString(baseline.CurrentDeploymentId),
		EnvironmentId: environmentId, TargetRevision: targetRevision, Status: state, UpdatedAt: time.Now().UTC(),
	})
	if err != nil {
		return false, fmt.Errorf("update service observed status %s: %w", baseline.Id, sqlcommon.TranslateError(err))
	}
	return rows == 1, nil
}
