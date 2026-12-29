package gitwork

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	gitDiagnosticFile = ".agentflow/git-network-diagnostics.jsonl"
	gitDiagnosticMax  = 64 << 10
	gitDiagnosticTail = 4096
)

var gitDiagnosticMu sync.Mutex

type GitNetworkDiagnostic struct {
	RemoteHost      string    `json:"remoteHost,omitempty"`
	Command         string    `json:"command"`
	StartedAt       time.Time `json:"startedAt"`
	FinishedAt      time.Time `json:"finishedAt"`
	TimeoutSeconds  int       `json:"timeoutSeconds"`
	OuterDeadline   bool      `json:"outerDeadline"`
	ExitCode        *int      `json:"exitCode,omitempty"`
	Signal          string    `json:"signal,omitempty"`
	OutputTail      string    `json:"outputTail,omitempty"`
	OutputTruncated bool      `json:"outputTruncated,omitempty"`
	Attempt         int       `json:"attempt,omitempty"`
	Classification  string    `json:"classification,omitempty"`
}

func diagnosticTail(s string) (string, bool) {
	s = strings.TrimSpace(s)
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lower := strings.ToLower(line)
		for _, key := range []string{"authorization", "cookie", "password", "token", "secret"} {
			if idx := strings.Index(lower, key); idx >= 0 {
				sep := strings.IndexAny(line[idx+len(key):], ":=")
				if sep >= 0 {
					sep += idx + len(key)
					lines[i] = line[:idx+len(key)] + line[sep:sep+1] + " ***"
					break
				}
				if key == "authorization" || key == "cookie" {
					lines[i] = line[:idx+len(key)] + " ***"
					break
				}
			}
		}
	}
	s = strings.Join(lines, "\n")
	if len(s) <= gitDiagnosticTail {
		return s, false
	}
	return "[truncated]\n" + s[len(s)-gitDiagnosticTail:], true
}

func diagnosticHost(ctx context.Context, args []string) string {
	for _, arg := range append([]string{WorkspaceRemote(ctx, args)}, args...) {
		if u, err := url.Parse(arg); err == nil && u.Hostname() != "" {
			return strings.ToLower(u.Hostname())
		}
		if remote, err := ParseSSHRemote(arg); err == nil {
			return strings.ToLower(remote.Host)
		}
	}
	return "unknown"
}

func recordGitDiagnostic(workspace string, args []string, ctx context.Context, started time.Time, output string, runErr error) {
	if !isGitPushArgs(args) {
		return
	}
	tail, truncated := diagnosticTail(redactContextGitSecrets(ctx, Redact(output, TokenFrom(ctx))))
	d := GitNetworkDiagnostic{RemoteHost: diagnosticHost(ctx, args), Command: "push", StartedAt: started, FinishedAt: time.Now().UTC(), TimeoutSeconds: int(gitNetworkTimeout() / time.Second), OutputTail: tail, OutputTruncated: truncated, Attempt: gitAttempt(ctx), Classification: gitErrorClassification(ctx, runErr)}
	if deadline, ok := ctx.Value(gitOuterDeadlineKey{}).(time.Time); ok && !deadline.IsZero() {
		d.OuterDeadline = !deadline.After(time.Now())
	}
	var exitErr *exec.ExitError
	if errors.As(runErr, &exitErr) {
		code := exitErr.ExitCode()
		d.ExitCode = &code
		if status, ok := exitErr.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			d.Signal = status.Signal().String()
		}
	}
	b, _ := json.Marshal(d)
	// Diagnostics are best effort. Never follow workspace-controlled links or
	// overwrite existing inodes (including hard links) outside this workspace.
	gitDiagnosticMu.Lock()
	defer gitDiagnosticMu.Unlock()
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return
	}
	defer root.Close()
	if err := root.Mkdir(".agentflow", 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return
	}
	info, err := root.Lstat(".agentflow")
	if err != nil || !info.IsDir() {
		return
	}
	dir, err := root.OpenRoot(".agentflow")
	if err != nil {
		return
	}
	defer dir.Close()
	const name = "git-network-diagnostics.jsonl"
	var old []byte
	if info, err := dir.Lstat(name); err == nil {
		if !info.Mode().IsRegular() {
			return
		}
		if stat, ok := info.Sys().(*syscall.Stat_t); !ok || stat.Nlink != 1 {
			return
		}
		f, err := dir.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
		if err != nil {
			return
		}
		info, err = f.Stat()
		if err != nil || !info.Mode().IsRegular() {
			f.Close()
			return
		}
		if stat, ok := info.Sys().(*syscall.Stat_t); !ok || stat.Nlink != 1 {
			f.Close()
			return
		}
		// Bound reads even if the workspace supplies an oversized file.
		if info.Size() <= gitDiagnosticMax {
			old, _ = io.ReadAll(io.LimitReader(f, gitDiagnosticMax))
		}
		f.Close()
	}
	data := append(old, append(b, '\n')...)
	if len(data) > gitDiagnosticMax {
		data = data[len(data)-gitDiagnosticMax:]
		if newline := bytes.IndexByte(data, '\n'); newline >= 0 {
			data = data[newline+1:]
		}
	}
	// O_EXCL and rename avoid truncating an attacker-controlled inode.
	for i := 0; i < 10; i++ {
		temp := fmt.Sprintf(".git-network-diagnostics-%d-%d", time.Now().UnixNano(), i)
		f, err := dir.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			continue
		}
		_, writeErr := f.Write(data)
		closeErr := f.Close()
		if writeErr == nil && closeErr == nil {
			_ = dir.Rename(temp, name)
		}
		_ = dir.Remove(temp)
		return
	}
}

func gitErrorClassification(ctx context.Context, err error) string {
	if err == nil {
		return "success"
	}
	if errors.Is(ctx.Err(), context.Canceled) || errors.Is(err, context.Canceled) {
		return "canceled"
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	if errors.Is(err, context.Canceled) {
		return "canceled"
	}
	if isGitNetworkError(err) {
		return "network"
	}
	return "other"
}
