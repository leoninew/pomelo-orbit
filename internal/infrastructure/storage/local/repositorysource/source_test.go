package repositorysource

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSourceRepositoryBoundary(t *testing.T) {
	root := t.TempDir()
	repositoryPath := filepath.Join(root, "service")
	gitOutputForTest(t, root, "init", repositoryPath)
	gitOutputForTest(t, repositoryPath, "-c", "user.name=Orbit Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "initial")

	t.Run("valid repository and host path", func(t *testing.T) {
		ctx := t.Context()
		expectedHostPath := filepath.Join(root, "host-source")
		resolvedRepoPath, err := filepath.EvalSymlinks(repositoryPath)
		if err != nil {
			t.Fatal(err)
		}
		var resolverCalls int
		source := New(func(_ context.Context, logicalPath string) (string, error) {
			resolverCalls++
			if !samePath(logicalPath, resolvedRepoPath) {
				t.Fatalf("unexpected source path for Docker mount: %q", logicalPath)
			}
			return expectedHostPath, nil
		})
		localPath := filepath.ToSlash(repositoryPath)
		validated, err := source.Validate(ctx, localPath)
		if err != nil {
			t.Fatal(err)
		}
		if validated != filepath.ToSlash(filepath.Clean(resolvedRepoPath)) {
			t.Fatalf("validated path = %q, want %q", validated, filepath.ToSlash(filepath.Clean(resolvedRepoPath)))
		}
		if resolverCalls != 1 {
			t.Fatalf("Validate should verify Docker host path mapping via resolver, calls = %d", resolverCalls)
		}
		if hostPath, err := source.DockerHostPath(ctx, localPath); err != nil || hostPath != expectedHostPath {
			t.Fatalf("unexpected Docker host path: %q, %v", hostPath, err)
		}
	})

	t.Run("resolver failure rejected without leaking internals", func(t *testing.T) {
		source := New(func(context.Context, string) (string, error) {
			return "", errors.New("secret-internal-mount-detail")
		})
		_, err := source.Validate(t.Context(), repositoryPath)
		if err == nil {
			t.Fatal("expected Validate to fail when resolver rejects path")
		}
		if strings.Contains(err.Error(), "secret-internal-mount-detail") {
			t.Fatalf("error leaked internal resolver details: %v", err)
		}
		_, err = source.DockerHostPath(t.Context(), repositoryPath)
		if err == nil {
			t.Fatal("expected DockerHostPath to fail when resolver rejects path")
		}
		if strings.Contains(err.Error(), "secret-internal-mount-detail") {
			t.Fatalf("error leaked internal resolver details: %v", err)
		}
	})

	t.Run("empty and relative paths rejected", func(t *testing.T) {
		source := New(nil)
		if _, err := source.Validate(t.Context(), "   "); err == nil || !strings.Contains(err.Error(), "required") {
			t.Fatalf("expected empty path error, got %v", err)
		}
		if _, err := source.Validate(t.Context(), "relative/repo"); err == nil || !strings.Contains(err.Error(), "absolute") {
			t.Fatalf("expected relative path error, got %v", err)
		}
	})

	t.Run("nonexistent path and non-directory rejected", func(t *testing.T) {
		source := New(nil)
		missing := filepath.Join(root, "does-not-exist")
		if _, err := source.Validate(t.Context(), missing); err == nil || strings.Contains(err.Error(), missing) {
			t.Fatalf("expected sanitized nonexistent path error, got %v", err)
		}
		filePath := filepath.Join(root, "plain.txt")
		if err := os.WriteFile(filePath, []byte("hello"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := source.Validate(t.Context(), filePath); err == nil || !strings.Contains(err.Error(), "directory") {
			t.Fatalf("expected non-directory error, got %v", err)
		}
	})

	t.Run("non-git directory rejected without raw git stderr", func(t *testing.T) {
		plainDir := filepath.Join(root, "plain-dir")
		if err := os.MkdirAll(plainDir, 0o755); err != nil {
			t.Fatal(err)
		}
		_, err := New(nil).Validate(t.Context(), plainDir)
		if err == nil || !strings.Contains(err.Error(), "not a Git repository") {
			t.Fatalf("expected non-git directory error, got %v", err)
		}
		if strings.Contains(strings.ToLower(err.Error()), "fatal:") {
			t.Fatalf("error leaked raw git stderr: %v", err)
		}
	})

	t.Run("bare repository root accepted and subdirectory rejected", func(t *testing.T) {
		barePath := filepath.Join(root, "bare.git")
		gitOutputForTest(t, root, "init", "--bare", barePath)
		if _, err := New(nil).Validate(t.Context(), barePath); err != nil {
			t.Fatalf("expected bare repository to be accepted, got %v", err)
		}
		bareSubdir := filepath.Join(barePath, "objects")
		if _, err := New(nil).Validate(t.Context(), bareSubdir); err == nil || !strings.Contains(err.Error(), "root of a Git repository") {
			t.Fatalf("expected bare repository subdirectory to be rejected, got %v", err)
		}
	})

	t.Run("worktree subdirectory rejected", func(t *testing.T) {
		subDir := filepath.Join(repositoryPath, "subdir")
		if err := os.MkdirAll(subDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if _, err := New(nil).Validate(t.Context(), subDir); err == nil || !strings.Contains(err.Error(), "root of a Git repository") {
			t.Fatalf("expected worktree subdirectory to be rejected, got %v", err)
		}
	})

	t.Run("linked worktree", func(t *testing.T) {
		linkedWorktree := filepath.Join(root, "linked")
		gitOutputForTest(t, repositoryPath, "worktree", "add", "--detach", linkedWorktree)
		if _, err := New(nil).Validate(t.Context(), linkedWorktree); err == nil || !strings.Contains(err.Error(), "linked Git worktrees") {
			t.Fatalf("expected linked worktree to be rejected, got %v", err)
		}
	})

	t.Run("git submodule rejected", func(t *testing.T) {
		subOrigin := filepath.Join(root, "sub-origin")
		gitOutputForTest(t, root, "init", subOrigin)
		gitOutputForTest(t, subOrigin, "-c", "user.name=Orbit Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "sub")

		superRepo := filepath.Join(root, "super")
		gitOutputForTest(t, root, "init", superRepo)
		gitOutputForTest(t, superRepo, "-c", "protocol.file.allow=always", "submodule", "add", subOrigin, "deps/sub")

		submodulePath := filepath.Join(superRepo, "deps", "sub")
		if _, err := New(nil).Validate(t.Context(), submodulePath); err == nil || !strings.Contains(err.Error(), "submodules") {
			t.Fatalf("expected Git submodule to be rejected, got %v", err)
		}
	})
}

func gitOutputForTest(t *testing.T, repositoryPath string, args ...string) string {
	t.Helper()
	output, err := exec.CommandContext(t.Context(), "git", append([]string{"-C", repositoryPath}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, output)
	}
	return strings.TrimSpace(string(output))
}
