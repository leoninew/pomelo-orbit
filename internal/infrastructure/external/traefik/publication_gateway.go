package traefik

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"strconv"
	"strings"

	deploymentport "github.com/leoninew/pomelo-orbit/internal/application/deployment/port"
	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	routeport "github.com/leoninew/pomelo-orbit/internal/application/route/port"
	apperror "github.com/leoninew/pomelo-orbit/internal/common/errors"
	"github.com/leoninew/pomelo-orbit/internal/common/operation"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"gopkg.in/yaml.v3"
)

func (m *RouteManager) ValidateGateway(ctx context.Context, projectId string, gateway model.GatewayConfig, routes []model.Route) (fingerprint string, resultErr error) {
	ctx, finish := operation.StartStage(ctx, "Route sync", "validate_gateway", m.timeouts.StateLoad)
	defer func() { resultErr = finish(resultErr) }()
	target, err := m.resolveTarget(ctx, projectId)
	if err != nil {
		return "", err
	}
	container, err := m.gatewayContainer(ctx, target, gateway)
	if err != nil {
		return "", err
	}
	content, err := m.runtime.QueryAtEnvironmentRoot(ctx, target, "docker", "exec", container, "cat", "/etc/traefik/traefik.yml")
	if err != nil {
		return "", fmt.Errorf("inspect Gateway static configuration: %w", err)
	}
	var config struct {
		Providers struct {
			File struct {
				Directory string `yaml:"directory"`
				Watch     bool   `yaml:"watch"`
			} `yaml:"file"`
			Rest any `yaml:"rest"`
		} `yaml:"providers"`
		EntryPoints map[string]any `yaml:"entryPoints"`
		Resolvers   map[string]any `yaml:"certificatesResolvers"`
	}
	if err := yaml.Unmarshal([]byte(content), &config); err != nil {
		return "", err
	}
	if config.Providers.File.Directory != model.GatewayRouteConfigTarget || !config.Providers.File.Watch || config.Providers.Rest != nil {
		return "", apperror.New(apperror.KindValidation, "Gateway is not running the managed File provider configuration")
	}
	for _, route := range routes {
		if !route.Enabled {
			continue
		}
		entrypoint := "web"
		if route.Protocol == "tcp" && route.ListenPort != nil {
			entrypoint = "tcp" + strconv.Itoa(*route.ListenPort)
		} else if route.HTTPSEnabled {
			entrypoint = "websecure"
		}
		if _, found := config.EntryPoints[entrypoint]; !found {
			return "", apperror.New(apperror.KindValidation, "Gateway is missing Route entrypoint "+entrypoint)
		}
		if route.HTTPSEnabled && route.CertType == "letsencrypt" {
			resolver := "letsencrypt"
			if route.AcmeChallenge == "dns" {
				resolver = "letsencrypt-dns"
			}
			if _, found := config.Resolvers[resolver]; !found {
				return "", apperror.New(apperror.KindValidation, "Gateway is missing Route certificate resolver "+resolver)
			}
		}
	}
	output, err := m.runtime.QueryAtEnvironmentRoot(ctx, target, "docker", "inspect", container, "--format", "{{json .Mounts}}")
	if err != nil {
		return "", err
	}
	var mounts []struct {
		Source      string
		Destination string
		RW          bool
	}
	if err := json.Unmarshal([]byte(output), &mounts); err != nil {
		return "", err
	}
	physical, err := m.runtime.ComposeMountSourceDir(ctx, target, gatewayLocation(gateway))
	if err != nil {
		return "", err
	}
	managedSources := []string{physical}
	for _, spec := range []struct {
		source, target string
		writable       bool
	}{
		{"gateway/dynamic", model.GatewayRouteConfigTarget, false}, {"gateway/certs", "/etc/traefik/certs", false}, {"gateway/acme", "/letsencrypt", true},
	} {
		expected, err := m.runtime.ComposeMountSourceDir(ctx, target, deploymentport.ServiceLocation{Code: gateway.RuntimeServiceCode, Directory: path.Join(gateway.RuntimeDirectory, spec.source)})
		if err != nil {
			return "", err
		}
		managedSources = append(managedSources, expected)
		found := false
		for _, mount := range mounts {
			if mount.Destination == spec.target && strings.EqualFold(strings.ReplaceAll(mount.Source, "\\", "/"), strings.ReplaceAll(expected, "\\", "/")) && mount.RW == spec.writable {
				found = true
			}
		}
		if !found {
			return "", apperror.New(apperror.KindValidation, "Gateway is missing the declared managed directory mount: "+spec.target)
		}
	}
	return digest([]byte(target.Environment.Id + ":" + strconv.FormatInt(target.Environment.TargetRevision, 10) + "\x00" + content + "\x00" + strings.Join(managedSources, "\x00"))), nil
}

func (m *RouteManager) gatewayContainer(ctx context.Context, target environmentport.Target, gateway model.GatewayConfig) (string, error) {
	container, err := m.runtime.Query(ctx, target, gatewayLocation(gateway), "docker", "compose", "ps", "-q", model.GatewayComponentName())
	if err != nil {
		cause := fmt.Errorf("resolve running Gateway container: %w", err)
		if diagnostic := strings.TrimSpace(container); diagnostic != "" {
			const maxDiagnosticBytes = 4 * 1024
			if len(diagnostic) > maxDiagnosticBytes {
				diagnostic = "...\n" + diagnostic[len(diagnostic)-maxDiagnosticBytes:]
			}
			cause = fmt.Errorf("%w\n%s", cause, diagnostic)
		}
		return "", apperror.WrapWithCode(apperror.KindUnavailable, "route_sync_gateway_unavailable", "Failed to query the Gateway container. Check Docker, Docker Compose, and the Gateway deployment on the target host.", cause)
	}
	container = strings.TrimSpace(container)
	if container == "" || strings.ContainsAny(container, "\r\n ") {
		return "", apperror.NewWithCode(apperror.KindUnavailable, "route_sync_gateway_not_running", "The Gateway container is not running. Start or deploy the Gateway before syncing Routes.")
	}
	return container, nil
}

func (m *RouteManager) reloadFileProvider(ctx context.Context, target environmentport.Target, gateway model.GatewayConfig) (resultErr error) {
	ctx, finish := operation.StartStage(ctx, "Route sync", "reload", m.timeouts.Reload)
	defer func() { resultErr = finish(resultErr) }()
	required := target.IsSSH() && target.Environment.Platform == model.EnvironmentPlatformWindows
	if target.IsLocal() {
		physical, err := m.runtime.ComposeMountSourceDir(ctx, target, gatewayLocation(gateway))
		if err != nil {
			return apperror.WrapWithCode(apperror.KindInternal, "route_sync_reload_failed", "Failed to resolve the Gateway mount source for configuration reload", err)
		}
		// DooD can expose a Windows bind mount to an Orbit process running on Linux.
		required = isWindowsMountSource(physical)
	}
	if !required {
		return nil
	}
	container, err := m.gatewayContainer(ctx, target, gateway)
	if err == nil {
		_, err = m.runtime.QueryAtEnvironmentRoot(ctx, target, "docker", "kill", "--signal=HUP", container)
	}
	if err != nil {
		return apperror.WrapWithCode(apperror.KindInternal, "route_sync_reload_failed", "Failed to reload the Traefik File provider", err)
	}
	return nil
}

func isWindowsMountSource(source string) bool {
	source = strings.ReplaceAll(source, "\\", "/")
	if len(source) >= 3 && source[1] == ':' && source[2] == '/' || strings.HasPrefix(source, "//") {
		return true
	}
	for _, prefix := range []string{"/run/desktop/mnt/host/", "/host_mnt/"} {
		if rest, ok := strings.CutPrefix(source, prefix); ok && len(rest) >= 2 && rest[1] == '/' && (rest[0] >= 'a' && rest[0] <= 'z' || rest[0] >= 'A' && rest[0] <= 'Z') {
			return true
		}
	}
	return false
}

func (m *RouteManager) loadFileConfiguration(ctx context.Context, projectId string, gateway model.GatewayConfig, target environmentport.Target, body []byte, absent ...routeResource) error {
	if err := m.reloadFileProvider(ctx, target, gateway); err != nil {
		return err
	}
	return m.waitConfiguration(ctx, projectId, gateway, body, absent...)
}

func validCertificateRevision(revision string) bool {
	if len(revision) != sha256.Size*2 {
		return false
	}
	_, err := hex.DecodeString(revision)
	return err == nil
}

func readCertificateRevision(ctx context.Context, target environmentport.Target, files deploymentport.WorkspaceFiles, base string, item routeport.Publication) (string, error) {
	if !validCertificateRevision(item.CertificateRevision) {
		return "", errors.New("invalid Route certificate revision")
	}
	directory := path.Join(base, "gateway", "certs", model.GatewayRouteCertificateDirectory(item.Route.Id), item.CertificateRevision)
	cert, err := files.ReadFile(ctx, target, path.Join(directory, "cert.pem"))
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	key, err := files.ReadFile(ctx, target, path.Join(directory, "key.pem"))
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return digest(append(append(cert, 0), key...)), nil
}

func (m *RouteManager) ensureCertificateVersion(ctx context.Context, target environmentport.Target, files deploymentport.WorkspaceFiles, base string, route model.Route) error {
	directory := path.Join(base, "gateway", "certs", model.GatewayRouteCertificateDirectory(route.Id), certificateRevision(route))
	missing := []deploymentport.WorkspaceFile{}
	for name, content := range map[string]string{"cert.pem": *route.CertPEM, "key.pem": *route.CertKey} {
		filename := path.Join(directory, name)
		body, err := files.ReadFile(ctx, target, filename)
		if os.IsNotExist(err) {
			missing = append(missing, deploymentport.WorkspaceFile{Path: filename, Content: []byte(content), Mode: 0o600, IgnoreIfExists: true})
			continue
		}
		if err != nil {
			return err
		}
		if string(body) != content {
			return apperror.NewWithCode(apperror.KindConflict, "route_sync_certificate_changed", "An immutable Route certificate version was modified")
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return m.runtime.SyncFiles(ctx, target, directory, missing, "")
}

func (m *RouteManager) cleanupCertificateVersions(ctx context.Context, target environmentport.Target, files deploymentport.WorkspaceFiles, base string, item routeport.Publication) error {
	root := path.Join(base, "gateway", "certs", model.GatewayRouteCertificateDirectory(item.Route.Id))
	versions, err := files.ListFiles(ctx, target, root)
	if err != nil {
		return err
	}
	for _, revision := range versions {
		if !validCertificateRevision(revision) || revision == item.CertificateRevision || item.Previous != nil && revision == item.Previous.CertificateRevision {
			continue
		}
		for _, name := range []string{"cert.pem", "key.pem"} {
			if err := files.RemoveFile(ctx, target, path.Join(root, revision, name)); err != nil {
				return err
			}
		}
	}
	return nil
}
