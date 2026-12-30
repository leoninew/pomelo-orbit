package sshrunner

import (
	"errors"
	"fmt"
	"os"
	"path"
	"strings"

	"github.com/leoninew/pomelo-orbit/internal/model"
)

func normalizeRemotePath(value string) string {
	value = strings.TrimSpace(strings.ReplaceAll(value, "\\", "/"))
	if value == "" {
		return ""
	}
	if strings.HasPrefix(value, "//") {
		return "//" + strings.TrimPrefix(path.Clean(value), "/")
	}
	return path.Clean(value)
}

type sftpHomeResolver interface {
	RealPath(string) (string, error)
}

type sftpPathResolver struct {
	client   sftpHomeResolver
	platform string
	home     string
}

func newSFTPPathResolver(client sftpHomeResolver, platform string) *sftpPathResolver {
	return &sftpPathResolver{client: client, platform: platform}
}

func (r *sftpPathResolver) resolve(value string) (string, error) {
	value = normalizeRemotePath(value)
	if value == "" {
		return "", errors.New("remote path is required")
	}
	if !isRemoteHomePath(value) {
		return value, nil
	}
	if r.home == "" {
		home, err := r.client.RealPath(".")
		if err != nil {
			return "", fmt.Errorf("resolve remote SSH home directory: %w", err)
		}
		r.home = normalizeSFTPHomePath(r.platform, home)
		if r.home == "" {
			return "", errors.New("remote SSH home directory is empty")
		}
	}
	if value == "~" {
		return r.home, nil
	}
	return path.Join(r.home, strings.TrimPrefix(value, "~/")), nil
}

// Resolve existing ancestors before appending children that staging will create.
func (r *sftpPathResolver) canonical(value string) (string, error) {
	value, err := r.resolve(value)
	if err != nil {
		return "", err
	}
	var suffix []string
	for {
		resolved, err := r.client.RealPath(value)
		if err == nil {
			resolved = normalizeSFTPHomePath(r.platform, resolved)
			if resolved == "" {
				return "", errors.New("remote canonical path is empty")
			}
			for i := len(suffix) - 1; i >= 0; i-- {
				resolved = path.Join(resolved, suffix[i])
			}
			return resolved, nil
		}
		if !os.IsNotExist(err) || path.Dir(value) == value {
			return "", fmt.Errorf("resolve remote deployment path: %w", err)
		}
		suffix = append(suffix, path.Base(value))
		value = path.Dir(value)
	}
}

func (r *sftpPathResolver) scoped(root, value string) (string, error) {
	root, err := r.resolve(root)
	if err != nil {
		return "", err
	}
	value, err = r.resolve(value)
	if err != nil {
		return "", err
	}
	if !remotePathWithin(root, value, r.platform) {
		return "", errors.New("remote path is outside the service scope")
	}
	canonicalRoot, err := r.canonical(root)
	if err != nil {
		return "", err
	}
	canonicalValue, err := r.canonical(value)
	if err != nil {
		return "", err
	}
	if !remotePathWithin(canonicalRoot, canonicalValue, r.platform) {
		return "", errors.New("remote path is outside the service scope")
	}
	return value, nil
}

func normalizeSFTPHomePath(platform, home string) string {
	home = normalizeRemotePath(home)
	if platform == model.EnvironmentPlatformWindows && strings.HasPrefix(home, "/") && windowsDrivePath.MatchString(home[1:]) {
		return home[1:]
	}
	return home
}

func isRemoteHomePath(value string) bool {
	return value == "~" || strings.HasPrefix(value, "~/")
}

func safePathSegment(value string) bool {
	return value != "" && value != "." && value != ".." && !strings.ContainsAny(value, "/\\\r\n")
}

func safeTempSuffix(value string) string {
	var builder strings.Builder
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			builder.WriteRune(r)
		}
	}
	if builder.Len() == 0 {
		return "staged"
	}
	return builder.String()
}

func remotePathWithin(root, value, platform string) bool {
	root, value = normalizeRemotePath(root), normalizeRemotePath(value)
	if platform == model.EnvironmentPlatformWindows {
		root, value = strings.ToLower(root), strings.ToLower(value)
	}
	return root != "" && (value == root || strings.HasPrefix(value, strings.TrimRight(root, "/")+"/"))
}
