package port

import "context"

// LocalDirectorySource validates local Git repositories and resolves their host mount path.
type LocalDirectorySource interface {
	Validate(ctx context.Context, localPath string) (string, error)
	DockerHostPath(ctx context.Context, localPath string) (string, error)
}
