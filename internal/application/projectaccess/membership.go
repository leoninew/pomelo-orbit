package projectaccess

import (
	"context"
	"errors"
	"strings"

	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

// ProjectReader is the minimal persistence view required to verify project
// existence and membership across application domains.
type ProjectReader interface {
	Project(ctx context.Context, id string) (model.Project, error)
	IsProjectMember(ctx context.Context, projectId string, userId string) (bool, error)
}

// LoadForMember validates projectId, loads the project, and verifies userId is
// a member of that project.
func LoadForMember(ctx context.Context, projects ProjectReader, projectId string, userId string) (model.Project, error) {
	if projects == nil {
		return model.Project{}, apperror.New(apperror.KindInternal, "project store is not configured")
	}
	projectId = strings.TrimSpace(projectId)
	if projectId == "" {
		return model.Project{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	project, err := projects.Project(ctx, projectId)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.Project{}, apperror.New(apperror.KindNotFound, "Project "+projectId+" not found")
		}
		return model.Project{}, apperror.Wrap(apperror.KindInternal, "Failed to load project", err)
	}
	member, err := projects.IsProjectMember(ctx, projectId, userId)
	if err != nil {
		return model.Project{}, apperror.Wrap(apperror.KindInternal, "Failed to check project member", err)
	}
	if !member {
		return model.Project{}, apperror.New(apperror.KindForbidden, "Permission denied")
	}
	return project, nil
}

// EnsureMember verifies that projectId exists and userId is a member.
func EnsureMember(ctx context.Context, projects ProjectReader, projectId string, userId string) error {
	_, err := LoadForMember(ctx, projects, projectId, userId)
	return err
}
