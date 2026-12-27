package runtime

import "os"

// Restore still parses the tar and creates files in order. Only file Sync
// and Close can overlap, with at most four pending files per restore.
const checkpointSyncLimit = 4

type checkpointFiles struct {
	syncFile func(*os.File) error
	done     chan error
	pending  int
}

func syncCheckpointFile(file *os.File) error {
	err := file.Sync()
	closeErr := file.Close()
	if err != nil {
		return err
	}
	return closeErr
}

// submit takes ownership of file even when an earlier sync failed.
func (q *checkpointFiles) submit(file *os.File) error {
	if q.pending == cap(q.done) {
		q.pending--
		if err := <-q.done; err != nil {
			_ = file.Close()
			return err
		}
	}
	q.pending++
	go func() { q.done <- q.syncFile(file) }()
	return nil
}

// Always wait before publishing OR removing the staging tree.
func (q *checkpointFiles) wait() error {
	var first error
	for q.pending > 0 {
		q.pending--
		if err := <-q.done; first == nil {
			first = err
		}
	}
	return first
}
