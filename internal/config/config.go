package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	mapstructure "github.com/go-viper/mapstructure/v2"
	"github.com/spf13/viper"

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

func (c Config) OrbitRoot() string {
	return filepath.Clean(c.Orbit.Root)
}

func (c Config) TraefikConfigPath() string {
	if c.Runtime != nil && c.Runtime.cwd != "" {
		return filepath.Join(c.Runtime.cwd, DefaultTraefikConfigFile)
	}
	return DefaultTraefikConfigFile
}
