package repositorysource

import (
	"context"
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

	t.Run("revision and host path", func(t *testing.T) {
		ctx := t.Context()
		expectedHostPath := filepath.Join(root, "host-source")
		source := New(func(_ context.Context, logicalPath string) (string, error) {
			if logicalPath != repositoryPath {
				t.Fatalf("unexpected source path for Docker mount: %q", logicalPath)
			}
			return expectedHostPath, nil
		})
		localPath := filepath.ToSlash(repositoryPath)
		revision, err := source.ResolveRevision(ctx, localPath, "HEAD")
		if err != nil {
			t.Fatal(err)
		}
		if want := gitOutputForTest(t, repositoryPath, "rev-parse", "HEAD"); revision != want {
			t.Fatalf("unexpected revision: got %q want %q", revision, want)
		}
		if hostPath, err := source.DockerHostPath(ctx, localPath); err != nil || hostPath != expectedHostPath {
			t.Fatalf("unexpected Docker host path: %q, %v", hostPath, err)
		}
	})
	t.Run("linked worktree", func(t *testing.T) {
		linkedWorktree := filepath.Join(root, "linked")
		gitOutputForTest(t, repositoryPath, "worktree", "add", "--detach", linkedWorktree)
		if _, err := New(nil).Validate(t.Context(), linkedWorktree); err == nil || !strings.Contains(err.Error(), "linked Git worktrees") {
			t.Fatalf("expected linked worktree to be rejected, got %v", err)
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
