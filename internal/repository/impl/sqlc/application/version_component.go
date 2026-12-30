package applicationrepo

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	applicationsqlc "github.com/leoninew/pomelo-orbit/internal/gen/sqlc/application"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/database/tx"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/dbmodel"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlcommon"
)

func (r Repository) VersionComponentsByVersion(ctx context.Context, projectId string, versionId string) ([]model.VersionComponent, error) {
	q := r.q(ctx)
	rows, err := q.VersionComponentsByVersion(ctx, applicationsqlc.VersionComponentsByVersionParams{VersionId: versionId, ProjectId: projectScopeId(projectId)})
	if err != nil {
		return nil, fmt.Errorf("list version components %s: %w", versionId, sqlcommon.TranslateError(err))
	}
	converted := make([]applicationsqlc.VersionComponentByIdRow, len(rows))
	for i, row := range rows {
		converted[i] = applicationsqlc.VersionComponentByIdRow(row)
	}
	return hydrateVersionComponents(ctx, q, converted)
}

func (r Repository) VersionComponentsByVersions(ctx context.Context, projectId string, versionIds []string) (map[string][]model.VersionComponent, error) {
	ids := dbmodel.UniqueIds(versionIds)
	result := make(map[string][]model.VersionComponent, len(ids))
	if len(ids) == 0 {
		return result, nil
	}
	q := r.q(ctx)
	rows, err := q.VersionComponentsByVersions(ctx, applicationsqlc.VersionComponentsByVersionsParams{
		VersionIds: ids,
		ProjectId:  projectScopeId(projectId),
	})
	if err != nil {
		return nil, fmt.Errorf("list version components by versions: %w", sqlcommon.TranslateError(err))
	}
	converted := make([]applicationsqlc.VersionComponentByIdRow, len(rows))
	for i, row := range rows {
		converted[i] = applicationsqlc.VersionComponentByIdRow(row)
	}
	components, err := hydrateVersionComponents(ctx, q, converted)
	if err != nil {
		return nil, err
	}
	for _, component := range components {
		result[component.VersionId] = append(result[component.VersionId], component)
	}
	return result, nil
}

func (r Repository) VersionComponent(ctx context.Context, projectId string, id string) (model.VersionComponent, error) {
	q := r.q(ctx)
	row, err := q.VersionComponentById(ctx, applicationsqlc.VersionComponentByIdParams{Id: id, ProjectId: projectScopeId(projectId)})
	if err != nil {
		return model.VersionComponent{}, fmt.Errorf("load version component %s: %w", id, sqlcommon.TranslateError(err))
	}
	items, err := hydrateVersionComponents(ctx, q, []applicationsqlc.VersionComponentByIdRow{row})
	if err != nil {
		return model.VersionComponent{}, err
	}
	return items[0], nil
}

func (r Repository) ReplaceVersionComponents(ctx context.Context, projectId string, versionId string, components []model.VersionComponent) error {
	return tx.RunInTx(ctx, r.db, func(txCtx context.Context) error {
		return r.replaceVersionComponents(txCtx, projectId, versionId, components)
	})
}

func (r Repository) replaceVersionComponents(ctx context.Context, projectId string, versionId string, components []model.VersionComponent) error {
	q := r.q(ctx)
	if err := q.DeleteVersionComponents(ctx, applicationsqlc.DeleteVersionComponentsParams{VersionId: versionId, ProjectId: projectScopeId(projectId)}); err != nil {
		return fmt.Errorf("delete version components %s: %w", versionId, sqlcommon.TranslateDeleteError(err))
	}
	now := time.Now().UTC()
	for _, c := range components {
		c.VersionId = versionId
		if err := insertVersionComponent(ctx, q, c, now); err != nil {
			return err
		}
	}
	if err := q.UpdateVersionComponentSummary(ctx, applicationsqlc.UpdateVersionComponentSummaryParams{
		ComponentSummary: model.VersionComponentSummary(components),
		UpdatedAt:        time.Now().UTC(),
		Id:               versionId,
		ProjectId:        projectScopeId(projectId),
	}); err != nil {
		return fmt.Errorf("update version component summary %s: %w", versionId, sqlcommon.TranslateWriteError(err))
	}
	return nil
}

func (r Repository) CreateVersionComponent(ctx context.Context, projectId string, component model.VersionComponent) error {
	return tx.RunInTx(ctx, r.db, func(txCtx context.Context) error {
		q := r.q(txCtx)
		if _, err := r.Version(txCtx, projectId, component.VersionId); err != nil {
			return err
		}
		if err := insertVersionComponent(txCtx, q, component, time.Now().UTC()); err != nil {
			return err
		}
		return r.updateComponentSummary(txCtx, q, projectId, component.VersionId)
	})
}

func (r Repository) UpdateVersionComponentBasic(ctx context.Context, projectId string, component model.VersionComponent, oldName string) error {
	now := time.Now().UTC()
	entrypointJSON, err := commandJSON(component.Entrypoint)
	if err != nil {
		return fmt.Errorf("encode component entrypoint: %w", err)
	}
	commandJSON, err := commandJSON(component.Command)
	if err != nil {
		return fmt.Errorf("encode component command: %w", err)
	}
	artifactId, artifactName, artifactImageRef, artifactLocalImageSha256, artifactSourceCommitSha := artifactColumns(component)
	return tx.RunInTx(ctx, r.db, func(txCtx context.Context) error {
		q := r.q(txCtx)
		if err := q.UpdateVersionComponentBasic(txCtx, applicationsqlc.UpdateVersionComponentBasicParams{
			Name:                     component.Name,
			Image:                    component.Image,
			ArtifactRegistryId:       dbmodel.NullString(component.ArtifactRegistryId),
			ArtifactId:               artifactId,
			ArtifactName:             artifactName,
			ArtifactImageRef:         artifactImageRef,
			ArtifactLocalImageSha256: artifactLocalImageSha256,
			ArtifactSourceCommitSha:  artifactSourceCommitSha,
			EntrypointJson:           entrypointJSON,
			CommandJson:              commandJSON,
			PullPolicy:               component.PullPolicy,
			RestartPolicy:            dbmodel.NullString(component.RestartPolicy),
			UpdatedAt:                now,
			Id:                       component.Id,
			ProjectId:                projectScopeId(projectId),
		}); err != nil {
			return fmt.Errorf("update version component %s: %w", component.Id, sqlcommon.TranslateWriteError(err))
		}
		if oldName != component.Name {
			if err := q.RenameVersionComponentDependencies(txCtx, applicationsqlc.RenameVersionComponentDependenciesParams{
				NewName: component.Name, VersionId: component.VersionId, OldName: oldName, ProjectId: projectScopeId(projectId),
			}); err != nil {
				return fmt.Errorf("rename version component dependencies: %w", sqlcommon.TranslateWriteError(err))
			}
		}
		return r.updateComponentSummary(txCtx, q, projectId, component.VersionId)
	})
}

func (r Repository) UpdateVersionComponentIdentity(ctx context.Context, projectId string, component model.VersionComponent) error {
	q := r.q(ctx)
	groupAddJSON, err := dbmodel.StringListJSON(component.GroupAdd)
	if err != nil {
		return fmt.Errorf("encode component group_add: %w", err)
	}
	if err := q.UpdateVersionComponentIdentity(ctx, applicationsqlc.UpdateVersionComponentIdentityParams{
		ContainerUser: dbmodel.NullString(component.User), GroupAddJson: groupAddJSON,
		UpdatedAt: time.Now().UTC(), Id: component.Id, ProjectId: projectScopeId(projectId),
	}); err != nil {
		return fmt.Errorf("update component identity: %w", sqlcommon.TranslateWriteError(err))
	}
	return nil
}

func (r Repository) UpdateVersionComponentRuntime(ctx context.Context, projectId string, component model.VersionComponent) error {
	return r.updateVersionComponentConfig(ctx, projectId, component, deleteVersionComponentRuntimeConfig, insertVersionComponentRuntimeConfig)
}

func (r Repository) UpdateVersionComponentEndpoints(ctx context.Context, projectId string, component model.VersionComponent) error {
	return r.updateVersionComponentConfig(ctx, projectId, component, deleteVersionComponentEndpointsConfig, insertVersionComponentEndpointsConfig)
}

func (r Repository) UpdateVersionComponentEnv(ctx context.Context, projectId string, component model.VersionComponent) error {
	return r.updateVersionComponentConfig(ctx, projectId, component, deleteVersionComponentEnvConfig, insertVersionComponentEnvConfig)
}

func (r Repository) UpdateVersionComponentMounts(ctx context.Context, projectId string, component model.VersionComponent) error {
	return r.updateVersionComponentConfig(ctx, projectId, component, deleteVersionComponentMountsConfig, insertVersionComponentMountsConfig)
}

func (r Repository) UpdateVersionComponentDependencies(ctx context.Context, projectId string, component model.VersionComponent) error {
	return r.updateVersionComponentConfig(ctx, projectId, component, deleteVersionComponentDependenciesConfig, insertVersionComponentDependenciesConfig)
}

func (r Repository) UpdateVersionComponentAdvanced(ctx context.Context, projectId string, component model.VersionComponent) error {
	return r.updateVersionComponentConfig(ctx, projectId, component, deleteVersionComponentAdvancedConfig, insertVersionComponentAdvancedConfig)
}

func (r Repository) UpdateVersionComponentDevices(ctx context.Context, projectId string, component model.VersionComponent) error {
	return r.updateVersionComponentConfig(ctx, projectId, component, deleteVersionComponentDevicesConfig, insertVersionComponentDevicesConfig)
}

func (r Repository) updateVersionComponentConfig(ctx context.Context, projectId string, component model.VersionComponent, deleteConfig func(context.Context, *applicationsqlc.Queries, string) error, insertConfig func(context.Context, *applicationsqlc.Queries, model.VersionComponent) error) error {
	return tx.RunInTx(ctx, r.db, func(txCtx context.Context) error {
		q := r.q(txCtx)
		if err := q.TouchVersionComponent(txCtx, applicationsqlc.TouchVersionComponentParams{UpdatedAt: time.Now().UTC(), Id: component.Id, ProjectId: projectScopeId(projectId)}); err != nil {
			return fmt.Errorf("touch version component %s: %w", component.Id, sqlcommon.TranslateWriteError(err))
		}
		if err := deleteConfig(txCtx, q, component.Id); err != nil {
			return err
		}
		return insertConfig(txCtx, q, component)
	})
}

func (r Repository) DeleteVersionComponent(ctx context.Context, projectId string, component model.VersionComponent) error {
	return tx.RunInTx(ctx, r.db, func(txCtx context.Context) error {
		q := r.q(txCtx)
		if err := q.DeleteVersionComponent(txCtx, applicationsqlc.DeleteVersionComponentParams{Id: component.Id, ProjectId: projectScopeId(projectId)}); err != nil {
			return fmt.Errorf("delete version component %s: %w", component.Id, sqlcommon.TranslateDeleteError(err))
		}
		return r.updateComponentSummary(txCtx, q, projectId, component.VersionId)
	})
}

func hydrateVersionComponents(ctx context.Context, q *applicationsqlc.Queries, rows []applicationsqlc.VersionComponentByIdRow) ([]model.VersionComponent, error) {
	if len(rows) == 0 {
		return []model.VersionComponent{}, nil
	}
	items := make([]model.VersionComponent, 0, len(rows))
	byId := make(map[string]*model.VersionComponent, len(rows))
	rawIds := make([]string, 0, len(rows))
	for _, row := range rows {
		entrypoint, err := commandFromJSON(row.EntrypointJson)
		if err != nil {
			return nil, fmt.Errorf("decode version component entrypoint %s: %w", row.Id, err)
		}
		command, err := commandFromJSON(row.CommandJson)
		if err != nil {
			return nil, fmt.Errorf("decode version component command %s: %w", row.Id, err)
		}
		groupAdd, err := dbmodel.StringListFromJSON(row.GroupAddJson)
		if err != nil {
			return nil, fmt.Errorf("decode version component group_add %s: %w", row.Id, err)
		}
		component := model.VersionComponent{
			Id: row.Id, VersionId: row.VersionId, Name: row.Name, Image: row.Image,
			ArtifactRegistryId:   dbmodel.StringPtr(row.ArtifactRegistryId),
			ArtifactRegistryName: row.ArtifactRegistryName, ArtifactRegistryHost: row.ArtifactRegistryHost, ArtifactRegistryNamespace: row.ArtifactRegistryNamespace,
			ArtifactId: dbmodel.StringPtr(row.ArtifactId),
			Entrypoint: entrypoint, Command: command,
			PullPolicy: row.PullPolicy, RestartPolicy: dbmodel.StringPtr(row.RestartPolicy), User: dbmodel.StringPtr(row.ContainerUser), GroupAdd: groupAdd,
			CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		}
		if row.ArtifactId.Valid || row.ArtifactName.Valid || row.ArtifactImageRef.Valid || row.ArtifactLocalImageSha256.Valid || row.ArtifactSourceCommitSha.Valid {
			component.Artifact = &model.VersionComponentArtifact{
				ArtifactId: row.ArtifactId.String, ArtifactName: row.ArtifactName.String, ImageRef: row.ArtifactImageRef.String,
				LocalImageSha256: row.ArtifactLocalImageSha256.String, SourceCommitSha: row.ArtifactSourceCommitSha.String,
			}
		}
		items = append(items, component)
		rawIds = append(rawIds, row.Id)
	}
	for index := range items {
		byId[items[index].Id] = &items[index]
	}
	componentIds := dbmodel.UniqueIds(rawIds)
	envRows, err := q.VersionComponentEnvByComponents(ctx, componentIds)
	if err != nil {
		return nil, fmt.Errorf("load version component env: %w", sqlcommon.TranslateError(err))
	}
	for _, item := range envRows {
		if component := byId[item.ComponentId]; component != nil {
			component.Env = append(component.Env, model.VersionComponentEnv{Key: item.EnvKey, Value: item.Value})
		}
	}
	endpointRows, err := q.VersionComponentEndpointsByComponents(ctx, componentIds)
	if err != nil {
		return nil, fmt.Errorf("load version component endpoints: %w", sqlcommon.TranslateError(err))
	}
	for _, item := range endpointRows {
		if component := byId[item.ComponentId]; component != nil {
			component.Endpoints = append(component.Endpoints, model.VersionComponentEndpoint{
				Protocol: item.Protocol, ContainerPort: int(item.ContainerPort), Mode: item.Mode,
				BindAddress: dbmodel.StringPtr(item.BindAddress), ListenPort: dbmodel.IntPtrFromNullInt64(item.ListenPort),
				Entrypoint: dbmodel.StringPtr(item.Entrypoint), PathPrefix: dbmodel.StringPtr(item.PathPrefix),
			})
		}
	}
	mountRows, err := q.VersionComponentMountsByComponents(ctx, componentIds)
	if err != nil {
		return nil, fmt.Errorf("load version component mounts: %w", sqlcommon.TranslateError(err))
	}
	for _, item := range mountRows {
		if component := byId[item.ComponentId]; component != nil {
			component.Mounts = append(component.Mounts, model.VersionComponentMount{
				SourceType: item.SourceType, Source: item.Source, Target: item.Target, ReadOnly: dbmodel.IntBool(item.ReadOnly),
				SourceIsHostPath: dbmodel.IntBool(item.SourceIsHostPath), Shared: dbmodel.IntBool(item.Shared), Content: ptrValue(dbmodel.StringPtr(item.Content)),
				Mode: item.Mode, IgnoreIfExists: dbmodel.IntBool(item.IgnoreIfExists),
			})
		}
	}
	dependencyRows, err := q.VersionComponentDependenciesByComponents(ctx, componentIds)
	if err != nil {
		return nil, fmt.Errorf("load version component dependencies: %w", sqlcommon.TranslateError(err))
	}
	for _, item := range dependencyRows {
		if component := byId[item.ComponentId]; component != nil {
			component.Dependencies = append(component.Dependencies, model.VersionComponentDependency{Name: item.DependsOnName, Condition: item.Condition})
		}
	}
	healthcheckRows, err := q.VersionComponentHealthchecksByComponents(ctx, componentIds)
	if err != nil {
		return nil, fmt.Errorf("load version component healthchecks: %w", sqlcommon.TranslateError(err))
	}
	for _, item := range healthcheckRows {
		if component := byId[item.ComponentId]; component != nil {
			component.Healthcheck = &model.VersionComponentHealthcheck{
				TestMode: item.TestMode.String, Test: item.Test, Interval: dbmodel.StringPtr(item.Interval), Timeout: dbmodel.StringPtr(item.Timeout),
				Retries: dbmodel.IntPtrFromNullInt64(item.Retries), StartPeriod: dbmodel.StringPtr(item.StartPeriod),
				StartInterval: dbmodel.StringPtr(item.StartInterval), Disabled: dbmodel.IntBool(item.Disabled),
			}
		}
	}
	resourceRows, err := q.VersionComponentResourcesByComponents(ctx, componentIds)
	if err != nil {
		return nil, fmt.Errorf("load version component resources: %w", sqlcommon.TranslateError(err))
	}
	for _, item := range resourceRows {
		if component := byId[item.ComponentId]; component != nil {
			component.Resources = &model.VersionComponentResources{
				LimitCPUs: dbmodel.StringPtr(item.LimitCpus), LimitMemory: dbmodel.StringPtr(item.LimitMemory),
				ReservationCPUs: dbmodel.StringPtr(item.ReservationCpus), ReservationMemory: dbmodel.StringPtr(item.ReservationMemory),
			}
		}
	}
	tmpfsRows, err := q.VersionComponentTmpfsByComponents(ctx, componentIds)
	if err != nil {
		return nil, fmt.Errorf("load version component tmpfs: %w", sqlcommon.TranslateError(err))
	}
	for _, item := range tmpfsRows {
		if component := byId[item.ComponentId]; component != nil {
			component.Tmpfs = append(component.Tmpfs, model.VersionComponentTmpfs{Target: item.Target, SizeBytes: item.SizeBytes, Mode: item.Mode})
		}
	}
	ulimitRows, err := q.VersionComponentUlimitsByComponents(ctx, componentIds)
	if err != nil {
		return nil, fmt.Errorf("load version component ulimits: %w", sqlcommon.TranslateError(err))
	}
	for _, item := range ulimitRows {
		if component := byId[item.ComponentId]; component != nil {
			component.Ulimits = append(component.Ulimits, model.VersionComponentUlimit{Name: item.Name, Soft: item.Soft, Hard: item.Hard})
		}
	}
	deviceRows, err := q.VersionComponentDevicesByComponents(ctx, componentIds)
	if err != nil {
		return nil, fmt.Errorf("load version component devices: %w", sqlcommon.TranslateError(err))
	}
	for _, item := range deviceRows {
		var capabilities []string
		if err := json.Unmarshal([]byte(item.CapabilitiesJson), &capabilities); err != nil || capabilities == nil {
			if err == nil {
				err = fmt.Errorf("must be a JSON array")
			}
			return nil, fmt.Errorf("decode version component device %s: %w", item.ComponentId, err)
		}
		if component := byId[item.ComponentId]; component != nil {
			component.Devices = append(component.Devices, model.VersionComponentDeviceRequest{
				Driver: item.Driver, Count: item.DeviceCount, Capabilities: capabilities,
			})
		}
	}
	return items, nil
}

func insertVersionComponent(ctx context.Context, q *applicationsqlc.Queries, component model.VersionComponent, fallback time.Time) error {
	entrypointJSON, err := commandJSON(component.Entrypoint)
	if err != nil {
		return fmt.Errorf("encode version component entrypoint %s: %w", component.Name, err)
	}
	commandJSON, err := commandJSON(component.Command)
	if err != nil {
		return fmt.Errorf("encode version component command %s: %w", component.Name, err)
	}
	createdAt, updatedAt := component.CreatedAt, component.UpdatedAt
	if createdAt.IsZero() {
		createdAt = fallback
	}
	if updatedAt.IsZero() {
		updatedAt = fallback
	}
	artifactId, artifactName, artifactImageRef, artifactLocalImageSha256, artifactSourceCommitSha := artifactColumns(component)
	groupAddJSON, err := dbmodel.StringListJSON(component.GroupAdd)
	if err != nil {
		return fmt.Errorf("encode version component group_add %s: %w", component.Name, err)
	}
	if err := q.InsertVersionComponent(ctx, applicationsqlc.InsertVersionComponentParams{
		Id: component.Id, VersionId: component.VersionId, Name: component.Name, Image: component.Image,
		ArtifactRegistryId: dbmodel.NullString(component.ArtifactRegistryId), ArtifactId: artifactId,
		ArtifactName: artifactName, ArtifactImageRef: artifactImageRef, ArtifactLocalImageSha256: artifactLocalImageSha256, ArtifactSourceCommitSha: artifactSourceCommitSha, EntrypointJson: entrypointJSON, CommandJson: commandJSON,
		PullPolicy: component.PullPolicy, RestartPolicy: dbmodel.NullString(component.RestartPolicy), ContainerUser: dbmodel.NullString(component.User), GroupAddJson: groupAddJSON,
		CreatedAt: createdAt, UpdatedAt: updatedAt,
	}); err != nil {
		return fmt.Errorf("insert version component %s: %w", component.Name, sqlcommon.TranslateWriteError(err))
	}
	return insertVersionComponentConfig(ctx, q, component)
}

func artifactColumns(component model.VersionComponent) (artifactId, artifactName, artifactImageRef, artifactLocalImageSha256, artifactSourceCommitSha sql.NullString) {
	artifactId = dbmodel.NullString(component.ArtifactId)
	if artifact := component.Artifact; artifact != nil {
		artifactId = sql.NullString{String: artifact.ArtifactId, Valid: artifact.ArtifactId != ""}
		artifactName = sql.NullString{String: artifact.ArtifactName, Valid: artifact.ArtifactName != ""}
		artifactImageRef = sql.NullString{String: artifact.ImageRef, Valid: artifact.ImageRef != ""}
		artifactLocalImageSha256 = sql.NullString{String: artifact.LocalImageSha256, Valid: artifact.LocalImageSha256 != ""}
		artifactSourceCommitSha = sql.NullString{String: artifact.SourceCommitSha, Valid: artifact.SourceCommitSha != ""}
	}
	return artifactId, artifactName, artifactImageRef, artifactLocalImageSha256, artifactSourceCommitSha
}

func insertVersionComponentConfig(ctx context.Context, q *applicationsqlc.Queries, component model.VersionComponent) error {
	for _, insertConfig := range []func(context.Context, *applicationsqlc.Queries, model.VersionComponent) error{
		insertVersionComponentRuntimeConfig,
		insertVersionComponentConnectivityConfig,
		insertVersionComponentAdvancedConfig,
		insertVersionComponentDevicesConfig,
	} {
		if err := insertConfig(ctx, q, component); err != nil {
			return err
		}
	}
	return nil
}

func insertVersionComponentRuntimeConfig(ctx context.Context, q *applicationsqlc.Queries, component model.VersionComponent) error {
	if component.Healthcheck != nil {
		if err := q.InsertVersionComponentHealthcheck(ctx, applicationsqlc.InsertVersionComponentHealthcheckParams{
			ComponentId: component.Id, TestMode: optionalText(component.Healthcheck.TestMode), Test: component.Healthcheck.Test, Interval: dbmodel.NullString(component.Healthcheck.Interval),
			Timeout: dbmodel.NullString(component.Healthcheck.Timeout), Retries: dbmodel.NullInt64FromIntPtr(component.Healthcheck.Retries),
			StartPeriod: dbmodel.NullString(component.Healthcheck.StartPeriod), StartInterval: dbmodel.NullString(component.Healthcheck.StartInterval),
			Disabled: dbmodel.BoolInt(component.Healthcheck.Disabled),
		}); err != nil {
			return fmt.Errorf("insert component healthcheck: %w", sqlcommon.TranslateWriteError(err))
		}
	}
	return nil
}

func insertVersionComponentConnectivityConfig(ctx context.Context, q *applicationsqlc.Queries, component model.VersionComponent) error {
	for _, insertConfig := range []func(context.Context, *applicationsqlc.Queries, model.VersionComponent) error{
		insertVersionComponentEnvConfig,
		insertVersionComponentEndpointsConfig,
		insertVersionComponentMountsConfig,
		insertVersionComponentDependenciesConfig,
	} {
		if err := insertConfig(ctx, q, component); err != nil {
			return err
		}
	}
	return nil
}

func insertVersionComponentEnvConfig(ctx context.Context, q *applicationsqlc.Queries, component model.VersionComponent) error {
	for position, item := range component.Env {
		if err := q.InsertVersionComponentEnv(ctx, applicationsqlc.InsertVersionComponentEnvParams{ComponentId: component.Id, EnvKey: item.Key, Value: item.Value, Position: int64(position)}); err != nil {
			return fmt.Errorf("insert component env: %w", sqlcommon.TranslateWriteError(err))
		}
	}
	return nil
}

func insertVersionComponentEndpointsConfig(ctx context.Context, q *applicationsqlc.Queries, component model.VersionComponent) error {
	for position, item := range component.Endpoints {
		if err := q.InsertVersionComponentEndpoint(ctx, applicationsqlc.InsertVersionComponentEndpointParams{ComponentId: component.Id, Protocol: item.Protocol, ContainerPort: int64(item.ContainerPort), Mode: item.Mode, BindAddress: dbmodel.NullString(item.BindAddress), ListenPort: dbmodel.NullInt64FromIntPtr(item.ListenPort), Entrypoint: dbmodel.NullString(item.Entrypoint), PathPrefix: dbmodel.NullString(item.PathPrefix), Position: int64(position)}); err != nil {
			return fmt.Errorf("insert component endpoint: %w", sqlcommon.TranslateWriteError(err))
		}
	}
	return nil
}

func insertVersionComponentMountsConfig(ctx context.Context, q *applicationsqlc.Queries, component model.VersionComponent) error {
	for position, item := range component.Mounts {
		if err := q.InsertVersionComponentMount(ctx, applicationsqlc.InsertVersionComponentMountParams{
			ComponentId: component.Id, SourceType: item.SourceType, Source: item.Source, Target: item.Target, ReadOnly: dbmodel.BoolInt(item.ReadOnly),
			SourceIsHostPath: dbmodel.BoolInt(item.SourceIsHostPath), Shared: dbmodel.BoolInt(item.Shared), Content: optionalText(item.Content),
			Mode: item.Mode, IgnoreIfExists: dbmodel.BoolInt(item.IgnoreIfExists), Position: int64(position),
		}); err != nil {
			return fmt.Errorf("insert component mount: %w", sqlcommon.TranslateWriteError(err))
		}
	}
	return nil
}

func insertVersionComponentDependenciesConfig(ctx context.Context, q *applicationsqlc.Queries, component model.VersionComponent) error {
	for position, item := range component.Dependencies {
		if err := q.InsertVersionComponentDependency(ctx, applicationsqlc.InsertVersionComponentDependencyParams{ComponentId: component.Id, DependsOnName: item.Name, Condition: item.Condition, Position: int64(position)}); err != nil {
			return fmt.Errorf("insert component dependency: %w", sqlcommon.TranslateWriteError(err))
		}
	}
	return nil
}

func insertVersionComponentAdvancedConfig(ctx context.Context, q *applicationsqlc.Queries, component model.VersionComponent) error {
	if component.Resources != nil {
		if err := q.InsertVersionComponentResource(ctx, applicationsqlc.InsertVersionComponentResourceParams{
			ComponentId: component.Id, LimitCpus: dbmodel.NullString(component.Resources.LimitCPUs), LimitMemory: dbmodel.NullString(component.Resources.LimitMemory),
			ReservationCpus: dbmodel.NullString(component.Resources.ReservationCPUs), ReservationMemory: dbmodel.NullString(component.Resources.ReservationMemory),
		}); err != nil {
			return fmt.Errorf("insert component resources: %w", sqlcommon.TranslateWriteError(err))
		}
	}
	for position, item := range component.Tmpfs {
		if err := q.InsertVersionComponentTmpfs(ctx, applicationsqlc.InsertVersionComponentTmpfsParams{ComponentId: component.Id, Target: item.Target, SizeBytes: item.SizeBytes, Mode: item.Mode, Position: int64(position)}); err != nil {
			return fmt.Errorf("insert component tmpfs: %w", sqlcommon.TranslateWriteError(err))
		}
	}
	for position, item := range component.Ulimits {
		if err := q.InsertVersionComponentUlimit(ctx, applicationsqlc.InsertVersionComponentUlimitParams{ComponentId: component.Id, Name: item.Name, Soft: item.Soft, Hard: item.Hard, Position: int64(position)}); err != nil {
			return fmt.Errorf("insert component ulimit: %w", sqlcommon.TranslateWriteError(err))
		}
	}
	return nil
}

func insertVersionComponentDevicesConfig(ctx context.Context, q *applicationsqlc.Queries, component model.VersionComponent) error {
	for position, item := range component.Devices {
		capabilitiesJSON, err := json.Marshal(item.Capabilities)
		if err != nil {
			return fmt.Errorf("encode component device capabilities: %w", err)
		}
		if err := q.InsertVersionComponentDevice(ctx, applicationsqlc.InsertVersionComponentDeviceParams{
			ComponentId: component.Id, Driver: item.Driver, DeviceCount: item.Count,
			CapabilitiesJson: string(capabilitiesJSON), Position: int64(position),
		}); err != nil {
			return fmt.Errorf("insert component device: %w", sqlcommon.TranslateWriteError(err))
		}
	}
	return nil
}

func deleteVersionComponentRuntimeConfig(ctx context.Context, q *applicationsqlc.Queries, componentId string) error {
	return deleteVersionComponentConfigRows(ctx, componentId, q.DeleteVersionComponentHealthcheck)
}

func commandFromJSON(value string) ([]string, error) {
	var command []string
	if err := json.Unmarshal([]byte(value), &command); err != nil {
		return nil, err
	}
	if command == nil {
		return nil, fmt.Errorf("must be a JSON array")
	}
	return command, nil
}

func commandJSON(command []string) (string, error) {
	if command == nil {
		command = []string{}
	}
	encoded, err := json.Marshal(command)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

func deleteVersionComponentEndpointsConfig(ctx context.Context, q *applicationsqlc.Queries, componentId string) error {
	return deleteVersionComponentConfigRows(ctx, componentId, q.DeleteVersionComponentEndpoints)
}

func deleteVersionComponentEnvConfig(ctx context.Context, q *applicationsqlc.Queries, componentId string) error {
	return deleteVersionComponentConfigRows(ctx, componentId, q.DeleteVersionComponentEnv)
}

func deleteVersionComponentMountsConfig(ctx context.Context, q *applicationsqlc.Queries, componentId string) error {
	return deleteVersionComponentConfigRows(ctx, componentId, q.DeleteVersionComponentMounts)
}

func deleteVersionComponentDependenciesConfig(ctx context.Context, q *applicationsqlc.Queries, componentId string) error {
	return deleteVersionComponentConfigRows(ctx, componentId, q.DeleteVersionComponentDependencies)
}

func deleteVersionComponentAdvancedConfig(ctx context.Context, q *applicationsqlc.Queries, componentId string) error {
	return deleteVersionComponentConfigRows(ctx, componentId,
		q.DeleteVersionComponentResource,
		q.DeleteVersionComponentTmpfs,
		q.DeleteVersionComponentUlimits,
	)
}

func deleteVersionComponentDevicesConfig(ctx context.Context, q *applicationsqlc.Queries, componentId string) error {
	return deleteVersionComponentConfigRows(ctx, componentId, q.DeleteVersionComponentDevices)
}

func deleteVersionComponentConfigRows(ctx context.Context, componentId string, deletes ...func(context.Context, string) error) error {
	for _, deleteConfig := range deletes {
		if err := deleteConfig(ctx, componentId); err != nil {
			return fmt.Errorf("delete component config %s: %w", componentId, sqlcommon.TranslateDeleteError(err))
		}
	}
	return nil
}

func (r Repository) updateComponentSummary(ctx context.Context, q *applicationsqlc.Queries, projectId string, versionId string) error {
	rows, err := q.VersionComponentsByVersion(ctx, applicationsqlc.VersionComponentsByVersionParams{VersionId: versionId, ProjectId: projectScopeId(projectId)})
	if err != nil {
		return fmt.Errorf("list version components for summary %s: %w", versionId, sqlcommon.TranslateError(err))
	}
	components := make([]model.VersionComponent, 0, len(rows))
	for _, row := range rows {
		components = append(components, model.VersionComponent{Name: row.Name, Image: row.Image})
	}
	if err := q.UpdateVersionComponentSummary(ctx, applicationsqlc.UpdateVersionComponentSummaryParams{
		ComponentSummary: model.VersionComponentSummary(components), UpdatedAt: time.Now().UTC(), Id: versionId, ProjectId: projectScopeId(projectId),
	}); err != nil {
		return fmt.Errorf("update version component summary %s: %w", versionId, sqlcommon.TranslateWriteError(err))
	}
	return nil
}

func ptrValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func optionalText(value string) sql.NullString {
	if value == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: value, Valid: true}
}
