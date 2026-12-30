package localrunner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	deploymentport "github.com/leoninew/pomelo-orbit/internal/application/deployment/port"
	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

func TestRunWithDockerAuthStagesConfigLogsInViaStdinAndCleansUp(t *testing.T) {
	serviceDir := t.TempDir()
	target := environmentport.Target{
		Access: model.EnvironmentAccess{TargetType: model.EnvironmentTargetTypeLocal},
	}
	location := deploymentport.ServiceLocation{Code: "api", Directory: serviceDir}
	creds := []deploymentport.RegistryCredential{
		{RegistryId: "r2", RegistryName: "Hub", Host: "index.docker.io", Username: "hub-user", Password: "hub-secret-value"},
		{RegistryId: "r1", RegistryName: "Private", Host: "reg.example.com", Username: "priv-user", Password: "priv-secret-value"},
	}

	type call struct {
		cwd   string
		stdin string
		name  string
		args  []string
	}
	var calls []call
	var configDir string
	rt := NewRuntime(nil)
	rt.execRun = func(_ context.Context, cwd, stdin string, stdout, _ io.Writer, name string, args ...string) error {
		calls = append(calls, call{cwd: cwd, stdin: stdin, name: name, args: slices.Clone(args)})
		if len(args) >= 2 && args[0] == "--config" {
			configDir = args[1]
			cfgPath := filepath.Join(configDir, "config.json")
			data, err := os.ReadFile(cfgPath)
			if err != nil {
				t.Fatalf("read config.json during execution: %v", err)
			}
			var parsed map[string]any
			if err := json.Unmarshal(data, &parsed); err != nil {
				t.Fatalf("decode config.json: %v", err)
			}
			if _, hasCredsStore := parsed["credsStore"]; hasCredsStore {
				t.Fatalf("config.json must omit credsStore: %s", data)
			}
			auths, ok := parsed["auths"].(map[string]any)
			if !ok || len(auths) != 2 {
				t.Fatalf("unexpected auths in config.json: %s", data)
			}
			if _, ok := auths["docker.io"]; !ok {
				t.Fatalf("expected normalized docker.io in config.json: %s", data)
			}
			if _, ok := auths["reg.example.com"]; !ok {
				t.Fatalf("expected reg.example.com in config.json: %s", data)
			}
			if runtime.GOOS != "windows" {
				info, err := os.Stat(cfgPath)
				if err != nil {
					t.Fatal(err)
				}
				if perm := info.Mode().Perm(); perm != 0o600 {
					t.Fatalf("config.json perm = %o, want 0600", perm)
				}
			}
		}
		_, _ = io.WriteString(stdout, "Login Succeeded\n")
		return nil
	}

	var log bytes.Buffer
	if err := rt.RunWithDockerAuth(context.Background(), target, location, creds, &log, "docker", "compose", "-p", "api", "up", "-d"); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 3 {
		t.Fatalf("expected 2 logins + 1 compose call, got %d: %+v", len(calls), calls)
	}
	if calls[0].stdin != "hub-secret-value\n" || calls[1].stdin != "priv-secret-value\n" {
		t.Fatalf("unexpected login stdin order: %+v", calls[:2])
	}
	for _, c := range calls {
		if c.cwd != serviceDir {
			t.Fatalf("call cwd = %q, want %q", c.cwd, serviceDir)
		}
		joined := strings.Join(c.args, " ")
		if strings.Contains(joined, "hub-secret-value") || strings.Contains(joined, "priv-secret-value") {
			t.Fatalf("secret leaked in args: %s", joined)
		}
	}
	if calls[2].name != "docker" || !slices.Equal(calls[2].args, []string{"--config", configDir, "compose", "-p", "api", "up", "-d"}) {
		t.Fatalf("unexpected compose call: %+v", calls[2])
	}
	if configDir == "" {
		t.Fatal("configDir was not captured")
	}
	if _, err := os.Stat(configDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected temp configDir %q to be removed, stat err = %v", configDir, err)
	}
	logText := log.String()
	if strings.Contains(logText, "hub-secret-value") || strings.Contains(logText, "priv-secret-value") {
		t.Fatalf("secret leaked in log: %s", logText)
	}
	if !strings.Contains(logText, "Authenticating registry Hub (docker.io)") || !strings.Contains(logText, "Authenticating registry Private (reg.example.com)") {
		t.Fatalf("missing non-sensitive auth log lines: %s", logText)
	}
}

func TestRunWithDockerAuthCleansUpAndRedactsOnFailureAndCancel(t *testing.T) {
	serviceDir := t.TempDir()
	target := environmentport.Target{
		Access: model.EnvironmentAccess{TargetType: model.EnvironmentTargetTypeLocal},
	}
	location := deploymentport.ServiceLocation{Code: "api", Directory: serviceDir}
	creds := []deploymentport.RegistryCredential{
		{RegistryId: "r1", RegistryName: "Private", Host: "reg.example.com", Username: "user", Password: "top-secret-password"},
	}

	for _, tc := range []struct {
		name      string
		failAt    int
		cancelCtx bool
	}{
		{name: "login-failure", failAt: 1},
		{name: "compose-failure", failAt: 2},
		{name: "canceled", failAt: 2, cancelCtx: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var configDir string
			callCount := 0
			rt := NewRuntime(nil)
			rt.execRun = func(_ context.Context, _, _ string, _, stderr io.Writer, _ string, args ...string) error {
				callCount++
				if len(args) >= 2 && args[0] == "--config" {
					configDir = args[1]
				}
				if callCount == tc.failAt {
					_, _ = io.WriteString(stderr, "echoed top-secret-password failure")
					if tc.cancelCtx {
						cancel()
						return context.Canceled
					}
					return errors.New("exit status 1: top-secret-password")
				}
				return nil
			}
			var log bytes.Buffer
			err := rt.RunWithDockerAuth(ctx, target, location, creds, &log, "docker", "compose", "up", "-d")
			if err == nil {
				t.Fatal("expected error")
			}
			if strings.Contains(err.Error(), "top-secret-password") || strings.Contains(log.String(), "top-secret-password") {
				t.Fatalf("secret leaked: err=%v log=%s", err, log.String())
			}
			if configDir == "" {
				t.Fatal("configDir was not captured")
			}
			if _, statErr := os.Stat(configDir); !errors.Is(statErr, os.ErrNotExist) {
				t.Fatalf("temp configDir %q was not cleaned up: %v", configDir, statErr)
			}
		})
	}
}
