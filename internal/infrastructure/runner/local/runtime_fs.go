package localrunner

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	deploymentport "github.com/leoninew/pomelo-orbit/internal/application/deployment/port"
	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
)

func (r *Runtime) StageWorkspace(ctx context.Context, target environmentport.Target, workspace deploymentport.Workspace) error {
	serviceDir, err := r.ServiceDir(target, workspace.Location)
	if err != nil {
		return err
	}
	unlock, err := r.lock(ctx, serviceDir)
	if err != nil {
		return err
	}
	defer unlock()
	if err := os.MkdirAll(serviceDir, 0o750); err != nil {
		return fmt.Errorf("create local service workspace: %w", err)
	}
	for _, directory := range workspace.Directories {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := ensureWorkspacePath(serviceDir, directory); err != nil {
			return err
		}
		if err := os.MkdirAll(directory, 0o750); err != nil {
			return fmt.Errorf("create local mount directory: %w", err)
		}
	}
	for _, file := range workspace.Files {
		if err := r.writeFile(ctx, serviceDir, file); err != nil {
			return err
		}
	}
	if err := r.writeFile(ctx, serviceDir, deploymentport.WorkspaceFile{Path: filepath.Join(serviceDir, "docker-compose.yml"), Content: []byte(workspace.Compose), Mode: 0o600}); err != nil {
		return fmt.Errorf("write local compose configuration: %w", err)
	}
	return nil
}

func (r *Runtime) SyncFiles(ctx context.Context, target environmentport.Target, directory string, files []deploymentport.WorkspaceFile, pruneSuffix string) error {
	root := target.FileScope
	if root == "" {
		return errors.New("explicit service file scope is required")
	}
	directory = filepath.Clean(directory)
	if err := ensureWorkspacePath(root, directory); err != nil {
		return err
	}
	if directory == "." || !pathWithin(root, directory) {
		return errors.New("local sync directory is outside the deployment workspace")
	}
	unlock, err := r.lock(ctx, directory)
	if err != nil {
		return err
	}
	defer unlock()
	if err := os.MkdirAll(directory, 0o750); err != nil {
		return fmt.Errorf("create local sync directory: %w", err)
	}
	keep := make(map[string]struct{}, len(files))
	for _, file := range files {
		if filepath.Dir(filepath.Clean(file.Path)) != directory || !safePathSegment(filepath.Base(file.Path)) {
			return errors.New("local sync file must be a direct child of the sync directory")
		}
		keep[filepath.Base(file.Path)] = struct{}{}
		if err := r.writeFile(ctx, directory, file); err != nil {
			return err
		}
	}
	if pruneSuffix == "" {
		return nil
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		return fmt.Errorf("inspect local sync directory: %w", err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), pruneSuffix) {
			continue
		}
		if _, found := keep[entry.Name()]; found {
			continue
		}
		if err := os.Remove(filepath.Join(directory, entry.Name())); err != nil {
			return fmt.Errorf("prune local sync file: %w", err)
		}
	}
	return nil
}

func (r *Runtime) writeFile(ctx context.Context, serviceDir string, file deploymentport.WorkspaceFile) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	path := filepath.Clean(file.Path)
	if err := ensureWorkspacePath(serviceDir, path); err != nil {
		return err
	}
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		return fmt.Errorf("local workspace path %s is a directory", path)
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("inspect local workspace file: %w", err)
	}
	if file.IgnoreIfExists {
		if _, err := os.Stat(path); err == nil {
			return nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("inspect local workspace file: %w", err)
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf("create local workspace file parent: %w", err)
	}
	mode := fs.FileMode(file.Mode)
	staged, err := os.CreateTemp(filepath.Dir(path), ".orbit-*.tmp")
	if err != nil {
		return fmt.Errorf("create local staged file: %w", err)
	}
	defer func() { _ = os.Remove(staged.Name()) }()
	if err := staged.Chmod(mode); err != nil {
		_ = staged.Close()
		return fmt.Errorf("set local staged file mode: %w", err)
	}
	_, writeErr := staged.Write(file.Content)
	closeErr := staged.Close()
	if writeErr != nil {
		return fmt.Errorf("write local staged file: %w", writeErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close local staged file: %w", closeErr)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.Rename(staged.Name(), path); err != nil {
		return fmt.Errorf("commit local staged file: %w", err)
	}
	return nil
}

func ensureWorkspacePath(root, value string) error {
	canonicalRoot, err := canonicalLocalPath(root)
	if err != nil {
		return err
	}
	canonicalValue, err := canonicalLocalPath(value)
	if err != nil {
		return err
	}
	if !pathWithin(root, value) || !pathWithin(canonicalRoot, canonicalValue) {
		return errors.New("local workspace path is outside the service directory")
	}
	return nil
}

func pathWithin(root, value string) bool {
	relative, err := filepath.Rel(filepath.Clean(root), filepath.Clean(value))
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) && !filepath.IsAbs(relative)
}

func safePathSegment(value string) bool {
	return value != "" && value != "." && value != ".." && !strings.ContainsAny(value, "/\\\r\n")
}

func canonicalLocalPath(value string) (string, error) {
	value = filepath.Clean(value)
	suffix := []string{}
	for {
		resolved, err := filepath.EvalSymlinks(value)
		if err == nil {
			for index := len(suffix) - 1; index >= 0; index-- {
				resolved = filepath.Join(resolved, suffix[index])
			}
			return resolved, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		parent := filepath.Dir(value)
		if parent == value {
			return "", err
		}
		suffix = append(suffix, filepath.Base(value))
		value = parent
	}
}
