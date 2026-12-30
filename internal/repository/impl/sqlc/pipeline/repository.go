package pipelinerepo

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	pipelinesqlc "github.com/leoninew/pomelo-orbit/internal/gen/sqlc/pipeline"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/database/tx"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/dbmodel"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlcommon"
)

var _ repository.PipelineStore = Repository{}

type Repository struct{ db *sql.DB }

func NewRepository(db *sql.DB) Repository { return Repository{db: db} }

func (r Repository) q(ctx context.Context) *pipelinesqlc.Queries {
	return dbmodel.Queries(ctx, r.db, func(dbtx tx.DbTX) *pipelinesqlc.Queries { return pipelinesqlc.New(dbtx) })
}

func (r Repository) Pipeline(ctx context.Context, projectId string, id string) (model.Pipeline, error) {
	item, err := r.q(ctx).PipelineById(ctx, pipelinesqlc.PipelineByIdParams{Id: id, ProjectId: nullString(&projectId)})
	return pipelineModel(item), sqlcommon.TranslateError(err)
}

func (r Repository) PipelineByName(ctx context.Context, projectId, kind, name string) (model.Pipeline, error) {
	item, err := r.q(ctx).PipelineByName(ctx, pipelinesqlc.PipelineByNameParams{ProjectId: nullString(&projectId), Kind: kind, Name: name})
	return pipelineModel(item), sqlcommon.TranslateError(err)
}

func (r Repository) ListPipelines(ctx context.Context, projectId, kind string, page, perPage int, search string) (repository.Page[model.Pipeline], error) {
	page, perPage = repository.NormalizePage(page, perPage)
	rawSearch, pattern := dbmodel.SearchPattern(search)
	searchPattern := sql.NullString{String: pattern, Valid: rawSearch != ""}
	kindValue := sql.NullString{String: kind, Valid: kind != ""}
	projectIdArg := sql.NullString{String: projectId, Valid: true}
	count, err := r.q(ctx).CountPipelines(ctx, pipelinesqlc.CountPipelinesParams{ProjectId: projectIdArg, Kind: kindValue, SearchPattern: searchPattern})
	if err != nil {
		return repository.Page[model.Pipeline]{}, sqlcommon.TranslateError(err)
	}
	offset, ok := dbmodel.BoundedPageOffset(page, perPage, count)
	if !ok {
		return repository.Page[model.Pipeline]{Items: []model.Pipeline{}, Total: int(count), Page: page, PerPage: perPage}, nil
	}
	args := pipelinesqlc.ListPipelinesParams{ProjectId: projectIdArg, Kind: kindValue, SearchPattern: searchPattern, Limit: int32(perPage), Offset: offset}
	rows, err := r.q(ctx).ListPipelines(ctx, args)
	if err != nil {
		return repository.Page[model.Pipeline]{}, sqlcommon.TranslateError(err)
	}
	items := make([]model.Pipeline, 0, len(rows))
	for _, item := range rows {
		items = append(items, pipelineModel(item))
	}
	return repository.Page[model.Pipeline]{Items: items, Total: int(count), Page: page, PerPage: perPage}, nil
}

func (r Repository) CreatePipeline(ctx context.Context, item model.Pipeline) error {
	return sqlcommon.TranslateWriteError(r.q(ctx).CreatePipeline(ctx, pipelineParams(item)))
}

func (r Repository) UpdatePipeline(ctx context.Context, projectId string, item model.Pipeline) error {
	return sqlcommon.TranslateWriteError(r.q(ctx).UpdatePipeline(ctx, pipelinesqlc.UpdatePipelineParams{
		Name: item.Name, Description: item.Description, VariableDeclarations: item.VariableDeclarations,
		Version: int64(item.Version), ApplicationId: nullString(item.ApplicationId), ApplicationName: nullString(item.ApplicationName),
		VersionForkStrategy: nullString(item.VersionForkStrategy), FixedVersionId: nullString(item.FixedVersionId),
		FixedVersionLabel: nullString(item.FixedVersionLabel), UpdatedAt: time.Now().UTC(),
		Id: item.Id, ProjectId: nullString(&projectId),
	}))
}

func (r Repository) DeletePipeline(ctx context.Context, projectId string, id string) error {
	return sqlcommon.TranslateDeleteError(r.q(ctx).DeletePipeline(ctx, pipelinesqlc.DeletePipelineParams{Id: id, ProjectId: nullString(&projectId)}))
}

func (r Repository) LockApplicationPipeline(ctx context.Context, projectId string, id string) error {
	rows, err := r.q(ctx).LockApplicationPipeline(ctx, pipelinesqlc.LockApplicationPipelineParams{Id: id, ProjectId: nullString(&projectId)})
	if err != nil {
		return sqlcommon.TranslateError(err)
	}
	if rows == 0 {
		return repository.ErrNotFound
	}
	return nil
}

func (r Repository) ListPipelineStageTemplates(ctx context.Context, page, perPage int, search string) (repository.Page[model.PipelineStageTemplate], error) {
	page, perPage = repository.NormalizePage(page, perPage)
	rawSearch, pattern := dbmodel.SearchPattern(search)
	searchPattern := sql.NullString{String: pattern, Valid: rawSearch != ""}
	count, err := r.q(ctx).CountPipelineStageTemplates(ctx, pipelinesqlc.CountPipelineStageTemplatesParams{SearchPattern: searchPattern})
	if err != nil {
		return repository.Page[model.PipelineStageTemplate]{}, sqlcommon.TranslateError(err)
	}
	offset, ok := dbmodel.BoundedPageOffset(page, perPage, count)
	if !ok {
		return repository.Page[model.PipelineStageTemplate]{Items: []model.PipelineStageTemplate{}, Total: int(count), Page: page, PerPage: perPage}, nil
	}
	args := pipelinesqlc.ListPipelineStageTemplatesParams{SearchPattern: searchPattern, Limit: int32(perPage), Offset: offset}
	rows, err := r.q(ctx).ListPipelineStageTemplates(ctx, args)
	if err != nil {
		return repository.Page[model.PipelineStageTemplate]{}, sqlcommon.TranslateError(err)
	}
	items := make([]model.PipelineStageTemplate, 0, len(rows))
	for _, row := range rows {
		items = append(items, stageTemplateModel(row))
	}
	return repository.Page[model.PipelineStageTemplate]{Items: items, Total: int(count), Page: page, PerPage: perPage}, nil
}

func (r Repository) PipelineStageTemplate(ctx context.Context, id string) (model.PipelineStageTemplate, error) {
	row, err := r.q(ctx).PipelineStageTemplateById(ctx, id)
	return stageTemplateModel(row), sqlcommon.TranslateError(err)
}

func (r Repository) PipelineStageTemplatesByIds(ctx context.Context, ids []string) (map[string]model.PipelineStageTemplate, error) {
	uniqueIds := dbmodel.UniqueIds(ids)
	result := make(map[string]model.PipelineStageTemplate, len(uniqueIds))
	if len(uniqueIds) == 0 {
		return result, nil
	}
	rows, err := r.q(ctx).PipelineStageTemplatesByIds(ctx, uniqueIds)
	if err != nil {
		return nil, sqlcommon.TranslateError(err)
	}
	for _, row := range rows {
		item := stageTemplateModel(row)
		result[item.Id] = item
	}
	return result, nil
}

func (r Repository) PipelineStageTemplateByName(ctx context.Context, name string) (model.PipelineStageTemplate, error) {
	row, err := r.q(ctx).PipelineStageTemplateByName(ctx, name)
	return stageTemplateModel(row), sqlcommon.TranslateError(err)
}

func (r Repository) CreatePipelineStageTemplate(ctx context.Context, item model.PipelineStageTemplate) error {
	return sqlcommon.TranslateWriteError(r.q(ctx).InsertPipelineStageTemplate(ctx, stageTemplateParams(item)))
}

func (r Repository) UpdatePipelineStageTemplate(ctx context.Context, item model.PipelineStageTemplate) error {
	return sqlcommon.TranslateWriteError(r.q(ctx).UpdatePipelineStageTemplate(ctx, pipelinesqlc.UpdatePipelineStageTemplateParams{
		Name: item.Name, Image: item.Image, Script: item.Script, Description: item.Description,
		Version: int64(item.Version), Artifacts: item.Artifacts, UpdatedAt: time.Now().UTC(), Id: item.Id,
	}))
}

func (r Repository) DeletePipelineStageTemplate(ctx context.Context, id string) error {
	return sqlcommon.TranslateDeleteError(r.q(ctx).DeletePipelineStageTemplate(ctx, id))
}

func (r Repository) PipelineStageNodes(ctx context.Context, projectId string, pipelineId string) ([]model.PipelineStageNode, error) {
	rows, err := r.q(ctx).PipelineStageNodes(ctx, pipelinesqlc.PipelineStageNodesParams{
		PipelineId: pipelineId,
		ProjectId:  nullString(&projectId),
	})
	if err != nil {
		return nil, sqlcommon.TranslateError(err)
	}
	result := make([]model.PipelineStageNode, 0, len(rows))
	for _, row := range rows {
		result = append(result, stageNodeModel(row))
	}
	return result, nil
}

func (r Repository) PipelineStageNodesByPipelineIds(ctx context.Context, projectId string, pipelineIds []string) (map[string][]model.PipelineStageNode, error) {
	uniqueIds := dbmodel.UniqueIds(pipelineIds)
	result := make(map[string][]model.PipelineStageNode, len(uniqueIds))
	if len(uniqueIds) == 0 {
		return result, nil
	}
	rows, err := r.q(ctx).PipelineStageNodesByPipelineIds(ctx, pipelinesqlc.PipelineStageNodesByPipelineIdsParams{
		PipelineIds: uniqueIds,
		ProjectId:   nullString(&projectId),
	})
	if err != nil {
		return nil, sqlcommon.TranslateError(err)
	}
	for _, row := range rows {
		node := stageNodeModel(row)
		result[node.PipelineId] = append(result[node.PipelineId], node)
	}
	return result, nil
}

func (r Repository) CreatePipelineWithStageNodes(ctx context.Context, pipeline model.Pipeline, nodes []model.PipelineStageNode) error {
	return tx.RunInTx(ctx, r.db, func(txCtx context.Context) error {
		if err := r.CreatePipeline(txCtx, pipeline); err != nil {
			return err
		}
		for _, node := range nodes {
			if err := r.insertStageNode(txCtx, node); err != nil {
				return err
			}
		}
		return nil
	})
}

func (r Repository) UpdatePipelineWithStageNodes(ctx context.Context, projectId string, pipeline model.Pipeline, nodes []model.PipelineStageNode) error {
	return tx.RunInTx(ctx, r.db, func(txCtx context.Context) error {
		if err := r.UpdatePipeline(txCtx, projectId, pipeline); err != nil {
			return err
		}
		q := r.q(txCtx)
		if err := sqlcommon.TranslateDeleteError(q.DeletePipelineStageNodes(txCtx, pipelinesqlc.DeletePipelineStageNodesParams{
			PipelineId: pipeline.Id,
			ProjectId:  nullString(&projectId),
		})); err != nil {
			return err
		}
		for _, node := range nodes {
			if err := r.insertStageNode(txCtx, node); err != nil {
				return err
			}
		}
		return nil
	})
}

func (r Repository) UpdateApplicationPipelineWithStageNodesIfVersion(ctx context.Context, projectId string, pipeline model.Pipeline, nodes []model.PipelineStageNode, expectedVersion int) error {
	return tx.RunInTx(ctx, r.db, func(txCtx context.Context) error {
		q := r.q(txCtx)
		rows, err := q.UpdateApplicationPipelineIfVersion(txCtx, pipelinesqlc.UpdateApplicationPipelineIfVersionParams{
			SourceTemplateName: nullString(pipeline.SourceTemplateName), SourceTemplateVersion: nullInt(pipeline.SourceTemplateVersion),
			Name: pipeline.Name, Description: pipeline.Description, VariableDeclarations: pipeline.VariableDeclarations, Version: int64(pipeline.Version),
			ApplicationId: nullString(pipeline.ApplicationId), ApplicationName: nullString(pipeline.ApplicationName), VersionForkStrategy: nullString(pipeline.VersionForkStrategy),
			FixedVersionId: nullString(pipeline.FixedVersionId), FixedVersionLabel: nullString(pipeline.FixedVersionLabel), UpdatedAt: time.Now().UTC(),
			Id: pipeline.Id, ProjectId: nullString(&projectId), ExpectedVersion: int64(expectedVersion),
		})
		if err != nil {
			return sqlcommon.TranslateWriteError(err)
		}
		if rows != 1 {
			return repository.ErrStateConflict
		}
		if err := sqlcommon.TranslateDeleteError(q.DeletePipelineStageNodes(txCtx, pipelinesqlc.DeletePipelineStageNodesParams{
			PipelineId: pipeline.Id,
			ProjectId:  nullString(&projectId),
		})); err != nil {
			return err
		}
		for _, node := range nodes {
			if err := r.insertStageNode(txCtx, node); err != nil {
				return err
			}
		}
		return nil
	})
}

func (r Repository) insertStageNode(ctx context.Context, node model.PipelineStageNode) error {
	queries := r.q(ctx)
	if err := queries.InsertPipelineStageNode(ctx, stageNodeParams(node)); err != nil {
		return sqlcommon.TranslateWriteError(err)
	}
	if node.Artifacts == "" || node.Artifacts == "[]" {
		return nil
	}
	var artifacts []model.ArtifactConfig
	if err := json.Unmarshal([]byte(node.Artifacts), &artifacts); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, artifact := range artifacts {
		if artifact.RegistryId == nil || seen[*artifact.RegistryId] {
			continue
		}
		seen[*artifact.RegistryId] = true
		if err := queries.InsertStageRegistry(ctx, pipelinesqlc.InsertStageRegistryParams{StageId: node.Id, RegistryId: *artifact.RegistryId}); err != nil {
			return sqlcommon.TranslateWriteError(err)
		}
	}
	return nil
}

func (r Repository) LatestPipelineSnapshot(ctx context.Context, projectId string, pipelineId string) (model.PipelineSnapshot, error) {
	item, err := r.q(ctx).LatestPipelineSnapshot(ctx, pipelinesqlc.LatestPipelineSnapshotParams{PipelineId: pipelineId, ProjectId: nullString(&projectId)})
	return snapshotModel(item), sqlcommon.TranslateError(err)
}

func (r Repository) PipelineSnapshotAtVersion(ctx context.Context, projectId string, pipelineId string, pipelineVersion int) (model.PipelineSnapshot, error) {
	item, err := r.q(ctx).PipelineSnapshotAtVersion(ctx, pipelinesqlc.PipelineSnapshotAtVersionParams{PipelineId: pipelineId, PipelineVersion: int64(pipelineVersion), ProjectId: nullString(&projectId)})
	return snapshotModel(item), sqlcommon.TranslateError(err)
}

func (r Repository) PipelineSnapshotsByVersions(ctx context.Context, projectId string, keys []repository.PipelineSnapshotVersionKey) (map[repository.PipelineSnapshotVersionKey]model.PipelineSnapshot, error) {
	wanted := make(map[repository.PipelineSnapshotVersionKey]struct{}, len(keys))
	pipelineIds := make([]string, 0, len(keys))
	seenPipeline := make(map[string]struct{}, len(keys))
	versions := make([]int64, 0, len(keys))
	seenVersion := make(map[int64]struct{}, len(keys))
	for _, key := range keys {
		if key.PipelineId == "" || key.PipelineVersion <= 0 {
			continue
		}
		if _, exists := wanted[key]; exists {
			continue
		}
		wanted[key] = struct{}{}
		if _, exists := seenPipeline[key.PipelineId]; !exists {
			seenPipeline[key.PipelineId] = struct{}{}
			pipelineIds = append(pipelineIds, key.PipelineId)
		}
		version := int64(key.PipelineVersion)
		if _, exists := seenVersion[version]; !exists {
			seenVersion[version] = struct{}{}
			versions = append(versions, version)
		}
	}
	result := make(map[repository.PipelineSnapshotVersionKey]model.PipelineSnapshot, len(wanted))
	if len(wanted) == 0 {
		return result, nil
	}
	rows, err := r.q(ctx).PipelineSnapshotsByPipelineAndVersions(ctx, pipelinesqlc.PipelineSnapshotsByPipelineAndVersionsParams{
		PipelineIds:      pipelineIds,
		PipelineVersions: versions,
		ProjectId:        nullString(&projectId),
	})
	if err != nil {
		return nil, sqlcommon.TranslateError(err)
	}
	for _, row := range rows {
		snap := snapshotModel(row)
		key := repository.PipelineSnapshotVersionKey{PipelineId: snap.PipelineId, PipelineVersion: snap.PipelineVersion}
		if _, ok := wanted[key]; ok {
			result[key] = snap
		}
	}
	return result, nil
}

func (r Repository) PipelineSnapshot(ctx context.Context, projectId string, id string) (model.PipelineSnapshot, error) {
	item, err := r.q(ctx).PipelineSnapshotById(ctx, pipelinesqlc.PipelineSnapshotByIdParams{Id: id, ProjectId: nullString(&projectId)})
	return snapshotModel(item), sqlcommon.TranslateError(err)
}

func (r Repository) CreatePipelineSnapshot(ctx context.Context, item model.PipelineSnapshot) error {
	return sqlcommon.TranslateWriteError(r.q(ctx).InsertPipelineSnapshot(ctx, pipelinesqlc.InsertPipelineSnapshotParams{
		Id: item.Id, ProjectId: nullString(item.ProjectId), PipelineId: item.PipelineId, PipelineName: item.PipelineName,
		PipelineVersion: int64(item.PipelineVersion), SourcePipelineId: item.SourcePipelineId, SourceTemplateName: item.SourceTemplateName,
		SourceTemplateVersion: int64(item.SourceTemplateVersion), ApplicationId: nullString(item.ApplicationId),
		ApplicationName: nullString(item.ApplicationName), RepositoryId: item.RepositoryId, RepositoryName: item.RepositoryName,
		VersionForkStrategy: nullString(item.VersionForkStrategy), FixedVersionId: nullString(item.FixedVersionId),
		FixedVersionLabel: nullString(item.FixedVersionLabel), StagesSnapshot: item.StagesSnapshot,
		VariablesSnapshot: item.VariablesSnapshot, CreatedAt: dbmodel.NormalizeUTC(item.CreatedAt, time.Now().UTC()),
	}))
}

func (r Repository) HasCDConfigurationReferences(ctx context.Context, projectId string) (bool, error) {
	count, err := r.q(ctx).CountCDConfigurationReferences(ctx, pipelinesqlc.CountCDConfigurationReferencesParams{ProjectId: nullString(&projectId)})
	return count > 0, sqlcommon.TranslateError(err)
}

func pipelineParams(item model.Pipeline) pipelinesqlc.CreatePipelineParams {
	return pipelinesqlc.CreatePipelineParams{
		Id: item.Id, ProjectId: nullString(item.ProjectId), Kind: item.Kind, SourcePipelineId: nullString(item.SourcePipelineId),
		SourceTemplateName: nullString(item.SourceTemplateName), SourceTemplateVersion: nullInt(item.SourceTemplateVersion),
		ApplicationId: nullString(item.ApplicationId), ApplicationName: nullString(item.ApplicationName),
		RepositoryId: nullString(item.RepositoryId), RepositoryName: nullString(item.RepositoryName),
		VersionForkStrategy: nullString(item.VersionForkStrategy), FixedVersionId: nullString(item.FixedVersionId),
		FixedVersionLabel: nullString(item.FixedVersionLabel), Name: item.Name, Description: item.Description,
		VariableDeclarations: item.VariableDeclarations, Version: int64(item.Version),
		CreatedAt: dbmodel.NormalizeUTC(item.CreatedAt, time.Now().UTC()), UpdatedAt: dbmodel.NormalizeUTC(item.UpdatedAt, time.Now().UTC()),
	}
}

func stageTemplateParams(item model.PipelineStageTemplate) pipelinesqlc.InsertPipelineStageTemplateParams {
	return pipelinesqlc.InsertPipelineStageTemplateParams{
		Id: item.Id, Name: item.Name, Image: item.Image, Script: item.Script, Description: item.Description,
		Version: int64(item.Version), Artifacts: item.Artifacts,
		CreatedAt: dbmodel.NormalizeUTC(item.CreatedAt, time.Now().UTC()), UpdatedAt: dbmodel.NormalizeUTC(item.UpdatedAt, time.Now().UTC()),
	}
}

func stageNodeParams(item model.PipelineStageNode) pipelinesqlc.InsertPipelineStageNodeParams {
	return pipelinesqlc.InsertPipelineStageNodeParams{
		Id: item.Id, PipelineId: item.PipelineId,
		SourceTemplateStageId: nullString(item.SourceTemplateStageId), SourceTemplateStageName: nullString(item.SourceTemplateStageName),
		SourceTemplateStageVersion: nullInt(item.SourceTemplateStageVersion), SourceTemplateStageDescription: nullString(item.SourceTemplateStageDescription),
		Name: item.Name, Image: item.Image, Script: item.Script, Description: item.Description,
		Artifacts: item.Artifacts, DependsOn: item.DependsOn, SortOrder: int64(item.SortOrder),
		CreatedAt: dbmodel.NormalizeUTC(item.CreatedAt, time.Now().UTC()), UpdatedAt: dbmodel.NormalizeUTC(item.UpdatedAt, time.Now().UTC()),
	}
}

func pipelineModel(item pipelinesqlc.Pipeline) model.Pipeline {
	result := model.Pipeline{
		Id: item.Id, ProjectId: dbmodel.StringPtr(item.ProjectId), Kind: item.Kind, SourcePipelineId: dbmodel.StringPtr(item.SourcePipelineId),
		SourceTemplateName: dbmodel.StringPtr(item.SourceTemplateName), ApplicationId: dbmodel.StringPtr(item.ApplicationId),
		ApplicationName: dbmodel.StringPtr(item.ApplicationName), RepositoryId: dbmodel.StringPtr(item.RepositoryId),
		RepositoryName: dbmodel.StringPtr(item.RepositoryName), VersionForkStrategy: dbmodel.StringPtr(item.VersionForkStrategy),
		FixedVersionId: dbmodel.StringPtr(item.FixedVersionId), FixedVersionLabel: dbmodel.StringPtr(item.FixedVersionLabel),
		Name: item.Name, Description: item.Description, VariableDeclarations: item.VariableDeclarations,
		Version: int(item.Version), CreatedAt: item.CreatedAt, UpdatedAt: item.UpdatedAt,
	}
	if item.SourceTemplateVersion.Valid {
		value := int(item.SourceTemplateVersion.Int64)
		result.SourceTemplateVersion = &value
	}
	return result
}

func stageTemplateModel(item pipelinesqlc.PipelineStageTemplate) model.PipelineStageTemplate {
	return model.PipelineStageTemplate{
		Id:          item.Id,
		Name:        item.Name,
		Image:       item.Image,
		Script:      item.Script,
		Description: item.Description,
		Version:     int(item.Version),
		Artifacts:   item.Artifacts,
		CreatedAt:   item.CreatedAt,
		UpdatedAt:   item.UpdatedAt,
	}
}

func stageNodeModel(item pipelinesqlc.PipelineStageNode) model.PipelineStageNode {
	return model.PipelineStageNode{
		Id:                             item.Id,
		PipelineId:                     item.PipelineId,
		SourceTemplateStageId:          dbmodel.StringPtr(item.SourceTemplateStageId),
		SourceTemplateStageName:        dbmodel.StringPtr(item.SourceTemplateStageName),
		SourceTemplateStageVersion:     dbmodel.IntPtrFromNullInt64(item.SourceTemplateStageVersion),
		SourceTemplateStageDescription: dbmodel.StringPtr(item.SourceTemplateStageDescription),
		Name:                           item.Name,
		Image:                          item.Image,
		Script:                         item.Script,
		Description:                    item.Description,
		Artifacts:                      item.Artifacts,
		DependsOn:                      item.DependsOn,
		SortOrder:                      int(item.SortOrder),
		CreatedAt:                      item.CreatedAt,
		UpdatedAt:                      item.UpdatedAt,
	}
}

func snapshotModel(item pipelinesqlc.PipelineSnapshot) model.PipelineSnapshot {
	return model.PipelineSnapshot{
		Id: item.Id, ProjectId: dbmodel.StringPtr(item.ProjectId), PipelineId: item.PipelineId, PipelineName: item.PipelineName,
		PipelineVersion: int(item.PipelineVersion), SourcePipelineId: item.SourcePipelineId, SourceTemplateName: item.SourceTemplateName,
		SourceTemplateVersion: int(item.SourceTemplateVersion), ApplicationId: dbmodel.StringPtr(item.ApplicationId),
		ApplicationName: dbmodel.StringPtr(item.ApplicationName), RepositoryId: item.RepositoryId, RepositoryName: item.RepositoryName,
		VersionForkStrategy: dbmodel.StringPtr(item.VersionForkStrategy), FixedVersionId: dbmodel.StringPtr(item.FixedVersionId),
		FixedVersionLabel: dbmodel.StringPtr(item.FixedVersionLabel), StagesSnapshot: item.StagesSnapshot,
		VariablesSnapshot: item.VariablesSnapshot, CreatedAt: item.CreatedAt,
	}
}

func nullString(value *string) sql.NullString {
	if value == nil || *value == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: *value, Valid: true}
}

func nullInt(value *int) sql.NullInt64 {
	if value == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: int64(*value), Valid: true}
}
