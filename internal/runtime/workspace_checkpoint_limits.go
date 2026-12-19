package runtime

import (
	"errors"
	"fmt"
	"strings"
)

// WorkspaceCheckpointLimitError describes a capture/transport bound. LargestFiles
// contains only relative paths observed before capture stopped, never a second
// directory scan or an assertion about the entire workspace.
type WorkspaceCheckpointLimitError struct {
	Stage        string
	Limit        int64
	Observed     int64
	Unit         string
	LargestFiles []CheckpointFileSize
}

type CheckpointFileSize struct {
	Path  string
	Bytes int64
}

func (e *WorkspaceCheckpointLimitError) Error() string {
	reason := "workspace checkpoint exceeds size limit"
	if e.Unit == "entries" {
		reason = "workspace checkpoint exceeds file count limit"
	}
	if e.Stage == "expanded tar" {
		reason = "workspace checkpoint exceeds expanded size limit"
	}
	text := fmt.Sprintf("%s (%s: limit=%d %s, observed=%d); keep original workspace", reason, e.Stage, e.Limit, e.Unit, e.Observed)
	if len(e.LargestFiles) > 0 {
		var files []string
		for _, f := range e.LargestFiles {
			files = append(files, fmt.Sprintf("%q=%d bytes", f.Path, f.Bytes))
		}
		text += "; largest observed files: " + strings.Join(files, ", ")
	}
	return text
}

func checkpointLimit(stage string, limit, observed int64, unit string) error {
	return &WorkspaceCheckpointLimitError{Stage: stage, Limit: limit, Observed: observed, Unit: unit}
}

// Keep at most five file names; the diagnostic cost does not grow with the
// number of entries. Quoting in Error prevents file names forging log lines.
func recordCheckpointFile(largest []CheckpointFileSize, path string, size int64) []CheckpointFileSize {
	if size <= 0 {
		return largest
	}
	if len(path) > 160 {
		path = path[:160] + "…"
	}
	pos := 0
	for pos < len(largest) && largest[pos].Bytes >= size {
		pos++
	}
	if pos >= 5 {
		return largest
	}
	largest = append(largest, CheckpointFileSize{})
	copy(largest[pos+1:], largest[pos:])
	largest[pos] = CheckpointFileSize{Path: path, Bytes: size}
	if len(largest) > 5 {
		largest = largest[:5]
	}
	return largest
}

func checkpointSources(err error, largest []CheckpointFileSize) error {
	var limit *WorkspaceCheckpointLimitError
	if errors.As(err, &limit) {
		limit.LargestFiles = append([]CheckpointFileSize(nil), largest...)
	}
	return err
}
