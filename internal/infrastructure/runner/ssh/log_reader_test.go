package sshrunner

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/pkg/sftp"

	logport "github.com/leoninew/pomelo-orbit/internal/application/logstream/port"
)

func newTestSFTPClient(t *testing.T) *sftp.Client {
	t.Helper()
	serverConn, clientConn := net.Pipe()
	server, err := sftp.NewServer(serverConn)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		_ = server.Serve()
		_ = server.Close()
		_ = serverConn.Close()
	}()
	client, err := sftp.NewClientPipe(clientConn, clientConn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = client.Close()
		_ = clientConn.Close()
	})
	return client
}

func TestStageLogReaderValidationTruncationAndClose(t *testing.T) {
	ctx := t.Context()

	// Guard checks without an SFTP client.
	unconfigured := &stageLogReader{}
	if _, _, err := unconfigured.Read(ctx, 0, 16); err == nil {
		t.Fatal("expected error for nil SFTP client")
	}
	if _, _, err := unconfigured.Read(ctx, -1, 16); err == nil {
		t.Fatal("expected error for negative offset")
	}
	if _, _, err := unconfigured.Read(ctx, 0, 0); err == nil {
		t.Fatal("expected error for non-positive limit")
	}
	if err := unconfigured.Close(); err != nil {
		t.Fatalf("Close with nil cleanup failed: %v", err)
	}

	canceledCtx, cancel := context.WithCancel(ctx)
	cancel()
	if _, _, err := unconfigured.Read(canceledCtx, 0, 16); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled Read err = %v, want context.Canceled", err)
	}

	client := newTestSFTPClient(t)
	dir := t.TempDir()
	missingPath := filepath.Join(dir, "missing.log")
	closeCalls := 0
	reader := &stageLogReader{
		client:   client,
		path:     missingPath,
		platform: "linux",
		cleanup:  func() { closeCalls++ },
	}

	// Missing file returns (nil, false, nil).
	data, exists, err := reader.Read(ctx, 0, 1024)
	if err != nil || exists || len(data) != 0 {
		t.Fatalf("missing Read = %q, %v, %v", data, exists, err)
	}

	// Regular file read & truncation -> ErrLogTruncated.
	if err := os.WriteFile(missingPath, []byte("stage-output"), 0o644); err != nil {
		t.Fatal(err)
	}
	data, exists, err = reader.Read(ctx, 0, 5)
	if err != nil || !exists || string(data) != "stage" {
		t.Fatalf("bounded Read = %q, %v, %v", data, exists, err)
	}
	if _, _, err := reader.Read(ctx, 100, 16); !errors.Is(err, logport.ErrLogTruncated) {
		t.Fatalf("truncated Read err = %v, want ErrLogTruncated", err)
	}

	// Non-regular file (directory) is rejected.
	dirReader := &stageLogReader{client: client, path: dir, platform: "linux"}
	if _, _, err := dirReader.Read(ctx, 0, 16); err == nil {
		t.Fatal("expected non-regular file rejection")
	}

	// Close runs cleanup at most once.
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	if closeCalls != 1 {
		t.Fatalf("cleanup calls = %d, want 1", closeCalls)
	}
	_ = io.EOF
}
