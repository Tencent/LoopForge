package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"time"

	"agentflow/internal/objectstore"
)

// Check only a fresh random key under the dedicated probes prefix. No DB,
// enumeration of buckets, or reads of customer objects are necessary.
func probe(ctx context.Context, apply bool, out io.Writer) error {
	s, err := objectstore.Required()
	if err != nil {
		return err
	}
	if !s.Writable() {
		return errors.New("storage is in drain mode; probe writes are disabled")
	}
	if !apply {
		fmt.Fprintln(out, "apply=false scope=probe config=valid network=skipped")
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	data := make([]byte, 64<<10)
	rand.Read(data)
	identity := objectstore.Identity("probes", "self-test", rand.Text())
	token := s.NewToken()
	start := time.Now()
	// Upload includes a full read-back with length and SHA-256 verification.
	uploadErr := s.Upload(ctx, identity, token, data, objectstore.Digest(data))
	// A cancelled PUT may have reached the service. Attempt cleanup even on
	// that path with its own deadline, without retrying the upload.
	clean, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
	defer cancel()
	if deleteErr := s.Delete(clean, identity, token); deleteErr != nil {
		return errors.Join(uploadErr, fmt.Errorf("probe cleanup failed under probes/: %w", deleteErr))
	}
	if uploadErr != nil {
		return uploadErr
	}
	fmt.Fprintf(out, "apply=true scope=probe bytes=%d sha256=verified delete=accepted elapsed_ms=%d\n", len(data), time.Since(start).Milliseconds())
	return nil
}
