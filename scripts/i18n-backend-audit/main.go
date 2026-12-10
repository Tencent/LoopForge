// Command i18n-backend-audit inventories source string literals using Go's AST.
// It does not modify the source tree, execute source code, or read runtime data.
package main

import (
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

type record struct {
	File       string `json:"file"`
	Scope      string `json:"scope"`
	Line       int    `json:"line"`
	Start      int    `json:"start"`
	End        int    `json:"end"`
	Text       string `json:"text"`
	Context    string `json:"context"`
	FileSHA256 string `json:"file_sha256"`
}

type report struct {
	SchemaVersion int      `json:"schemaVersion"`
	SourceLocale  string   `json:"sourceLocale"`
	TargetLocale  string   `json:"targetLocale"`
	SourcePattern string   `json:"sourcePattern"`
	Files         int      `json:"files"`
	Records       []record `json:"records"`
}

func label(n ast.Expr) string {
	switch x := n.(type) {
	case *ast.Ident:
		return x.Name
	case *ast.SelectorExpr:
		return label(x.X) + "." + x.Sel.Name
	case *ast.BasicLit:
		s, _ := strconv.Unquote(x.Value)
		return s
	}
	return ""
}

func inventory(root string, pattern *regexp.Regexp) (report, error) {
	result := report{SchemaVersion: 1, SourcePattern: pattern.String(), Records: []record{}}
	fset := token.NewFileSet()
	for _, dir := range []string{"internal", "cmd", "deploy", "web", "docs/api"} {
		base := filepath.Join(root, dir)
		if info, err := os.Lstat(base); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return result, err
		} else if !info.IsDir() {
			continue
		}
		err := filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				switch d.Name() {
				case "vendor", "node_modules", "native-chat", "vscode-web", "monaco", ".local", ".git":
					return filepath.SkipDir
				}
				return nil
			}
			if !d.Type().IsRegular() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return nil
			}
			data, e := os.ReadFile(p)
			if e != nil {
				return e
			}
			f, e := parser.ParseFile(fset, p, data, 0)
			if e != nil {
				return e
			}
			rel, e := filepath.Rel(root, p)
			if e != nil {
				return e
			}
			result.Files++
			digest := fmt.Sprintf("%x", sha256.Sum256(data))
			var stack []ast.Node
			ast.Inspect(f, func(n ast.Node) bool {
				if n == nil {
					stack = stack[:len(stack)-1]
					return true
				}
				defer func() { stack = append(stack, n) }()
				lit, ok := n.(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					return true
				}
				s, e := strconv.Unquote(lit.Value)
				if e != nil || !pattern.MatchString(s) {
					return true
				}
				scope, context := "", "other"
				for _, a := range stack {
					switch v := a.(type) {
					case *ast.FuncDecl:
						scope = v.Name.Name
					case *ast.ValueSpec:
						if len(v.Names) == 1 {
							scope = v.Names[0].Name
						}
					}
				}
				if len(stack) > 0 {
					switch v := stack[len(stack)-1].(type) {
					case *ast.CallExpr:
						context = "call:" + label(v.Fun)
					case *ast.KeyValueExpr:
						if v.Value == lit {
							context = "field:" + label(v.Key)
						} else {
							context = "map-key"
						}
					case *ast.BinaryExpr:
						context = "binary:" + v.Op.String()
					case *ast.CaseClause:
						context = "case"
					case *ast.ReturnStmt:
						context = "return"
					case *ast.ValueSpec:
						context = "constant"
					}
				}
				pos, end := fset.PositionFor(lit.Pos(), false), fset.PositionFor(lit.End(), false)
				result.Records = append(result.Records, record{filepath.ToSlash(rel), scope, pos.Line, pos.Offset, end.Offset, s, context, digest})
				return true
			})
			return nil
		})
		if err != nil {
			return result, err
		}
	}
	return result, nil
}

func main() {
	root := flag.String("root", ".", "source checkout root")
	source := flag.String("source-locale", "zh", "source locale label (not language detection)")
	target := flag.String("target-locale", "en", "target locale label")
	pattern := flag.String("source-pattern", `\p{Han}`, "Go regexp selecting candidate literals")
	flag.Parse()
	if flag.NArg() == 1 {
		*root = flag.Arg(0)
	} else if flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "expected at most one source root")
		os.Exit(2)
	}
	rx, err := regexp.Compile(*pattern)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	r, err := inventory(*root, rx)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	r.SourceLocale = *source
	r.TargetLocale = *target
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err = enc.Encode(r); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
