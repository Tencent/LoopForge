package gitwork

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"agentflow/internal/procwatch"
)

// Git's exit status (usually 128) does not identify transport failures.
// Match explicit messages rather than numbers that can occur in refs or URLs.
var (
	httpAuthFailure = regexp.MustCompile(`(?i)could not read (username|password)|authentication failed|HTTP Basic: access denied|` +
		`invalid username or (password|token)|(returned error:|HTTP(/[0-9.]+)?) 40[13]\b`)
	sshAuthFailure = regexp.MustCompile(`(?i)permission denied( \([a-z0-9@._-]+(, *[a-z0-9@._-]+)*\)|, please try again)|host key verification failed`)
	// "Could not read from remote repository" also follows authentication and
	// repository errors. Retry only when SSH reports a dropped connection.
	transientFailure = regexp.MustCompile(`(?i)could not resolve (host|proxy)|temporary failure in name resolution|name or service not known|` +
		`failed to connect|connection (reset|refused|timed out)|network is unreachable|operation (timed out|too slow)|` +
		`TLS handshake timeout|SSL_ERROR_SYSCALL|empty reply from server|(recv|send) failure|unexpected (disconnect|EOF)|` +
		`\bconnection (?:to \S+(?: port \d+)? )?closed by (?:remote host|\S+ port \d+)\b|` +
		`\b(?:kex_exchange_identification|ssh_dispatch_run_fatal):[^\r\n]*(?:broken pipe|connection closed|connection timed out)\b|` +
		`\bclient_loop: send disconnect: broken pipe\b|\bfatal: the remote end hung up unexpectedly\b|` +
		`(returned error:|HTTP(/[0-9.]+)?) 50[234]\b`)
)

// IsHTTPAuthFailure distinguishes token errors from SSH or local file errors.
func IsHTTPAuthFailure(err error) bool {
	return err != nil && httpAuthFailure.MatchString(err.Error())
}

func transportFailure(err error) string {
	switch {
	case err == nil:
		return "success"
	case errors.Is(err, context.Canceled):
		return "canceled"
	case IsHTTPAuthFailure(err), errors.Is(err, ErrSSHKeyRequired), sshAuthFailure.MatchString(err.Error()), strings.Contains(err.Error(), ErrSSHKeyRequired.Error()):
		return "auth"
	case errors.Is(err, context.DeadlineExceeded), procwatch.Stopped(err):
		return "timeout"
	case transientFailure.MatchString(err.Error()):
		return "network"
	default:
		return "other"
	}
}

// CanFallbackCheckout keeps cache repair and branch recovery available for
// local failures. Neither a full clone nor a recovery Agent can reauthenticate
// or fix a failed connection, and stopped transfers must stay stopped.
func CanFallbackCheckout(ctx context.Context, err error) bool {
	return err != nil && ctx.Err() == nil && !errors.Is(err, ErrWorkBranchExists) && transportFailure(err) == "other"
}
