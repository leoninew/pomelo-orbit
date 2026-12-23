package bootstrap

import (
	"database/sql"

	applicationrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/application"
	artifactregistryrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/artifact_registry"
	authrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/auth"
	credentialrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/credential"
	deploymentrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/deployment"
	dialoguerepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/dialogue"
	dnsrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/dns"
	environmentrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/environment"
	environmentcredentialrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/environment_credential"
	gatewayrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/gateway"
	pipelinerepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/pipeline"
	pipelinerunrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/pipeline_run"
	projectrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/project"
	vcsrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/repository"
	rolerepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/role"
	routerepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/route"
	servicerepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/service"
	userrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/user"
)

// domainStores holds per-domain sqlc repositories for HTTP and worker wiring.
// Keep construction here so bootstrap paths cannot drift domain by domain.
type domainStores struct {
	user                  userrepo.Repository
	auth                  authrepo.Repository
	role                  rolerepo.Repository
	project               projectrepo.Repository
	credential            credentialrepo.Repository
	artifactRegistry      artifactregistryrepo.Repository
	environmentCredential environmentcredentialrepo.Repository
	repository            vcsrepo.Repository
	pipeline              pipelinerepo.Repository
	pipelineRun           pipelinerunrepo.Repository
	application           applicationrepo.Repository
	service               servicerepo.Repository
	deployment            deploymentrepo.Repository
	dialogue              dialoguerepo.Repository
	dns                   dnsrepo.Repository
	environment           environmentrepo.Repository
	gateway               gatewayrepo.Repository
	route                 routerepo.Repository
}

func newDomainStores(database *sql.DB, secretKey string) domainStores {
	return domainStores{
		user:                  userrepo.NewRepository(database),
		auth:                  authrepo.NewRepository(database),
		role:                  rolerepo.NewRepository(database),
		project:               projectrepo.NewRepository(database),
		credential:            credentialrepo.NewRepository(database),
		artifactRegistry:      artifactregistryrepo.NewRepository(database),
		environmentCredential: environmentcredentialrepo.NewRepository(database),
		repository:            vcsrepo.NewRepository(database),
		pipeline:              pipelinerepo.NewRepository(database),
		pipelineRun:           pipelinerunrepo.NewRepository(database),
		application:           applicationrepo.NewRepository(database),
		service:               servicerepo.NewRepository(database),
		deployment:            deploymentrepo.NewRepository(database),
		dialogue:              dialoguerepo.NewRepository(database),
		dns:                   dnsrepo.NewRepository(database, secretKey),
		environment:           environmentrepo.NewRepository(database),
		gateway:               gatewayrepo.NewRepository(database),
		route:                 routerepo.NewRepository(database, secretKey),
	}
}
