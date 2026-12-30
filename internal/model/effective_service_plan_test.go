package model

import (
	"strings"
	"testing"
)

func TestBuildEffectiveServicePlanMergesSparseOverrides(t *testing.T) {
	baseCPUs := "1"
	overrideCPUs := "2"
	baseSource := "/var/lib/postgres"
	overrideSource := "/srv/postgres"
	overrideSourceIsHostPath := true
	basePort := 5432
	overridePort := 15432
	mode := "host"
	declaration := VersionComponent{
		Id: "component-db", VersionId: "version-1", Name: "db", Image: "postgres:16",
		Env:       []VersionComponentEnv{{Key: "POSTGRES_DB", Value: "orbit"}},
		Mounts:    []VersionComponentMount{{SourceType: "directory", Source: baseSource, Target: "/var/lib/postgresql/data"}},
		Resources: &VersionComponentResources{LimitCPUs: &baseCPUs},
		Endpoints: []VersionComponentEndpoint{{Protocol: "tcp", ContainerPort: basePort, Mode: "local", ListenPort: &basePort}},
	}
	overrideValue := "orbit-runtime"
	plan, hash, err := BuildEffectiveServicePlan(
		Application{Id: "app-1", Code: "demo", Kind: "standard"},
		Version{Id: "version-1", ApplicationId: "app-1", Label: "v1"},
		Service{Id: "service-1", ApplicationId: "app-1", VersionId: "version-1", Code: "demo-default"},
		[]VersionComponent{declaration},
		[]ServiceComponent{{
			Id: "service-component-db", ServiceId: "service-1", SourceVersionComponentId: declaration.Id, ComponentName: declaration.Name,
			Env:       []ServiceComponentEnv{{Key: "POSTGRES_DB", Value: &overrideValue, State: ServiceComponentOverlayOverride}},
			Mounts:    []ServiceComponentMount{{Target: "/var/lib/postgresql/data", Source: &overrideSource, SourceIsHostPath: &overrideSourceIsHostPath, State: ServiceComponentOverlayOverride}},
			Resources: &ServiceComponentResources{LimitCPUs: &overrideCPUs, State: ServiceComponentOverlayOverride},
			Endpoints: []ServiceComponentEndpoint{{Protocol: "tcp", ContainerPort: basePort, Mode: &mode, ListenPort: &overridePort, State: ServiceComponentOverlayOverride}},
		}},
		nil,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if hash == "" {
		t.Fatal("effective plan hash must be populated")
	}
	component := plan.Components[0]
	if component.Env[0].Value != overrideValue || component.Mounts[0].Source != overrideSource {
		t.Fatalf("unexpected merged component: %#v", component)
	}
	if !component.Mounts[0].SourceIsHostPath {
		t.Fatal("mount source must be rendered as a host path")
	}
	if component.Resources.LimitCPUs == nil || *component.Resources.LimitCPUs != overrideCPUs {
		t.Fatalf("resource override = %#v", component.Resources)
	}
	endpoint := component.Endpoints[0]
	if endpoint.Protocol != "tcp" || endpoint.ContainerPort != basePort || endpoint.Mode != mode || endpoint.ListenPort == nil || *endpoint.ListenPort != overridePort {
		t.Fatalf("endpoint overlay must retain the declaration contract: %#v", endpoint)
	}
}

func TestEffectiveServicePlanHashTracksTraefikNetworkOption(t *testing.T) {
	plan := EffectiveServicePlan{
		Application: Application{Code: "demo", Kind: "standard"},
		Version:     Version{Label: "v1"},
		Service:     Service{Code: "demo-default"},
		Gateway: &GatewayConfig{
			NetworkName: "traefik", RestApiUrl: "http://127.0.0.1:8080",
			InternalDomain: "example.com", DefaultEntrypoint: "websecure", TLSMode: "letsencrypt",
		},
		Components: []EffectiveServiceComponent{{
			Name: "web", Image: "nginx:latest",
			Endpoints: []VersionComponentEndpoint{{Protocol: "http", ContainerPort: 80, Mode: "gateway"}},
		}},
	}
	original, err := EffectiveServicePlanHash(plan)
	if err != nil {
		t.Fatal(err)
	}
	plan.Gateway.InternalDomain = "changed.example.com"
	withGatewayPolicyChange, err := EffectiveServicePlanHash(plan)
	if err != nil {
		t.Fatal(err)
	}
	if withGatewayPolicyChange != original {
		t.Fatalf("gateway policy changed plan hash: original=%s changed=%s", original, withGatewayPolicyChange)
	}
	plan.Gateway = nil
	withoutGatewayProjection, err := EffectiveServicePlanHash(plan)
	if err != nil {
		t.Fatal(err)
	}
	if withoutGatewayProjection != original {
		t.Fatalf("service detail and deployment plan hashes differ: detail=%s deployment=%s", withoutGatewayProjection, original)
	}
	disabled := false
	plan.JoinTraefikNetwork = &disabled
	withoutNetwork, err := EffectiveServicePlanHash(plan)
	if err != nil {
		t.Fatal(err)
	}
	if withoutNetwork == original {
		t.Fatalf("Traefik network option did not change plan hash: enabled=%s disabled=%s", original, withoutNetwork)
	}
}

func TestBuildEffectiveServicePlanAppliesTombstones(t *testing.T) {
	value := "value"
	source := "/srv/data"
	cpus := "1"
	port := 8080
	declaration := VersionComponent{
		Id: "component-web", VersionId: "version-1", Name: "web", Image: "nginx",
		Env:       []VersionComponentEnv{{Key: "FEATURE", Value: value}},
		Mounts:    []VersionComponentMount{{SourceType: "directory", Source: source, Target: "/data"}},
		Resources: &VersionComponentResources{LimitCPUs: &cpus},
		Endpoints: []VersionComponentEndpoint{{Protocol: "http", ContainerPort: port, Mode: "host", ListenPort: &port}},
	}
	plan, _, err := BuildEffectiveServicePlan(
		Application{Id: "app-1", Code: "demo", Kind: "standard"},
		Version{Id: "version-1", ApplicationId: "app-1"},
		Service{Id: "service-1", ApplicationId: "app-1", VersionId: "version-1"},
		[]VersionComponent{declaration},
		[]ServiceComponent{{
			Id: "service-component-web", ServiceId: "service-1", SourceVersionComponentId: declaration.Id, ComponentName: declaration.Name,
			Env:       []ServiceComponentEnv{{Key: "FEATURE", State: ServiceComponentOverlayDeleted}},
			Mounts:    []ServiceComponentMount{{Target: "/data", State: ServiceComponentOverlayDeleted}},
			Resources: &ServiceComponentResources{State: ServiceComponentOverlayDeleted},
			Endpoints: []ServiceComponentEndpoint{{Protocol: "http", ContainerPort: port, State: ServiceComponentOverlayDeleted}},
		}},
		nil,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	component := plan.Components[0]
	if len(component.Env) != 0 || len(component.Mounts) != 0 || component.Resources != nil {
		t.Fatalf("tombstones must suppress declared runtime values: %#v", component)
	}
	endpoint := component.Endpoints[0]
	if endpoint.Mode != "internal" || endpoint.BindAddress != nil || endpoint.ListenPort != nil || endpoint.Entrypoint != nil || endpoint.PathPrefix != nil {
		t.Fatalf("deleted endpoint = %#v, want internal without runtime values", endpoint)
	}
}

func TestBuildEffectiveServicePlanRejectsUndeclaredOverlay(t *testing.T) {
	_, _, err := BuildEffectiveServicePlan(
		Application{Id: "app-1", Code: "demo", Kind: "standard"},
		Version{Id: "version-1", ApplicationId: "app-1"},
		Service{Id: "service-1", ApplicationId: "app-1", VersionId: "version-1"},
		[]VersionComponent{{Id: "component-web", VersionId: "version-1", Name: "web", Image: "nginx"}},
		[]ServiceComponent{{
			Id: "service-component-web", ServiceId: "service-1", SourceVersionComponentId: "component-web", ComponentName: "web",
			Env: []ServiceComponentEnv{{Key: "UNDECLARED", State: ServiceComponentOverlayDeleted}},
		}},
		nil,
		nil,
	)
	if err == nil || !strings.Contains(err.Error(), "undeclared environment") {
		t.Fatalf("error = %v, want undeclared environment rejection", err)
	}
}

func TestBuildEffectiveServicePlanKeepsGatewayApiEndpointConfiguration(t *testing.T) {
	defaultPort := 18080
	listenPort := 8080
	mode := "host"
	plan, _, err := BuildEffectiveServicePlan(
		Application{Id: "gateway-app", Code: "traefik", Kind: "gateway"},
		Version{Id: "version-1", ApplicationId: "gateway-app"},
		Service{Id: "service-1", ApplicationId: "gateway-app", VersionId: "version-1"},
		[]VersionComponent{{
			Id: "component-traefik", VersionId: "version-1", Name: "traefik", Image: "traefik:3.6",
			Endpoints: []VersionComponentEndpoint{{
				Protocol: "tcp", ContainerPort: 8080, Mode: "local", ListenPort: &defaultPort,
			}},
		}},
		[]ServiceComponent{{
			Id: "service-component-traefik", ServiceId: "service-1", SourceVersionComponentId: "component-traefik", ComponentName: "traefik",
			Endpoints: []ServiceComponentEndpoint{{
				Protocol: "tcp", ContainerPort: 8080, Mode: &mode, ListenPort: &listenPort, State: ServiceComponentOverlayOverride,
			}},
		}},
		nil,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	endpoint := plan.Components[0].Endpoints[0]
	if endpoint.Mode != "host" || endpoint.ListenPort == nil || *endpoint.ListenPort != listenPort {
		t.Fatalf("gateway api endpoint configuration changed: %#v", endpoint)
	}
}

func TestBuildEffectiveServicePlanResolvesSharedServiceEnvironment(t *testing.T) {
	declarations := []VersionComponent{
		{Id: "component-api", VersionId: "version-1", Name: "api", Image: "api:latest", Env: []VersionComponentEnv{{Key: "DATABASE_PASSWORD", Value: "${SHARED_PASSWORD:?required}"}}},
		{Id: "component-worker", VersionId: "version-1", Name: "worker", Image: "worker:latest", Env: []VersionComponentEnv{{Key: "DATABASE_PASSWORD", Value: "${SHARED_PASSWORD}"}}},
		{Id: "component-sidecar", VersionId: "version-1", Name: "sidecar", Image: "sidecar:latest", Env: []VersionComponentEnv{{Key: "DATABASE_PASSWORD", Value: "${SHARED_PASSWORD}"}}},
	}
	override := "component-only"
	plan, _, err := BuildEffectiveServicePlan(
		Application{Id: "app-1", Code: "demo", Kind: "standard"},
		Version{Id: "version-1", ApplicationId: "app-1"},
		Service{Id: "service-1", ApplicationId: "app-1", VersionId: "version-1"},
		declarations,
		[]ServiceComponent{
			{Id: "service-component-api", ServiceId: "service-1", SourceVersionComponentId: "component-api", ComponentName: "api"},
			{Id: "service-component-worker", ServiceId: "service-1", SourceVersionComponentId: "component-worker", ComponentName: "worker"},
			{Id: "service-component-sidecar", ServiceId: "service-1", SourceVersionComponentId: "component-sidecar", ComponentName: "sidecar", Env: []ServiceComponentEnv{{Key: "DATABASE_PASSWORD", Value: &override, State: ServiceComponentOverlayOverride}}},
		},
		[]ServiceEnv{{Key: "SHARED_PASSWORD", Value: "shared-value"}},
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Components[0].Env[0].Value != "shared-value" || plan.Components[1].Env[0].Value != "shared-value" {
		t.Fatalf("shared service environment was not applied: %#v", plan.Components)
	}
	if plan.Components[2].Env[0].Value != override {
		t.Fatalf("component override must take precedence: %#v", plan.Components[2].Env)
	}
}

func TestBuildEffectiveServicePlanRejectsMissingRequiredServiceEnvironment(t *testing.T) {
	_, _, err := BuildEffectiveServicePlan(
		Application{Id: "app-1", Code: "demo", Kind: "standard"},
		Version{Id: "version-1", ApplicationId: "app-1"},
		Service{Id: "service-1", ApplicationId: "app-1", VersionId: "version-1"},
		[]VersionComponent{{Id: "component-api", VersionId: "version-1", Name: "api", Image: "api:latest", Env: []VersionComponentEnv{{Key: "DATABASE_PASSWORD", Value: "${SHARED_PASSWORD:?required}"}}}},
		[]ServiceComponent{{Id: "service-component-api", ServiceId: "service-1", SourceVersionComponentId: "component-api", ComponentName: "api"}},
		nil,
		nil,
	)
	if err == nil || !strings.Contains(err.Error(), "requires service environment SHARED_PASSWORD") {
		t.Fatalf("error = %v, want missing service environment", err)
	}
}

func TestBuildEffectiveServiceEndpointsSkipsEnvEvaluationAndValidatesOverlays(t *testing.T) {
	listenPort := 18080
	mode := "host"
	service := Service{Id: "service-1", ApplicationId: "app-1", VersionId: "version-1"}
	declarations := []VersionComponent{{
		Id: "comp-api", VersionId: "version-1", Name: "api", Image: "api:latest",
		Env:       []VersionComponentEnv{{Key: "REQUIRED_SECRET", Value: "${MISSING_REQUIRED:?required}"}},
		Endpoints: []VersionComponentEndpoint{{Protocol: "http", ContainerPort: 8080, Mode: "gateway"}},
	}}
	overlays := []ServiceComponent{{
		Id: "sc-api", ServiceId: "service-1", SourceVersionComponentId: "comp-api", ComponentName: "api",
		Endpoints: []ServiceComponentEndpoint{{Protocol: "http", ContainerPort: 8080, Mode: &mode, ListenPort: &listenPort, State: ServiceComponentOverlayOverride}},
	}}

	components, err := BuildEffectiveServiceEndpoints(service, declarations, overlays)
	if err != nil {
		t.Fatalf("BuildEffectiveServiceEndpoints should not evaluate env placeholders: %v", err)
	}
	if len(components) != 1 || components[0].Name != "api" || components[0].SourceComponentId != "comp-api" || components[0].ServiceComponentId != "sc-api" {
		t.Fatalf("unexpected components: %+v", components)
	}
	if len(components[0].Endpoints) != 1 || components[0].Endpoints[0].Mode != "host" || components[0].Endpoints[0].ListenPort == nil || *components[0].Endpoints[0].ListenPort != listenPort {
		t.Fatalf("unexpected endpoints: %+v", components[0].Endpoints)
	}

	if _, err := BuildEffectiveServiceEndpoints(service, declarations, []ServiceComponent{{
		Id: "sc-wrong-svc", ServiceId: "other-service", SourceVersionComponentId: "comp-api", ComponentName: "api",
	}}); err == nil || !strings.Contains(err.Error(), "does not belong to service") {
		t.Fatalf("wrong service overlay error = %v", err)
	}
	if _, err := BuildEffectiveServiceEndpoints(service, declarations, []ServiceComponent{
		overlays[0],
		{Id: "sc-extra", ServiceId: "service-1", SourceVersionComponentId: "comp-extra", ComponentName: "extra"},
	}); err == nil || !strings.Contains(err.Error(), "does not match selected version") {
		t.Fatalf("mismatched overlay count error = %v", err)
	}
}

func TestEffectiveServicePlanHashIncludesArtifactRegistryId(t *testing.T) {
	regA, regB := "reg-a", "reg-b"
	base := EffectiveServicePlan{
		Application: Application{Code: "demo", Kind: "standard"},
		Version:     Version{Label: "v1"},
		Service:     Service{Code: "demo"},
		Components: []EffectiveServiceComponent{
			{Name: "api", Image: "harbor.example.test/team/api:v1", PullPolicy: "missing"},
		},
	}
	hashNil, err := EffectiveServicePlanHash(base)
	if err != nil {
		t.Fatal(err)
	}
	base.Components[0].ArtifactRegistryId = &regA
	hashA, err := EffectiveServicePlanHash(base)
	if err != nil {
		t.Fatal(err)
	}
	base.Components[0].ArtifactRegistryId = &regB
	hashB, err := EffectiveServicePlanHash(base)
	if err != nil {
		t.Fatal(err)
	}
	if hashNil == hashA || hashA == hashB {
		t.Fatalf("expected distinct hashes for nil/%s/%s, got %s, %s, %s", regA, regB, hashNil, hashA, hashB)
	}
}
