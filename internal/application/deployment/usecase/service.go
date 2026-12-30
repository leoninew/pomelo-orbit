package deploymentsvc

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strings"
	"time"

	deploymentdto "github.com/leoninew/pomelo-orbit/internal/application/deployment/dto"
	deploymentport "github.com/leoninew/pomelo-orbit/internal/application/deployment/port"
	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	"github.com/leoninew/pomelo-orbit/internal/application/projectaccess"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

type Service struct {
	versionSelector    deploymentport.ServiceVersionSelector
	project            repository.ProjectReader
	application        repository.ApplicationStore
	service            repository.ServiceStore
	deployment         repository.DeploymentStore
	logStore           deploymentport.DeploymentLogs
	targetResolver     environmentport.TargetResolver
	runtime            deploymentport.WorkspaceReader
	inspector          deploymentport.RuntimeInspector
	commands           deploymentport.LifecycleCommands
	containerLogs      deploymentport.ContainerLogs
	dispatcher         deploymentport.Dispatcher
	logger             *slog.Logger
	transactionRunner  deploymentport.TransactionRunner
	gatewayCoordinator deploymentport.GatewayDeploymentCoordinator
	dnsConfig          deploymentport.DNSConfigReader
	registries         deploymentport.ArtifactRegistryReader
	credentials        deploymentport.RegistryCredentialReader
	secretKey          string
}

// WithDNSConfigReader wires project-scoped DNS credentials for Gateway DNS-01 plans.
func (s Service) WithDNSConfigReader(reader deploymentport.DNSConfigReader) Service {
	s.dnsConfig = reader
	return s
}

// WithRegistryAuth wires explicit artifact registry and pull-credential readers
// used to validate and freeze non-sensitive RegistryAuthTargets at acceptance time.
func (s Service) WithRegistryAuth(registries deploymentport.ArtifactRegistryReader, credentials deploymentport.RegistryCredentialReader, secretKey string) Service {
	s.registries = registries
	s.credentials = credentials
	s.secretKey = secretKey
	return s
}

func (s Service) gatewayDNSApiToken(ctx context.Context, projectId string, plan model.EffectiveServicePlan) (string, error) {
	if !isGatewayCarrier(plan) || (plan.Gateway.AcmeProfile != "dns" && plan.Gateway.AcmeProfile != "http-dns") {
		return "", nil
	}
	if s.dnsConfig == nil {
		return "", apperror.New(apperror.KindInternal, "deployment DNS config reader is not configured")
	}
	cfg, err := s.dnsConfig.DNSConfigByProject(ctx, projectId)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return "", nil
		}
		return "", apperror.Wrap(apperror.KindInternal, "Failed to load project DNS configuration", err)
	}
	return cfg.ApiToken, nil
}

func (s Service) ListDeployments(ctx context.Context, userId string, input deploymentdto.DeploymentListInput) (repository.Page[model.Deployment], error) {
	if input.ProjectId == "" {
		return repository.Page[model.Deployment]{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := s.ensureProjectMembership(ctx, input.ProjectId, userId); err != nil {
		return repository.Page[model.Deployment]{}, err
	}
	if s.deployment == nil {
		return repository.Page[model.Deployment]{}, apperror.New(apperror.KindInternal, "deployment store is not configured")
	}
	dateFrom, err := parseOptionalRunTime(input.DateFrom, "date_from")
	if err != nil {
		return repository.Page[model.Deployment]{}, err
	}
	dateTo, err := parseOptionalRunTime(input.DateTo, "date_to")
	if err != nil {
		return repository.Page[model.Deployment]{}, err
	}
	items, err := s.deployment.ListDeployments(ctx, input.ProjectId, input.ApplicationId, input.Status, input.Search, dateFrom, dateTo, input.Page, input.PerPage)
	if err != nil {
		return repository.Page[model.Deployment]{}, apperror.Wrap(apperror.KindInternal, "Failed to list deployments", err)
	}
	return items, nil
}

// ClearProjectDeploymentHistory removes persisted deployment records without
// touching runtime workspaces, containers, or execution logs.
func (s Service) ClearProjectDeploymentHistory(ctx context.Context, userId, projectId string) error {
	if projectId == "" {
		return apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return err
	}
	if s.deployment == nil {
		return apperror.New(apperror.KindInternal, "deployment store is not configured")
	}
	if err := s.deployment.ClearProjectDeploymentHistory(ctx, projectId); err != nil {
		return apperror.Wrap(apperror.KindInternal, "Failed to clear Project deployment history", err)
	}
	return nil
}

func (s Service) DeploymentForUser(ctx context.Context, userId string, projectId string, deploymentId string) (model.Deployment, error) {
	return s.loadDeploymentForUser(ctx, userId, projectId, deploymentId)
}

func (s Service) DeploymentLog(ctx context.Context, userId string, projectId string, deploymentId string, offset int) (deploymentdto.DeploymentLog, error) {
	if offset < 0 {
		return deploymentdto.DeploymentLog{}, apperror.New(apperror.KindValidation, "offset must be greater than or equal to 0")
	}
	deployment, err := s.loadDeploymentForUser(ctx, userId, projectId, deploymentId)
	if err != nil {
		return deploymentdto.DeploymentLog{}, err
	}
	logs, newOffset, err := s.readDeploymentLog(ctx, projectId, deployment, offset)
	if err != nil {
		return deploymentdto.DeploymentLog{}, err
	}
	return deploymentdto.DeploymentLog{Logs: logs, Offset: newOffset, IsComplete: status.WorkStatusIsComplete(deployment.Status), Status: deployment.Status}, nil
}

func (s Service) CancelDeployment(ctx context.Context, userId string, projectId string, deploymentId string) (model.Deployment, error) {
	deployment, err := s.loadDeploymentForUser(ctx, userId, projectId, deploymentId)
	if err != nil {
		return model.Deployment{}, err
	}
	if deployment.Status != status.WorkStatusWaitingToRun && deployment.Status != status.WorkStatusRunning {
		return model.Deployment{}, apperror.New(apperror.KindValidation, "Cannot cancel deployment with status "+deployment.Status)
	}
	canceled, err := s.deployment.CancelDeployment(ctx, projectId, deployment.Id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.Deployment{}, apperror.New(apperror.KindNotFound, "Deployment "+deployment.Id+" not found")
		}
		return model.Deployment{}, apperror.Wrap(apperror.KindInternal, "Failed to cancel deployment", err)
	}
	if !canceled {
		return model.Deployment{}, apperror.New(apperror.KindValidation, "Cannot cancel deployment with status "+deployment.Status)
	}
	return s.loadDeployment(ctx, projectId, deployment.Id)
}

func (s Service) DeleteDeployment(ctx context.Context, userId string, projectId string, deploymentId string) error {
	deployment, err := s.loadDeploymentForUser(ctx, userId, projectId, deploymentId)
	if err != nil {
		return err
	}
	if !status.WorkStatusIsComplete(deployment.Status) {
		return apperror.New(apperror.KindValidation, "Cannot delete deployment with status "+deployment.Status)
	}
	if err := s.deployment.DeleteDeployment(ctx, projectId, deployment.Id); err != nil {
		if errors.Is(err, repository.ErrReferenced) {
			return apperror.New(apperror.KindConflict, "Deployment is referenced and cannot be deleted")
		}
		return apperror.Wrap(apperror.KindInternal, "Failed to delete deployment", err)
	}
	return s.removeDeploymentLog(ctx, projectId, deployment)
}

func (s Service) loadDeploymentForUser(ctx context.Context, userId string, projectId string, deploymentId string) (model.Deployment, error) {
	if projectId == "" {
		return model.Deployment{}, apperror.New(apperror.KindValidation, "project_id is required")
	}
	if err := s.ensureProjectMembership(ctx, projectId, userId); err != nil {
		return model.Deployment{}, err
	}
	return s.loadDeployment(ctx, projectId, deploymentId)
}

func (s Service) loadDeployment(ctx context.Context, projectId string, deploymentId string) (model.Deployment, error) {
	if s.deployment == nil {
		return model.Deployment{}, apperror.New(apperror.KindInternal, "deployment store is not configured")
	}
	deployment, err := s.deployment.Deployment(ctx, projectId, deploymentId)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.Deployment{}, apperror.New(apperror.KindNotFound, "Deployment "+deploymentId+" not found")
		}
		return model.Deployment{}, apperror.Wrap(apperror.KindInternal, "Failed to load deployment", err)
	}
	return deployment, nil
}

func (s Service) removeDeploymentLog(ctx context.Context, projectId string, deployment model.Deployment) error {
	if deployment.ServiceId == nil || *deployment.ServiceId == "" {
		s.warnDeploymentLogCleanupSkipped(deployment.Id, "deployment has no associated service")
		return nil
	}
	if s.service == nil {
		return apperror.New(apperror.KindInternal, "deployment service store is not configured")
	}
	service, err := s.service.Service(ctx, projectId, *deployment.ServiceId)
	if errors.Is(err, repository.ErrNotFound) {
		s.warnDeploymentLogCleanupSkipped(deployment.Id, "associated service no longer exists")
		return nil
	}
	if err != nil {
		return apperror.Wrap(apperror.KindInternal, "Failed to load deployment service", err)
	}
	if strings.TrimSpace(service.Code) == "" {
		s.warnDeploymentLogCleanupSkipped(deployment.Id, "associated service has no code")
		return nil
	}
	if s.logStore == nil {
		return apperror.New(apperror.KindInternal, "deployment log store is not configured")
	}
	if err := s.logStore.Remove(service.Code, deployment.Id); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			s.warnDeploymentLogCleanupSkipped(deployment.Id, "deployment log file does not exist")
			return nil
		}
		return apperror.Wrap(apperror.KindInternal, "Failed to delete deployment log", err)
	}
	return nil
}

func (s Service) warnDeploymentLogCleanupSkipped(deploymentId string, reason string) {
	if s.logger != nil {
		s.logger.Warn("skipped deployment log cleanup", "deployment_id", deploymentId, "reason", reason)
	}
}

func (s Service) ensureProjectMembership(ctx context.Context, projectId string, userId string) error {
	return ensureProjectMembership(ctx, s.project, projectId, userId)
}

func ensureProjectMembership(ctx context.Context, project repository.ProjectReader, projectId string, userId string) error {
	return projectaccess.EnsureMember(ctx, project, projectId, userId)
}

func (s Service) deploymentLogService(ctx context.Context, projectId string, deployment model.Deployment) (model.Service, error) {
	if deployment.ServiceId == nil || *deployment.ServiceId == "" {
		return model.Service{}, apperror.New(apperror.KindNotFound, "Deployment service not found")
	}
	if s.service == nil {
		return model.Service{}, apperror.New(apperror.KindInternal, "deployment service store is not configured")
	}
	svc, err := s.service.Service(ctx, projectId, *deployment.ServiceId)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.Service{}, apperror.New(apperror.KindNotFound, "Deployment service not found")
		}
		return model.Service{}, apperror.Wrap(apperror.KindInternal, "Failed to load service", err)
	}
	if deployment.ApplicationId != nil && *deployment.ApplicationId != "" && svc.ApplicationId != *deployment.ApplicationId {
		return model.Service{}, apperror.New(apperror.KindNotFound, "Deployment service not found")
	}
	if strings.TrimSpace(svc.Code) == "" {
		return model.Service{}, apperror.New(apperror.KindValidation, "Deployment service has no code")
	}
	return svc, nil
}

func (s Service) readDeploymentLog(ctx context.Context, projectId string, deployment model.Deployment, offset int) (string, int, error) {
	if s.logStore == nil {
		return "", offset, apperror.New(apperror.KindInternal, "deployment log store is not configured")
	}
	svc, err := s.deploymentLogService(ctx, projectId, deployment)
	if err != nil {
		return "", offset, err
	}
	content, newOffset, err := s.logStore.Read(svc.Code, deployment.Id, offset)
	if err != nil {
		return "", offset, apperror.Wrap(apperror.KindInternal, "Failed to read deployment log", err)
	}
	return string(content), newOffset, nil
}

func parseOptionalRunTime(value string, name string) (*time.Time, error) {
	if value == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return nil, apperror.New(apperror.KindValidation, name+" must be ISO 8601")
	}
	utc := parsed.UTC()
	return &utc, nil
}
