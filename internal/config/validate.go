package config

import (
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/url"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
	"unicode"

	security "github.com/leoninew/pomelo-orbit/internal/common/crypto"
	"github.com/leoninew/pomelo-orbit/internal/common/workspacepath"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

func (c Config) Validate() error {
	if err := validateGoogleConfig(c.Google); err != nil {
		return err
	}
	if err := validateServerRuntimeOriginConfig(c.Server); err != nil {
		return err
	}
	if err := validateServerListenConfig(c.Server); err != nil {
		return err
	}
	if _, err := c.Database.ParseUrl(); err != nil {
		return err
	}
	if err := validateLoggingLevel(c.Logging.Level); err != nil {
		return err
	}
	if strings.TrimSpace(c.Logging.File) == "" {
		return errors.New("logging.file is required")
	}
	if strings.ContainsAny(c.Logging.File, "\r\n\x00") {
		return errors.New("logging.file must not contain control characters")
	}
	if strings.TrimSpace(c.Logging.DeploymentRoot) == "" {
		return errors.New("logging.deployment_root is required")
	}
	if c.Logging.MaxSizeMB <= 0 {
		return errors.New("logging.max_size_mb must be positive")
	}
	if c.Logging.MaxBackups <= 0 {
		return errors.New("logging.max_backups must be positive")
	}
	if err := validateJwtSecretKey(c.Jwt.SecretKey); err != nil {
		return err
	}
	if c.Turnstile.Enabled {
		if strings.TrimSpace(c.Turnstile.SiteKey) == "" {
			return errors.New("turnstile.site_key is required when turnstile is enabled")
		}
		if strings.TrimSpace(c.Turnstile.SecretKey) == "" {
			return errors.New("turnstile.secret_key is required when turnstile is enabled")
		}
		if strings.TrimSpace(c.Turnstile.VerifyUrl) == "" {
			return errors.New("turnstile.verify_url is required when turnstile is enabled")
		}
		if err := validateHTTPUrl("turnstile.verify_url", c.Turnstile.VerifyUrl, false); err != nil {
			return err
		}
	}
	if c.Worker.PollInterval <= 0 {
		return errors.New("worker.poll_interval must be positive")
	}
	if c.Worker.LeaseDuration <= 0 {
		return errors.New("worker.lease_duration must be positive")
	}
	if c.Worker.HeartbeatInterval <= 0 {
		return errors.New("worker.heartbeat_interval must be positive")
	}
	if c.Worker.HeartbeatInterval >= c.Worker.LeaseDuration {
		return errors.New("worker.heartbeat_interval must be less than worker.lease_duration")
	}
	if c.PipelineRun.ExecutionTimeout <= 0 {
		return errors.New("pipeline_run.execution_timeout must be positive")
	}
	if c.Deployment.ExecutionTimeout <= 0 {
		return errors.New("deployment.execution_timeout must be positive")
	}
	if c.Deployment.CancelTimeout <= 0 {
		return errors.New("deployment.cancel_timeout must be positive")
	}
	if err := validateRouteConfig(c.Route); err != nil {
		return err
	}
	if err := validateWorkspaceConfig(c.Workspace); err != nil {
		return err
	}
	if err := validateOrbitConfig(c.Orbit); err != nil {
		return err
	}
	if c.Worker.MaxAttempts < 1 {
		return errors.New("worker.max_attempts must be at least 1")
	}
	if c.Worker.Concurrency < 1 {
		return errors.New("worker.concurrency must be at least 1")
	}
	if err := validateLLMConfig(c.LLM); err != nil {
		return err
	}
	if c.MCP.HTTP.SessionTimeout <= 0 {
		return errors.New("mcp.http.session_timeout must be positive")
	}
	if err := validateProjectInitializationConfig(c.ProjectInitialization); err != nil {
		return err
	}
	return nil
}

func validateGoogleConfig(cfg GoogleConfig) error {
	if cfg == (GoogleConfig{}) {
		return nil
	}
	if strings.TrimSpace(cfg.ClientId) == "" || strings.TrimSpace(cfg.ClientSecret) == "" || strings.TrimSpace(cfg.RedirectUri) == "" {
		return errors.New("google.client_id, google.client_secret and google.redirect_uri must be configured together")
	}
	callback, err := url.Parse(cfg.RedirectUri)
	if err != nil || callback.Hostname() == "" || callback.User != nil || callback.RawQuery != "" || callback.Fragment != "" || callback.Path != "/google/callback" {
		return errors.New("google.redirect_uri must be an absolute URL ending in /google/callback without credentials, query or fragment")
	}
	if callback.Scheme == "https" {
		return nil
	}
	ip := net.ParseIP(callback.Hostname())
	if callback.Scheme == "http" && (callback.Hostname() == "localhost" || (ip != nil && ip.IsLoopback())) {
		return nil
	}
	return errors.New("google.redirect_uri must use HTTPS or HTTP on localhost/loopback")
}

var windowsInitializationWorkspacePattern = regexp.MustCompile(`^[A-Za-z]:\\`)

func validateRouteConfig(cfg RouteConfig) error {
	for _, field := range []struct {
		name  string
		value time.Duration
	}{
		{"gateway_lock_timeout", cfg.GatewayLockTimeout},
		{"state_load_timeout", cfg.StateLoadTimeout},
		{"file_publication_timeout", cfg.FilePublicationTimeout},
		{"api_request_timeout", cfg.ApiRequestTimeout},
		{"reload_timeout", cfg.ReloadTimeout},
		{"configuration_match_timeout", cfg.ConfigurationMatchTimeout},
		{"recovery_timeout", cfg.RecoveryTimeout},
	} {
		if field.value <= 0 {
			return fmt.Errorf("route.%s must be positive", field.name)
		}
	}
	return nil
}

func validateProjectInitializationConfig(cfg ProjectInitializationConfig) error {
	if !validInitializationLocalWorkspaceRoot(cfg.Environment.LocalWorkspaceRoot) {
		return errors.New("project_initialization.environment.local_workspace_root must be a ~ / ~/... home path or an absolute path for the control-plane platform")
	}
	if cfg.Gateway.Image == "" {
		return errors.New("project_initialization.gateway.image is required")
	}
	if cfg.Gateway.RestApiUrl == "" {
		return errors.New("project_initialization.gateway.rest_api_url is required")
	}
	if err := validateHTTPUrl("project_initialization.gateway.rest_api_url", cfg.Gateway.RestApiUrl, false); err != nil {
		return err
	}
	if cfg.Gateway.RestApiHostUrl == "" {
		return errors.New("project_initialization.gateway.rest_api_host_url is required")
	}
	if err := validateHTTPUrl("project_initialization.gateway.rest_api_host_url", cfg.Gateway.RestApiHostUrl, false); err != nil {
		return err
	}
	if cfg.Gateway.InternalDomain == "" {
		return errors.New("project_initialization.gateway.internal_domain is required")
	}
	if strings.Contains(cfg.Gateway.InternalDomain, "://") || strings.Contains(cfg.Gateway.InternalDomain, "/") || strings.Contains(cfg.Gateway.InternalDomain, " ") {
		return errors.New("project_initialization.gateway.internal_domain must be a bare domain (e.g. lvh.me)")
	}
	if cfg.Gateway.ExternalDomain != "" && !model.IsExternalDomainSuffix(cfg.Gateway.ExternalDomain) {
		return errors.New("project_initialization.gateway.external_domain must be a valid domain suffix")
	}
	if cfg.Gateway.RestReadyTimeout <= 0 {
		return errors.New("project_initialization.gateway.rest_ready_timeout must be positive")
	}
	if cfg.Gateway.DefaultEntrypoint != "web" && cfg.Gateway.DefaultEntrypoint != "websecure" {
		return errors.New("project_initialization.gateway.default_entrypoint must be web or websecure")
	}
	if cfg.Gateway.TLSMode != "none" && cfg.Gateway.TLSMode != "letsencrypt" && cfg.Gateway.TLSMode != "tls" {
		return errors.New("project_initialization.gateway.tls_mode must be none, letsencrypt, or tls")
	}
	switch cfg.Gateway.AcmeProfile {
	case "", "http", "dns", "http-dns":
	default:
		return errors.New("project_initialization.gateway.acme_profile must be empty, http, dns, or http-dns")
	}
	if cfg.Gateway.AcmeEmail != "" {
		if _, err := mail.ParseAddress(cfg.Gateway.AcmeEmail); err != nil {
			return errors.New("project_initialization.gateway.acme_email must be a valid email address")
		}
	}
	return nil
}

func validInitializationLocalWorkspaceRoot(workspaceRoot string) bool {
	if workspaceRoot == "" || strings.ContainsAny(workspaceRoot, "\r\n") {
		return false
	}
	if workspacepath.IsHomeWorkspaceRoot(workspaceRoot) {
		return true
	}
	switch runtime.GOOS {
	case "windows":
		return windowsInitializationWorkspacePattern.MatchString(workspaceRoot)
	default:
		return path.IsAbs(filepath.ToSlash(workspaceRoot))
	}
}

func validateWorkspaceConfig(cfg WorkspaceConfig) error {
	if cfg.Root == "" {
		return errors.New("workspace.root is required")
	}
	return nil
}

func validateOrbitConfig(cfg OrbitConfig) error {
	if strings.TrimSpace(cfg.NodeId) == "" {
		return nil
	}
	_, err := NormalizeNodeId(cfg.NodeId)
	return err
}

func validateLLMConfig(cfg LLMConfig) error {
	if cfg.MaxToolCallRounds < 1 {
		return errors.New("llm.max_tool_call_rounds must be at least 1")
	}
	configured := strings.TrimSpace(cfg.BaseUrl) != "" || strings.TrimSpace(cfg.ApiKey) != "" || strings.TrimSpace(cfg.Model) != ""
	if !configured {
		return nil
	}
	if strings.TrimSpace(cfg.BaseUrl) == "" || strings.TrimSpace(cfg.ApiKey) == "" || strings.TrimSpace(cfg.Model) == "" {
		return errors.New("llm.base_url, llm.api_key, and llm.model must be configured together")
	}
	if err := validateHTTPUrl("llm.base_url", cfg.BaseUrl, false); err != nil {
		return err
	}
	if cfg.Timeout <= 0 {
		return errors.New("llm.timeout must be positive")
	}
	return nil
}

func validateServerListenConfig(cfg ServerConfig) error {
	if cfg.Port < 1 || cfg.Port > 65535 {
		return errors.New("server.port must be between 1 and 65535")
	}
	for _, r := range cfg.Host {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return errors.New("server.host must not contain whitespace or control characters")
		}
	}
	return nil
}

func validateLoggingLevel(level string) error {
	normalized := strings.ToLower(strings.TrimSpace(level))
	if normalized == "" {
		return nil
	}
	switch normalized {
	case "debug", "info", "warn", "warning", "error":
		return nil
	default:
		return errors.New("logging.level must be one of debug, info, warn, warning, or error")
	}
}

func validateServerRuntimeOriginConfig(cfg ServerConfig) error {
	if err := validateApiPathPrefixes(cfg.ApiPathPrefixes); err != nil {
		return err
	}
	if cfg.PublicUrl != "" {
		if err := validateHTTPUrl("server.public_url", cfg.PublicUrl, false); err != nil {
			return err
		}
	}
	for _, origin := range cfg.CorsAllowedOrigins {
		if err := validateHTTPUrl("server.cors_allowed_origins", origin, true); err != nil {
			return err
		}
		parsed, err := url.Parse(strings.TrimSpace(origin))
		if err != nil || strings.ContainsAny(parsed.Hostname(), "*?[]") {
			return errors.New("server.cors_allowed_origins must not contain wildcard characters")
		}
	}
	return nil
}

func validateApiPathPrefixes(prefixes []string) error {
	if len(prefixes) == 0 {
		return errors.New("server.api_path_prefixes must not be empty")
	}
	for _, prefix := range prefixes {
		if prefix == "/" {
			return errors.New("server.api_path_prefixes must not contain root path")
		}
		if !strings.HasPrefix(prefix, "/") {
			return fmt.Errorf("server.api_path_prefixes must start with /: %s", prefix)
		}
	}
	return nil
}

func validateHTTPUrl(key string, value string, originOnly bool) error {
	parsed, err := url.Parse(strings.TrimSpace(value))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return fmt.Errorf("%s must be an absolute http or https URL", key)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return fmt.Errorf("%s must use http or https scheme", key)
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return fmt.Errorf("%s must not include query or fragment", key)
	}
	if originOnly && parsed.Path != "" {
		return fmt.Errorf("%s must not include path, query, or fragment", key)
	}
	return nil
}

func validateJwtSecretKey(secretKey string) error {
	secretKey = strings.TrimSpace(secretKey)
	if secretKey == "" {
		return errors.New("jwt.secret_key is required")
	}
	if err := security.ValidateFernetKey(secretKey); err != nil {
		return fmt.Errorf("jwt.secret_key must be a valid Fernet key: %w", err)
	}
	return nil
}
