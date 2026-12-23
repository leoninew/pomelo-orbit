package bootstrap

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	deliverycli "github.com/leoninew/pomelo-orbit/internal/api/cli"
	authsvc "github.com/leoninew/pomelo-orbit/internal/application/auth/usecase"
	dnssvc "github.com/leoninew/pomelo-orbit/internal/application/dns/usecase"
	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	environmentsvc "github.com/leoninew/pomelo-orbit/internal/application/environment/usecase"
	jwt "github.com/leoninew/pomelo-orbit/internal/auth/jwt"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	databasetx "github.com/leoninew/pomelo-orbit/internal/infrastructure/database/tx"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/external/cloudflare"
	environmentrunner "github.com/leoninew/pomelo-orbit/internal/infrastructure/runner/environment"
	"github.com/leoninew/pomelo-orbit/internal/infrastructure/runner/forwardprocess"
	sshrunner "github.com/leoninew/pomelo-orbit/internal/infrastructure/runner/ssh"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

// LocalForwardProcesses has no database or PAT dependency. Its directory uses
// the same startup cwd as config.Load, without configuration discovery.
func LocalForwardProcesses() (*forwardprocess.Manager, error) {
	return forwardprocess.New(filepath.Join("data", "cli", "forward"))
}

func (a App) OpenCLI(ctx context.Context) (deliverycli.Services, func(), error) {
	processes, err := LocalForwardProcesses()
	if err != nil {
		return deliverycli.Services{}, nil, err
	}
	return a.openCLI(ctx, processes)
}

func (a App) openCLI(ctx context.Context, processes environmentport.ForwardProcesses) (deliverycli.Services, func(), error) {
	nodeId, err := resolveCurrentNodeId(a.cfg, a.logger)
	if err != nil {
		return deliverycli.Services{}, nil, err
	}
	database, err := OpenDatabase(a.cfg)
	if err != nil {
		return deliverycli.Services{}, nil, err
	}
	closeDatabase := func() { _ = database.Close() }
	stores := newDomainStores(database, a.cfg.Jwt.SecretKey)
	auth := authsvc.New(stores.user, stores.auth, jwt.NewTokenService(a.cfg.Jwt.SecretKey), a.logger, a.cfg.Jwt.SecretKey)
	actor, err := auth.AuthenticateMCPAccessToken(ctx, a.cfg.MCP.AccessToken)
	if err != nil {
		closeDatabase()
		return deliverycli.Services{}, nil, err
	}
	// These are the same application constructors used by WebAPI. No deployment
	// runtime, worker, migrations, or browser transport is started for this entry.
	environments := environmentsvc.New(stores.environment, stores.project, stores.environmentCredential,
		a.cfg.Jwt.SecretKey, environmentrunner.NewProber(nil, sshrunner.NewEnvironmentProber()), a.logger).
		WithLocalDisplay(localEnvironmentDisplay(nodeId)).
		WithTransactionRunner(databasetx.NewTransactionRunner(database))
	terminal := environmentsvc.NewTerminalService(environments)
	access := environmentsvc.NewAccessService(environments, stores.project, terminal)
	runtime := sshrunner.NewRuntime()
	return deliverycli.Services{ActorId: actor.User.Id, Access: access, Terminal: terminal, TerminalRunner: runtime,
		Command:  environmentsvc.NewCommandService(access, sshrunner.NewCommandRunner()),
		Forward:  environmentsvc.NewForwardService(access, runtime, processes),
		DNS:      dnssvc.New(stores.project, stores.gateway, stores.dns, stores.dns, cloudflare.New()),
		Projects: cliProjectResolver{projects: stores.project}}, closeDatabase, nil
}

type cliProjectResolver struct {
	projects repository.ProjectStore
}

func (r cliProjectResolver) ProjectIdByCode(ctx context.Context, code string) (string, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return "", apperror.New(apperror.KindValidation, "project_code is required")
	}
	project, err := r.projects.ProjectByCode(ctx, code)
	if errors.Is(err, repository.ErrNotFound) {
		return "", apperror.New(apperror.KindNotFound, "Project not found")
	}
	if err != nil {
		return "", apperror.Wrap(apperror.KindInternal, "Failed to load project", err)
	}
	return project.Id, nil
}

func (a App) RunCLIForward(ctx context.Context, port int, runId string) error {
	processes, err := LocalForwardProcesses()
	if err != nil {
		return err
	}
	return processes.Run(ctx, port, runId, func(ctx context.Context, input environmentdto.ForwardInput, ready func(environmentdto.ForwardSpec) error) error {
		services, closeServices, err := a.openCLI(ctx, processes)
		if err != nil {
			return err
		}
		defer closeServices()
		return services.Forward.Run(ctx, services.ActorId, input, ready)
	})
}
