package sshrunner

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"encoding/pem"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	deploymentport "github.com/leoninew/pomelo-orbit/internal/application/deployment/port"
	environmentdto "github.com/leoninew/pomelo-orbit/internal/application/environment/dto"
	environmentport "github.com/leoninew/pomelo-orbit/internal/application/environment/port"
	"github.com/leoninew/pomelo-orbit/internal/model"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

type authSessionCapture struct {
	command string
	stdin   string
}

type authSessionServer struct {
	root        string
	captures    chan authSessionCapture
	sawConfig   bool
	configMode  os.FileMode
	dirMode     os.FileMode
	failLogin   bool
	failCompose bool
	blockOnExec bool
	blocked     chan struct{}
	mu          sync.Mutex
}

func startAuthSessionServer(t *testing.T, platform, workspaceRoot string, failLogin, failCompose, blockOnExec bool) (environmentport.Target, *authSessionServer) {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(key, "")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	ws := filepath.Join(root, "workspace")
	if err := os.MkdirAll(filepath.Join(ws, "api"), 0o700); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &authSessionServer{
		root:        root,
		captures:    make(chan authSessionCapture, 16),
		failLogin:   failLogin,
		failCompose: failCompose,
		blockOnExec: blockOnExec,
		blocked:     make(chan struct{}, 4),
	}
	config := &ssh.ServerConfig{NoClientAuth: true}
	config.AddHostKey(signer)
	var workers sync.WaitGroup
	var connections sync.Map
	accepted := make(chan struct{})
	go func() {
		defer close(accepted)
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			connections.Store(conn, true)
			workers.Add(1)
			go func() {
				defer workers.Done()
				defer connections.Delete(conn)
				defer func() { _ = conn.Close() }()
				sshConn, channels, requests, err := ssh.NewServerConn(conn, config)
				if err != nil {
					return
				}
				go ssh.DiscardRequests(requests)
				for newChannel := range channels {
					channel, reqs, err := newChannel.Accept()
					if err != nil {
						return
					}
					workers.Add(1)
					go func() {
						defer workers.Done()
						defer func() { _ = channel.Close() }()
						for req := range reqs {
							switch req.Type {
							case "subsystem":
								_ = req.Reply(true, nil)
								files, err := sftp.NewServer(channel, sftp.WithServerWorkingDirectory(root))
								if err == nil {
									_ = files.Serve()
									_ = files.Close()
								}
								return
							case "exec":
								_ = req.Reply(true, nil)
								var payload struct{ Command string }
								_ = ssh.Unmarshal(req.Payload, &payload)
								decoded := payload.Command
								if platform == model.EnvironmentPlatformWindows {
									decoded = decodePowerShellEncodedCommand(t, payload.Command)
								}
								var stdinBytes []byte
								if strings.Contains(decoded, "login") {
									stdinBytes, _ = io.ReadAll(channel)
								}
								srv.inspectAuthDir(ws)
								srv.captures <- authSessionCapture{command: decoded, stdin: string(stdinBytes)}
								if srv.blockOnExec && strings.Contains(decoded, "compose") {
									srv.blocked <- struct{}{}
									_ = sshConn.Wait()
									return
								}
								if srv.failLogin && strings.Contains(decoded, "login") {
									_, _ = channel.Stderr().Write([]byte("denied ssh-secret-pw"))
									_, _ = channel.SendRequest("exit-status", false, ssh.Marshal(struct{ Code uint32 }{1}))
									return
								}
								if srv.failCompose && strings.Contains(decoded, "compose") {
									_, _ = channel.Stderr().Write([]byte("compose fail ssh-secret-pw"))
									_, _ = channel.SendRequest("exit-status", false, ssh.Marshal(struct{ Code uint32 }{1}))
									return
								}
								_, _ = io.WriteString(channel, "ok")
								_, _ = channel.SendRequest("exit-status", false, ssh.Marshal(struct{ Code uint32 }{0}))
								return
							default:
								_ = req.Reply(false, nil)
							}
						}
					}()
				}
			}()
		}
	}()
	t.Cleanup(func() {
		_ = listener.Close()
		<-accepted
		connections.Range(func(c, _ any) bool { _ = c.(net.Conn).Close(); return true })
		workers.Wait()
	})
	host, port, _ := net.SplitHostPort(listener.Addr().String())
	portNum, _ := strconv.Atoi(port)
	return environmentport.Target{
		FileScope: workspaceRoot,
		Environment: model.Environment{
			Id:             "env-1",
			ProjectId:      "proj-1",
			Platform:       platform,
			WorkspaceRoot:  workspaceRoot,
			TargetRevision: 1,
		},
		Access: model.EnvironmentAccess{
			Id:            "acc-1",
			EnvironmentId: "env-1",
			TargetType:    model.EnvironmentTargetTypeSSH,
			Revision:      1,
			SSH: &model.EnvironmentSSHTarget{
				Host:               host,
				Port:               portNum,
				Username:           "managed-user",
				HostKeyFingerprint: ssh.FingerprintSHA256(signer.PublicKey()),
				HostIdentityPolicy: model.EnvironmentHostIdentityPolicyNegotiated,
			},
		},
		PrivateKey: &environmentdto.DeploymentSSHPrivateKey{PrivateKey: string(pem.EncodeToMemory(block))},
	}, srv
}

func (s *authSessionServer) inspectAuthDir(ws string) {
	entries, err := os.ReadDir(ws)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), ".orbit-docker-config-") {
			continue
		}
		dirPath := filepath.Join(ws, entry.Name())
		cfgPath := filepath.Join(dirPath, "config.json")
		data, err := os.ReadFile(cfgPath)
		if err != nil {
			continue
		}
		var parsed map[string]any
		if json.Unmarshal(data, &parsed) != nil {
			continue
		}
		if _, hasCredsStore := parsed["credsStore"]; hasCredsStore {
			continue
		}
		s.mu.Lock()
		s.sawConfig = true
		if info, err := os.Stat(dirPath); err == nil {
			s.dirMode = info.Mode().Perm()
		}
		if info, err := os.Stat(cfgPath); err == nil {
			s.configMode = info.Mode().Perm()
		}
		s.mu.Unlock()
	}
}

func TestSSHRunWithDockerAuthLinuxAndWindows(t *testing.T) {
	for _, platform := range []string{model.EnvironmentPlatformLinux, model.EnvironmentPlatformWindows} {
		t.Run(platform, func(t *testing.T) {
			target, srv := startAuthSessionServer(t, platform, "workspace", false, false, false)
			rt := NewRuntime()
			creds := []deploymentport.RegistryCredential{
				{RegistryId: "r1", RegistryName: "Private", Host: "reg.example.com", Username: "bot", Password: "ssh-secret-pw"},
			}
			var log bytes.Buffer
			location := deploymentport.ServiceLocation{Code: "api", Directory: "~/api"}
			if err := rt.RunWithDockerAuth(t.Context(), target, location, creds, &log, "docker", "compose", "-p", "api", "up", "-d"); err != nil {
				t.Fatal(err)
			}
			srv.mu.Lock()
			sawConfig, dirMode, cfgMode := srv.sawConfig, srv.dirMode, srv.configMode
			srv.mu.Unlock()
			if !sawConfig {
				t.Fatal("expected .orbit-docker-config-*/config.json to exist during SSH execution")
			}
			if platform == model.EnvironmentPlatformLinux && runtime.GOOS != "windows" {
				if dirMode != 0o700 || cfgMode != 0o600 {
					t.Fatalf("unexpected modes dir=%o file=%o", dirMode, cfgMode)
				}
			}
			var captures []authSessionCapture
			for len(srv.captures) > 0 {
				captures = append(captures, <-srv.captures)
			}
			if len(captures) != 2 {
				t.Fatalf("expected login + compose, got %d: %+v", len(captures), captures)
			}
			if captures[0].stdin != "ssh-secret-pw\n" {
				t.Fatalf("login stdin = %q, want password on stdin", captures[0].stdin)
			}
			if strings.Contains(captures[0].command, "ssh-secret-pw") || strings.Contains(captures[1].command, "ssh-secret-pw") {
				t.Fatal("password leaked into remote command")
			}
			if !strings.Contains(captures[0].command, ".orbit-docker-config-") || !strings.Contains(captures[1].command, ".orbit-docker-config-") {
				t.Fatalf("missing isolated --config dir in commands: %+v", captures)
			}
			if strings.Contains(log.String(), "ssh-secret-pw") {
				t.Fatalf("password leaked into log: %s", log.String())
			}
			assertNoAuthConfigLeft(t, filepath.Join(srv.root, "workspace"))
		})
	}
}

func TestSSHRunWithDockerAuthCleansUpOnFailureAndCancel(t *testing.T) {
	for _, tc := range []struct {
		name        string
		failLogin   bool
		failCompose bool
		blockOnExec bool
	}{
		{name: "login-failure", failLogin: true},
		{name: "compose-failure", failCompose: true},
		{name: "canceled", blockOnExec: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			target, srv := startAuthSessionServer(t, model.EnvironmentPlatformLinux, "workspace", tc.failLogin, tc.failCompose, tc.blockOnExec)
			rt := NewRuntime()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			creds := []deploymentport.RegistryCredential{
				{RegistryId: "r1", RegistryName: "Private", Host: "reg.example.com", Username: "bot", Password: "ssh-secret-pw"},
			}
			var log bytes.Buffer
			location := deploymentport.ServiceLocation{Code: "api", Directory: "~/api"}
			done := make(chan error, 1)
			go func() {
				done <- rt.RunWithDockerAuth(ctx, target, location, creds, &log, "docker", "compose", "-p", "api", "up", "-d")
			}()
			if tc.blockOnExec {
				select {
				case <-srv.blocked:
				case <-time.After(5 * time.Second):
					t.Fatal("timed out waiting for blocked compose command")
				}
				cancel()
			}
			var err error
			select {
			case err = <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("timed out waiting for RunWithDockerAuth to finish")
			}
			if err == nil {
				t.Fatal("expected error")
			}
			if strings.Contains(err.Error(), "ssh-secret-pw") || strings.Contains(log.String(), "ssh-secret-pw") {
				t.Fatalf("password leaked: err=%v log=%s", err, log.String())
			}
			assertNoAuthConfigLeft(t, filepath.Join(srv.root, "workspace"))
		})
	}
}

func assertNoAuthConfigLeft(t *testing.T, ws string) {
	t.Helper()
	entries, err := os.ReadDir(ws)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".orbit-docker-config-") {
			t.Fatalf("temporary docker config directory was not cleaned up: %s", entry.Name())
		}
	}
}
