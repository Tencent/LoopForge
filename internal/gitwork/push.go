package gitwork

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"agentflow/internal/procwatch"
	"agentflow/internal/textclip"
)

const networkTimeoutEnv = "AGENTFLOW_GIT_NETWORK_TIMEOUT"

func pushTimeout() time.Duration {
	const fallback = 2 * time.Minute
	// Accept bare seconds as well as Go durations, only for Git pushes.
	raw := strings.TrimSpace(os.Getenv(networkTimeoutEnv))
	if raw != "" && strings.Trim(raw, "0123456789") == "" {
		raw += "s"
	}
	if d, err := time.ParseDuration(raw); err == nil && d > 0 {
		return d
	}
	return fallback
}

// Recognize the subcommand, never a branch, repository or commit message.
func isPush(args []string) bool {
	for len(args) > 0 {
		switch args[0] {
		case "-C", "-c", "--git-dir", "--work-tree", "--config-env", "--namespace":
			if len(args) < 2 {
				return false
			}
			args = args[2:]
		default:
			if !strings.HasPrefix(args[0], "-") {
				return args[0] == "push"
			}
			args = args[1:]
		}
	}
	return false
}

// TransportArgs adds HTTP stall detection after credentials have been scoped
// to the original command. Both host and sandbox use the same settings.
func TransportArgs(args []string) []string {
	if !isPush(args) {
		return args
	}
	return append([]string{"-c", "http.lowSpeedLimit=1", "-c", "http.lowSpeedTime=60"}, args...)
}

// The shared-branch merge pushes from a temporary worktree. Keep its report
// in the original checkout even after the temporary directory is removed.
func pushBranch(ctx context.Context, workspace, dir string, args []string) error {
	if !HasWorkspaceExecutor(ctx) {
		args = append([]string{"-C", dir}, args...)
	}
	_, err := runPush(ctx, workspace, dir, procwatch.Options{}, args, 3)
	return err
}

// One deadline covers every attempt and the existing 2s/4s backoff. The
// watched path also terminates Git's helper process group on cancellation.
func runPush(ctx context.Context, workspace, dir string, opts procwatch.Options, args []string, attempts int) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, pushTimeout())
	defer cancel()
	deadline, _ := ctx.Deadline()
	if opts.Stage == "" {
		opts.Stage = "push"
	}
	if opts.Label == "" {
		opts.Label = "推送 Git 分支"
	}
	var report []pushAttempt
	for attempt := 1; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		started := time.Now()
		out, err := watchGit(ctx, dir, opts, args...)
		if err != nil && ctx.Err() != nil && !errors.Is(err, ctx.Err()) {
			err = errors.Join(ctx.Err(), err)
		}
		entry := newPushAttempt(ctx, attempt, started, deadline, out, err)
		report = append(report, entry)
		savePushReport(ctx, workspace, report)
		if attempt >= attempts || ctx.Err() != nil || entry.Classification != "network" {
			return out, err
		}
		select {
		case <-ctx.Done():
			return out, ctx.Err()
		case <-time.After(time.Duration(attempt) * 2 * time.Second):
		}
	}
}

type pushAttempt struct {
	Attempt        int       `json:"attempt"`
	StartedAt      time.Time `json:"startedAt"`
	ElapsedMS      int64     `json:"elapsedMs"`
	TimeoutMS      int64     `json:"timeoutMs"`
	Classification string    `json:"classification"`
	ExitCode       *int      `json:"exitCode,omitempty"`
	Signal         string    `json:"signal,omitempty"`
	OutputTail     string    `json:"outputTail,omitempty"`
}

var rejectedPush = regexp.MustCompile(`(?i)remote rejected|stale info|hook declined|permission denied|access denied|certificate (problem|verification failed)|repository not found`)
var privateGitLine = regexp.MustCompile(`(?im)^.*(authorization|cookie|password|token|secret|private key|credential).*$`)

func pushClassification(err error) string {
	kind := transportFailure(err)
	if (kind == "network" || kind == "other") && (IsNonFastForward(err) || rejectedPush.MatchString(err.Error())) {
		return "rejected"
	}
	return kind
}

var pushTransportTimeout = regexp.MustCompile(`(?i)\b(operation too slow|low speed limit|TLS handshake timeout|connection timed out|operation timed out|context deadline exceeded|i/o timeout)\b`)

// Refine the final message only. A transient transport timeout can still
// be retried within the shared deadline, unlike a stopped command.
func pushFailureLabel(err error) string {
	kind := pushClassification(err)
	if (kind == "network" || kind == "other") && pushTransportTimeout.MatchString(err.Error()) {
		return "timeout"
	}
	return kind
}

func newPushAttempt(ctx context.Context, attempt int, started, deadline time.Time, out string, err error) pushAttempt {
	out = redactContextGitSecrets(ctx, Redact(out, TokenFrom(ctx)))
	out = privateGitLine.ReplaceAllString(out, "***")
	entry := pushAttempt{
		Attempt:        attempt,
		StartedAt:      started.UTC(),
		ElapsedMS:      time.Since(started).Milliseconds(),
		TimeoutMS:      max(0, deadline.Sub(started).Round(time.Millisecond).Milliseconds()),
		Classification: pushClassification(err),
		OutputTail:     textclip.Suffix(out, 2048),
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		code := exit.ExitCode()
		entry.ExitCode = &code
		if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			entry.Signal = status.Signal().String()
		}
	} else if err == nil {
		code := 0
		entry.ExitCode = &code
	}
	return entry
}

// Replace the last operation's bounded report, without reading or truncating
// any existing file. Diagnostics are best effort and never enter a patch.
func savePushReport(ctx context.Context, workspace string, report []pushAttempt) {
	if workspace == "" {
		return
	}
	root, checkout, err := openCheckoutWorkspace(ctx, workspace)
	if err != nil {
		return
	}
	defer root.Close()
	meta, err := workspaceCheckoutMetadata(root, checkout)
	if err != nil {
		return
	}
	path := filepath.Join(meta.dir, "agentflow-push.json")
	tmp := path + "." + rand.Text()
	f, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return
	}
	defer root.Remove(tmp)
	err = json.NewEncoder(f).Encode(report)
	if closeErr := f.Close(); err == nil && closeErr == nil {
		_ = root.Rename(tmp, path)
	}
}
