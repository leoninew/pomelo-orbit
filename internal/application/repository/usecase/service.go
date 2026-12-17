package repositorysvc

import (
	"log/slog"

	repositoryport "github.com/leoninew/pomelo-orbit/internal/application/repository/port"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type Service struct {
	projects     repository.ProjectReader
	credentials  repository.CredentialStore
	repositories repository.RepositoryStore
	localSource  repositoryport.LocalDirectorySource
}

func New(project repository.ProjectReader, credential repository.CredentialStore, repos repository.RepositoryStore, localSource repositoryport.LocalDirectorySource, _ *slog.Logger) Service {
	return Service{
		projects:     project,
		credentials:  credential,
		repositories: repos,
		localSource:  localSource,
	}
}
