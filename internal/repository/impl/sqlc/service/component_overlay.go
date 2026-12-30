package servicerepo

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	idutil "github.com/leoninew/pomelo-orbit/internal/common/util"
	servicesqlc "github.com/leoninew/pomelo-orbit/internal/gen/sqlc/service"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/database/tx"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/dbmodel"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlcommon"
)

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
	componentIds := dbmodel.UniqueIds(rawIds)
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
