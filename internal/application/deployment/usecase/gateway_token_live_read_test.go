package deploymentsvc

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	deploymentdto "github.com/leoninew/pomelo-orbit/internal/application/deployment/dto"
	deploymentport "github.com/leoninew/pomelo-orbit/internal/application/deployment/port"
	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

func TestExecuteUpLiveReadsGatewayDNSApiTokenAndMatchesPlanHash(t *testing.T) {
	const liveToken = "cf-live-secret-token"
	plan := testGatewayEnrichmentPlan("dns", "ops@example.test")
	versionId := plan.Version.Id
	serviceId := "svc-gw-1"
	workingDir := "/srv/orbit/deployments/traefik-default"
	rev := int64(1)
	plan.Service = model.Service{
		Id:                      serviceId,
		ProjectId:               "proj-1",
		ApplicationId:           plan.Application.Id,
		VersionId:               versionId,
		Code:                    "traefik-default",
		DeploymentDirectory:     workingDir,
		DirectoryTargetRevision: rev,
	}

	components := []model.VersionComponent{{
		Id:         "cmp-1",
		VersionId:  versionId,
		Name:       "traefik",
		Image:      "traefik:3.6",
		PullPolicy: "missing",
		Mounts:     plan.Components[0].Mounts,
	}}
	overlays := []model.ServiceComponent{{
		Id:                       "scmp-1",
		ServiceId:                serviceId,
		ComponentName:            "traefik",
		SourceVersionComponentId: "cmp-1",
	}}
	expectedPlan, _, err := model.BuildEffectiveServicePlan(plan.Application, plan.Version, plan.Service, components, overlays, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	expectedPlan.Gateway = cloneGatewayConfig(plan.Gateway)
	if err := enrichGatewayPlan(&expectedPlan, liveToken); err != nil {
		t.Fatal(err)
	}
	planHash, err := model.EffectiveServicePlanHash(expectedPlan)
	if err != nil {
		t.Fatal(err)
	}

	// options_json carries only non-secret Gateway metadata and must never leak project DNS token.
	optsBytes, err := json.Marshal(deploymentdto.DeployOptionsJSON{
		PullPolicy:    "missing",
		GatewayConfig: plan.Gateway,
	})
	if err != nil {
		t.Fatal(err)
	}
	optsRaw := string(optsBytes)
	if strings.Contains(optsRaw, liveToken) || strings.Contains(optsRaw, "DNSApiToken") {
		t.Fatalf("options_json leaked DNSApiToken: %s", optsRaw)
	}

	target := environmentport.Target{
		Environment: model.Environment{Id: "env-1", ProjectId: "proj-1", Platform: model.EnvironmentPlatformLinux, TargetRevision: rev, WorkspaceRoot: "/srv/orbit"},
		Access:      model.EnvironmentAccess{Id: "acc-1", TargetType: model.EnvironmentTargetTypeLocal, Revision: rev},
	}
	store := &liveTokenExecutionStore{
		svc:        plan.Service,
		ver:        plan.Version,
		components: components,
		overlays:   overlays,
		dnsToken:   liveToken,
	}
	envId := target.Environment.Id
	targetType := target.Access.TargetType
	accessId := target.Access.Id
	deployment := model.Deployment{
		Id:                        "dep-gw-1",
		ApplicationId:             &plan.Application.Id,
		ServiceId:                 &serviceId,
		VersionId:                 &versionId,
		WorkingDirectory:          &workingDir,
		EnvironmentId:             &envId,
		EnvironmentTargetType:     &targetType,
		EnvironmentTargetRevision: &rev,
		EnvironmentAccessId:       &accessId,
		EnvironmentAccessRevision: &rev,
		OptionsJSON:               &optsRaw,
		EffectivePlanHash:         &planHash,
	}

	svc := ExecutionService{
		executionStore: store,
		targetResolver: staticTargetResolver{target: target},
	}
	err = svc.executeUp(context.Background(), "proj-1", plan.Application, deployment, false)
	if err == nil {
		t.Fatal("expected sentinel error when runtime is nil after hash verification")
	}
	// Passing enrichGatewayPlan and verifyDeploymentPlanHash reaches renderAndDeployWithOptions.
	if !strings.Contains(err.Error(), "deployment runtime is not configured") {
		t.Fatalf("executeUp failed before reaching runtime (hash or live read failed): %v", err)
	}
	if store.dnsCalls != 1 {
		t.Fatalf("DNSConfigByProject calls = %d, want 1", store.dnsCalls)
	}
}

type liveTokenExecutionStore struct {
	deploymentport.ExecutionStore
	svc        model.Service
	ver        model.Version
	components []model.VersionComponent
	overlays   []model.ServiceComponent
	dnsToken   string
	dnsCalls   int
}

func (s *liveTokenExecutionStore) Service(context.Context, string, string) (model.Service, error) {
	return s.svc, nil
}

func (s *liveTokenExecutionStore) Version(context.Context, string, string) (model.Version, error) {
	return s.ver, nil
}

func (s *liveTokenExecutionStore) VersionComponentsByVersion(context.Context, string, string) ([]model.VersionComponent, error) {
	return s.components, nil
}

func (s *liveTokenExecutionStore) ServiceComponentsByService(context.Context, string, string) ([]model.ServiceComponent, error) {
	return s.overlays, nil
}

func (s *liveTokenExecutionStore) ServiceEnvByService(context.Context, string, string) ([]model.ServiceEnv, error) {
	return nil, nil
}

func (s *liveTokenExecutionStore) DNSConfigByProject(_ context.Context, projectId string) (model.ProjectDNSConfig, error) {
	s.dnsCalls++
	if projectId != "proj-1" {
		return model.ProjectDNSConfig{}, errors.New("unexpected project id")
	}
	return model.ProjectDNSConfig{ProjectId: projectId, Provider: "cloudflare", ApiToken: s.dnsToken}, nil
}
