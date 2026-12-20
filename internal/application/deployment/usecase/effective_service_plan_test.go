package deploymentsvc

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	deploymentdto "github.com/leoninew/pomelo-orbit/internal/application/deployment/dto"
	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

func TestDeploymentPlanHashSurvivesGatewaySnapshotRoundTrip(t *testing.T) {
	joinTraefikNetwork := true
	queuedPlan := model.EffectiveServicePlan{
		Application:        model.Application{Code: "redis", Kind: status.ApplicationKindStandard},
		Version:            model.Version{Label: "v1"},
		Service:            model.Service{Code: "redis-default"},
		JoinTraefikNetwork: &joinTraefikNetwork,
		Gateway: &model.GatewayConfig{
			ApplicationId: "gateway-1",
			NetworkName:   model.GatewayNetworkName(),
		},
		Components: []model.EffectiveServiceComponent{{Name: "redis", Image: "redis:8-alpine"}},
	}
	queuedHash, err := model.EffectiveServicePlanHash(queuedPlan)
	if err != nil {
		t.Fatal(err)
	}

	optionsData, err := json.Marshal(deploymentdto.DeployOptionsJSON{
		JoinTraefikNetwork: deploymentJoinTraefikNetwork(queuedPlan),
		GatewayConfig:      cloneGatewayConfig(queuedPlan.Gateway),
	})
	if err != nil {
		t.Fatal(err)
	}
	options, err := parseDeployOptions(stringPointer(string(optionsData)))
	if err != nil {
		t.Fatal(err)
	}

	executionPlan := queuedPlan
	executionPlan.Gateway = cloneGatewayConfig(options.GatewayConfig)
	setPlanJoinTraefikNetwork(&executionPlan, options.JoinTraefikNetwork)
	deployment := model.Deployment{Id: "deployment-1", EffectivePlanHash: &queuedHash}
	if err := verifyDeploymentPlanHash(deployment, executionPlan); err != nil {
		t.Fatalf("Gateway snapshot changed an unchanged deployment plan: %v", err)
	}
	if got := executionPlan.Gateway.NetworkName; got != model.GatewayNetworkName() {
		t.Fatalf("Gateway network name = %q, want %q", got, model.GatewayNetworkName())
	}
}

func TestBuildVersionPreviewPlanUsesVersionDeclarations(t *testing.T) {
	listenPort := 8080
	app := model.Application{Id: "app-1", Code: "demo", Kind: status.ApplicationKindStandard}
	version := model.Version{Id: "version-1", ApplicationId: app.Id, Label: "v1"}
	declarations := []model.VersionComponent{{
		Id: "component-web", VersionId: version.Id, Name: "web", Image: "nginx:latest",
		Env:       []model.VersionComponentEnv{{Key: "MODE", Value: "version"}},
		Endpoints: []model.VersionComponentEndpoint{{Protocol: "http", ContainerPort: 80, Mode: "local", ListenPort: &listenPort}},
	}}

	plan, err := model.BuildVersionPreviewPlan(app, version, declarations, nil)
	if err != nil {
		t.Fatalf("BuildVersionPreviewPlan returned error: %v", err)
	}
	if plan.Service.Id != "" || plan.Service.Code != "demo-preview" {
		t.Fatalf("preview must not use a persisted service: %+v", plan.Service)
	}
	if len(plan.Components) != 1 {
		t.Fatalf("components = %+v", plan.Components)
	}
	component := plan.Components[0]
	if component.Image != "nginx:latest" || len(component.Env) != 1 || component.Env[0].Value != "version" {
		t.Fatalf("preview component = %+v", component)
	}
	if len(component.Endpoints) != 1 || component.Endpoints[0].ListenPort == nil || *component.Endpoints[0].ListenPort != listenPort {
		t.Fatalf("preview endpoints = %+v", component.Endpoints)
	}

	disabled := false
	plan.JoinTraefikNetwork = &disabled
	compose, err := RenderCompose(context.Background(), RenderInput{Plan: plan})
	if err != nil {
		t.Fatalf("RenderCompose returned error: %v", err)
	}
	if !strings.Contains(compose, "MODE: version") || !strings.Contains(compose, "127.0.0.1:8080:80") {
		t.Fatalf("version declaration was not rendered:\n%s", compose)
	}
}

func TestBuildVersionPreviewPlanRendersGatewayHTTPHost(t *testing.T) {
	app := model.Application{Id: "app-1", Code: "demo", Kind: status.ApplicationKindStandard}
	version := model.Version{Id: "version-1", ApplicationId: app.Id, Label: "v1"}
	declarations := []model.VersionComponent{{
		Id: "component-web", VersionId: version.Id, Name: "web", Image: "nginx:latest",
		Endpoints: []model.VersionComponentEndpoint{{Protocol: "http", ContainerPort: 80, Mode: "gateway"}},
	}}

	plan, err := model.BuildVersionPreviewPlan(app, version, declarations, &model.GatewayConfig{InternalDomain: "example.test", DefaultEntrypoint: "web", NetworkName: "traefik"})
	if err != nil {
		t.Fatalf("BuildVersionPreviewPlan returned error: %v", err)
	}
	compose, err := RenderCompose(context.Background(), RenderInput{Plan: plan})
	if err != nil {
		t.Fatalf("RenderCompose returned error: %v", err)
	}
	if !strings.Contains(compose, "Host(`web.demo-preview.example.test`)") {
		t.Fatalf("gateway host was not rendered:\n%s", compose)
	}
}
