package repository

import (
	"context"

	"github.com/leoninew/pomelo-orbit/internal/model"
)

// ProjectReader is the project membership read surface shared by downstream domains.
type ProjectReader interface {
	Project(ctx context.Context, id string) (model.Project, error)
	IsProjectMember(ctx context.Context, projectId string, userId string) (bool, error)
}

// ProjectStore persists projects and project membership.
type ProjectStore interface {
	ProjectReader
	ListProjectsByMember(ctx context.Context, userId string) ([]model.Project, error)
	ListActiveProjectsByMember(ctx context.Context, userId string) ([]model.Project, error)
	ProjectByCode(ctx context.Context, code string) (model.Project, error)
	CreateProject(ctx context.Context, project model.Project, userId string) error
	UpdateProject(ctx context.Context, project model.Project) error
	DeprecateProject(ctx context.Context, projectId string) error
	RestoreProject(ctx context.Context, projectId string) error
	HasApplicationsOrServices(ctx context.Context, projectId string) (bool, error)
	DeleteProject(ctx context.Context, projectId string) error
	ProjectMembers(ctx context.Context, projectId string) ([]model.User, error)
	AddProjectMember(ctx context.Context, projectId string, userId string) error
	RemoveProjectMember(ctx context.Context, projectId string, userId string) error
	CountSoleMemberProjectsByUser(ctx context.Context, userId string) (int64, error)
	RemoveUserFromAllProjects(ctx context.Context, userId string) error
}
