// Command loopforge-objects operates on one explicitly selected record. A
// preview never uploads bytes, changes schema or scans the deployment.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"

	"agentflow/internal/objectstore"
	"agentflow/internal/repo"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out io.Writer) error {
	f := flag.NewFlagSet("loopforge-objects", flag.ContinueOnError)
	f.SetOutput(out)
	scope := f.String("scope", "", "attachment, preview, artifact, gc, or probe")
	action := f.String("action", "migrate", "migrate, verify, or restore. Only verify reads the remote body during preview")
	owner := f.Int64("owner", 0, "attachment owner ID")
	runID := f.String("run", "", "artifact run ID")
	id := f.String("id", "", "attachment ID, preview SHA-256 or artifact blob ID")
	apply := f.Bool("apply", false, "publish the verified replacement or collect expired objects")
	if err := f.Parse(args); err != nil {
		return err
	}
	if *scope == "probe" {
		if f.NArg() != 0 || *id != "" || *runID != "" || *owner != 0 || *action != "migrate" {
			return errors.New("probe accepts only -scope probe and optional -apply")
		}
		return probe(ctx, *apply, out)
	}
	if f.NArg() != 0 || (*scope != "gc" && *id == "") || (*action != "migrate" && *action != "restore" && *action != "verify") {
		return errors.New("select a scope, a single ID and a valid action")
	}
	var n int64
	var err error
	switch *scope {
	case "attachment":
		base := os.Getenv("AGENTFLOW_ASSISTANT_SESSION_DIR")
		if !filepath.IsAbs(base) || *owner < 1 || !objectstore.ValidID(*id) {
			return errors.New("set an absolute AGENTFLOW_ASSISTANT_SESSION_DIR and specify an attachment owner and ID")
		}
		dir := filepath.Join(base, strconv.FormatInt(*owner, 10), "attachments")
		n, err = objectstore.TransferAttachment(ctx, dir, *owner, *id, *action, *apply)
	case "preview", "artifact", "gc":
		if *scope == "artifact" && *runID == "" {
			return errors.New("artifact transfer needs -run and -id")
		}
		if *scope == "gc" && (*id != "" || *runID != "" || *owner != 0 || *action != "migrate") {
			return errors.New("gc accepts only -apply")
		}
		db, openErr := repo.OpenExisting("")
		if openErr != nil {
			return errors.New("cannot connect to upgraded database, check AGENTFLOW_MYSQL_DSN")
		}
		defer db.Close()
		switch *scope {
		case "preview":
			n, err = db.TransferPreview(ctx, *id, *action, *apply)
		case "artifact":
			n, err = db.TransferArtifact(ctx, *runID, *id, *action, *apply)
		case "gc":
			count, err := repo.CollectObjects(ctx, db.DB, *apply)
			fmt.Fprintf(out, "apply=%t gc objects=%d\n", *apply, count)
			return err
		}
	default:
		return errors.New("expected -scope attachment, preview, artifact or gc")
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "apply=%t scope=%s action=%s bytes=%d\n", *apply, *scope, *action, n)
	return nil
}
