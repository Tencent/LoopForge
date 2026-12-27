// Command loopforge-checkpoints inspects or moves bounded batches of
// published checkpoint chunks. Preview is the default for every operation.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"time"

	"agentflow/internal/repo"
)

func main() {
	action := flag.String("action", "report", "report, offload, restore, or gc")
	limit := flag.Int("limit", 25, "maximum number of chunks (1 to 100)")
	apply := flag.Bool("apply", false, "perform the selected action (default is read-only)")
	flag.Parse()
	switch *action {
	case "report", "offload", "restore", "gc":
	default:
		flag.Usage()
		os.Exit(2)
	}
	if flag.NArg() != 0 || *limit < 1 || *limit > 100 || (*apply && *action == "report") {
		flag.Usage()
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	if err := run(ctx, *action, *limit, *apply); err != nil {
		// Never print a database DSN or provider response.
		fmt.Fprintln(os.Stderr, "checkpoint operation failed; check configuration, destination, permissions and data integrity")
		os.Exit(1)
	}
}

func run(ctx context.Context, action string, limit int, apply bool) error {
	db, err := repo.OpenExisting("")
	if err != nil {
		return err
	}
	defer db.Close()
	if action == "report" {
		report, err := db.CheckpointStorage(ctx)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(report)
	}
	var n int
	if action == "gc" {
		n, err = db.CollectCheckpointObjects(ctx, limit, apply)
	} else {
		n, err = db.MoveCheckpointParts(ctx, action == "restore", limit, apply)
	}
	if printErr := json.NewEncoder(os.Stdout).Encode(map[string]any{"action": action, "apply": apply, "parts": n, "limit": limit, "complete": err == nil}); printErr != nil {
		return printErr
	}
	return err
}
