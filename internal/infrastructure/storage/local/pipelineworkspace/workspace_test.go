package pipelineworkspace

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	"github.com/leoninew/pomelo-orbit/internal/model"
)

func TestWorkspaceResolvesRelativeRootToAbsolutePhysicalMounts(t *testing.T) {
	workspace := NewWithResolver("workspace", resolveAbsolutePhysicalWorkspaceRoot)
	mounts, err := workspace.DockerStageMounts(context.Background(), "repo", "run-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(mounts) != 2 {
		t.Fatalf("expected workspace and artifacts mounts, got %d", len(mounts))
	}
	for _, mount := range mounts {
		if !filepath.IsAbs(mount.HostPath) {
			t.Fatalf("expected absolute host path, got %q", mount.HostPath)
		}
		if strings.HasPrefix(filepath.ToSlash(mount.HostPath), "workspace/") {
			t.Fatalf("expected physical host path, got relative workspace path %q", mount.HostPath)
		}
	}
	if mounts[0].ContainerPath != "/workspace" || mounts[1].ContainerPath != "/artifacts" {
		t.Fatalf("unexpected container paths: %+v", mounts)
	}
}

func TestWorkspaceKeepsAbsolutePhysicalWorkspaceRootSemantics(t *testing.T) {
	workspaceRoot := t.TempDir()
	workspace := NewWithResolver(workspaceRoot, resolveAbsolutePhysicalWorkspaceRoot)
	mounts, err := workspace.DockerStageMounts(context.Background(), "repo", "run-1")
	if err != nil {
		t.Fatal(err)
	}
	wantWorkspace := filepath.Join(workspaceRoot, "repo", "workspace")
	wantArtifacts := filepath.Join(workspaceRoot, "runs", "run-1", "artifacts")
	if mounts[0].HostPath != wantWorkspace || mounts[1].HostPath != wantArtifacts {
		t.Fatalf("unexpected mounts: %+v", mounts)
	}
}

func TestWorkspaceUsesLogicalRootWithoutDockerResolver(t *testing.T) {
	workspaceRoot := t.TempDir()
	workspace := NewWithResolver(workspaceRoot, nil)
	mounts, err := workspace.DockerStageMounts(context.Background(), "repo", "run-1")
	if err != nil {
		t.Fatal(err)
	}
	if mounts[0].HostPath != filepath.Join(workspaceRoot, "repo", "workspace") {
		t.Fatalf("workspace mount source = %q", mounts[0].HostPath)
	}
	if mounts[1].HostPath != filepath.Join(workspaceRoot, "runs", "run-1", "artifacts") {
		t.Fatalf("artifacts mount source = %q", mounts[1].HostPath)
	}
}

func TestWorkspaceUsesResolvedPhysicalWorkspaceRootForDockerMounts(t *testing.T) {
	logicalRoot := filepath.Join(string(filepath.Separator), "app", "ci")
	physicalRoot := filepath.Join(t.TempDir(), "ci")
	workspace := NewWithResolver(logicalRoot, func(ctx context.Context, logicalWorkspaceRoot string) (string, error) {
		if logicalWorkspaceRoot != filepath.Clean(logicalRoot) {
			t.Fatalf("unexpected logical workspace root: %s", logicalWorkspaceRoot)
		}
		return physicalRoot, nil
	})
	mounts, err := workspace.DockerStageMounts(context.Background(), "repo", "run-1")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(mounts[0].HostPath, physicalRoot) || !strings.HasPrefix(mounts[1].HostPath, physicalRoot) {
		t.Fatalf("expected physical root %q, got %+v", physicalRoot, mounts)
	}
}

func TestWorkspaceForTargetDerivesPipelineChildFromEnvironmentRoot(t *testing.T) {
	root := t.TempDir()
	workspace := NewWithResolver("unused", nil)
	target := environmentport.Target{
		Environment: model.Environment{WorkspaceRoot: root},
		Access:      model.EnvironmentAccess{TargetType: model.EnvironmentTargetTypeLocal},
	}
	projectWorkspace, err := workspace.WorkspaceForTarget(context.Background(), target)
	if err != nil {
		t.Fatal(err)
	}
	if got := projectWorkspace.(*Workspace).WorkspacePath("repo"); got != filepath.Join(root, "pipeline", "repo", "workspace") {
		t.Fatalf("pipeline workspace path = %q", got)
	}
}

func TestWorkspaceForTargetExpandsHomeEnvironmentRoot(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	workspace := NewWithResolver("unused", nil)
	target := environmentport.Target{
		Environment: model.Environment{WorkspaceRoot: "~/.pomelo-orbit"},
		Access:      model.EnvironmentAccess{TargetType: model.EnvironmentTargetTypeLocal},
	}
	projectWorkspace, err := workspace.WorkspaceForTarget(context.Background(), target)
	if err != nil {
		t.Fatal(err)
	}
	got := projectWorkspace.(*Workspace).WorkspacePath("repo")
	want := filepath.Join(home, ".pomelo-orbit", "pipeline", "repo", "workspace")
	if got != want {
		t.Fatalf("pipeline workspace path = %q, want %q", got, want)
	}
	mounts, err := projectWorkspace.DockerStageMounts(context.Background(), "repo", "run-1")
	if err != nil {
		t.Fatal(err)
	}
	if mounts[0].HostPath != want || mounts[1].HostPath != filepath.Join(home, ".pomelo-orbit", "pipeline", "runs", "run-1", "artifacts") {
		t.Fatalf("pipeline mounts = %+v", mounts)
	}
}

func TestRemoveRunFilesRemovesOnlyRunDirectory(t *testing.T) {
	workspaceRoot := t.TempDir()
	workspace := NewWithResolver(workspaceRoot, nil)
	stageLog := workspace.StageLogPath("run-1", "stage-run-1")
	artifact := filepath.Join(workspace.ArtifactsPath("run-1"), "output.tar")
	projectWorkspaceFile := filepath.Join(workspace.WorkspacePath("repo-1"), "source.txt")
	for path, content := range map[string]string{
		stageLog:             "stage log",
		artifact:             "artifact",
		projectWorkspaceFile: "source",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("create directory for %s: %v", path, err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}

	if err := workspace.RemoveRunFiles("run-1"); err != nil {
		t.Fatalf("RemoveRunFiles returned error: %v", err)
	}
	if _, err := os.Stat(filepath.Dir(workspace.ArtifactsPath("run-1"))); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("run directory stat error = %v, want not exist", err)
	}
	if _, err := os.Stat(projectWorkspaceFile); err != nil {
		t.Fatalf("project workspace must remain: %v", err)
	}
}

func resolveAbsolutePhysicalWorkspaceRoot(ctx context.Context, logicalWorkspaceRoot string) (string, error) {
	return filepath.Abs(logicalWorkspaceRoot)
}
