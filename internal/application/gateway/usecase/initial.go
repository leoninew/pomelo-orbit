package gatewaysvc

import (
	"bytes"
	"fmt"
	"io"
	"slices"

	"gopkg.in/yaml.v3"

	idutil "github.com/leoninew/pomelo-orbit/internal/common/util"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

const (
	gatewayVersionRoleBase    = "base"
	gatewayVersionProfileHTTP = "http"
	gatewayVersionProfileDNS  = "dns"
	gatewayVersionProfileBoth = "http-dns"

	gatewayDockerSocketPath      = "/var/run/docker.sock"
	gatewayMountTargetTraefikYml = "/etc/traefik/traefik.yml"
	gatewayMountTargetCertDir    = "/etc/traefik/certs"
	gatewayMountTargetAcmeDir    = "/letsencrypt"

	gatewayRestApiPort     = 8080
	gatewayRestApiProtocol = "http"
)

type initialGatewayVersion struct {
	Role      string
	Version   model.Version
	Component model.VersionComponent
}

func buildInitialGatewayVersions(applicationId, image, pullPolicy, componentName, networkName string, template []byte) ([]initialGatewayVersion, error) {
	roles := []string{gatewayVersionRoleBase, gatewayVersionProfileHTTP, gatewayVersionProfileDNS, gatewayVersionProfileBoth}
	items := make([]initialGatewayVersion, 0, len(roles))
	for _, role := range roles {
		label := image
		if role != gatewayVersionRoleBase {
			label += " (" + role + ")"
		}
		version := model.Version{
			Id:               idutil.NewId(),
			ApplicationId:    applicationId,
			Label:            label,
			Status:           "unpublished",
			ComponentSummary: componentName,
		}
		component, err := buildInitialGatewayComponent(version.Id, image, pullPolicy, componentName, role, networkName, template)
		if err != nil {
			return nil, fmt.Errorf("gateway profile %q: %w", role, err)
		}
		items = append(items, initialGatewayVersion{
			Role:      role,
			Version:   version,
			Component: component,
		})
	}
	return items, nil
}

// buildInitialGatewayComponent creates an ordinary Version declaration. The
// resolver layout is fixed per profile and never derived from GatewayConfig.
func buildInitialGatewayComponent(versionId, image, pullPolicy, componentName, role, networkName string, template []byte) (model.VersionComponent, error) {
	staticConfig, err := renderTraefikStaticConfig(template, role, networkName)
	if err != nil {
		return model.VersionComponent{}, err
	}
	return model.VersionComponent{
		Id:            idutil.NewId(),
		VersionId:     versionId,
		Name:          componentName,
		Image:         image,
		PullPolicy:    pullPolicy,
		RestartPolicy: stringRef("unless-stopped"),
		Endpoints: []model.VersionComponentEndpoint{
			{Protocol: "tcp", ContainerPort: 80, Mode: "host", BindAddress: stringRef("0.0.0.0"), ListenPort: intRef(80)},
			{Protocol: "tcp", ContainerPort: 443, Mode: "host", BindAddress: stringRef("0.0.0.0"), ListenPort: intRef(443)},
			{Protocol: gatewayRestApiProtocol, ContainerPort: gatewayRestApiPort, Mode: "local", BindAddress: stringRef("127.0.0.1"), ListenPort: intRef(gatewayRestApiPort)},
		},
		Mounts: []model.VersionComponentMount{
			{SourceType: "file", Source: gatewayDockerSocketPath, SourceIsHostPath: true, Target: gatewayDockerSocketPath, ReadOnly: true},
			{SourceType: "controlled_file", Source: "./traefik.yml", Target: gatewayMountTargetTraefikYml, Content: staticConfig, Mode: "0644"},
			{SourceType: "directory", Source: "./gateway/certs", Target: gatewayMountTargetCertDir, ReadOnly: true},
			{SourceType: "directory", Source: "./gateway/acme", Target: gatewayMountTargetAcmeDir},
			{SourceType: "directory", Source: model.GatewayRouteConfigSource, Target: model.GatewayRouteConfigTarget, ReadOnly: true},
		},
	}, nil
}

func renderTraefikStaticConfig(template []byte, role, networkName string) (string, error) {
	var document yaml.Node
	decoder := yaml.NewDecoder(bytes.NewReader(template))
	if err := decoder.Decode(&document); err != nil {
		return "", fmt.Errorf("parse Traefik YAML: %w", err)
	}
	if len(document.Content) != 1 || document.Content[0].Kind != yaml.MappingNode {
		return "", fmt.Errorf("expected a YAML mapping for Traefik static config")
	}
	if err := decoder.Decode(&yaml.Node{}); err != io.EOF {
		return "", fmt.Errorf("expected a single YAML document for Traefik static config")
	}
	var values map[string]any
	if err := document.Decode(&values); err != nil {
		return "", fmt.Errorf("invalid Traefik YAML mapping: %w", err)
	}
	root := document.Content[0]
	providers, _ := mappingEntry(root, "providers")
	docker, _ := mappingEntry(providers, "docker")
	if docker == nil || docker.Kind != yaml.MappingNode {
		return "", fmt.Errorf("providers.docker must be a YAML mapping")
	}
	network, _ := mappingEntry(docker, "network")
	if network == nil {
		network = &yaml.Node{}
		docker.Content = append(docker.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "network"}, network)
	} else if network.Kind != yaml.ScalarNode {
		return "", fmt.Errorf("providers.docker.network must be a YAML scalar")
	}
	network.SetString(networkName)
	if err := selectProfileResolvers(root, role); err != nil {
		return "", err
	}
	result, err := yaml.Marshal(&document)
	if err != nil {
		return "", fmt.Errorf("marshal Traefik static config: %w", err)
	}
	return string(result), nil
}

func selectProfileResolvers(root *yaml.Node, role string) error {
	resolvers, index := mappingEntry(root, "certificatesResolvers")
	if resolvers == nil || resolvers.Kind != yaml.MappingNode {
		return fmt.Errorf("certificatesResolvers must be a YAML mapping")
	}
	var names []string
	switch role {
	case gatewayVersionRoleBase:
		root.Content = slices.Delete(root.Content, index, index+2)
		return nil
	case gatewayVersionProfileHTTP:
		names = []string{"letsencrypt"}
	case gatewayVersionProfileDNS:
		names = []string{"letsencrypt-dns"}
	case gatewayVersionProfileBoth:
		names = []string{"letsencrypt", "letsencrypt-dns"}
	default:
		return fmt.Errorf("unknown gateway profile %q", role)
	}
	var selected []*yaml.Node
	for _, name := range names {
		resolver, index := mappingEntry(resolvers, name)
		if resolver == nil || resolver.Kind != yaml.MappingNode {
			return fmt.Errorf("certificatesResolvers.%s must be a YAML mapping", name)
		}
		selected = append(selected, resolvers.Content[index], resolver)
	}
	resolvers.Content = selected
	return nil
}

func mappingEntry(mapping *yaml.Node, key string) (*yaml.Node, int) {
	if mapping != nil && mapping.Kind == yaml.MappingNode {
		for index := 0; index+1 < len(mapping.Content); index += 2 {
			if mapping.Content[index].Value == key {
				return mapping.Content[index+1], index
			}
		}
	}
	return nil, -1
}

func stringRef(value string) *string { return &value }
func intRef(value int) *int          { return &value }
