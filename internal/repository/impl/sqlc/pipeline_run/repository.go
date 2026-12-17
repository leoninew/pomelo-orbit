package pipelinerunrepo

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"time"

	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	pipelinerunsqlc "github.com/leoninew/pomelo-orbit/internal/gen/sqlc/pipeline_run"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/database/tx"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/dbmodel"
	"github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlcommon"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

var _ repository.PipelineRunStore = Repository{}

type Repository struct{ db *sql.DB }

func NewRepository(db *sql.DB) Repository { return Repository{db: db} }
func (r Repository) q(ctx context.Context) *pipelinerunsqlc.Queries {
	return dbmodel.Queries(ctx, r.db, func(dbtx tx.DbTX) *pipelinerunsqlc.Queries { return pipelinerunsqlc.New(dbtx) })
}

func (r Repository) ListPipelineRuns(ctx context.Context, projectId, repositoryId, pipelineId string, from, to *time.Time, search string, page, perPage int) (repository.Page[model.PipelineRun], error) {
	page, perPage = repository.NormalizePage(page, perPage)
	rawSearch, pattern := dbmodel.LowerSearchPattern(search)
	searchPattern := sql.NullString{String: pattern, Valid: rawSearch != ""}
	projectIdArg := requiredArgument(projectId)
	repositoryIdArg := nullableArgument(repositoryId)
	pipelineIdArg := nullableArgument(pipelineId)
	fromArg := dbmodel.NullTime(from)
	toArg := dbmodel.NullTime(to)
	count, err := r.q(ctx).CountPipelineRuns(ctx, pipelinerunsqlc.CountPipelineRunsParams{
		ProjectId:     projectIdArg,
		RepositoryId:  repositoryIdArg,
		PipelineId:    pipelineIdArg,
		FromAt:        fromArg,
		ToAt:          toArg,
		SearchPattern: searchPattern,
	})
	if err != nil {
		return repository.Page[model.PipelineRun]{}, translate(err)
	}
	if count == 0 || int64(page-1) > math.MaxInt32/int64(perPage) {
		return repository.Page[model.PipelineRun]{Items: []model.PipelineRun{}, Total: int(count), Page: page, PerPage: perPage}, nil
	}
	offset := int32((page - 1) * perPage)
	if int64(offset) >= count {
		return repository.Page[model.PipelineRun]{Items: []model.PipelineRun{}, Total: int(count), Page: page, PerPage: perPage}, nil
	}
	rows, err := r.q(ctx).ListPipelineRuns(ctx, pipelinerunsqlc.ListPipelineRunsParams{
		ProjectId:     projectIdArg,
		RepositoryId:  repositoryIdArg,
		PipelineId:    pipelineIdArg,
		FromAt:        fromArg,
		ToAt:          toArg,
		SearchPattern: searchPattern,
		Limit:         int32(perPage),
		Offset:        offset,
	})
	if err != nil {
		return repository.Page[model.PipelineRun]{}, translate(err)
	}
	items := make([]model.PipelineRun, 0, len(rows))
	for _, row := range rows {
		run, err := pipelineRunModel(row.PipelineRun, row.Targets)
		if err != nil {
			return repository.Page[model.PipelineRun]{}, err
		}
		items = append(items, run)
	}
	return repository.Page[model.PipelineRun]{Items: items, Total: int(count), Page: page, PerPage: perPage}, nil
}

func (r Repository) PipelineRun(ctx context.Context, projectId string, id string) (model.PipelineRun, error) {
	item, err := r.q(ctx).PipelineRunById(ctx, pipelinerunsqlc.PipelineRunByIdParams{Id: id, ProjectId: requiredArgument(projectId)})
	if err != nil {
		return model.PipelineRun{}, translate(err)
	}
	return pipelineRunModel(item.PipelineRun, item.Targets)
}

func (r Repository) DeletePipelineRun(ctx context.Context, projectId, id string) error {
	return tx.RunInTx(ctx, r.db, func(ctx context.Context) error {
		q := r.q(ctx)
		projectIdArg := requiredArgument(projectId)
		deleteParams := pipelinerunsqlc.DeletePipelineRunOutputsParams{PipelineRunId: id, ProjectId: projectIdArg}
		if err := q.DeletePipelineRunOutputs(ctx, deleteParams); err != nil {
			return translateDeleteError(err)
		}
		if err := q.DeletePipelineStageRuns(ctx, pipelinerunsqlc.DeletePipelineStageRunsParams(deleteParams)); err != nil {
			return translateDeleteError(err)
		}
		if err := q.DeletePipelineRunVersionBinding(ctx, pipelinerunsqlc.DeletePipelineRunVersionBindingParams(deleteParams)); err != nil {
			return translateDeleteError(err)
		}
		return translateDeleteError(q.DeletePipelineRun(ctx, pipelinerunsqlc.DeletePipelineRunParams{Id: id, ProjectId: projectIdArg}))
	})
}

func (r Repository) ListPipelineStageRuns(ctx context.Context, projectId, runId string) ([]model.PipelineStageRun, error) {
	rows, err := r.q(ctx).ListPipelineStageRuns(ctx, pipelinerunsqlc.ListPipelineStageRunsParams{PipelineRunId: runId, ProjectId: requiredArgument(projectId)})
	if err != nil {
		return nil, translate(err)
	}
	items := make([]model.PipelineStageRun, 0, len(rows))
	for _, row := range rows {
		items = append(items, pipelineStageRunModel(row))
	}
	return items, nil
}

func (r Repository) PipelineStageRun(ctx context.Context, projectId, id string) (model.PipelineStageRun, error) {
	item, err := r.q(ctx).PipelineStageRunById(ctx, pipelinerunsqlc.PipelineStageRunByIdParams{Id: id, ProjectId: requiredArgument(projectId)})
	return pipelineStageRunModel(item), translate(err)
}

func (r Repository) ListPipelineRunOutputsByRun(ctx context.Context, projectId string, runId string) ([]model.PipelineRunOutput, error) {
	rows, err := r.q(ctx).ListPipelineRunOutputsByRun(ctx, pipelinerunsqlc.ListPipelineRunOutputsByRunParams{
		PipelineRunId: runId,
		ProjectId:     requiredArgument(projectId),
	})
	if err != nil {
		return nil, translate(err)
	}
	items := make([]model.PipelineRunOutput, 0, len(rows))
	for _, row := range rows {
		items = append(items, pipelineRunOutputModel(row))
	}
	return items, nil
}

func (r Repository) CreatePipelineRun(ctx context.Context, run model.PipelineRun, binding *model.PipelineRunVersionBinding, stageRuns []model.PipelineStageRun) error {
	return tx.RunInTx(ctx, r.db, func(ctx context.Context) error {
		q := r.q(ctx)
		if err := q.InsertPipelineRun(ctx, pipelineRunParams(run)); err != nil {
			return translateWriteError(err)
		}
		if len(run.ArchiveTargets) > 0 {
			data, err := json.Marshal(run.ArchiveTargets)
			if err != nil {
				return err
			}
			if err := q.InsertRunArchive(ctx, pipelinerunsqlc.InsertRunArchiveParams{PipelineRunId: run.Id, Targets: string(data)}); err != nil {
				return translateWriteError(err)
			}
		}
		for _, stageRun := range stageRuns {
			if err := q.InsertPipelineStageRun(ctx, pipelineStageRunParams(stageRun)); err != nil {
				return translateWriteError(err)
			}
		}
		if binding == nil {
			return nil
		}
		return translateWriteError(q.InsertPipelineRunVersionBinding(ctx, pipelinerunsqlc.InsertPipelineRunVersionBindingParams{
			PipelineRunId:         run.Id,
			ApplicationId:         binding.ApplicationId,
			ApplicationName:       binding.ApplicationName,
			SourceVersionId:       binding.SourceVersionId,
			SourceVersionLabel:    binding.SourceVersionLabel,
			GeneratedVersionId:    nullString(binding.GeneratedVersionId),
			GeneratedVersionLabel: nullString(binding.GeneratedVersionLabel),
		}))
	})
}

func (r Repository) RepositoryHasActivePipelineRun(ctx context.Context, projectId, repositoryId string) (bool, error) {
	count, err := r.q(ctx).CountActivePipelineRunsByRepository(ctx, pipelinerunsqlc.CountActivePipelineRunsByRepositoryParams{ProjectId: requiredArgument(projectId), RepositoryId: repositoryId, WaitingStatus: status.WorkStatusWaitingToRun, RunningStatus: status.WorkStatusRunning})
	return count > 0, translate(err)
}

func (r Repository) PipelineHasActiveRun(ctx context.Context, projectId, pipelineId string) (bool, error) {
	count, err := r.q(ctx).CountActivePipelineRunsByPipeline(ctx, pipelinerunsqlc.CountActivePipelineRunsByPipelineParams{
		ProjectId: requiredArgument(projectId), PipelineId: pipelineId,
		WaitingStatus: status.WorkStatusWaitingToRun, RunningStatus: status.WorkStatusRunning,
	})
	return count > 0, translate(err)
}

func (r Repository) HasCDConfigurationReferences(ctx context.Context, projectId string) (bool, error) {
	count, err := r.q(ctx).CountCDConfigurationReferences(ctx, requiredArgument(projectId))
	return count > 0, translate(err)
}

func (r Repository) PipelineRunVersionBinding(ctx context.Context, projectId, runId string) (model.PipelineRunVersionBinding, error) {
	item, err := r.q(ctx).PipelineRunVersionBindingByRunId(ctx, pipelinerunsqlc.PipelineRunVersionBindingByRunIdParams{PipelineRunId: runId, ProjectId: requiredArgument(projectId)})
	return pipelineRunVersionBindingModel(item), translate(err)
}

func (r Repository) CancelPipelineRun(ctx context.Context, projectId, id string) (bool, error) {
	var canceled bool
	err := tx.RunInTx(ctx, r.db, func(ctx context.Context) error {
		q := r.q(ctx)
		now := time.Now().UTC()
		projectIdArg := requiredArgument(projectId)
		rows, err := q.CancelPipelineRun(ctx, pipelinerunsqlc.CancelPipelineRunParams{Status: status.WorkStatusCanceled, FinishedAt: sql.NullTime{Time: now, Valid: true}, ErrorMessage: sql.NullString{String: "Cancelled by user", Valid: true}, Id: id, ProjectId: projectIdArg, WaitingStatus: status.WorkStatusWaitingToRun, RunningStatus: status.WorkStatusRunning})
		if err != nil {
			return translateWriteError(err)
		}
		if rows == 0 {
			return nil
		}
		canceled = true
		_, err = q.CancelRunningPipelineStageRuns(ctx, pipelinerunsqlc.CancelRunningPipelineStageRunsParams{Status: status.WorkStatusCanceled, FinishedAt: sql.NullTime{Time: now, Valid: true}, ErrorMessage: sql.NullString{String: "Cancelled by user", Valid: true}, PipelineRunId: id, ExpectedStatus: status.WorkStatusRunning, ProjectId: projectIdArg})
		return translateWriteError(err)
	})
	return canceled, err
}

func (r Repository) BeginPipelineRun(ctx context.Context, projectId, id string) (bool, error) {
	rows, err := r.q(ctx).BeginPipelineRun(ctx, pipelinerunsqlc.BeginPipelineRunParams{Status: status.WorkStatusRunning, StartedAt: sql.NullTime{Time: time.Now().UTC(), Valid: true}, Id: id, ProjectId: requiredArgument(projectId), ExpectedStatus: status.WorkStatusWaitingToRun})
	return rows == 1, translateWriteError(err)
}

func (r Repository) CompletePipelineRun(ctx context.Context, projectId, id, statusValue, message string) (bool, error) {
	var completed bool
	err := tx.RunInTx(ctx, r.db, func(ctx context.Context) error {
		q := r.q(ctx)
		finished := time.Now().UTC()
		projectIdArg := requiredArgument(projectId)
		errorMessage := optionalText(message)
		rows, err := q.CompletePipelineRun(ctx, pipelinerunsqlc.CompletePipelineRunParams{Status: statusValue, ErrorMessage: errorMessage, FinishedAt: sql.NullTime{Time: finished, Valid: true}, Id: id, ProjectId: projectIdArg, ExpectedStatus: status.WorkStatusRunning})
		if err != nil {
			return translateWriteError(err)
		}
		completed = rows == 1
		if completed && statusValue == status.WorkStatusFaulted {
			_, err = q.CancelRunningPipelineStageRuns(ctx, pipelinerunsqlc.CancelRunningPipelineStageRunsParams{
				Status:         status.WorkStatusFaulted,
				FinishedAt:     sql.NullTime{Time: finished, Valid: true},
				ErrorMessage:   errorMessage,
				PipelineRunId:  id,
				ExpectedStatus: status.WorkStatusRunning,
				ProjectId:      projectIdArg,
			})
			if err != nil {
				return translateWriteError(err)
			}
		}
		return nil
	})
	return completed, err
}

func (r Repository) BeginPipelineStageRun(ctx context.Context, projectId, id string) (bool, error) {
	rows, err := r.q(ctx).BeginPipelineStageRun(ctx, pipelinerunsqlc.BeginPipelineStageRunParams{Status: status.WorkStatusRunning, StartedAt: sql.NullTime{Time: time.Now().UTC(), Valid: true}, Id: id, ExpectedStatus: status.WorkStatusWaitingToRun, ProjectId: requiredArgument(projectId), ParentStatus: status.WorkStatusRunning})
	return rows == 1, translateWriteError(err)
}

func (r Repository) CompletePipelineStageRun(ctx context.Context, projectId string, stage model.PipelineStageRun) (bool, error) {
	rows, err := r.q(ctx).CompletePipelineStageRun(ctx, pipelinerunsqlc.CompletePipelineStageRunParams{Status: stage.Status, FinishedAt: dbmodel.NullTime(stage.FinishedAt), ExitCode: dbmodel.NullInt64FromIntPtr(stage.ExitCode), ErrorMessage: nullString(stage.ErrorMessage), Id: stage.Id, ExpectedStatus: status.WorkStatusRunning, ProjectId: requiredArgument(projectId)})
	return rows == 1, translateWriteError(err)
}

func (r Repository) CreatePipelineRunOutput(ctx context.Context, output model.PipelineRunOutput) error {
	return translateWriteError(r.q(ctx).InsertPipelineRunOutput(ctx, pipelineRunOutputParams(output)))
}

func (r Repository) CommandOutputByRunStageAndName(ctx context.Context, projectId, runId, stageId, name string) (model.PipelineRunOutput, error) {
	item, err := r.q(ctx).CommandOutputByRunStageAndName(ctx, pipelinerunsqlc.CommandOutputByRunStageAndNameParams{PipelineRunId: runId, PipelineStageId: stageId, Name: name, ProjectId: requiredArgument(projectId)})
	if err != nil {
		return model.PipelineRunOutput{}, translate(err)
	}
	return model.PipelineRunOutput{Id: item.Id, Value: dbmodel.StringPtr(item.Value), ValueFormat: dbmodel.StringPtr(item.ValueFormat)}, nil
}

func (r Repository) CompletePipelineRunVersionBinding(ctx context.Context, projectId, runId, versionId, label string) error {
	return translateWriteError(r.q(ctx).CompletePipelineRunVersionBinding(ctx, pipelinerunsqlc.CompletePipelineRunVersionBindingParams{GeneratedVersionId: sql.NullString{String: versionId, Valid: true}, GeneratedVersionLabel: sql.NullString{String: label, Valid: true}, PipelineRunId: runId, ProjectId: requiredArgument(projectId)}))
}

func pipelineRunParams(item model.PipelineRun) pipelinerunsqlc.InsertPipelineRunParams {
	return pipelinerunsqlc.InsertPipelineRunParams{Id: item.Id, ProjectId: nullString(item.ProjectId), RepositoryId: item.RepositoryId, RepositoryName: item.RepositoryName, SnapshotId: item.SnapshotId, PipelineId: item.PipelineId, PipelineName: item.PipelineName, PipelineVersion: int64(item.PipelineVersion), Trigger: item.Trigger, RepositoryRef: item.RepositoryRef, VariablesSnapshot: item.VariablesSnapshot, Status: item.Status, RetryOf: nullString(item.RetryOf), EnvironmentId: dbmodel.NullString(item.EnvironmentId), EnvironmentTargetType: dbmodel.NullString(item.EnvironmentTargetType), EnvironmentTargetRevision: dbmodel.NullInt64(item.EnvironmentTargetRevision), EnvironmentAccessId: dbmodel.NullString(item.EnvironmentAccessId), EnvironmentAccessRevision: dbmodel.NullInt64(item.EnvironmentAccessRevision), SSHCredentialId: dbmodel.NullString(item.SSHCredentialId), SshCredentialRevision: dbmodel.NullInt64(item.SSHCredentialRevision), StartedAt: dbmodel.NullTime(item.StartedAt), FinishedAt: dbmodel.NullTime(item.FinishedAt), ErrorMessage: nullString(item.ErrorMessage), CreatedAt: timeOrNow(item.CreatedAt)}
}

func pipelineStageRunParams(item model.PipelineStageRun) pipelinerunsqlc.InsertPipelineStageRunParams {
	return pipelinerunsqlc.InsertPipelineStageRunParams{Id: item.Id, PipelineRunId: item.PipelineRunId, StageId: item.StageId, StageName: item.StageName, Status: item.Status, StartedAt: dbmodel.NullTime(item.StartedAt), FinishedAt: dbmodel.NullTime(item.FinishedAt), ExitCode: dbmodel.NullInt64FromIntPtr(item.ExitCode), ErrorMessage: nullString(item.ErrorMessage)}
}

func pipelineRunOutputParams(item model.PipelineRunOutput) pipelinerunsqlc.InsertPipelineRunOutputParams {
	return pipelinerunsqlc.InsertPipelineRunOutputParams{
		Id:              item.Id,
		ProjectId:       nullString(item.ProjectId),
		PipelineRunId:   item.PipelineRunId,
		RepositoryId:    item.RepositoryId,
		RepositoryName:  item.RepositoryName,
		PipelineId:      item.PipelineId,
		PipelineName:    item.PipelineName,
		PipelineStageId: item.PipelineStageId,
		StageName:       item.StageName,
		Collector:       item.Collector,
		Name:            item.Name,
		Location:        nullString(item.Location),
		Value:           dbmodel.NullString(item.Value),
		ValueFormat:     nullString(item.ValueFormat),
		CreatedAt:       timeOrNow(item.CreatedAt),
	}
}

func pipelineRunModel(item pipelinerunsqlc.PipelineRun, targets sql.NullString) (model.PipelineRun, error) {
	run := model.PipelineRun{Id: item.Id, ProjectId: dbmodel.StringPtr(item.ProjectId), RepositoryId: item.RepositoryId, RepositoryName: item.RepositoryName, SnapshotId: item.SnapshotId, PipelineId: item.PipelineId, PipelineName: item.PipelineName, PipelineVersion: int(item.PipelineVersion), Trigger: item.Trigger, RepositoryRef: item.RepositoryRef, VariablesSnapshot: item.VariablesSnapshot, Status: item.Status, RetryOf: dbmodel.StringPtr(item.RetryOf), EnvironmentId: dbmodel.StringPtr(item.EnvironmentId), EnvironmentTargetType: dbmodel.StringPtr(item.EnvironmentTargetType), EnvironmentTargetRevision: dbmodel.Int64Ptr(item.EnvironmentTargetRevision), EnvironmentAccessId: dbmodel.StringPtr(item.EnvironmentAccessId), EnvironmentAccessRevision: dbmodel.Int64Ptr(item.EnvironmentAccessRevision), SSHCredentialId: dbmodel.StringPtr(item.SSHCredentialId), SSHCredentialRevision: dbmodel.Int64Ptr(item.SshCredentialRevision), StartedAt: dbmodel.TimePtr(item.StartedAt), FinishedAt: dbmodel.TimePtr(item.FinishedAt), ErrorMessage: dbmodel.StringPtr(item.ErrorMessage), CreatedAt: item.CreatedAt}
	if targets.Valid {
		if err := json.Unmarshal([]byte(targets.String), &run.ArchiveTargets); err != nil {
			return model.PipelineRun{}, err
		}
	}
	return run, nil
}

func pipelineStageRunModel(item pipelinerunsqlc.PipelineStageRun) model.PipelineStageRun {
	return model.PipelineStageRun{Id: item.Id, PipelineRunId: item.PipelineRunId, StageId: item.StageId, StageName: item.StageName, Status: item.Status, StartedAt: dbmodel.TimePtr(item.StartedAt), FinishedAt: dbmodel.TimePtr(item.FinishedAt), ExitCode: dbmodel.IntPtrFromNullInt64(item.ExitCode), ErrorMessage: dbmodel.StringPtr(item.ErrorMessage)}
}

func pipelineRunVersionBindingModel(item pipelinerunsqlc.PipelineRunVersionBinding) model.PipelineRunVersionBinding {
	return model.PipelineRunVersionBinding{PipelineRunId: item.PipelineRunId, ApplicationId: item.ApplicationId, ApplicationName: item.ApplicationName, SourceVersionId: item.SourceVersionId, SourceVersionLabel: item.SourceVersionLabel, GeneratedVersionId: dbmodel.StringPtr(item.GeneratedVersionId), GeneratedVersionLabel: dbmodel.StringPtr(item.GeneratedVersionLabel)}
}

func pipelineRunOutputModel(item pipelinerunsqlc.ListPipelineRunOutputsByRunRow) model.PipelineRunOutput {
	return model.PipelineRunOutput{
		Id:              item.Id,
		ProjectId:       dbmodel.StringPtr(item.ProjectId),
		PipelineRunId:   item.PipelineRunId,
		RepositoryId:    item.RepositoryId,
		RepositoryName:  item.RepositoryName,
		PipelineId:      item.PipelineId,
		PipelineName:    item.PipelineName,
		PipelineStageId: item.PipelineStageId,
		StageName:       item.StageName,
		Collector:       item.Collector,
		Name:            item.Name,
		Location:        dbmodel.StringPtr(item.Location),
		Value:           dbmodel.StringPtr(item.Value),
		ValueFormat:     dbmodel.StringPtr(item.ValueFormat),
		CreatedAt:       item.CreatedAt,
	}
}

func nullableArgument(value string) sql.NullString {
	value = strings.TrimSpace(value)
	if value == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: value, Valid: true}
}

func requiredArgument(value string) sql.NullString {
	return sql.NullString{String: strings.TrimSpace(value), Valid: true}
}

func nullString(value *string) sql.NullString {
	if value == nil || strings.TrimSpace(*value) == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: *value, Valid: true}
}

func optionalText(value string) sql.NullString {
	if strings.TrimSpace(value) == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: value, Valid: true}
}

func timeOrNow(value time.Time) time.Time {
	if value.IsZero() {
		return time.Now().UTC()
	}
	return value
}

func translate(err error) error {
	if err == nil {
		return nil
	}
	return sqlcommon.TranslateError(err)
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

func translateDeleteError(err error) error {
	if err == nil {
		return nil
	}
	if sqlcommon.IsForeignKeyViolation(err) {
		return errors.Join(repository.ErrReferenced, err)
	}
	return sqlcommon.TranslateError(err)
}
