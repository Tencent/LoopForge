// Check repository and HTTP handler receiver ownership from the repo root.
package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func main() {
	fset := token.NewFileSet()
	failed := false
	for _, layer := range []struct{ dir, suffix, container string }{
		{"internal/repo", "Repo", "Store"},
		{"internal/httpapi", "Handlers", "Server"},
	} {
		paths, err := filepath.Glob(filepath.Join(layer.dir, "*.go"))
		if err != nil || len(paths) == 0 {
			fmt.Fprintf(os.Stderr, "%s: could not find Go files\n", layer.dir)
			os.Exit(1)
		}
		for _, path := range paths {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				failed = true
				continue
			}
			owners := make(map[string]bool)
			for _, decl := range file.Decls {
				method, ok := decl.(*ast.FuncDecl)
				if !ok || method.Recv == nil || len(method.Recv.List) == 0 {
					continue
				}
				receiver := receiverName(method.Recv.List[0].Type)
				if receiver == layer.container || strings.HasSuffix(receiver, layer.suffix) {
					owners[receiver] = true
				}
				if layer.container == "Store" && receiver == "Store" {
					switch method.Name.Name {
					case "Close", "StorageInfo": // Existing connection operations.
					default:
						fmt.Fprintf(os.Stderr, "%s: put Store.%s on its domain Repo\n",
							fset.Position(method.Pos()), method.Name.Name)
						failed = true
					}
				}
			}
			if len(owners) > 1 {
				names := make([]string, 0, len(owners))
				for name := range owners {
					names = append(names, name)
				}
				sort.Strings(names)
				fmt.Fprintf(os.Stderr, "%s: keep methods for %s in separate files\n", path, strings.Join(names, ", "))
				failed = true
			}
		}
	}
	if failed {
		os.Exit(1)
	}
	fmt.Println("Repository and handler receiver ownership passed.")
}

func receiverName(expr ast.Expr) string {
	switch receiver := ast.Unparen(expr).(type) {
	case *ast.Ident:
		return receiver.Name
	case *ast.StarExpr:
		return receiverName(receiver.X)
	case *ast.IndexExpr:
		return receiverName(receiver.X)
	case *ast.IndexListExpr:
		return receiverName(receiver.X)
	default:
		return ""
	}
}
