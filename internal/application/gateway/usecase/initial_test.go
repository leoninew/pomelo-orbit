package gatewaysvc

import (
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/leoninew/pomelo-orbit/internal/config"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"gopkg.in/yaml.v3"
)

const testTraefikConfigPath = "../../../../" + config.DefaultTraefikConfigFile

func readTestTraefikTemplate(t *testing.T) []byte {
	t.Helper()
	template, err := os.ReadFile(testTraefikConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	return template
}

func TestBuildInitialGatewayVersionsDeclareStaticTopology(t *testing.T) {
	versions, err := buildInitialGatewayVersions("gateway-1", "traefik:3.6", "missing", "traefik", "traefik", readTestTraefikTemplate(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(versions) != 4 {
		t.Fatalf("initial versions = %#v", versions)
	}
	roles := map[string]bool{}
	for _, version := range versions {
		roles[version.Role] = true
		component := version.Component
		if component.VersionId != version.Version.Id || component.Name != "traefik" || component.Image != "traefik:3.6" || component.PullPolicy != "missing" {
			t.Fatalf("initial component = %#v", component)
		}
		if len(component.Mounts) != 5 || len(component.Endpoints) != 3 {
			t.Fatalf("initial component topology = %#v", component)
		}
		routeMount := component.Mounts[4]
		if routeMount.Source != model.GatewayRouteConfigSource || routeMount.Target != model.GatewayRouteConfigTarget || !routeMount.ReadOnly {
			t.Fatalf("initial Route mount = %+v", routeMount)
		}
	}
	for _, role := range []string{"base", "http", "dns", "http-dns"} {
		if !roles[role] {
			t.Fatalf("missing initial Gateway Version role %q", role)
		}
	}
}

func TestInitialGatewayProfileStaticConfigsAreValidYAML(t *testing.T) {
	template := readTestTraefikTemplate(t)
	const network = "project-gateway"
	for _, profile := range []struct {
		role      string
		resolvers []string
	}{
		{"base", nil},
		{"http", []string{"letsencrypt"}},
		{"dns", []string{"letsencrypt-dns"}},
		{"http-dns", []string{"letsencrypt", "letsencrypt-dns"}},
	} {
		t.Run(profile.role, func(t *testing.T) {
			var document struct {
				EntryPoints map[string]struct {
					Transport struct {
						RespondingTimeouts map[string]string `yaml:"respondingTimeouts"`
					} `yaml:"transport"`
				} `yaml:"entryPoints"`
				ServersTransport struct {
					MaxIdleConnsPerHost int               `yaml:"maxIdleConnsPerHost"`
					ForwardingTimeouts  map[string]string `yaml:"forwardingTimeouts"`
				} `yaml:"serversTransport"`
				Providers struct {
					Docker struct {
						Network string `yaml:"network"`
					} `yaml:"docker"`
					File struct {
						Directory string `yaml:"directory"`
						Watch     bool   `yaml:"watch"`
					} `yaml:"file"`
				} `yaml:"providers"`
				CertificatesResolvers yaml.Node `yaml:"certificatesResolvers"`
			}
			content, err := renderTraefikStaticConfig(template, profile.role, network)
			if err != nil {
				t.Fatal(err)
			}
			if err := yaml.Unmarshal([]byte(content), &document); err != nil {
				t.Fatalf("parse static config: %v", err)
			}
			for _, name := range []string{"web", "websecure"} {
				timeouts := document.EntryPoints[name].Transport.RespondingTimeouts
				if !maps.Equal(timeouts, map[string]string{"readTimeout": "600s", "writeTimeout": "0s", "idleTimeout": "180s"}) {
					t.Fatalf("%s respondingTimeouts = %v", name, timeouts)
				}
			}
			transport := document.ServersTransport
			if transport.MaxIdleConnsPerHost != 200 || !maps.Equal(transport.ForwardingTimeouts, map[string]string{"dialTimeout": "30s", "responseHeaderTimeout": "0s", "idleConnTimeout": "90s"}) {
				t.Fatalf("serversTransport = %+v", transport)
			}
			if document.Providers.Docker.Network != network {
				t.Fatalf("Docker provider network = %q", document.Providers.Docker.Network)
			}
			if document.Providers.File.Directory != model.GatewayRouteConfigTarget || !document.Providers.File.Watch {
				t.Fatalf("File provider = %+v", document.Providers.File)
			}
			if profile.role == "base" {
				if !document.CertificatesResolvers.IsZero() {
					t.Fatal("base config contains certificatesResolvers")
				}
				return
			}
			var resolvers map[string]struct {
				ACME struct {
					DNSChallenge struct {
						Provider    string   `yaml:"provider"`
						Resolvers   []string `yaml:"resolvers"`
						Propagation struct {
							DelayBeforeChecks string `yaml:"delayBeforeChecks"`
						} `yaml:"propagation"`
					} `yaml:"dnsChallenge"`
				} `yaml:"acme"`
			}
			if err := document.CertificatesResolvers.Decode(&resolvers); err != nil {
				t.Fatal(err)
			}
			if names := slices.Sorted(maps.Keys(resolvers)); !slices.Equal(names, profile.resolvers) {
				t.Fatalf("resolvers = %v, want %v", names, profile.resolvers)
			}
			if profile.role == "http" {
				return
			}
			dnsResolver := resolvers["letsencrypt-dns"].ACME.DNSChallenge
			if dnsResolver.Provider != "cloudflare" || len(dnsResolver.Resolvers) != 2 || dnsResolver.Resolvers[0] != "1.1.1.1:53" || dnsResolver.Resolvers[1] != "8.8.8.8:53" || dnsResolver.Propagation.DelayBeforeChecks != "60s" {
				t.Fatalf("DNS resolver configuration = %#v", dnsResolver)
			}
		})
	}
}

func TestRenderTraefikStaticConfigRejectsInvalidInput(t *testing.T) {
	const docker = "providers: {docker: {}}\n"
	const httpResolver = "certificatesResolvers: {letsencrypt: {}}\n"
	for _, test := range []struct{ name, template, role, wantError string }{
		{"invalid YAML", "providers: [", "base", "parse Traefik YAML"},
		{"non-mapping root", "- a\n", "base", "expected a YAML mapping"},
		{"multiple documents", docker + httpResolver + "---\n{}", "http", "single YAML document"},
		{"missing docker", "providers: {}\n" + httpResolver, "http", "providers.docker"},
		{"non-scalar network", "providers:\n  docker:\n    network: []\n" + httpResolver, "http", "providers.docker.network must be a YAML scalar"},
		{"missing resolvers", docker, "base", "certificatesResolvers"},
		{"missing required resolver", docker + httpResolver, "http-dns", "certificatesResolvers.letsencrypt-dns"},
		{"unknown role", docker + httpResolver, "other", `unknown gateway profile "other"`},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := renderTraefikStaticConfig([]byte(test.template), test.role, "traefik")
			if err == nil || !strings.Contains(err.Error(), test.wantError) {
				t.Fatalf("render error = %v, want %q", err, test.wantError)
			}
		})
	}
}
