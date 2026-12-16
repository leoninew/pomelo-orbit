package bootstrap

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/leoninew/pomelo-orbit/internal/config"
)

func TestSSHUsernameHintStripsWindowsDomainPrefix(t *testing.T) {
	if got := sshUsernameHint(`DESKTOP-ABC\orbit`); got != "orbit" {
		t.Fatalf("windows username = %q", got)
	}
	if got := sshUsernameHint("orbit"); got != "orbit" {
		t.Fatalf("plain username = %q", got)
	}
}

func TestResolveNodeIdPrefersExplicitConfigAndWarnsInContainerFallback(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))

	got, err := resolveNodeId(config.Config{Orbit: config.OrbitConfig{NodeId: "  Prod-Node.01  "}}, logger, true, func() (string, error) {
		t.Fatal("hostname should not be read when orbit.node_id is configured")
		return "", nil
	})
	if err != nil || got != "prod-node.01" || logs.Len() != 0 {
		t.Fatalf("explicit node_id = %q err=%v logs=%q", got, err, logs.String())
	}

	got, err = resolveNodeId(config.Config{}, logger, true, func() (string, error) {
		return "Container-Host", nil
	})
	if err != nil || got != "container-host" {
		t.Fatalf("container fallback = %q err=%v", got, err)
	}
	if !strings.Contains(logs.String(), "orbit.node_id is not explicitly configured inside a container") || !strings.Contains(logs.String(), "node_id=container-host") {
		t.Fatalf("missing container fallback warning: %q", logs.String())
	}

	if _, err := resolveNodeId(config.Config{}, logger, false, func() (string, error) {
		return "", errors.New("hostname unavailable")
	}); err == nil {
		t.Fatal("expected error when hostname lookup fails")
	}
}
