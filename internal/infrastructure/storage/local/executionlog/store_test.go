package executionlog

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	logport "github.com/leoninew/pomelo-orbit/internal/application/logstream/port"
)

func TestReaderWaitsWithoutCreatingFileThenReadsBoundedAppends(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "stages", "one.log")
	reader, err := (Store{}).OpenReader(context.Background(), logPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reader.Close() }()
	data, exists, err := reader.Read(context.Background(), 0, 32*1024)
	if err != nil || exists || len(data) != 0 {
		t.Fatalf("missing log read = %q, %v, %v", data, exists, err)
	}
	if _, err := os.Stat(filepath.Dir(logPath)); !os.IsNotExist(err) {
		t.Fatalf("reader created parent directory: %v", err)
	}
	writer, err := (Store{}).Writer(logPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = writer.Close() }()
	content := bytes.Repeat([]byte("a"), 70*1024)
	if _, err := writer.Write(content); err != nil {
		t.Fatal(err)
	}
	var offset int64
	var output []byte
	for {
		data, exists, err := reader.Read(context.Background(), offset, 32*1024)
		if err != nil || !exists || len(data) > 32*1024 {
			t.Fatalf("read = %d, %v, %v", len(data), exists, err)
		}
		if len(data) == 0 {
			break
		}
		output = append(output, data...)
		offset += int64(len(data))
	}
	if !bytes.Equal(output, content) {
		t.Fatal("bounded reads lost content")
	}
	if _, err := writer.Write([]byte("last")); err != nil {
		t.Fatal(err)
	}
	data, _, err = reader.Read(context.Background(), offset, 32*1024)
	if err != nil || string(data) != "last" {
		t.Fatalf("append after EOF = %q, %v", data, err)
	}
}

func TestReaderAndStoreValidationTruncationAndReadCap(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	logPath := filepath.Join(dir, "app.log")
	if err := os.WriteFile(logPath, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	reader, err := (Store{}).OpenReader(ctx, logPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := reader.Read(ctx, -1, 10); err == nil {
		t.Fatal("expected error for negative offset")
	}
	if _, _, err := reader.Read(ctx, 0, 0); err == nil {
		t.Fatal("expected error for non-positive limit")
	}
	if _, _, err := reader.Read(ctx, 100, 10); !errors.Is(err, logport.ErrLogTruncated) {
		t.Fatalf("truncated read err = %v, want ErrLogTruncated", err)
	}

	// Non-regular file (directory) is rejected.
	subDir := filepath.Join(dir, "subdir")
	if err := os.Mkdir(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	dirReader, _ := (Store{}).OpenReader(ctx, subDir)
	if _, _, err := dirReader.Read(ctx, 0, 10); err == nil {
		t.Fatal("expected non-regular file rejection on reader")
	}
	if _, _, err := (Store{}).Read(subDir, 0); err == nil {
		t.Fatal("expected non-regular file rejection on Store.Read")
	}

	// Store.Read validates offset, truncation, and caps direct reads at maxDirectReadBytes.
	if _, _, err := (Store{}).Read(logPath, -1); err == nil {
		t.Fatal("expected error for negative Store.Read offset")
	}
	if _, _, err := (Store{}).Read(logPath, 100); !errors.Is(err, logport.ErrLogTruncated) {
		t.Fatalf("truncated Store.Read err = %v, want ErrLogTruncated", err)
	}
	largePath := filepath.Join(dir, "large.log")
	largeData := bytes.Repeat([]byte("z"), maxDirectReadBytes+1024)
	if err := os.WriteFile(largePath, largeData, 0o644); err != nil {
		t.Fatal(err)
	}
	chunk, nextOffset, err := (Store{}).Read(largePath, 0)
	if err != nil || len(chunk) != maxDirectReadBytes || nextOffset != maxDirectReadBytes {
		t.Fatalf("capped Store.Read len=%d next=%d err=%v", len(chunk), nextOffset, err)
	}
}

func TestDeploymentStorePathSafetySymlinksAndLifecycle(t *testing.T) {
	ctx := t.Context()

	// Blank root is rejected.
	emptyStore := NewDeploymentStore("   ")
	if _, err := emptyStore.OpenReader(ctx, "svc", "dep-1"); err == nil {
		t.Fatal("expected empty root to be rejected")
	}

	root := t.TempDir()
	store := NewDeploymentStore(root)

	// Path traversal and control characters are rejected.
	for _, bad := range []struct{ svc, dep string }{
		{"", "dep-1"},
		{"svc", ""},
		{".", "dep-1"},
		{"..", "dep-1"},
		{"svc", ".."},
		{"../escape", "dep-1"},
		{"svc", "../escape"},
		{"a/b", "dep-1"},
		{"a\\b", "dep-1"},
		{"svc\x00", "dep-1"},
		{"svc", "dep\n1"},
	} {
		if _, err := store.Writer(bad.svc, bad.dep); err == nil {
			t.Fatalf("Writer accepted unsafe (%q, %q)", bad.svc, bad.dep)
		}
		if _, err := store.OpenReader(ctx, bad.svc, bad.dep); err == nil {
			t.Fatalf("OpenReader accepted unsafe (%q, %q)", bad.svc, bad.dep)
		}
		if _, _, err := store.Read(bad.svc, bad.dep, 0); err == nil {
			t.Fatalf("Read accepted unsafe (%q, %q)", bad.svc, bad.dep)
		}
		if err := store.Remove(bad.svc, bad.dep); err == nil {
			t.Fatalf("Remove accepted unsafe (%q, %q)", bad.svc, bad.dep)
		}
	}

	// Valid lifecycle: Write -> Read -> OpenReader -> Remove.
	writer, err := store.Writer("web-svc", "dep-1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Write([]byte("line-1\n")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	content, nextOffset, err := store.Read("web-svc", "dep-1", 0)
	if err != nil || string(content) != "line-1\n" || nextOffset != 7 {
		t.Fatalf("Read = %q, %d, %v", content, nextOffset, err)
	}
	reader, err := store.OpenReader(ctx, "web-svc", "dep-1")
	if err != nil {
		t.Fatal(err)
	}
	data, exists, err := reader.Read(ctx, 0, 1024)
	if err != nil || !exists || string(data) != "line-1\n" {
		t.Fatalf("OpenReader.Read = %q, %v, %v", data, exists, err)
	}
	if err := store.Remove("web-svc", "dep-1"); err != nil {
		t.Fatal(err)
	}

	// Symlink escape detection (skip only if host OS denies symlink creation).
	outsideDir := t.TempDir()
	outsideFile := filepath.Join(outsideDir, "secret.log")
	if err := os.WriteFile(outsideFile, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	logsSvcDir := filepath.Join(root, "logs", "sym-svc")
	if err := os.MkdirAll(logsSvcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	symlinkFile := filepath.Join(logsSvcDir, "escape.log")
	if err := os.Symlink(outsideFile, symlinkFile); err != nil {
		t.Skipf("symlink creation unavailable on this host: %v", err)
	}
	if _, _, err := store.Read("sym-svc", "escape", 0); err == nil {
		t.Fatal("expected symlink escape to be rejected by DeploymentStore.Read")
	}
	if _, err := store.OpenReader(ctx, "sym-svc", "escape"); err == nil {
		t.Fatal("expected symlink escape to be rejected by DeploymentStore.OpenReader")
	}
}
