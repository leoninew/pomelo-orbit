package executionlog

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode"

	logport "github.com/leoninew/pomelo-orbit/internal/application/logstream/port"
)

const maxDirectReadBytes = 256 * 1024

type Store struct{}

type fileReader struct {
	path string
	root string
}

func (Store) OpenReader(_ context.Context, logPath string) (logport.Reader, error) {
	return fileReader{path: logPath}, nil
}

func (r fileReader) Read(ctx context.Context, offset int64, limit int) ([]byte, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	if offset < 0 {
		return nil, false, errors.New("log read offset must be non-negative")
	}
	if limit <= 0 {
		return nil, false, errors.New("log read limit must be positive")
	}
	if r.root != "" {
		if err := verifyWithinRoot(r.root, r.path); err != nil {
			return nil, false, err
		}
	}
	file, err := os.Open(r.path)
	if os.IsNotExist(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return nil, true, err
	}
	if !info.Mode().IsRegular() {
		return nil, true, errors.New("log path is not a regular file")
	}
	if offset > info.Size() {
		return nil, true, logport.ErrLogTruncated
	}
	buffer := make([]byte, limit)
	n, err := file.ReadAt(buffer, offset)
	if errors.Is(err, io.EOF) {
		err = nil
	}
	return buffer[:n], true, err
}

func (fileReader) Close() error { return nil }

func (Store) Writer(logPath string) (io.WriteCloser, error) {
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, err
	}
	return &logWriter{file: file}, nil
}

type logWriter struct {
	mu   sync.Mutex
	file *os.File
}

func (w *logWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.file.Write(p)
}

func (w *logWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.file.Close()
}

func (Store) Read(logPath string, offset int) ([]byte, int, error) {
	if offset < 0 {
		return nil, offset, errors.New("log read offset must be non-negative")
	}
	file, err := os.Open(logPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, offset, nil
		}
		return nil, offset, err
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return nil, offset, err
	}
	if !info.Mode().IsRegular() {
		return nil, offset, errors.New("log path is not a regular file")
	}
	if int64(offset) > info.Size() {
		return nil, offset, logport.ErrLogTruncated
	}
	if _, err := file.Seek(int64(offset), io.SeekStart); err != nil {
		return nil, offset, err
	}
	content, err := io.ReadAll(io.LimitReader(file, maxDirectReadBytes))
	if err != nil {
		return nil, offset, err
	}
	return content, offset + len(content), nil
}

// DeploymentStore keeps control-plane execution logs separate from the remote
// service workspace. Docker and deployment files never use this local root.
type DeploymentStore struct {
	Root string
}

func NewDeploymentStore(root string) DeploymentStore {
	if strings.TrimSpace(root) == "" {
		return DeploymentStore{}
	}
	return DeploymentStore{Root: filepath.Clean(root)}
}

func (s DeploymentStore) Writer(serviceCode string, deploymentId string) (io.WriteCloser, error) {
	logPath, err := s.path(serviceCode, deploymentId)
	if err != nil {
		return nil, err
	}
	return Store{}.Writer(logPath)
}

func (s DeploymentStore) OpenReader(_ context.Context, serviceCode, deploymentId string) (logport.Reader, error) {
	logPath, err := s.path(serviceCode, deploymentId)
	if err != nil {
		return nil, err
	}
	return fileReader{path: logPath, root: s.logsRoot()}, nil
}

func (s DeploymentStore) Read(serviceCode string, deploymentId string, offset int) ([]byte, int, error) {
	logPath, err := s.path(serviceCode, deploymentId)
	if err != nil {
		return nil, offset, err
	}
	return Store{}.Read(logPath, offset)
}

func (s DeploymentStore) Remove(serviceCode string, deploymentId string) error {
	logPath, err := s.path(serviceCode, deploymentId)
	if err != nil {
		return err
	}
	return os.Remove(logPath)
}

func (s DeploymentStore) logsRoot() string {
	return filepath.Clean(filepath.Join(s.Root, "logs"))
}

func (s DeploymentStore) path(serviceCode string, deploymentId string) (string, error) {
	if strings.TrimSpace(s.Root) == "" {
		return "", errors.New("deployment log root is required")
	}
	if !validLogSegment(serviceCode) {
		return "", errors.New("invalid deployment log service code")
	}
	if !validLogSegment(deploymentId) {
		return "", errors.New("invalid deployment log id")
	}
	logsRoot := s.logsRoot()
	target := filepath.Clean(filepath.Join(logsRoot, serviceCode, deploymentId+".log"))
	if !isWithinDir(logsRoot, target) {
		return "", errors.New("deployment log path escapes log root")
	}
	if err := verifyWithinRoot(logsRoot, target); err != nil {
		return "", err
	}
	return target, nil
}

func validLogSegment(value string) bool {
	if value == "" || value == "." || value == ".." {
		return false
	}
	if strings.ContainsAny(value, `/\`) {
		return false
	}
	for _, r := range value {
		if r == 0 || unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func isWithinDir(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == "." || rel == ".." || filepath.IsAbs(rel) {
		return false
	}
	return !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func verifyWithinRoot(root, target string) error {
	resolvedRoot, err := resolveWithExistingAncestor(root)
	if err != nil {
		return fmt.Errorf("resolve log root: %w", err)
	}
	resolvedTarget, err := resolveWithExistingAncestor(target)
	if err != nil {
		return fmt.Errorf("resolve log path: %w", err)
	}
	if !isWithinDir(resolvedRoot, resolvedTarget) {
		return errors.New("deployment log path escapes log root via symlink")
	}
	return nil
}

func resolveWithExistingAncestor(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	current := filepath.Clean(abs)
	var suffix []string
	for {
		resolved, err := filepath.EvalSymlinks(current)
		if err == nil {
			for i := len(suffix) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, suffix[i])
			}
			return filepath.Clean(resolved), nil
		}
		if !os.IsNotExist(err) {
			return "", err
		}
		parent := filepath.Dir(current)
		if parent == current {
			return abs, nil
		}
		suffix = append(suffix, filepath.Base(current))
		current = parent
	}
}
