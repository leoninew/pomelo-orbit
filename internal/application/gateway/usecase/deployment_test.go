package gatewaysvc

import (
	"context"
	"testing"

	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/leoninew/pomelo-orbit/internal/repository"
)

func TestGatewayForDeploymentResolvesGatewayWhenTraefikNetworkJoined(t *testing.T) {
	projectId := "project-1"
	plan := model.EffectiveServicePlan{
		Application: model.Application{Id: "app-1", ProjectId: &projectId, Kind: status.ApplicationKindStandard},
		Components: []model.EffectiveServiceComponent{{
			Name: "redis",
			Endpoints: []model.VersionComponentEndpoint{{
				Protocol: "tcp", ContainerPort: 6379, Mode: "internal",
			}},
		}},
	}
	if !plan.JoinsTraefikNetwork() {
		t.Fatal("standard plan with default JoinTraefikNetwork should join Traefik network")
	}
	service := Service{config: gatewayConfigStore{cfg: model.GatewayConfig{ApplicationId: "gateway-app", NetworkName: "traefik"}}}
	gateway, err := service.GatewayForDeployment(context.Background(), projectId, plan.Application, plan)
	if err != nil {
		t.Fatalf("GatewayForDeployment() error = %v", err)
	}
	if gateway == nil || gateway.ApplicationId != "gateway-app" {
		t.Fatalf("GatewayForDeployment() = %#v, want project gateway", gateway)
	}
}

func TestGatewayForDeploymentFindsCarrierEvenWhenNetworkWasRequestedDisabled(t *testing.T) {
	disabled := false
	projectId := "project-1"
	app := model.Application{Id: "gateway-app", ProjectId: &projectId, Kind: status.ApplicationKindGateway}
	plan := model.EffectiveServicePlan{
		Application: app, JoinTraefikNetwork: &disabled,
	}
	service := Service{config: gatewayConfigStore{cfg: model.GatewayConfig{ApplicationId: app.Id, NetworkName: "traefik"}}}

	config, err := service.GatewayForDeployment(context.Background(), projectId, app, plan)
	if err != nil {
		t.Fatalf("GatewayForDeployment() error = %v", err)
	}
	if config == nil || config.ApplicationId != app.Id || config.NetworkName != "traefik" {
		t.Fatalf("GatewayForDeployment() = %#v, want GatewayConfig for %q", config, app.Id)
	}
}

type gatewayConfigStore struct {
	cfg model.GatewayConfig
}

func (s gatewayConfigStore) GatewayConfig(_ context.Context, applicationId string) (model.GatewayConfig, error) {
	if applicationId != s.cfg.ApplicationId {
		return model.GatewayConfig{}, repository.ErrNotFound
	}
	return s.cfg, nil
}

func (s gatewayConfigStore) GatewayConfigByProject(_ context.Context, projectId string) (model.GatewayConfig, error) {
	if projectId == "" {
		return model.GatewayConfig{}, repository.ErrNotFound
	}
	return s.cfg, nil
}

func (gatewayConfigStore) UpsertGatewayConfig(context.Context, model.GatewayConfig) error {
	return nil
}

func (gatewayConfigStore) ReplaceGatewayVersionBindings(context.Context, string, []model.GatewayVersionBinding) error {
	return nil
}

func (gatewayConfigStore) DeleteGatewayConfig(context.Context, string) error {
	return nil
}

func TestGatewayForDeploymentSkipsGatewayConfigWhenTraefikNetworkDisabled(t *testing.T) {
	disabled := false
	plan := model.EffectiveServicePlan{
		Application:        model.Application{Kind: status.ApplicationKindStandard},
		JoinTraefikNetwork: &disabled,
		Components: []model.EffectiveServiceComponent{{
			Name: "api",
			Endpoints: []model.VersionComponentEndpoint{{
				Protocol: "http", ContainerPort: 80, Mode: "gateway",
			}},
		}},
	}

	gateway, err := (Service{}).GatewayForDeployment(context.Background(), "project-1", plan.Application, plan)
	if err != nil {
		t.Fatalf("GatewayForDeployment() error = %v", err)
	}
	if gateway != nil {
		t.Fatalf("GatewayForDeployment() = %#v, want nil", gateway)
	}
}
