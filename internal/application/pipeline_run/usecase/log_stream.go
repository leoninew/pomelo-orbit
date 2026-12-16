package pipelinerunsvc

import (
	"context"
	"fmt"

	logstream "github.com/leoninew/pomelo-orbit/internal/application/logstream/usecase"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
)

func (s Service) OpenStageLogStream(ctx context.Context, userId, projectId, runId, stageId, cursor string) (logstream.Subscription, error) {
	log, err := s.openStageLog(ctx, userId, projectId, runId, stageId)
	if err != nil {
		return logstream.Subscription{}, err
	}
	environment := log.environment
	initialTarget := log.target
	source := logstream.SourceId(fmt.Sprintf("ci:%s:%s:%s:%s:%d:%s", projectId, log.stage.PipelineRunId, log.stage.Id, environment.Id, environment.TargetRevision, environment.WorkspaceRoot))
	return logstream.File(source, cursor, log.stage.Status, log.reader, func(ctx context.Context) (string, error) {
		currentRun, err := s.loadPipelineRunForUser(ctx, userId, projectId, runId)
		if err != nil {
			return "", err
		}
		currentEnvironment, err := runEnvironment(ctx, s.environments, projectId, currentRun)
		if err != nil || currentEnvironment.Id != environment.Id || currentEnvironment.TargetRevision != environment.TargetRevision {
			return "", apperror.New(apperror.KindConflict, "Pipeline log target changed")
		}
		currentTarget, err := resolveProjectTarget(ctx, s.targetResolver, projectId)
		if err != nil {
			return "", err
		}
		if currentTarget.Environment.Id != environment.Id ||
			currentTarget.Environment.TargetRevision != environment.TargetRevision ||
			currentTarget.Access.Id != initialTarget.Access.Id ||
			currentTarget.Access.Revision != initialTarget.Access.Revision ||
			(initialTarget.IsSSH() && (!currentTarget.IsSSH() ||
				currentTarget.Access.SSH.CredentialId != initialTarget.Access.SSH.CredentialId ||
				currentTarget.Access.SSH.CredentialRevision != initialTarget.Access.SSH.CredentialRevision)) {
			return "", apperror.New(apperror.KindConflict, "Pipeline log target changed")
		}
		currentStage, err := s.stageForLog(ctx, projectId, currentRun.Id, stageId)
		return currentStage.Status, err
	})
}
