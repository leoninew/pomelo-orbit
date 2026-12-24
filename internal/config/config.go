package config

import (
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
	"unicode"

	mapstructure "github.com/go-viper/mapstructure/v2"
	"github.com/spf13/viper"

	security "github.com/leoninew/pomelo-orbit/internal/common/crypto"
	"github.com/leoninew/pomelo-orbit/internal/common/workspacepath"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

const (
	DefaultConfigFile        = "configs/config.yaml"
	DefaultTraefikConfigFile = "configs/traefik.yml"
	DefaultLLMTimeout        = 60 * time.Second
)

func EnvConfigFile(env string) string {
	return fmt.Sprintf("configs/config.%s.yaml", env)
}

type Config struct {
	App                   AppConfig                   `mapstructure:"app" yaml:"app"`
	Server                ServerConfig                `mapstructure:"server" yaml:"server"`
	Logging               LoggingConfig               `mapstructure:"logging" yaml:"logging"`
	Database              DatabaseConfig              `mapstructure:"database" yaml:"database"`
	Workspace             WorkspaceConfig             `mapstructure:"workspace" yaml:"workspace"`
	Route                 RouteConfig                 `mapstructure:"route" yaml:"route"`
	PipelineRun           PipelineRunConfig           `mapstructure:"pipeline_run" yaml:"pipeline_run"`
	Deployment            DeploymentConfig            `mapstructure:"deployment" yaml:"deployment"`
	Worker                WorkerConfig                `mapstructure:"worker" yaml:"worker"`
	Orbit                 OrbitConfig                 `mapstructure:"orbit" yaml:"orbit"`
	Jwt                   JwtConfig                   `mapstructure:"jwt" yaml:"jwt"`
	ProjectInitialization ProjectInitializationConfig `mapstructure:"project_initialization" yaml:"project_initialization"`
	Turnstile             TurnstileConfig             `mapstructure:"turnstile" yaml:"turnstile"`
	Google                GoogleConfig                `mapstructure:"google" yaml:"google"`
	Settings              SettingsConfig              `mapstructure:"settings" yaml:"settings"`
	LLM                   LLMConfig                   `mapstructure:"llm" yaml:"llm"`
	MCP                   MCPConfig                   `mapstructure:"mcp" yaml:"mcp"`
	Runtime               *Runtime                    `mapstructure:"-" yaml:"-"`
}

type AppConfig struct {
	Name    string `mapstructure:"name" yaml:"name"`
	Version string `mapstructure:"version" yaml:"version"`
	Env     string `mapstructure:"env" yaml:"env"`
	Debug   bool   `mapstructure:"debug" yaml:"debug"`
}

type ServerConfig struct {
	Host               string   `mapstructure:"host" yaml:"host"`
	Port               int      `mapstructure:"port" yaml:"port"`
	CorsAllowedOrigins []string `mapstructure:"cors_allowed_origins" yaml:"cors_allowed_origins"`
	ApiPathPrefixes    []string `mapstructure:"api_path_prefixes" yaml:"api_path_prefixes"`
	PublicUrl          string   `mapstructure:"public_url" yaml:"public_url"`
}

type LoggingConfig struct {
	Level          string        `mapstructure:"level" yaml:"level"`
	File           string        `mapstructure:"file" yaml:"file"`
	DeploymentRoot string        `mapstructure:"deployment_root" yaml:"deployment_root"`
	MaxSizeMB      int           `mapstructure:"max_size_mb" yaml:"max_size_mb"`
	MaxBackups     int           `mapstructure:"max_backups" yaml:"max_backups"`
	HTTP           LogHTTPConfig `mapstructure:"http" yaml:"http"`
}

type LogHTTPConfig struct {
	Enabled           bool `mapstructure:"enabled" yaml:"enabled"`
	RequestBodyLimit  int  `mapstructure:"request_body_limit" yaml:"request_body_limit"`
	ResponseBodyLimit int  `mapstructure:"response_body_limit" yaml:"response_body_limit"`
}

const (
	DatabaseDriverSQLite   = "sqlite"
	DatabaseDriverMySQL    = "mysql"
	DatabaseDriverPostgres = "postgres"
)

type DatabaseConfig struct {
	Url string `mapstructure:"url" yaml:"url"`
}

func (c DatabaseConfig) Driver() string {
	parsed, err := url.Parse(strings.TrimSpace(c.Url))
	if err != nil {
		return ""
	}
	if parsed.Scheme == "postgresql" {
		return DatabaseDriverPostgres
	}
	return parsed.Scheme
}

func (c DatabaseConfig) ParseUrl() (*url.URL, error) {
	if strings.TrimSpace(c.Url) == "" {
		return nil, errors.New("database.url is required")
	}
	parsed, err := url.Parse(strings.TrimSpace(c.Url))
	if err != nil || parsed.Opaque != "" || parsed.Fragment != "" {
		return nil, errors.New("database.url must be a valid database URL without a fragment")
	}
	if _, err := url.ParseQuery(parsed.RawQuery); err != nil {
		return nil, errors.New("database.url contains invalid query parameters")
	}
	switch parsed.Scheme {
	case DatabaseDriverSQLite:
		if parsed.Host != "" || parsed.User != nil || !strings.HasPrefix(parsed.Path, "/") || len(parsed.Path) == 1 {
			return nil, errors.New("database.url must use sqlite:///path with a non-empty file path")
		}
	case DatabaseDriverMySQL, DatabaseDriverPostgres, "postgresql":
		if parsed.Hostname() == "" || strings.TrimPrefix(parsed.Path, "/") == "" {
			return nil, errors.New("database.url must include a host and database name")
		}
	default:
		return nil, errors.New("database.url must use sqlite, mysql, postgres or postgresql scheme")
	}
	return parsed, nil
}

// WorkspaceConfig contains the Orbit workspace root. Relative values resolve
// against orbit.root; absolute values may be outside orbit.root. The runtime
// derives pipeline and deployment child directories from this single root.
type WorkspaceConfig struct {
	Root string `mapstructure:"root" yaml:"root"`
}

type RouteConfig struct {
	GatewayLockTimeout        time.Duration `mapstructure:"gateway_lock_timeout" yaml:"gateway_lock_timeout"`
	StateLoadTimeout          time.Duration `mapstructure:"state_load_timeout" yaml:"state_load_timeout"`
	FilePublicationTimeout    time.Duration `mapstructure:"file_publication_timeout" yaml:"file_publication_timeout"`
	ApiRequestTimeout         time.Duration `mapstructure:"api_request_timeout" yaml:"api_request_timeout"`
	ReloadTimeout             time.Duration `mapstructure:"reload_timeout" yaml:"reload_timeout"`
	ConfigurationMatchTimeout time.Duration `mapstructure:"configuration_match_timeout" yaml:"configuration_match_timeout"`
	RecoveryTimeout           time.Duration `mapstructure:"recovery_timeout" yaml:"recovery_timeout"`
}

type WorkerConfig struct {
	Id                string        `mapstructure:"id" yaml:"id"`
	PollInterval      time.Duration `mapstructure:"poll_interval" yaml:"poll_interval"`
	LeaseDuration     time.Duration `mapstructure:"lease_duration" yaml:"lease_duration"`
	HeartbeatInterval time.Duration `mapstructure:"heartbeat_interval" yaml:"heartbeat_interval"`
	MaxAttempts       int           `mapstructure:"max_attempts" yaml:"max_attempts"`
	Concurrency       int           `mapstructure:"concurrency" yaml:"concurrency"`
}

type PipelineRunConfig struct {
	ExecutionTimeout time.Duration `mapstructure:"execution_timeout" yaml:"execution_timeout"`
}

type DeploymentConfig struct {
	ExecutionTimeout time.Duration `mapstructure:"execution_timeout" yaml:"execution_timeout"`
	CancelTimeout    time.Duration `mapstructure:"cancel_timeout" yaml:"cancel_timeout"`
}

type OrbitConfig struct {
	Root   string `mapstructure:"root" yaml:"root"`
	NodeId string `mapstructure:"node_id" yaml:"node_id"`
}

func NormalizeNodeId(value string) (string, error) {
	normalized, err := model.NormalizeNodeId(value)
	if err != nil {
		return "", fmt.Errorf("orbit.node_id: %w", err)
	}
	return normalized, nil
}

type JwtConfig struct {
	SecretKey string `mapstructure:"secret_key" yaml:"secret_key"`
}

// ProjectInitializationConfig supplies Wizard form defaults only. Runtime
// Environment, GatewayConfig, and Gateway Version / Component values never
// fall back to this process configuration after persistence. Home paths
// (~ and ~/...) are kept as written and expanded only when local runtime uses them.
type ProjectInitializationConfig struct {
	Environment ProjectInitializationEnvironmentConfig `mapstructure:"environment" yaml:"environment"`
	Gateway     ProjectInitializationGatewayConfig     `mapstructure:"gateway" yaml:"gateway"`
}

type ProjectInitializationEnvironmentConfig struct {
	LocalWorkspaceRoot string `mapstructure:"local_workspace_root" yaml:"local_workspace_root"`
}

type ProjectInitializationGatewayConfig struct {
	Image             string        `mapstructure:"image" yaml:"image"`
	RestApiUrl        string        `mapstructure:"rest_api_url" yaml:"rest_api_url"`
	RestApiHostUrl    string        `mapstructure:"rest_api_host_url" yaml:"rest_api_host_url"`
	InternalDomain    string        `mapstructure:"internal_domain" yaml:"internal_domain"`
	ExternalDomain    string        `mapstructure:"external_domain" yaml:"external_domain"`
	RestReadyTimeout  time.Duration `mapstructure:"rest_ready_timeout" yaml:"rest_ready_timeout"`
	DefaultEntrypoint string        `mapstructure:"default_entrypoint" yaml:"default_entrypoint"`
	TLSMode           string        `mapstructure:"tls_mode" yaml:"tls_mode"`
	AcmeProfile       string        `mapstructure:"acme_profile" yaml:"acme_profile"`
	AcmeEmail         string        `mapstructure:"acme_email" yaml:"acme_email"`
	DNSApiToken       string        `mapstructure:"dns_api_token" yaml:"dns_api_token"`
}

func (c ProjectInitializationGatewayConfig) RestReadyTimeoutSeconds() int {
	seconds := int(c.RestReadyTimeout / time.Second)
	return seconds
}

type TurnstileConfig struct {
	Enabled   bool   `mapstructure:"enabled" yaml:"enabled"`
	SiteKey   string `mapstructure:"site_key" yaml:"site_key"`
	SecretKey string `mapstructure:"secret_key" yaml:"secret_key"`
	VerifyUrl string `mapstructure:"verify_url" yaml:"verify_url"`
}

type GoogleConfig struct {
	ClientId     string `mapstructure:"client_id" yaml:"client_id"`
	ClientSecret string `mapstructure:"client_secret" yaml:"client_secret"`
	RedirectUri  string `mapstructure:"redirect_uri" yaml:"redirect_uri"`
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

type SettingsConfig struct {
	SecretKeys []string `mapstructure:"secret_keys" yaml:"secret_keys"`
}

type LLMConfig struct {
	BaseUrl           string        `mapstructure:"base_url" yaml:"base_url"`
	ApiKey            string        `mapstructure:"api_key" yaml:"api_key"`
	Model             string        `mapstructure:"model" yaml:"model"`
	Timeout           time.Duration `mapstructure:"timeout" yaml:"timeout"`
	MaxToolCallRounds int           `mapstructure:"max_tool_call_rounds" yaml:"max_tool_call_rounds"`
}

// MCPConfig configures MCP transports and the local stdio PAT credential.
type MCPConfig struct {
	AccessToken string         `mapstructure:"access_token" yaml:"access_token"`
	Stdio       MCPStdioConfig `mapstructure:"stdio" yaml:"stdio"`
	HTTP        MCPHTTPConfig  `mapstructure:"http" yaml:"http"`
}

type MCPStdioConfig struct {
	Enabled bool `mapstructure:"enabled" yaml:"enabled"`
}

type MCPHTTPConfig struct {
	Enabled        bool          `mapstructure:"enabled" yaml:"enabled"`
	SessionTimeout time.Duration `mapstructure:"session_timeout" yaml:"session_timeout"`
}

func Load() (Config, error) {
	return loadRuntime()
}

func isOptionalConfigMissing(err error) bool {
	var notFound viper.ConfigFileNotFoundError
	return errors.As(err, &notFound) || errors.Is(err, os.ErrNotExist)
}

func configDecodeHook() viper.DecoderConfigOption {
	return viper.DecodeHook(mapstructure.ComposeDecodeHookFunc(
		mapstructure.StringToTimeDurationHookFunc(),
		mapstructure.StringToSliceHookFunc(","),
	))
}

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

func validateWorkspaceConfig(cfg WorkspaceConfig) error {
	if cfg.Root == "" {
		return errors.New("workspace.root is required")
	}
	return nil
}

func normalizeOrbitConfig(cfg *OrbitConfig) {
	cfg.NodeId = strings.ToLower(strings.TrimSpace(cfg.NodeId))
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

func (c Config) OrbitRoot() string {
	return filepath.Clean(c.Orbit.Root)
}

func (c Config) TraefikConfigPath() string {
	if c.Runtime != nil && c.Runtime.cwd != "" {
		return filepath.Join(c.Runtime.cwd, DefaultTraefikConfigFile)
	}
	return DefaultTraefikConfigFile
}
