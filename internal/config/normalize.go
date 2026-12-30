package config

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/leoninew/pomelo-orbit/internal/common/workspacepath"
)

func normalizeProjectInitializationConfig(cfg *ProjectInitializationConfig) error {
	workspaceRoot, err := normalizeInitializationWorkspaceRoot(cfg.Environment.LocalWorkspaceRoot)
	if err != nil {
		return fmt.Errorf("project_initialization.environment.local_workspace_root: %w", err)
	}
	cfg.Environment.LocalWorkspaceRoot = workspaceRoot
	cfg.Gateway.Image = strings.TrimSpace(cfg.Gateway.Image)
	cfg.Gateway.RestApiUrl = strings.TrimRight(strings.TrimSpace(cfg.Gateway.RestApiUrl), "/")
	cfg.Gateway.RestApiHostUrl = strings.TrimRight(strings.TrimSpace(cfg.Gateway.RestApiHostUrl), "/")
	cfg.Gateway.InternalDomain = strings.ToLower(strings.TrimSpace(cfg.Gateway.InternalDomain))
	cfg.Gateway.ExternalDomain = strings.ToLower(strings.TrimSpace(cfg.Gateway.ExternalDomain))
	cfg.Gateway.DefaultEntrypoint = strings.TrimSpace(cfg.Gateway.DefaultEntrypoint)
	cfg.Gateway.TLSMode = strings.ToLower(strings.TrimSpace(cfg.Gateway.TLSMode))
	cfg.Gateway.AcmeProfile = strings.TrimSpace(cfg.Gateway.AcmeProfile)
	cfg.Gateway.AcmeEmail = strings.TrimSpace(cfg.Gateway.AcmeEmail)
	cfg.Gateway.DNSApiToken = strings.TrimSpace(cfg.Gateway.DNSApiToken)
	return nil
}

func normalizeInitializationWorkspaceRoot(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", errors.New("is required")
	}
	if strings.ContainsAny(value, "\r\n") {
		return "", errors.New("must not contain newlines")
	}
	if workspacepath.IsHomeWorkspaceRoot(value) {
		return value, nil
	}
	if !filepath.IsAbs(value) {
		return "", errors.New("must be an absolute path or a ~ / ~/... home path")
	}
	return filepath.Clean(value), nil
}

func normalizeWorkspaceConfig(cfg *WorkspaceConfig, orbitRoot string) error {
	root, err := normalizeWorkspacePath(orbitRoot, cfg.Root)
	if err != nil {
		return fmt.Errorf("workspace.root: %w", err)
	}
	cfg.Root = root
	return nil
}

func normalizeLoggingConfig(cfg *LoggingConfig, orbitRoot string) error {
	deploymentRoot, err := normalizeWorkspacePath(orbitRoot, cfg.DeploymentRoot)
	if err != nil {
		return fmt.Errorf("logging.deployment_root: %w", err)
	}
	cfg.DeploymentRoot = deploymentRoot
	return nil
}

func normalizeWorkspacePath(orbitRoot string, value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", errors.New("is required")
	}
	if !filepath.IsAbs(value) {
		value = filepath.Join(orbitRoot, value)
	}
	path, err := filepath.Abs(value)
	if err != nil {
		return "", fmt.Errorf("resolve absolute path: %w", err)
	}
	return filepath.Clean(path), nil
}

func normalizeOrbitConfig(cfg *OrbitConfig) {
	cfg.NodeId = strings.ToLower(strings.TrimSpace(cfg.NodeId))
}

func normalizeLogHTTPConfig(cfg *LogHTTPConfig) {
	if cfg.RequestBodyLimit <= 0 {
		cfg.RequestBodyLimit = 0
	}
	if cfg.ResponseBodyLimit <= 0 {
		cfg.ResponseBodyLimit = 0
	}
}

func normalizeServerRuntimeOriginConfig(cfg *ServerConfig) {
	cfg.PublicUrl = strings.TrimRight(strings.TrimSpace(cfg.PublicUrl), "/")
	cfg.CorsAllowedOrigins = normalizeHTTPOrigins(cfg.CorsAllowedOrigins)
	cfg.ApiPathPrefixes = normalizeApiPathPrefixes(cfg.ApiPathPrefixes)
}

func normalizeHTTPOrigins(values []string) []string {
	out := make([]string, 0, len(values))
	seen := map[string]struct{}{}
	for _, value := range values {
		value = strings.TrimRight(strings.TrimSpace(value), "/")
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}

func normalizeApiPathPrefixes(values []string) []string {
	out := make([]string, 0, len(values))
	seen := map[string]struct{}{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "/" {
			value = strings.TrimRight(value, "/")
		}
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}
