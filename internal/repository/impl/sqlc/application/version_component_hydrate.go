package applicationrepo

import (
	"context"
	"encoding/json"
	"fmt"

	applicationsqlc "github.com/leoninew/pomelo-orbit/internal/gen/sqlc/application"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/dbmodel"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlcommon"
)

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

func ptrValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
