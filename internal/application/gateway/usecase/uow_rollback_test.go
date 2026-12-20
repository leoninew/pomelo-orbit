//go:build !unit

package gatewaysvc

import (
	"context"
	"testing"

	applicationsvc "github.com/leoninew/pomelo-orbit/internal/application/application/usecase"
	gatewaydto "github.com/leoninew/pomelo-orbit/internal/application/gateway/dto"
	databasetx "github.com/leoninew/pomelo-orbit/internal/infrastructure/database/tx"
	"github.com/leoninew/pomelo-orbit/internal/repository"
	environmentrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/environment"
	gatewayrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/gateway"
	projectrepo "github.com/leoninew/pomelo-orbit/internal/repository/impl/sqlc/project"
)

type failingDeleteGatewayConfigStore struct {
	repository.GatewayStore
	err error
}

func (s failingDeleteGatewayConfigStore) DeleteGatewayConfig(context.Context, string) error {
	return s.err
}

func TestUpdateAndRemoveGatewayRollBackAtomically(t *testing.T) {
	t.Run("UpdateGateway rolls back application rename when config upsert fails", func(t *testing.T) {
		service, applications, _, database := newGatewayFactoryService(t, nil)
		defer func() { _ = database.Close() }()
		ctx := context.Background()
		created, err := service.CreateGateway(ctx, gatewayFactoryUserId, gatewayFactoryProjectId, managedGatewayCreateInput())
		if err != nil {
			t.Fatal(err)
		}
		service.config = failingGatewayConfigStore{
			GatewayStore: gatewayrepo.NewRepository(database, testGatewaySecretKey),
			err:          context.DeadlineExceeded,
		}
		newName := "Renamed Gateway"
		if _, err := service.UpdateGateway(ctx, gatewayFactoryUserId, gatewayFactoryProjectId, created.Application.Id, gatewaydto.GatewayUpdateInput{Name: &newName}); err == nil {
			t.Fatal("expected config upsert failure")
		}
		app, err := applications.Application(ctx, gatewayFactoryProjectId, created.Application.Id)
		if err != nil {
			t.Fatal(err)
		}
		if app.Name != created.Application.Name {
			t.Fatalf("application rename survived rollback: got %q want %q", app.Name, created.Application.Name)
		}
	})

	t.Run("RemoveGateway rolls back service delete and unbind when config delete fails", func(t *testing.T) {
		service, applications, services, database := newGatewayFactoryService(t, nil)
		defer func() { _ = database.Close() }()
		ctx := context.Background()
		txRunner := databasetx.NewTransactionRunner(database)
		service = service.WithApplicationDefinitions(
			applicationsvc.New(projectrepo.NewRepository(database), applications, services).WithTransactionRunner(txRunner),
		)
		created, err := service.CreateGateway(ctx, gatewayFactoryUserId, gatewayFactoryProjectId, managedGatewayCreateInput())
		if err != nil {
			t.Fatal(err)
		}
		service.config = failingDeleteGatewayConfigStore{
			GatewayStore: gatewayrepo.NewRepository(database, testGatewaySecretKey),
			err:          context.DeadlineExceeded,
		}
		if err := service.RemoveGateway(ctx, gatewayFactoryUserId, gatewayFactoryProjectId, created.Application.Id); err == nil {
			t.Fatal("expected config delete failure")
		}
		env, err := environmentrepo.NewRepository(database).EnvironmentByProject(ctx, gatewayFactoryProjectId)
		if err != nil {
			t.Fatal(err)
		}
		if env.GatewayApplicationId == nil || *env.GatewayApplicationId != created.Application.Id {
			t.Fatalf("environment unbind survived rollback: %+v", env)
		}
		svcList, err := services.ListServicesByApplication(ctx, gatewayFactoryProjectId, created.Application.Id)
		if err != nil || len(svcList) != 1 {
			t.Fatalf("gateway service deletion survived rollback: list=%+v err=%v", svcList, err)
		}
	})
}
