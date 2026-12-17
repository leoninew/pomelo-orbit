package sshrunner

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
)

func TestStreamAtEnvironmentRootWithoutComposeConfiguration(t *testing.T) {
	target, server := startSessionServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var output bytes.Buffer
	err := NewRuntime().StreamAtEnvironmentRoot(ctx, target, &output, "docker", "compose", "-p", "demo-default", "logs", "--follow")
	if err != nil {
		t.Fatal(err)
	}
	if output.String() != "ok" || server.sftpClients.Load() != 0 {
		t.Fatalf("stream output = %q, SFTP clients = %d", output.String(), server.sftpClients.Load())
	}
}

func TestSSHStreamAtEnvironmentRootValidatesTargetAndPreservesCancel(t *testing.T) {
	var output bytes.Buffer
	if err := NewRuntime().StreamAtEnvironmentRoot(t.Context(), environmentport.Target{}, &output, "docker", "ps"); err == nil {
		t.Fatal("expected non-SSH target to be rejected")
	}

	target, _ := startSessionServer(t)
	emptyRoot := target
	emptyRoot.Environment.WorkspaceRoot = "   "
	if err := NewRuntime().StreamAtEnvironmentRoot(t.Context(), emptyRoot, &output, "docker", "ps"); err == nil {
		t.Fatal("expected empty workspace root to be rejected")
	}

	canceledCtx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := NewRuntime().StreamAtEnvironmentRoot(canceledCtx, target, &output, "docker", "ps"); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}
