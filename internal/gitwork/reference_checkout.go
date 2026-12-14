package gitwork

import (
	"context"
	"fmt"
)

// PrepareReferenceCheckout pins a dedicated checkout to its current commit,
// even on retries. Do not reset the tree or move to a remote tip here. These
// Git settings prevent accidental pushes, not writes by a privileged process.
// Never apply them to a borrowed checkout.
func PrepareReferenceCheckout(ctx context.Context, dir string) error {
	for _, args := range [][]string{
		{"config", "--local", "--replace-all", "remote.origin.pushurl", "file:///dev/null"},
		{"config", "--local", "push.default", "nothing"},
		{"checkout", "--quiet", "--detach", "HEAD"},
	} {
		if _, err := C(ctx, dir, args...); err != nil {
			return fmt.Errorf("prepare reference checkout: %w", err)
		}
	}
	return RecordBaselineContext(ctx, dir, "HEAD")
}
