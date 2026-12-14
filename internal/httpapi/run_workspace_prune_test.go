package httpapi

import (
	"reflect"
	"testing"

	"agentflow/internal/workspaceview"
)

func TestPruneEmptyWorkspaceDirs(t *testing.T) {
	dir := func(path string) workspaceview.Entry { return workspaceview.Entry{Path: path, Type: "directory"} }
	file := func(path string, size int64) workspaceview.Entry {
		return workspaceview.Entry{Path: path, Type: "file", Size: size}
	}
	for _, tc := range []struct {
		name string
		in   []workspaceview.Entry
		want []workspaceview.Entry
	}{
		{name: "empty input", in: nil, want: nil},
		{name: "files only", in: []workspaceview.Entry{file("b.txt", 2), file("a.txt", 1)}, want: []workspaceview.Entry{file("b.txt", 2), file("a.txt", 1)}},
		{name: "empty directories dropped", in: []workspaceview.Entry{dir("empty"), dir("empty/nested"), file("a.txt", 1)}, want: []workspaceview.Entry{file("a.txt", 1)}},
		{
			name: "ancestors of nested file kept in order",
			in:   []workspaceview.Entry{dir("src"), dir("src/pkg"), dir("src/pkg/empty"), file("src/pkg/a.go", 3), dir("docs"), file("README.md", 4)},
			want: []workspaceview.Entry{dir("src"), dir("src/pkg"), file("src/pkg/a.go", 3), file("README.md", 4)},
		},
		{name: "directory prefix is not an ancestor", in: []workspaceview.Entry{dir("src"), file("src2/a.go", 1)}, want: []workspaceview.Entry{file("src2/a.go", 1)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := workspaceview.PruneEmptyDirs(tc.in); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("workspaceview.PruneEmptyDirs() = %+v, want %+v", got, tc.want)
			}
		})
	}
}
