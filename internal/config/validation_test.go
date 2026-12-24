package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestValidateLLMRejectsNonPositiveToolCallRounds(t *testing.T) {
	if err := validateLLMConfig(LLMConfig{MaxToolCallRounds: 0}); err == nil || !strings.Contains(err.Error(), "llm.max_tool_call_rounds") {
		t.Fatalf("expected tool round limit validation, got %v", err)
	}
}

func TestValidateMCPHTTPConfig(t *testing.T) {
	for _, tc := range []struct {
		name    string
		enabled bool
		timeout time.Duration
		wantErr string
	}{
		{"enabled positive timeout", true, 15 * time.Minute, ""},
		{"disabled positive timeout", false, 30 * time.Minute, ""},
		{"enabled zero timeout", true, 0, "mcp.http.session_timeout must be positive"},
		{"disabled zero timeout", false, 0, "mcp.http.session_timeout must be positive"},
		{"negative timeout", true, -time.Second, "mcp.http.session_timeout must be positive"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := validTestConfig()
			cfg.MCP.HTTP = MCPHTTPConfig{Enabled: tc.enabled, SessionTimeout: tc.timeout}
			err := cfg.Validate()
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestValidateRouteRejectsNonPositiveStageTimeouts(t *testing.T) {
	for _, test := range []struct {
		field string
		clear func(*RouteConfig)
	}{
		{"gateway_lock_timeout", func(cfg *RouteConfig) { cfg.GatewayLockTimeout = 0 }},
		{"state_load_timeout", func(cfg *RouteConfig) { cfg.StateLoadTimeout = 0 }},
		{"file_publication_timeout", func(cfg *RouteConfig) { cfg.FilePublicationTimeout = 0 }},
		{"configuration_match_timeout", func(cfg *RouteConfig) { cfg.ConfigurationMatchTimeout = 0 }},
	} {
		t.Run(test.field, func(t *testing.T) {
			cfg := RouteConfig{GatewayLockTimeout: time.Second, StateLoadTimeout: time.Second, FilePublicationTimeout: time.Second, ApiRequestTimeout: time.Second, ReloadTimeout: time.Second, ConfigurationMatchTimeout: time.Second, RecoveryTimeout: time.Second}
			test.clear(&cfg)
			if err := validateRouteConfig(cfg); err == nil || !strings.Contains(err.Error(), "route."+test.field+" must be positive") {
				t.Fatalf("expected stage timeout validation, got %v", err)
			}
		})
	}
}

func TestValidateApiPathPrefixes(t *testing.T) {
	for _, test := range []struct {
		name     string
		prefixes []string
		want     string
	}{
		{"empty", nil, "must not be empty"},
		{"root", []string{"/"}, "must not contain root path"},
		{"missing slash", []string{"api"}, "must start with /"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := validateApiPathPrefixes(test.prefixes); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("expected %q, got %v", test.want, err)
			}
		})
	}
}

func TestValidateServerRejectsInvalidPublicUrl(t *testing.T) {
	cfg := ServerConfig{ApiPathPrefixes: []string{"/api"}, PublicUrl: "ftp://orbit.example.test"}
	if err := validateServerRuntimeOriginConfig(cfg); err == nil || !strings.Contains(err.Error(), "server.public_url must use http or https scheme") {
		t.Fatalf("expected public URL validation, got %v", err)
	}
}

func TestValidateServerRejectsInvalidCorsOrigin(t *testing.T) {
	cfg := ServerConfig{ApiPathPrefixes: []string{"/api"}, CorsAllowedOrigins: []string{"https://orbit.example.test/path"}}
	if err := validateServerRuntimeOriginConfig(cfg); err == nil || !strings.Contains(err.Error(), "server.cors_allowed_origins must not include path") {
		t.Fatalf("expected CORS origin validation, got %v", err)
	}

	for _, wildcard := range []string{
		"https://*.example.com",
		"https://app?.example.com",
		"https://[a-z].example.com",
		"https://bad].example.com",
	} {
		wCfg := ServerConfig{ApiPathPrefixes: []string{"/api"}, CorsAllowedOrigins: []string{wildcard}}
		if err := validateServerRuntimeOriginConfig(wCfg); err == nil {
			t.Fatalf("accepted wildcard CORS origin %q", wildcard)
		}
	}

	valid := ServerConfig{
		ApiPathPrefixes:    []string{"/api"},
		CorsAllowedOrigins: []string{"https://orbit.example.test", "http://[::1]:5173"},
	}
	if err := validateServerRuntimeOriginConfig(valid); err != nil {
		t.Fatalf("rejected valid CORS origins: %v", err)
	}
}

func TestValidateJwtSecretKeyRejectsInvalidFernetKeys(t *testing.T) {
	for _, test := range []struct{ name, value string }{
		{"invalid encoding", strings.Repeat("!", 44)},
		{"wrong decoded length", strings.Repeat("A", 40)},
		{"standard Base64", "J69d31L/5Dg4yhJXhp+CacFovpi8Ikhr34zSsHmE3x4="},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := validateJwtSecretKey(test.value); err == nil {
				t.Fatal("accepted an invalid Fernet key")
			}
		})
	}
}

func TestNormalizeAndValidateOrbitNodeId(t *testing.T) {
	got, err := NormalizeNodeId("  DESKTOP-5C03B03.local_1  ")
	if err != nil {
		t.Fatalf("NormalizeNodeId returned error: %v", err)
	}
	if got != "desktop-5c03b03.local_1" {
		t.Fatalf("NormalizeNodeId = %q, want %q", got, "desktop-5c03b03.local_1")
	}
	empty, err := NormalizeNodeId("   ")
	if err != nil || empty != "" {
		t.Fatalf("empty NormalizeNodeId = %q, %v", empty, err)
	}
	for _, invalid := range []string{
		"-starts-with-dash",
		".starts-with-dot",
		"has space",
		"has/slash",
		strings.Repeat("a", 129),
	} {
		if _, err := NormalizeNodeId(invalid); err == nil {
			t.Fatalf("expected error for invalid node_id %q", invalid)
		}
		if err := validateOrbitConfig(OrbitConfig{NodeId: invalid}); err == nil || !strings.Contains(err.Error(), "orbit.node_id") {
			t.Fatalf("expected orbit.node_id error for %q, got %v", invalid, err)
		}
	}
}

func TestValidateServerListenLoggingAndTurnstileURL(t *testing.T) {
	t.Run("server.port bounds", func(t *testing.T) {
		for _, port := range []int{-1, 0, 65536, 99999} {
			if err := validateServerListenConfig(ServerConfig{Host: "127.0.0.1", Port: port}); err == nil || !strings.Contains(err.Error(), "server.port") {
				t.Fatalf("port=%d err=%v, want server.port error", port, err)
			}
		}
		for _, port := range []int{1, 9021, 65535} {
			if err := validateServerListenConfig(ServerConfig{Host: "127.0.0.1", Port: port}); err != nil {
				t.Fatalf("port=%d unexpected err=%v", port, err)
			}
		}
	})

	t.Run("server.host rejects whitespace and control characters", func(t *testing.T) {
		for _, host := range []string{"127.0.0.1 ", " 0.0.0.0", "host\nname", "host\x00name", "host\tname"} {
			if err := validateServerListenConfig(ServerConfig{Host: host, Port: 9021}); err == nil || !strings.Contains(err.Error(), "server.host") {
				t.Fatalf("host=%q err=%v, want server.host error", host, err)
			}
		}
		for _, host := range []string{"", "127.0.0.1", "0.0.0.0", "::1"} {
			if err := validateServerListenConfig(ServerConfig{Host: host, Port: 9021}); err != nil {
				t.Fatalf("host=%q unexpected err=%v", host, err)
			}
		}
	})

	t.Run("logging.level allows empty and standard levels, rejects unknown", func(t *testing.T) {
		for _, level := range []string{"", "   ", "debug", "INFO", " warn ", "Warning", "ERROR"} {
			if err := validateLoggingLevel(level); err != nil {
				t.Fatalf("level=%q unexpected err=%v", level, err)
			}
		}
		for _, level := range []string{"trace", "verbose", "invalid"} {
			if err := validateLoggingLevel(level); err == nil || !strings.Contains(err.Error(), "logging.level") {
				t.Fatalf("level=%q err=%v, want logging.level error", level, err)
			}
		}
	})

	t.Run("Config.Validate checks logging.file control chars and turnstile.verify_url", func(t *testing.T) {
		base := validTestConfig()
		if err := base.Validate(); err != nil {
			t.Fatalf("base valid config failed: %v", err)
		}

		badFile := base
		badFile.Logging.File = "logs/app\n.log"
		if err := badFile.Validate(); err == nil || !strings.Contains(err.Error(), "logging.file") {
			t.Fatalf("bad logging.file err=%v", err)
		}

		badFileNul := base
		badFileNul.Logging.File = "logs/app\x00.log"
		if err := badFileNul.Validate(); err == nil || !strings.Contains(err.Error(), "logging.file") {
			t.Fatalf("nul logging.file err=%v", err)
		}

		badTurnstile := base
		badTurnstile.Turnstile = TurnstileConfig{
			Enabled:   true,
			SiteKey:   "site",
			SecretKey: "secret",
			VerifyUrl: "ftp://challenges.cloudflare.com/verify",
		}
		if err := badTurnstile.Validate(); err == nil || !strings.Contains(err.Error(), "turnstile.verify_url") {
			t.Fatalf("bad turnstile.verify_url err=%v", err)
		}

		queryTurnstile := badTurnstile
		queryTurnstile.Turnstile.VerifyUrl = "https://challenges.cloudflare.com/verify?a=1"
		if err := queryTurnstile.Validate(); err == nil || !strings.Contains(err.Error(), "turnstile.verify_url") {
			t.Fatalf("query turnstile.verify_url err=%v", err)
		}
	})
}

func TestValidateWorkerHeartbeatDecoupledFromExecutionTimeout(t *testing.T) {
	for _, tc := range []struct {
		name              string
		leaseDuration     time.Duration
		heartbeatInterval time.Duration
		deployTimeout     time.Duration
		pipelineTimeout   time.Duration
		wantErr           string
	}{
		{"short lease accepted with long timeouts", 30 * time.Second, 10 * time.Second, time.Hour, time.Hour, ""},
		{"zero heartbeat rejected", 30 * time.Second, 0, time.Hour, time.Hour, "worker.heartbeat_interval must be positive"},
		{"equal heartbeat rejected", 30 * time.Second, 30 * time.Second, time.Hour, time.Hour, "worker.heartbeat_interval must be less than worker.lease_duration"},
		{"greater heartbeat rejected", 30 * time.Second, 40 * time.Second, time.Hour, time.Hour, "worker.heartbeat_interval must be less than worker.lease_duration"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := validTestConfig()
			cfg.Worker.LeaseDuration = tc.leaseDuration
			cfg.Worker.HeartbeatInterval = tc.heartbeatInterval
			cfg.Deployment.ExecutionTimeout = tc.deployTimeout
			cfg.PipelineRun.ExecutionTimeout = tc.pipelineTimeout
			err := cfg.Validate()
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected validation error: %v", err)
			}
		})
	}
}

func TestRuntimeResolveConfigFileReadDoesNotLeakHostPath(t *testing.T) {
	dir := t.TempDir()
	runtime := &Runtime{cwd: dir, environment: map[string]string{}}

	_, err := runtime.Resolve(nil)
	if !errors.Is(err, ErrConfigFileRead) {
		t.Fatalf("missing base config err = %v, want ErrConfigFileRead", err)
	}
	if strings.Contains(err.Error(), dir) {
		t.Fatalf("base config error leaked host path %q: %v", dir, err)
	}

	if err := os.MkdirAll(filepath.Join(dir, "configs"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, DefaultConfigFile), []byte("app:\n  name: test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, EnvConfigFile("prod")), []byte("app: [invalid\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = runtime.Resolve(map[string]string{EnvPrefix + "APP__ENV": "prod"})
	if !errors.Is(err, ErrConfigFileRead) {
		t.Fatalf("corrupt env config err = %v, want ErrConfigFileRead", err)
	}
	if strings.Contains(err.Error(), dir) {
		t.Fatalf("env config error leaked host path %q: %v", dir, err)
	}
}

func validTestConfig() Config {
	return Config{
		Server: ServerConfig{
			Host:            "127.0.0.1",
			Port:            9021,
			ApiPathPrefixes: []string{"/api"},
		},
		Logging: LoggingConfig{
			Level:          "info",
			File:           "logs/pomelo-orbit.log",
			DeploymentRoot: "data/deployment-logs",
			MaxSizeMB:      100,
			MaxBackups:     7,
		},
		Database:  DatabaseConfig{Url: "sqlite:///data/db/pomelo-orbit.db"},
		Workspace: WorkspaceConfig{Root: "data"},
		Route: RouteConfig{
			GatewayLockTimeout:        30 * time.Second,
			StateLoadTimeout:          10 * time.Second,
			FilePublicationTimeout:    5 * time.Second,
			ApiRequestTimeout:         10 * time.Second,
			ReloadTimeout:             5 * time.Second,
			ConfigurationMatchTimeout: 5 * time.Second,
			RecoveryTimeout:           20 * time.Second,
		},
		PipelineRun: PipelineRunConfig{ExecutionTimeout: time.Hour},
		Deployment:  DeploymentConfig{ExecutionTimeout: 10 * time.Minute, CancelTimeout: 30 * time.Second},
		Worker: WorkerConfig{
			PollInterval:      time.Second,
			LeaseDuration:     30 * time.Second,
			HeartbeatInterval: 10 * time.Second,
			MaxAttempts:       1,
			Concurrency:       1,
		},
		Orbit: OrbitConfig{Root: "."},
		Jwt:   JwtConfig{SecretKey: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="},
		ProjectInitialization: ProjectInitializationConfig{
			Environment: ProjectInitializationEnvironmentConfig{LocalWorkspaceRoot: "~/.pomelo-orbit"},
			Gateway: ProjectInitializationGatewayConfig{
				Image:             "traefik:3.6",
				RestApiUrl:        "http://traefik:8080",
				RestApiHostUrl:    "http://127.0.0.1:8080",
				InternalDomain:    "lvh.me",
				RestReadyTimeout:  20 * time.Second,
				DefaultEntrypoint: "web",
				TLSMode:           "none",
			},
		},
		Turnstile: TurnstileConfig{
			Enabled:   true,
			SiteKey:   "site-key",
			SecretKey: "secret-key",
			VerifyUrl: "https://challenges.cloudflare.com/turnstile/v0/siteverify",
		},
		LLM: LLMConfig{MaxToolCallRounds: 32},
		MCP: MCPConfig{
			Stdio: MCPStdioConfig{Enabled: true},
			HTTP:  MCPHTTPConfig{Enabled: true, SessionTimeout: 30 * time.Minute},
		},
	}
}
