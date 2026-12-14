package application_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Planning and approval logic should only see domain contracts. A transport
// should be replaceable without pulling in a database, worker or runner.
// Inspect all production files, including builds for other target platforms.
func TestUseCaseBoundaries(t *testing.T) {
	for _, root := range []string{".", "../evolution"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			src, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			for _, imp := range src.Imports {
				name, err := strconv.Unquote(imp.Path.Value)
				if err != nil {
					return err
				}
				switch name {
				case "agentflow/internal/domain", "agentflow/internal/locale", "agentflow/internal/apperr":
					continue
				}
				// Only rollout may consume the pure evolution scoring library.
				// Audit that library too so adapters cannot enter through a transitive edge.
				if name == "agentflow/internal/evolution" && strings.HasPrefix(filepath.ToSlash(path), "rollout/") {
					continue
				}
				if root == "." && (strings.HasPrefix(name, "agentflow/internal/application/") || name == "agentflow/internal/application") {
					continue
				}
				module, _, _ := strings.Cut(name, "/")
				if module == "agentflow" || module == "gorm.io" || module == "database" || name == "os/exec" || name == "net/http" {
					t.Errorf("%s directly imports %q; inject the implementation through a use-case interface", path, name)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
