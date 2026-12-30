package applicationsvc

import (
	"context"
	"errors"
	"regexp"
	"strings"

	applicationdto "github.com/leoninew/pomelo-orbit/internal/application/application/dto"
	applicationport "github.com/leoninew/pomelo-orbit/internal/application/application/port"
	"github.com/leoninew/pomelo-orbit/internal/application/projectaccess"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	idutil "github.com/leoninew/pomelo-orbit/internal/common/util"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

var applicationCreateCodePattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// ArtifactRegistryReader reads shared artifact registry metadata for component binding validation.
type ArtifactRegistryReader interface {
	ArtifactRegistry(ctx context.Context, id string) (model.ArtifactRegistry, error)
}

// RegistryArtifactReader resolves image artifacts accessible to a user or project.
type RegistryArtifactReader interface {
	RegistryArtifact(ctx context.Context, projectId string, artifactId string) (model.RegistryArtifact, error)
	SharedRegistryArtifact(ctx context.Context, userId string, artifactId string) (model.RegistryArtifact, error)
}

// Service owns application and version specifications only.
type Service struct {
	project            repository.ProjectReader
	application        repository.ApplicationStore
	service            repository.ServiceReader
	artifactRegistries ArtifactRegistryReader
	registryArtifacts  RegistryArtifactReader
	transaction        applicationport.TransactionRunner
}

func New(project repository.ProjectReader, application repository.ApplicationStore, services ...repository.ServiceReader) Service {
	svc := Service{project: project, application: application}
	if len(services) > 0 {
		svc.service = services[0]
	}
	return svc
}

func (s Service) WithArtifactReaders(registries ArtifactRegistryReader, artifacts RegistryArtifactReader) Service {
	s.artifactRegistries = registries
	s.registryArtifacts = artifacts
	return s
}

func (s Service) WithTransactionRunner(runner applicationport.TransactionRunner) Service {
	s.transaction = runner
	return s
}

func (s Service) runInTransaction(ctx context.Context, fn func(context.Context) error) error {
	if s.transaction == nil {
		return apperror.New(apperror.KindInternal, "application transaction runner is not configured")
	}
	return s.transaction.RunInTransaction(ctx, fn)
}

func (s Service) ListApplications(ctx context.Context, userId string, projectId string, page int, perPage int, search string, kind string) (repository.Page[model.Application], error) {
	if projectId == "" {
		return repository.Page[model.Application]{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return repository.Page[model.Application]{}, err
	}
	items, err := s.application.ListApplications(ctx, projectId, page, perPage, search, strings.TrimSpace(kind))
	if err != nil {
		return repository.Page[model.Application]{}, apperror.Wrap(apperror.KindInternal, "Failed to list applications", err)
	}
	return items, nil
}

func (s Service) CreateApplication(ctx context.Context, userId string, input applicationdto.ApplicationCreateInput) (model.Application, error) {
	projectId := input.ProjectId
	if projectId == "" {
		return model.Application{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return model.Application{}, err
	}
	name, code, kind, err := normalizeApplicationCreateInput(input)
	if err != nil {
		return model.Application{}, err
	}
	if err := s.ensureApplicationNameAvailable(ctx, projectId, name); err != nil {
		return model.Application{}, err
	}
	if err := s.ensureApplicationCodeAvailable(ctx, projectId, code); err != nil {
		return model.Application{}, err
	}
	app := model.Application{Id: idutil.NewId(), ProjectId: &projectId, Name: name, Code: code, Kind: kind}
	initialVersion := model.Version{Id: idutil.NewId(), ApplicationId: app.Id, Label: code, Status: status.VersionStatusUnpublished}
	if err := s.runInTransaction(ctx, func(txCtx context.Context) error {
		if err := s.application.CreateApplication(txCtx, app); err != nil {
			if errors.Is(err, repository.ErrDuplicate) {
				return apperror.New(apperror.KindValidation, "Application name or code already exists")
			}
			return apperror.Wrap(apperror.KindInternal, "Failed to create application", err)
		}
		if err := s.application.CreateVersion(txCtx, projectId, initialVersion); err != nil {
			return versionWriteError("Failed to create initial version", initialVersion.Label, err)
		}
		return nil
	}); err != nil {
		return model.Application{}, err
	}
	created, err := s.application.Application(ctx, projectId, app.Id)
	if err != nil {
		return model.Application{}, apperror.Wrap(apperror.KindInternal, "Failed to load application", err)
	}
	return created, nil
}

func (s Service) ApplicationForUser(ctx context.Context, userId string, projectId string, applicationId string) (model.Application, error) {
	return s.loadApplicationForUser(ctx, userId, projectId, applicationId)
}

// ApplicationDefinitionForUser returns an Application with all of its Version
// and Component definitions. It does not include runtime Service bindings.
func (s Service) ApplicationDefinitionForUser(ctx context.Context, userId, projectId, applicationId string) (applicationdto.ApplicationDefinition, error) {
	app, err := s.loadApplicationForUser(ctx, userId, projectId, applicationId)
	if err != nil {
		return applicationdto.ApplicationDefinition{}, err
	}
	versions, err := s.application.ListVersions(ctx, projectId, app.Id)
	if err != nil {
		return applicationdto.ApplicationDefinition{}, apperror.Wrap(apperror.KindInternal, "Failed to list application versions", err)
	}
	definition := applicationdto.ApplicationDefinition{Application: app, Versions: make([]applicationdto.VersionDefinition, 0, len(versions))}
	if len(versions) == 0 {
		return definition, nil
	}
	versionIds := make([]string, len(versions))
	for i, version := range versions {
		versionIds[i] = version.Id
	}
	componentsByVersion, err := s.application.VersionComponentsByVersions(ctx, projectId, versionIds)
	if err != nil {
		return applicationdto.ApplicationDefinition{}, apperror.Wrap(apperror.KindInternal, "Failed to list version components", err)
	}
	for _, version := range versions {
		components := componentsByVersion[version.Id]
		if components == nil {
			components = []model.VersionComponent{}
		}
		definition.Versions = append(definition.Versions, applicationdto.VersionDefinition{Version: version, Components: components})
	}
	return definition, nil
}

// CreateApplicationFromDefinition creates the complete static Application
// definition without synthesizing an interactive initial Version.
func (s Service) CreateApplicationFromDefinition(ctx context.Context, userId, projectId string, input applicationdto.ApplicationDefinition) (applicationdto.ApplicationDefinition, error) {
	if projectId == "" {
		return applicationdto.ApplicationDefinition{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return applicationdto.ApplicationDefinition{}, err
	}
	name, code, kind, err := normalizeApplicationCreateInput(applicationdto.ApplicationCreateInput{
		ProjectId: projectId, Name: input.Application.Name, Code: input.Application.Code, Kind: input.Application.Kind,
	})
	if err != nil {
		return applicationdto.ApplicationDefinition{}, err
	}
	if err := s.ensureApplicationNameAvailable(ctx, projectId, name); err != nil {
		return applicationdto.ApplicationDefinition{}, err
	}
	if err := s.ensureApplicationCodeAvailable(ctx, projectId, code); err != nil {
		return applicationdto.ApplicationDefinition{}, err
	}
	app := model.Application{Id: idutil.NewId(), ProjectId: &projectId, Name: name, Code: code, Kind: kind}
	plan, err := planDefinitionVersions(app.Id, input.Versions)
	if err != nil {
		return applicationdto.ApplicationDefinition{}, err
	}
	var createdVersions []applicationdto.VersionDefinition
	if err := s.runInTransaction(ctx, func(txCtx context.Context) error {
		if err := s.application.CreateApplication(txCtx, app); err != nil {
			if errors.Is(err, repository.ErrDuplicate) {
				return apperror.New(apperror.KindValidation, "Application name or code already exists")
			}
			return apperror.Wrap(apperror.KindInternal, "Failed to create application", err)
		}
		var persistErr error
		createdVersions, persistErr = s.persistDefinitionVersions(txCtx, projectId, plan)
		return persistErr
	}); err != nil {
		return applicationdto.ApplicationDefinition{}, err
	}
	return applicationdto.ApplicationDefinition{Application: app, Versions: createdVersions}, nil
}

func (s Service) UpdateApplication(ctx context.Context, userId string, projectId string, applicationId string, input applicationdto.ApplicationUpdateInput) (model.Application, error) {
	app, err := s.loadApplicationForUser(ctx, userId, projectId, applicationId)
	if err != nil {
		return model.Application{}, err
	}
	if input.Name != nil {
		name := strings.TrimSpace(*input.Name)
		if name == "" || len(name) > 100 {
			return model.Application{}, apperror.New(apperror.KindValidation, "Invalid application fields")
		}
		app.Name = name
	}
	if input.Code != nil {
		code := strings.TrimSpace(*input.Code)
		if code == "" || len(code) > 100 || !applicationCreateCodePattern.MatchString(code) {
			return model.Application{}, apperror.New(apperror.KindValidation, "Invalid application fields")
		}
		app.Code = code
	}
	if err := s.ensureApplicationNameAvailableExcept(ctx, projectId, app.Name, app.Id); err != nil {
		return model.Application{}, err
	}
	if err := s.ensureApplicationCodeAvailableExcept(ctx, projectId, app.Code, app.Id); err != nil {
		return model.Application{}, err
	}
	if err := s.application.UpdateApplication(ctx, projectId, app); err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			return model.Application{}, apperror.New(apperror.KindValidation, "Application name or code already exists")
		}
		return model.Application{}, apperror.Wrap(apperror.KindInternal, "Failed to update application", err)
	}
	updated, err := s.application.Application(ctx, projectId, app.Id)
	if err != nil {
		return model.Application{}, apperror.Wrap(apperror.KindInternal, "Failed to load application", err)
	}
	return updated, nil
}

// RemoveApplication removes a static Application definition after its runtime
// Service bindings have been removed by the Service domain.
func (s Service) RemoveApplication(ctx context.Context, userId, projectId, applicationId string) error {
	app, err := s.loadApplicationForUser(ctx, userId, projectId, applicationId)
	if err != nil {
		return err
	}
	if s.service == nil {
		return apperror.New(apperror.KindInternal, "application service reader is not configured")
	}
	services, err := s.service.ListServicesByApplication(ctx, projectId, app.Id)
	if err != nil {
		return apperror.Wrap(apperror.KindInternal, "Failed to list application services", err)
	}
	if len(services) > 0 {
		return apperror.New(apperror.KindValidation, "Application still has service bindings")
	}
	if err := s.application.DeleteApplication(ctx, projectId, app.Id); err != nil {
		if errors.Is(err, repository.ErrReferenced) {
			return apperror.New(apperror.KindValidation, "Application is still referenced and cannot be deleted")
		}
		return apperror.Wrap(apperror.KindInternal, "Failed to remove application", err)
	}
	return nil
}

func (s Service) loadApplicationForUser(ctx context.Context, userId string, projectId string, applicationId string) (model.Application, error) {
	if projectId == "" {
		return model.Application{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return model.Application{}, err
	}
	app, err := s.application.Application(ctx, projectId, applicationId)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.Application{}, apperror.New(apperror.KindNotFound, "Application "+applicationId+" not found")
		}
		return model.Application{}, apperror.Wrap(apperror.KindInternal, "Failed to load application", err)
	}
	return app, nil
}

func (s Service) ensureProjectMembership(ctx context.Context, projectId string, userId string) error {
	return projectaccess.EnsureMember(ctx, s.project, projectId, userId)
}

func (s Service) ensureApplicationNameAvailable(ctx context.Context, projectId string, name string) error {
	return s.ensureApplicationNameAvailableExcept(ctx, projectId, name, "")
}

func (s Service) ensureApplicationNameAvailableExcept(ctx context.Context, projectId, name, exceptId string) error {
	existing, err := s.application.ApplicationByProjectAndName(ctx, projectId, name)
	if err == nil && existing.Id != exceptId {
		return apperror.New(apperror.KindValidation, "Application '"+existing.Name+"' already exists")
	}
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return apperror.Wrap(apperror.KindInternal, "Failed to check application name", err)
	}
	return nil
}

func (s Service) ensureApplicationCodeAvailable(ctx context.Context, projectId string, code string) error {
	return s.ensureApplicationCodeAvailableExcept(ctx, projectId, code, "")
}

func (s Service) ensureApplicationCodeAvailableExcept(ctx context.Context, projectId, code, exceptId string) error {
	existing, err := s.application.ApplicationByProjectAndCode(ctx, projectId, code)
	if err == nil && existing.Id != exceptId {
		return apperror.New(apperror.KindValidation, "Application code '"+existing.Code+"' already exists")
	}
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return apperror.Wrap(apperror.KindInternal, "Failed to check application code", err)
	}
	return nil
}

func normalizeApplicationCreateInput(input applicationdto.ApplicationCreateInput) (string, string, string, error) {
	name := strings.TrimSpace(input.Name)
	code := strings.TrimSpace(input.Code)
	kind, err := normalizeApplicationKind(input.Kind)
	if err != nil {
		return "", "", "", err
	}
	if name == "" || len(name) > 100 || code == "" || len(code) > 100 || !applicationCreateCodePattern.MatchString(code) {
		return "", "", "", apperror.New(apperror.KindValidation, "Invalid application fields")
	}
	return name, code, kind, nil
}

func normalizeApplicationKind(kind string) (string, error) {
	switch strings.TrimSpace(kind) {
	case "":
		return status.ApplicationKindStandard, nil
	case status.ApplicationKindStandard, status.ApplicationKindGateway:
		return strings.TrimSpace(kind), nil
	default:
		return "", apperror.New(apperror.KindValidation, "kind must be standard or gateway")
	}
}

func validImagePullPolicy(value string) bool {
	return value == "always" || value == "missing" || value == "never"
}
