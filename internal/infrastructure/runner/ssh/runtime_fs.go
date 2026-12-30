package sshrunner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"strings"

	deploymentport "github.com/leoninew/pomelo-orbit/internal/application/deployment/port"
	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	idutil "github.com/leoninew/pomelo-orbit/internal/common/util"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/pkg/sftp"
)

func (r *Runtime) StageWorkspace(ctx context.Context, target environmentport.Target, workspace deploymentport.Workspace) error {
	logicalServiceDir, err := r.ServiceDir(target, workspace.Location)
	if err != nil {
		return err
	}
	unlock, err := r.lock(ctx, target.Environment.Id+"\x00"+workspace.Location.Directory)
	if err != nil {
		return err
	}
	defer unlock()

	client, cleanup, err := r.openSFTP(ctx, target)
	if err != nil {
		return err
	}
	defer cleanup()
	pathResolver := newSFTPPathResolver(client, target.Environment.Platform)
	serviceDir, err := pathResolver.canonical(logicalServiceDir)
	if err != nil {
		return err
	}
	if err := client.MkdirAll(serviceDir); err != nil {
		return fmt.Errorf("create remote service workspace: %w", err)
	}
	for _, directory := range workspace.Directories {
		if err := ctx.Err(); err != nil {
			return err
		}
		directory, err = pathResolver.scoped(serviceDir, directory)
		if err != nil {
			return err
		}
		if err := client.MkdirAll(directory); err != nil {
			return fmt.Errorf("create remote mount directory: %w", err)
		}
	}
	for _, file := range workspace.Files {
		file.Path, err = pathResolver.scoped(serviceDir, file.Path)
		if err != nil {
			return err
		}
		if err := writeWorkspaceFile(ctx, client, target.Environment.Platform, file.Path, file.Content, file.Mode, file.IgnoreIfExists, workspace.DeploymentId); err != nil {
			return err
		}
	}
	composePath, err := pathResolver.scoped(serviceDir, path.Join(serviceDir, "docker-compose.yml"))
	if err != nil {
		return err
	}
	if err := writeWorkspaceFile(ctx, client, target.Environment.Platform, composePath, []byte(workspace.Compose), 0o600, false, workspace.DeploymentId); err != nil {
		return err
	}
	return nil
}

func (r *Runtime) SyncFiles(ctx context.Context, target environmentport.Target, directory string, files []deploymentport.WorkspaceFile, pruneSuffix string) error {
	directory = normalizeRemotePath(directory)
	if directory == "" {
		return errors.New("remote sync directory is required")
	}
	unlock, err := r.lock(ctx, target.Environment.Id+"\x00"+directory)
	if err != nil {
		return err
	}
	defer unlock()
	client, cleanup, err := r.openSFTP(ctx, target)
	if err != nil {
		return err
	}
	defer cleanup()
	pathResolver := newSFTPPathResolver(client, target.Environment.Platform)
	directory, err = pathResolver.scoped(target.FileScope, directory)
	if err != nil {
		return err
	}
	if err := client.MkdirAll(directory); err != nil {
		return fmt.Errorf("create remote sync directory: %w", err)
	}
	keep := make(map[string]struct{}, len(files))
	for _, file := range files {
		file.Path, err = pathResolver.scoped(target.FileScope, file.Path)
		if err != nil {
			return err
		}
		if path.Dir(file.Path) != directory || !safePathSegment(path.Base(file.Path)) {
			return errors.New("remote sync file must be a direct child of the sync directory")
		}
		keep[path.Base(file.Path)] = struct{}{}
		if err := writeWorkspaceFile(ctx, client, target.Environment.Platform, file.Path, file.Content, file.Mode, file.IgnoreIfExists, "sync"); err != nil {
			return err
		}
	}
	if pruneSuffix == "" {
		return nil
	}
	entries, err := client.ReadDir(directory)
	if err != nil {
		return fmt.Errorf("inspect remote sync directory: %w", err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), pruneSuffix) {
			continue
		}
		if _, found := keep[entry.Name()]; found {
			continue
		}
		if err := client.Remove(path.Join(directory, entry.Name())); err != nil {
			return fmt.Errorf("prune remote sync file: %w", err)
		}
	}
	return nil
}

func writeWorkspaceFile(ctx context.Context, client *sftp.Client, platform string, filePath string, content []byte, mode uint32, ignoreIfExists bool, revision string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	filePath = normalizeRemotePath(filePath)
	if filePath == "" {
		return errors.New("remote file path is required")
	}
	if info, err := client.Stat(filePath); err == nil {
		if info.IsDir() {
			return fmt.Errorf("remote path %s is a directory", filePath)
		}
		if ignoreIfExists {
			return nil
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("inspect remote file: %w", err)
	}
	if err := client.MkdirAll(path.Dir(filePath)); err != nil {
		return fmt.Errorf("create remote file parent: %w", err)
	}
	tempPath := filePath + ".orbit-" + safeTempSuffix(revision)
	file, err := client.OpenFile(tempPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
	if err != nil {
		return fmt.Errorf("open remote staged file: %w", err)
	}
	_, writeErr := file.Write(content)
	closeErr := file.Close()
	if writeErr != nil {
		_ = client.Remove(tempPath)
		return fmt.Errorf("write remote staged file: %w", writeErr)
	}
	if closeErr != nil {
		_ = client.Remove(tempPath)
		return fmt.Errorf("close remote staged file: %w", closeErr)
	}
	if platform == model.EnvironmentPlatformLinux {
		if err := client.Chmod(tempPath, os.FileMode(mode)); err != nil {
			_ = client.Remove(tempPath)
			return fmt.Errorf("set remote file mode: %w", err)
		}
	}
	if err := ctx.Err(); err != nil {
		_ = client.Remove(tempPath)
		return err
	}
	if err := commitWorkspaceFile(client, platform, tempPath, filePath); err != nil {
		_ = client.Remove(tempPath)
		return fmt.Errorf("commit remote staged file: %w", err)
	}
	return nil
}

type workspaceFileRenamer interface {
	Rename(string, string) error
	PosixRename(string, string) error
	Remove(string) error
}

func commitWorkspaceFile(client workspaceFileRenamer, platform, tempPath, filePath string) error {
	if platform != model.EnvironmentPlatformWindows {
		return client.PosixRename(tempPath, filePath)
	}
	if err := client.Rename(tempPath, filePath); err == nil {
		return nil
	}

	// Windows OpenSSH SFTP cannot reliably rename over an existing file.
	backupPath := tempPath + ".previous-" + idutil.NewId()
	if err := client.Rename(filePath, backupPath); err != nil {
		return fmt.Errorf("back up remote file before replacement: %w", err)
	}
	if err := client.Rename(tempPath, filePath); err != nil {
		if restoreErr := client.Rename(backupPath, filePath); restoreErr != nil {
			return errors.Join(fmt.Errorf("replace remote file: %w", err), fmt.Errorf("restore remote file: %w", restoreErr))
		}
		return fmt.Errorf("replace remote file: %w", err)
	}
	if err := client.Remove(backupPath); err != nil {
		return fmt.Errorf("remove remote file backup: %w", err)
	}
	return nil
}
