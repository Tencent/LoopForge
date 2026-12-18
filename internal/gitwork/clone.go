package gitwork

import (
	"context"
	"strings"

	"agentflow/internal/procwatch"
)

type CloneOptions struct {
	SingleBranch bool
	Shallow      bool
}

func (options CloneOptions) command(noLocal bool, args ...string) []string {
	command := []string{"clone", "--progress"}
	if noLocal || options.Shallow {
		// A plain local path bypasses upload-pack and ignores --depth.
		command = append(command, "--no-local")
	}
	if options.SingleBranch {
		command = append(command, "--single-branch")
	}
	if options.Shallow {
		command = append(command, "--depth=1")
	}
	return append(command, args...)
}

// WatchClone falls back to the usual clone when the transport rejects depth.
// Both attempts share the clone timeout, and a stopped transfer is not retried.
func WatchClone(ctx context.Context, workspace string, watch procwatch.Options, options CloneOptions, args ...string) (string, error) {
	var tail string
	err := procwatch.WithinTimeout(ctx, watch, func(ctx context.Context) error {
		var err error
		tail, err = Watch(ctx, workspace, watch, options.command(false, args...)...)
		if err != nil && options.Shallow && ctx.Err() == nil && !procwatch.Stopped(err) &&
			shallowUnsupported(tail+"\n"+err.Error()) {
			options.Shallow = false
			tail, err = Watch(ctx, workspace, watch, options.command(false, args...)...)
		}
		return err
	})
	return tail, err
}

func shallowUnsupported(message string) bool {
	return strings.Contains(strings.ToLower(message), "does not support shallow")
}
