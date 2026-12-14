// Command loopforge-cache measures workspaces and previews or reclaims idle,
// private Git mirrors. No cleanup operation traverses the workspace itself.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"time"

	"agentflow/internal/gitwork"
	"agentflow/internal/runtime"
)

type options struct {
	root                string
	idle                time.Duration
	apply, report, json bool
	target              int64
	top                 int
}

func parse(args []string, stderr io.Writer) (options, error) {
	var o options
	flags := flag.NewFlagSet("loopforge-cache", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&o.root, "workspace-root", "", "workspace root used by the platform or Runner on this host")
	flags.DurationVar(&o.idle, "idle", 30*24*time.Hour, "minimum inactivity, at least 24h")
	flags.BoolVar(&o.apply, "apply", false, "remove eligible mirrors (default is preview)")
	flags.BoolVar(&o.report, "report", false, "read-only disk breakdown for workspaces and private Git cache")
	flags.BoolVar(&o.json, "json", false, "emit a single JSON report")
	flags.IntVar(&o.top, "top", 10, "largest entries per root in -report (0 omits names)")
	flags.Func("target-bytes", "stop at this many allocated bytes, oldest whole mirrors first", func(raw string) error {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n <= 0 {
			return fmt.Errorf("expected a positive byte count")
		}
		o.target = n
		return nil
	})
	if err := flags.Parse(args); err != nil {
		return o, err
	}
	if o.root == "" || flags.NArg() != 0 || o.idle < 24*time.Hour || o.top < 0 {
		flags.Usage()
		return o, fmt.Errorf("provide a workspace root, at least 24h idle and a nonnegative top count")
	}
	if o.apply && o.report {
		return o, fmt.Errorf("-report is read-only and cannot be combined with -apply")
	}
	return o, nil
}

type result struct {
	Action     string                   `json:"action"`
	Complete   bool                     `json:"complete"`
	Target     int64                    `json:"targetBytes,omitempty"`
	Shortfall  int64                    `json:"shortfallBytes,omitempty"`
	Selected   size                     `json:"selected"`
	Candidates []gitwork.CacheCandidate `json:"candidates"`
	Workspace  *usage                   `json:"workspaces,omitempty"`
	Cache      *usage                   `json:"gitCache,omitempty"`
}

func run(ctx context.Context, o options, out io.Writer) error {
	root, err := runtime.ExistingRepositoryCacheRoot(o.root)
	if err != nil {
		return err
	}
	r := result{Action: "preview", Target: o.target}
	if o.apply {
		r.Action = "removed"
	}
	if o.target > 0 {
		r.Candidates, err = gitwork.PruneRepositoryCachesToTarget(ctx, root, o.idle, o.apply, o.target)
	} else {
		r.Candidates, err = gitwork.PruneRepositoryCaches(ctx, root, o.idle, o.apply)
	}
	if r.Candidates == nil {
		r.Candidates = []gitwork.CacheCandidate{}
	}
	for _, c := range r.Candidates {
		r.Selected.add(size{Logical: c.Bytes, Allocated: c.AllocatedBytes})
	}
	r.Shortfall = max(0, r.Target-r.Selected.Allocated)
	if o.report && err == nil {
		r.Workspace, err = measure(ctx, o.root, o.top, false)
		if err == nil {
			r.Cache, err = measure(ctx, root, o.top, true)
		}
	}
	// If a later candidate failed or the operator cancelled, still record
	// successful removals, mark the result incomplete and return a nonzero exit.
	r.Complete = err == nil
	if o.json {
		if encErr := json.NewEncoder(out).Encode(r); encErr != nil {
			return encErr
		}
	} else {
		r.Workspace.print(out, "workspaces")
		r.Cache.print(out, "git cache")
		for _, c := range r.Candidates {
			fmt.Fprintf(out, "%s\t%s\tlast used %s\t%d logical bytes, %d allocated bytes\n", r.Action, c.RepositoryID, c.LastUsed.Format(time.RFC3339), c.Bytes, c.AllocatedBytes)
		}
		fmt.Fprintf(out, "%s: %d caches, %s\n", r.Action, len(r.Candidates), r.Selected)
		if r.Shortfall > 0 {
			fmt.Fprintf(out, "target shortfall: %d bytes\n", r.Shortfall)
		}
	}
	return err
}

func main() {
	o, err := parse(os.Args[1:], os.Stderr)
	if err == flag.ErrHelp {
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, o, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
