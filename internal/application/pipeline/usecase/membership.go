package pipelinesvc

import (
	"context"

	"github.com/leoninew/pomelo-orbit/internal/application/projectaccess"
)

func (s Service) ensureProjectMembership(ctx context.Context, projectId string, userId string) error {
	return projectaccess.EnsureMember(ctx, s.project, projectId, userId)
}
