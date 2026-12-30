package dockerauth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestFileStoreConfigDeduplicatesSortsAndOmitsCredsStore(t *testing.T) {
	raw := FileStoreConfig("GHCR.IO", "INDEX.DOCKER.IO", "ghcr.io", " ")
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("unmarshal config: %v (raw=%s)", err, raw)
	}
	if _, hasCredsStore := parsed["credsStore"]; hasCredsStore {
		t.Fatalf("config must omit credsStore: %s", raw)
	}
	auths, ok := parsed["auths"].(map[string]any)
	if !ok || len(auths) != 2 {
		t.Fatalf("auths = %#v, want 2 entries", parsed["auths"])
	}
	if _, ok := auths["ghcr.io"]; !ok {
		t.Fatalf("missing ghcr.io in %s", raw)
	}
	if _, ok := auths["docker.io"]; !ok {
		t.Fatalf("missing normalized docker.io in %s", raw)
	}
}

func TestLoginAllSendsPasswordsOnStdinAndRedactsSecrets(t *testing.T) {
	var logs bytes.Buffer
	var calls []string
	var stdins []string

	err := LoginAll(context.Background(), "/tmp/cfg", []Credential{
		{RegistryId: "r2", RegistryName: "Harbor", Host: "HARBOR.EXAMPLE.TEST", Username: "bot", Password: "super-secret-password"},
		{RegistryId: "r1", RegistryName: "DockerHub", Host: "index.docker.io", Username: "hub", Password: "hub-secret-password"},
		{RegistryId: "r3", RegistryName: "HarborDup", Host: "harbor.example.test", Username: "bot", Password: "super-secret-password"},
	}, &logs, func(_ context.Context, args []string, stdin string, stdout, _ io.Writer) error {
		calls = append(calls, strings.Join(args, " "))
		stdins = append(stdins, stdin)
		_, _ = io.WriteString(stdout, "Login Succeeded")
		return nil
	})
	if err != nil {
		t.Fatalf("LoginAll: %v", err)
	}
	if len(calls) != 2 {
		t.Fatalf("calls = %d, want 2: %v", len(calls), calls)
	}
	if !strings.Contains(calls[0], "docker.io") || !strings.Contains(calls[1], "harbor.example.test") {
		t.Fatalf("expected sorted host order, got %v", calls)
	}
	if stdins[0] != "hub-secret-password\n" || stdins[1] != "super-secret-password\n" {
		t.Fatalf("unexpected stdin values")
	}
	logText := logs.String()
	if strings.Contains(logText, "secret-password") || strings.Contains(strings.Join(calls, " "), "secret-password") {
		t.Fatalf("secret leaked into logs or args: %q / %v", logText, calls)
	}
	if !strings.Contains(logText, "Authenticating registry DockerHub (docker.io)") || !strings.Contains(logText, "Authenticating registry Harbor (harbor.example.test)") {
		t.Fatalf("missing auth progress log: %q", logText)
	}
}

func TestLoginAllRedactsSecretOnFailureAndRejectsConflicts(t *testing.T) {
	var logs bytes.Buffer
	secret := "top-secret-token"
	err := LoginAll(context.Background(), "/tmp/cfg", []Credential{
		{RegistryName: "Private", Host: "reg.example.test", Username: "user", Password: secret},
	}, &logs, func(_ context.Context, _ []string, _ string, _, stderr io.Writer) error {
		_, _ = io.WriteString(stderr, "denied for "+secret)
		return errors.New("exit 1: " + secret)
	})
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), secret) || strings.Contains(logs.String(), secret) {
		t.Fatalf("secret leaked on failure: err=%q logs=%q", err.Error(), logs.String())
	}
	if !strings.Contains(err.Error(), "[REDACTED]") {
		t.Fatalf("expected [REDACTED] in error, got %q", err.Error())
	}

	err = LoginAll(context.Background(), "/tmp/cfg", []Credential{
		{Host: "reg.example.test", Username: "a", Password: "p1"},
		{Host: "REG.EXAMPLE.TEST", Username: "b", Password: "p2"},
	}, io.Discard, func(context.Context, []string, string, io.Writer, io.Writer) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "conflicting credentials") {
		t.Fatalf("expected conflict error, got %v", err)
	}
}
