package applicationrepo

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	applicationsqlc "github.com/leoninew/pomelo-orbit/internal/gen/sqlc/application"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/dbmodel"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlcommon"
)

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

func optionalText(value string) sql.NullString {
	if value == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: value, Valid: true}
}
