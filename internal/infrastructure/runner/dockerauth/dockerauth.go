// Package dockerauth manages isolated temporary Docker CLI configuration and
// stdin-based registry logins shared by CI image pushes and CD image pulls.
package dockerauth

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"

	"github.com/leoninew/pomelo-orbit/internal/model"
)

const (
	maxErrorLines = 5
	maxErrorRunes = 512
)

// Credential holds transient plaintext credentials for authenticating one registry host.
// Callers must never persist or log Password.
type Credential struct {
	RegistryId   string
	RegistryName string
	Host         string
	Username     string
	Password     string
}

// RunFunc executes a docker CLI command with explicit args, stdin, stdout, and stderr.
type RunFunc func(ctx context.Context, args []string, stdin string, stdout, stderr io.Writer) error

// FileStoreConfig generates a minimal Docker config.json that stores auth entries
// in the isolated config directory and bypasses any host credsStore helper.
func FileStoreConfig(hosts ...string) []byte {
	seen := make(map[string]struct{}, len(hosts))
	auths := make(map[string]struct{}, len(hosts))
	for _, host := range hosts {
		normalized := model.NormalizedRegistryHost(host)
		if normalized == "" {
			continue
		}
		if _, exists := seen[normalized]; exists {
			continue
		}
		seen[normalized] = struct{}{}
		auths[normalized] = struct{}{}
	}
	encoded, err := json.Marshal(struct {
		Auths map[string]struct{} `json:"auths"`
	}{Auths: auths})
	if err != nil {
		// struct{}{} map with string keys cannot fail to marshal.
		panic(fmt.Sprintf("marshal docker file store config: %v", err))
	}
	return encoded
}

// LoginAll authenticates each unique registry host in deterministic sorted order
// using `docker --config <configDir> login --username <user> --password-stdin <host>`.
// Only non-sensitive registry name/host messages are written to logWriter, and
// passwords are redacted from any echoed output or error details.
func LoginAll(ctx context.Context, configDir string, credentials []Credential, logWriter io.Writer, run RunFunc) error {
	ordered, err := uniqueSortedCredentials(credentials)
	if err != nil {
		return err
	}
	safeLog := &syncWriter{writer: logWriter}
	for _, cred := range ordered {
		displayName := strings.TrimSpace(cred.RegistryName)
		if displayName == "" {
			displayName = cred.Host
		}
		if _, err := fmt.Fprintf(safeLog, "Authenticating registry %s (%s)\n", displayName, cred.Host); err != nil {
			return err
		}
		args := []string{"--config", configDir, "login", "--username", cred.Username, "--password-stdin", cred.Host}
		var stdoutBuf, stderrBuf bytes.Buffer
		runErr := run(ctx, args, cred.Password+"\n", &stdoutBuf, &stderrBuf)
		if stdoutText := redactSecret(strings.TrimSpace(stdoutBuf.String()), cred.Password); stdoutText != "" {
			if _, err := fmt.Fprintln(safeLog, stdoutText); err != nil {
				return err
			}
		}
		if stderrText := redactSecret(strings.TrimSpace(stderrBuf.String()), cred.Password); stderrText != "" {
			if _, err := fmt.Fprintln(safeLog, stderrText); err != nil {
				return err
			}
		}
		if runErr != nil {
			if detail := failureDetail(stderrBuf.String(), stdoutBuf.String(), cred.Password); detail != "" {
				return fmt.Errorf("authenticate registry %s (%s): %s: %s", displayName, cred.Host, redactSecret(runErr.Error(), cred.Password), detail)
			}
			return fmt.Errorf("authenticate registry %s (%s): %s", displayName, cred.Host, redactSecret(runErr.Error(), cred.Password))
		}
	}
	return nil
}

func uniqueSortedCredentials(credentials []Credential) ([]Credential, error) {
	byHost := make(map[string]Credential, len(credentials))
	for _, cred := range credentials {
		host := model.NormalizedRegistryHost(cred.Host)
		if host == "" {
			return nil, fmt.Errorf("registry credential host is required")
		}
		if existing, exists := byHost[host]; exists {
			if existing.Username != cred.Username || existing.Password != cred.Password {
				return nil, fmt.Errorf("conflicting credentials for registry host %s", host)
			}
			continue
		}
		cred.Host = host
		byHost[host] = cred
	}
	hosts := make([]string, 0, len(byHost))
	for host := range byHost {
		hosts = append(hosts, host)
	}
	sort.Strings(hosts)
	ordered := make([]Credential, 0, len(hosts))
	for _, host := range hosts {
		ordered = append(ordered, byHost[host])
	}
	return ordered, nil
}

func failureDetail(stderrText, stdoutText, secret string) string {
	detail := tailMeaningfulLines(stderrText, maxErrorLines, maxErrorRunes)
	if detail == "" {
		detail = tailMeaningfulLines(stdoutText, maxErrorLines, maxErrorRunes)
	}
	return redactSecret(detail, secret)
}

func redactSecret(text, secret string) string {
	if secret == "" || text == "" {
		return text
	}
	return strings.ReplaceAll(text, secret, "[REDACTED]")
}

// RedactSecrets replaces every non-empty credential password appearing in text.
func RedactSecrets(text string, credentials []Credential) string {
	for _, cred := range credentials {
		text = redactSecret(text, cred.Password)
	}
	return text
}

// RedactingWriter redacts credential passwords from line-oriented command output
// before forwarding to the underlying writer. Call Flush after the command exits.
type RedactingWriter struct {
	mu     sync.Mutex
	writer io.Writer
	creds  []Credential
	buf    bytes.Buffer
}

func NewRedactingWriter(writer io.Writer, credentials []Credential) *RedactingWriter {
	return &RedactingWriter{writer: writer, creds: credentials}
}

func (w *RedactingWriter) Write(p []byte) (int, error) {
	if w.writer == nil {
		return len(p), nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf.Write(p)
	for {
		data := w.buf.Bytes()
		idx := bytes.IndexByte(data, '\n')
		if idx < 0 {
			break
		}
		line := string(data[:idx+1])
		w.buf.Next(idx + 1)
		if _, err := io.WriteString(w.writer, RedactSecrets(line, w.creds)); err != nil {
			return 0, err
		}
	}
	return len(p), nil
}

func (w *RedactingWriter) Flush() error {
	if w.writer == nil {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.buf.Len() == 0 {
		return nil
	}
	rest := w.buf.String()
	w.buf.Reset()
	_, err := io.WriteString(w.writer, RedactSecrets(rest, w.creds))
	return err
}

func tailMeaningfulLines(output string, maxLines, maxRunes int) string {
	normalized := strings.ReplaceAll(output, "\r\n", "\n")
	rawLines := strings.Split(normalized, "\n")
	lines := make([]string, 0, len(rawLines))
	for _, rawLine := range rawLines {
		if idx := strings.LastIndex(rawLine, "\r"); idx >= 0 {
			rawLine = rawLine[idx+1:]
		}
		if trimmed := strings.TrimSpace(rawLine); trimmed != "" {
			lines = append(lines, trimmed)
		}
	}
	if len(lines) == 0 {
		return ""
	}
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	joined := strings.Join(lines, " | ")
	runes := []rune(joined)
	if len(runes) > maxRunes {
		return string(runes[len(runes)-maxRunes:])
	}
	return joined
}

type syncWriter struct {
	mu     sync.Mutex
	writer io.Writer
}

func (w *syncWriter) Write(content []byte) (int, error) {
	if w.writer == nil {
		return len(content), nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.writer.Write(content)
}
