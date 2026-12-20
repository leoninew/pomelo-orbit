package deploymentsvc

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	status "github.com/leoninew/pomelo-orbit/internal/common/constant"
	"github.com/leoninew/pomelo-orbit/internal/config"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"gopkg.in/yaml.v3"
)

func TestEnrichGatewayPlanPreservesDeclarationOwnership(t *testing.T) {
	for _, scenario := range []string{"success", "missing-token", "invalid-resolver"} {
		t.Run(scenario, func(t *testing.T) {
			declaration := testGatewayEnrichmentPlan("dns", "ops@example.test", "new-token")
			declaration.Components[0].Env = []model.VersionComponentEnv{{Key: gatewayDNSApiEnvKey, Value: "old-token"}}
			declaration.Components[0].Mounts[1].ReadOnly = false
			if scenario == "missing-token" {
				declaration.Gateway.DNSApiToken = ""
			}
			if scenario == "invalid-resolver" {
				declaration.Components[0].Mounts[0].Content = "providers: {}\n"
			}
			before, err := json.Marshal(declaration)
			if err != nil {
				t.Fatal(err)
			}
			plan := declaration
			err = enrichGatewayPlan(&plan)
			if (err != nil) != (scenario != "success") {
				t.Fatalf("enrichment error = %v", err)
			}
			after, err := json.Marshal(declaration)
			if err != nil {
				t.Fatal(err)
			}
			if string(before) != string(after) {
				t.Fatal("enrichment mutated shared declarations")
			}
			if scenario != "success" {
				if !reflect.DeepEqual(plan, declaration) {
					t.Fatal("failed enrichment partially updated the plan")
				}
				return
			}
			if plan.Components[0].Env[0].Value != "new-token" || !plan.Components[0].Mounts[1].ReadOnly {
				t.Fatal("successful enrichment did not publish managed settings")
			}
		})
	}
}

func TestRenderPreparedGatewayPlanPreservesPlan(t *testing.T) {
	plan := testGatewayEnrichmentPlan("dns", "ops@example.test", "token")
	plan.Components[0].Image = "traefik:3.6"
	if err := enrichGatewayPlan(&plan); err != nil {
		t.Fatal(err)
	}
	before, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	result, err := RenderComposeDetailed(context.Background(), RenderInput{Plan: plan, LogicalSvcDir: "/preview"})
	if err != nil {
		t.Fatal(err)
	}
	after, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) || result.ResolvedMounts[0].Content != plan.Components[0].Mounts[0].Content {
		t.Fatal("rendering changed prepared plan or static configuration")
	}
}

func TestEnrichGatewayPlanPatchesDeclaredResolverAndInjectsDNSToken(t *testing.T) {
	plan := testGatewayEnrichmentPlan("http-dns", "ops@example.test", "cfat_gateway_token")
	template, err := os.ReadFile("../../../../" + config.DefaultTraefikConfigFile)
	if err != nil {
		t.Fatal(err)
	}
	plan.Components[0].Mounts[0].Content = string(template)
	if err := enrichGatewayPlan(&plan); err != nil {
		t.Fatal(err)
	}
	component := plan.Components[0]
	type staticConfig struct {
		Providers struct {
			File struct {
				Directory string `yaml:"directory"`
				Watch     bool   `yaml:"watch"`
			} `yaml:"file"`
			Rest any `yaml:"rest"`
		} `yaml:"providers"`
		EntryPoints      map[string]any `yaml:"entryPoints"`
		Resolvers        map[string]any `yaml:"certificatesResolvers"`
		ServersTransport map[string]any `yaml:"serversTransport"`
	}
	var before, after staticConfig
	if err := yaml.Unmarshal(template, &before); err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal([]byte(component.Mounts[0].Content), &after); err != nil {
		t.Fatal(err)
	}
	if after.Providers.File.Directory != model.GatewayRouteConfigTarget || !after.Providers.File.Watch || after.Providers.Rest != nil {
		t.Fatalf("managed providers = %+v", after.Providers)
	}
	for _, name := range []string{"web", "websecure"} {
		if before.EntryPoints[name] == nil || !reflect.DeepEqual(before.EntryPoints[name], after.EntryPoints[name]) {
			t.Fatalf("entryPoints.%s changed: %v -> %v", name, before.EntryPoints[name], after.EntryPoints[name])
		}
	}
	if before.ServersTransport == nil || !reflect.DeepEqual(before.ServersTransport, after.ServersTransport) {
		t.Fatalf("serversTransport changed: %v -> %v", before.ServersTransport, after.ServersTransport)
	}
	if !strings.Contains(component.Mounts[0].Content, `email: "ops@example.test"`) {
		t.Fatalf("resolver email was not patched: %s", component.Mounts[0].Content)
	}
	if after.Resolvers["letsencrypt"] == nil || after.Resolvers["letsencrypt-dns"] == nil {
		t.Fatalf("declared resolver structure changed: %s", component.Mounts[0].Content)
	}
	if len(component.Env) != 1 || component.Env[0].Key != gatewayDNSApiEnvKey || component.Env[0].Value != "cfat_gateway_token" {
		t.Fatalf("effective environment = %#v", component.Env)
	}
}

func TestEnrichGatewayBaseProfileDoesNotRequireEmailOrToken(t *testing.T) {
	plan := testGatewayEnrichmentPlan("", "", "")
	if err := enrichGatewayPlan(&plan); err != nil {
		t.Fatal(err)
	}
	if len(plan.Components[0].Env) != 0 {
		t.Fatalf("base profile added environment: %#v", plan.Components[0].Env)
	}
}

func TestEnrichGatewayPlanReplacesManagedProviderAndMounts(t *testing.T) {
	plan := testGatewayEnrichmentPlan("", "", "")
	plan.Components[0].Mounts[0].Content = `api:
  dashboard: true
entryPoints:
  web:
    address: ":8081"
providers:
  providersThrottleDuration: 3s
  docker:
    endpoint: unix:///var/run/docker.sock
    exposedByDefault: false
    network: custom-network
  rest:
    insecure: true
  file:
    filename: /obsolete/routes.yaml
    watch: false
log:
  level: DEBUG
certificatesResolvers:
  custom:
    acme:
      email: custom@example.test
      storage: /letsencrypt/custom.json
`
	plan.Components[0].Mounts[0].IgnoreIfExists = true
	plan.Components[0].Mounts[1] = model.VersionComponentMount{SourceType: "named_volume", Source: "obsolete", Target: model.GatewayRouteConfigTarget}
	plan.Components[0].Mounts[2].ReadOnly = false
	plan.Components[0].Mounts = append(plan.Components[0].Mounts[:3], model.VersionComponentMount{SourceType: "directory", Source: "./custom", Target: "/custom", ReadOnly: true})
	customMount := plan.Components[0].Mounts[3]
	var before map[string]any
	if err := yaml.Unmarshal([]byte(plan.Components[0].Mounts[0].Content), &before); err != nil {
		t.Fatal(err)
	}
	if err := enrichGatewayPlan(&plan); err != nil {
		t.Fatal(err)
	}
	var after map[string]any
	if err := yaml.Unmarshal([]byte(plan.Components[0].Mounts[0].Content), &after); err != nil {
		t.Fatal(err)
	}
	providers := after["providers"].(map[string]any)
	if _, found := providers["rest"]; found {
		t.Fatal("REST provider is still enabled")
	}
	if !reflect.DeepEqual(providers["file"], map[string]any{"directory": model.GatewayRouteConfigTarget, "watch": true}) {
		t.Fatalf("File provider = %#v", providers["file"])
	}
	delete(providers, "file")
	delete(before["providers"].(map[string]any), "file")
	delete(before["providers"].(map[string]any), "rest")
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("unmanaged static config changed: %#v", after)
	}
	if !plan.Components[0].Mounts[0].IgnoreIfExists {
		t.Fatal("static config lost its preserve policy")
	}
	for _, want := range []model.VersionComponentMount{
		{SourceType: "directory", Source: model.GatewayRouteConfigSource, Target: model.GatewayRouteConfigTarget, ReadOnly: true},
		{SourceType: "directory", Source: "./gateway/certs", Target: "/etc/traefik/certs", ReadOnly: true},
		{SourceType: "directory", Source: "./gateway/acme", Target: "/letsencrypt"},
		customMount,
	} {
		found := false
		for _, mount := range plan.Components[0].Mounts {
			if reflect.DeepEqual(mount, want) {
				found = true
			}
		}
		if !found {
			t.Fatalf("missing mount: %+v", want)
		}
	}
	if len(plan.Components[0].Mounts) != 5 {
		t.Fatalf("mounts = %+v", plan.Components[0].Mounts)
	}
	hash, err := model.EffectiveServicePlanHash(plan)
	if err != nil {
		t.Fatal(err)
	}
	if err := enrichGatewayPlan(&plan); err != nil {
		t.Fatal(err)
	}
	repeatedHash, err := model.EffectiveServicePlanHash(plan)
	if err != nil {
		t.Fatal(err)
	}
	if hash != repeatedHash {
		t.Fatal("repeated enrichment changed the deployment plan hash")
	}
}

func testGatewayEnrichmentPlan(profile, email, token string) model.EffectiveServicePlan {
	role := profile
	if role == "" {
		role = "base"
	}
	versionId := "version-" + role
	return model.EffectiveServicePlan{
		Application: model.Application{Id: "gateway-1", Code: "traefik", Kind: status.ApplicationKindGateway},
		Version:     model.Version{Id: versionId},
		Gateway: &model.GatewayConfig{
			ApplicationId: "gateway-1", NetworkName: "traefik", AcmeProfile: profile, AcmeEmail: email, DNSApiToken: token,
			InternalDomain: "example.test", DefaultEntrypoint: "web",
			VersionBindings: []model.GatewayVersionBinding{{Profile: role, VersionId: versionId}},
		},
		Components: []model.EffectiveServiceComponent{{
			Name: "traefik",
			Mounts: []model.VersionComponentMount{{
				SourceType: "controlled_file", Source: "./traefik.yml", Target: gatewayMountTargetTraefikYml, Mode: "0644", Content: `providers:
  file:
    directory: /etc/traefik/dynamic
    watch: true
certificatesResolvers:
  letsencrypt:
    acme:
      email: ""
  letsencrypt-dns:
    acme:
      email: ""
`,
			},
				{SourceType: "directory", Source: model.GatewayRouteConfigSource, Target: model.GatewayRouteConfigTarget, ReadOnly: true},
				{SourceType: "directory", Source: "./gateway/certs", Target: "/etc/traefik/certs", ReadOnly: true},
				{SourceType: "directory", Source: "./gateway/acme", Target: "/letsencrypt"},
			},
		}},
	}
}
