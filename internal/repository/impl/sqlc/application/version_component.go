package applicationrepo

import (
	"context"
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
