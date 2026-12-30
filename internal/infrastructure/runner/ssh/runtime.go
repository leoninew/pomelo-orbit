package sshrunner

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	deploymentport "github.com/leoninew/pomelo-orbit/internal/application/deployment/port"
	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	"github.com/leoninew/pomelo-orbit/internal/common/workspacepath"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

const maxRemoteErrorOutputBytes = 4 * 1024

var windowsDrivePath = regexp.MustCompile(`^[A-Za-z]:/`)

type Runtime struct {
	dialContext func(context.Context, string, string) (net.Conn, error)
	locks       sync.Map
}

const (
	sshDialTimeout       = 15 * time.Second
	sshKeepAliveInterval = 30 * time.Second
)

func NewRuntime() *Runtime {
	dialer := net.Dialer{
		Timeout:   sshDialTimeout,
		KeepAlive: sshKeepAliveInterval,
	}
	return &Runtime{dialContext: dialer.DialContext}
}

func (r *Runtime) ServiceDir(target environmentport.Target, location deploymentport.ServiceLocation) (string, error) {
	if !target.IsSSH() {
		return "", errors.New("SSH deployment runtime received a non-SSH environment")
	}
	if !safePathSegment(location.Code) {
		return "", errors.New("invalid service code")
	}
	return workspacepath.NormalizeServiceDirectory(location.Directory, target.Environment.Platform)
}

func (r *Runtime) ResolveDirectory(ctx context.Context, target environmentport.Target, location deploymentport.ServiceLocation) (string, error) {
	serviceDir, err := r.ServiceDir(target, location)
	if err != nil {
		return "", err
	}
	client, cleanup, err := r.openSFTP(ctx, target)
	if err != nil {
		return "", err
	}
	defer cleanup()
	return newSFTPPathResolver(client, target.Environment.Platform).canonical(serviceDir)
}

func (r *Runtime) ComposeMountSourceDir(ctx context.Context, target environmentport.Target, location deploymentport.ServiceLocation) (string, error) {
	return r.ResolveDirectory(ctx, target, location)
}

func (r *Runtime) ServiceDirExists(ctx context.Context, target environmentport.Target, location deploymentport.ServiceLocation) (bool, error) {
	serviceDir, err := r.ServiceDir(target, location)
	if err != nil {
		return false, err
	}
	client, cleanup, err := r.openSFTP(ctx, target)
	if err != nil {
		return false, err
	}
	defer cleanup()
	serviceDir, err = newSFTPPathResolver(client, target.Environment.Platform).resolve(serviceDir)
	if err != nil {
		return false, err
	}
	info, err := client.Stat(serviceDir)
	if err == nil {
		return info.IsDir(), nil
	}
	if os.IsNotExist(err) {
		return false, nil
	}
	return false, fmt.Errorf("inspect remote service workspace: %w", err)
}

func (r *Runtime) openSFTP(ctx context.Context, target environmentport.Target) (*sftp.Client, func(), error) {
	sshClient, closeSSH, err := r.openSSH(ctx, target)
	if err != nil {
		return nil, nil, err
	}
	var client *sftp.Client
	if scope, ok := ctx.Value(sessionContextKey{}).(*runtimeSession); ok {
		client, err = scope.fileClient(sshClient)
	} else {
		client, err = sftp.NewClient(sshClient)
	}
	if err != nil {
		closeSSH()
		return nil, nil, fmt.Errorf("start SFTP client: %w", err)
	}
	return client, func() {
		if _, scoped := ctx.Value(sessionContextKey{}).(*runtimeSession); !scoped {
			_ = client.Close()
		}
		closeSSH()
	}, nil
}

func (r *Runtime) openSSH(ctx context.Context, target environmentport.Target) (*ssh.Client, func(), error) {
	if scope, ok := ctx.Value(sessionContextKey{}).(*runtimeSession); ok {
		if !scope.matches(r, target) {
			return nil, nil, errors.New("SSH runtime session target revision changed")
		}
		client, err := scope.acquire(ctx)
		if err != nil {
			return nil, nil, err
		}
		stop := context.AfterFunc(ctx, func() { scope.discard(client) })
		return client, func() {
			if !stop() {
				scope.discard(client)
			}
		}, nil
	}
	client, err := r.dialSSH(ctx, target)
	if err != nil {
		return nil, nil, err
	}
	stop := context.AfterFunc(ctx, func() { _ = client.Close() })
	return client, func() {
		stop()
		_ = client.Close()
	}, nil
}

func (r *Runtime) dialSSH(ctx context.Context, target environmentport.Target) (*ssh.Client, error) {
	return r.dialSSHWithHostKey(ctx, target, nil)
}

func (r *Runtime) dialSSHWithHostKey(ctx context.Context, target environmentport.Target, observed *string) (*ssh.Client, error) {
	if r == nil || r.dialContext == nil {
		return nil, errors.New("SSH runtime dialer is not configured")
	}
	if !target.IsSSH() || target.PrivateKey == nil {
		return nil, errors.New("SSH deployment runtime received an invalid SSH target")
	}
	signer, err := parseSigner(*target.PrivateKey)
	if err != nil {
		return nil, err
	}
	sshTarget := target.Access.SSH
	address := net.JoinHostPort(strings.TrimSpace(sshTarget.Host), strconv.Itoa(sshTarget.Port))
	connection, err := r.dialContext(ctx, "tcp", address)
	if err != nil {
		return nil, fmt.Errorf("dial SSH target: %w", err)
	}
	stopCancelClose := context.AfterFunc(ctx, func() { _ = connection.Close() })
	clientConfig := &ssh.ClientConfig{
		User:            sshTarget.Username,
		Auth:            []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyCallback: strictHostKeyCallback(sshTarget.HostKeyFingerprint, sshTarget.HostIdentityPolicy),
		Timeout:         sshDialTimeout,
	}
	if observed != nil {
		clientConfig.HostKeyCallback = probeHostKeyCallback(sshTarget.HostKeyFingerprint, sshTarget.HostIdentityPolicy, observed)
	}
	clientConnection, channels, requests, err := ssh.NewClientConn(connection, address, clientConfig)
	if err != nil {
		stopCancelClose()
		_ = connection.Close()
		return nil, fmt.Errorf("establish SSH connection: %w", err)
	}
	client := ssh.NewClient(clientConnection, channels, requests)
	stopCancelClose()
	if err := ctx.Err(); err != nil {
		_ = client.Close()
		return nil, err
	}
	return client, nil
}

func (r *Runtime) lock(ctx context.Context, key string) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	value, _ := r.locks.LoadOrStore(key, make(chan struct{}, 1))
	gate := value.(chan struct{})
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case gate <- struct{}{}:
		if err := ctx.Err(); err != nil {
			<-gate
			return nil, err
		}
		return func() { <-gate }, nil
	}
}
