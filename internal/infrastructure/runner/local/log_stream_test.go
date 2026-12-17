package localrunner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStreamAtEnvironmentRootWithoutComposeConfiguration(t *testing.T) {
	if os.Getenv("POMELO_ORBIT_LOG_STREAM_HELPER") == "1" {
		fmt.Println("container output")
		os.Exit(0)
	}
	t.Setenv("POMELO_ORBIT_LOG_STREAM_HELPER", "1")
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), "workspace")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var output bytes.Buffer
	err = NewRuntime(nil).StreamAtEnvironmentRoot(ctx, localTarget(root), &output, executable, "-test.run=^TestStreamAtEnvironmentRootWithoutComposeConfiguration$")
	if err != nil {
		t.Fatal(err)
	}
	if output.String() != "container output\n" {
		t.Fatalf("stream output = %q", output.String())
	}
}

func TestStreamAtEnvironmentRootRejectsEmptyCommandAndPreservesCancel(t *testing.T) {
	if os.Getenv("POMELO_ORBIT_LOG_STREAM_SLEEP_HELPER") == "1" {
		time.Sleep(10 * time.Second)
		os.Exit(0)
	}
	root := filepath.Join(t.TempDir(), "workspace")
	var output bytes.Buffer
	if err := NewRuntime(nil).StreamAtEnvironmentRoot(t.Context(), localTarget(root), &output, "   "); err == nil {
		t.Fatal("expected empty command to be rejected")
	}

	t.Setenv("POMELO_ORBIT_LOG_STREAM_SLEEP_HELPER", "1")
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 150*time.Millisecond)
	defer cancel()
	err = NewRuntime(nil).StreamAtEnvironmentRoot(ctx, localTarget(root), &output, executable, "-test.run=^TestStreamAtEnvironmentRootRejectsEmptyCommandAndPreservesCancel$")
	if !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context cancellation error, got %v", err)
	}
}
