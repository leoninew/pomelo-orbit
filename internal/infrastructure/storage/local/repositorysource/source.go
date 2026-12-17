package repositorysource

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	repositoryport "github.com/leoninew/pomelo-orbit/internal/application/repository/port"
)

var _ repositoryport.LocalDirectorySource = Source{}

type PhysicalPathResolver func(ctx context.Context, logicalPath string) (string, error)

type Source struct {
	resolver PhysicalPathResolver
}

func New(resolver PhysicalPathResolver) Source {
	return Source{resolver: resolver}
}

func (s Source) Validate(ctx context.Context, localPath string) (string, error) {
	path, err := s.resolvePath(localPath)
	if err != nil {
		return "", err
	}
	if err := inspectGitRepository(ctx, path); err != nil {
		return "", err
	}
	if s.resolver != nil {
		if _, err := s.resolver(ctx, path); err != nil {
			return "", errors.New("local source path is not accessible from the Docker host")
		}
	}
	return filepath.ToSlash(path), nil
}

func (s Source) DockerHostPath(ctx context.Context, localPath string) (string, error) {
	path, err := s.resolvePath(localPath)
	if err != nil {
		return "", err
	}
	if err := inspectGitRepository(ctx, path); err != nil {
		return "", err
	}
	if s.resolver == nil {
		return path, nil
	}
	hostPath, err := s.resolver(ctx, path)
	if err != nil {
		return "", errors.New("local source path is not accessible from the Docker host")
	}
	return hostPath, nil
}

func (s Source) resolvePath(localPath string) (string, error) {
	trimmed := strings.TrimSpace(localPath)
	if trimmed == "" {
		return "", errors.New("local source path is required")
	}
	candidate := filepath.FromSlash(trimmed)
	if !filepath.IsAbs(candidate) {
		return "", errors.New("local source path must be an absolute path")
	}
	path, err := filepath.EvalSymlinks(filepath.Clean(candidate))
	if err != nil {
		if os.IsNotExist(err) {
			return "", errors.New("local source path does not exist")
		}
		return "", errors.New("local source path cannot be resolved")
	}
	return filepath.Clean(path), nil
}

func inspectGitRepository(ctx context.Context, path string) error {
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return errors.New("local source path does not exist")
		}
		return errors.New("local source path cannot be accessed")
	}
	if !info.IsDir() {
		return errors.New("local source path must be a directory")
	}
	isBare, err := gitOutput(ctx, path, "rev-parse", "--is-bare-repository")
	if err != nil {
		return errors.New("local source is not a Git repository")
	}
	if strings.TrimSpace(isBare) == "true" {
		gitDir, err := gitPath(ctx, path, "--git-dir")
		if err != nil {
			return errors.New("local source Git metadata could not be inspected")
		}
		if !samePath(gitDir, path) {
			return errors.New("local source path must be the root of a Git repository")
		}
		return nil
	}
	isWorkTree, err := gitOutput(ctx, path, "rev-parse", "--is-inside-work-tree")
	if err != nil || strings.TrimSpace(isWorkTree) != "true" {
		return errors.New("local source must be a Git worktree or bare repository")
	}
	gitDir, err := gitPath(ctx, path, "--git-dir")
	if err != nil {
		return errors.New("local source Git metadata could not be inspected")
	}
	commonDir, err := gitPath(ctx, path, "--git-common-dir")
	if err != nil {
		return errors.New("local source Git metadata could not be inspected")
	}
	if !samePath(gitDir, commonDir) {
		return errors.New("linked Git worktrees are not supported as local sources")
	}
	topLevel, err := gitPath(ctx, path, "--show-toplevel")
	if err != nil {
		return errors.New("local source Git metadata could not be inspected")
	}
	if !samePath(topLevel, path) {
		return errors.New("local source path must be the root of a Git repository")
	}
	expectedGitDir := filepath.Join(path, ".git")
	dotGitInfo, err := os.Stat(expectedGitDir)
	if err != nil || !dotGitInfo.IsDir() || !samePath(gitDir, expectedGitDir) {
		return errors.New("git submodules and redirected .git files are not supported as local sources")
	}
	return nil
}

func gitPath(ctx context.Context, repositoryPath string, arg string) (string, error) {
	output, err := gitOutput(ctx, repositoryPath, "rev-parse", arg)
	if err != nil {
		return "", err
	}
	value := filepath.FromSlash(strings.TrimSpace(output))
	if !filepath.IsAbs(value) {
		value = filepath.Join(repositoryPath, value)
	}
	resolved, err := filepath.EvalSymlinks(filepath.Clean(value))
	if err != nil {
		return "", err
	}
	return filepath.Clean(resolved), nil
}

func samePath(a, b string) bool {
	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)
	if errA == nil && errB == nil {
		return os.SameFile(infoA, infoB)
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

func gitOutput(ctx context.Context, repositoryPath string, args ...string) (string, error) {
	commandArgs := append([]string{"-C", repositoryPath}, args...)
	output, err := exec.CommandContext(ctx, "git", commandArgs...).CombinedOutput()
	if err != nil {
		return "", err
	}
	return string(output), nil
}
