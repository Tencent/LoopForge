package domain

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
	"testing"
)

// A capability gate only works when the runner that ships it reports a version
// at least that new. Forgetting one side (0.13.5 shipped with a runner that
// still reported 0.13.4) disables the feature it just added and cannot be
// fixed by upgrading: the upgrade message names the version already running.
// This guard reads the capability constants from the source, so adding one
// without registering it fails here.
func TestRunnerCapabilityVersionsCoverEveryVersionConstant(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "runner.go", nil, 0)
	if err != nil {
		t.Fatalf("parse runner.go: %v", err)
	}
	declared := map[string]string{}
	ast.Inspect(file, func(node ast.Node) bool {
		spec, ok := node.(*ast.ValueSpec)
		if !ok {
			return true
		}
		for i, name := range spec.Names {
			if !strings.HasPrefix(name.Name, "RunnerVersion") || i >= len(spec.Values) {
				continue
			}
			literal, ok := spec.Values[i].(*ast.BasicLit)
			if !ok || literal.Kind != token.STRING {
				continue
			}
			value, err := strconv.Unquote(literal.Value)
			if err != nil {
				t.Fatalf("unquote %s: %v", name.Name, err)
			}
			declared[name.Name] = value
		}
		return true
	})
	if len(declared) < 10 {
		t.Fatalf("parsed %d capability versions, the scan is broken", len(declared))
	}
	registered := map[string]bool{}
	for _, version := range RunnerCapabilityVersions {
		registered[version] = true
	}
	for name, version := range declared {
		if !registered[version] {
			t.Errorf("%s (%s) is missing from RunnerCapabilityVersions", name, version)
		}
	}
	for _, version := range RunnerCapabilityVersions {
		found := false
		for _, declaredVersion := range declared {
			if declaredVersion == version {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("RunnerCapabilityVersions lists %q, which no constant declares", version)
		}
	}
}

func TestLatestRunnerVersionIsTheNewestCapability(t *testing.T) {
	if LatestRunnerVersion == "" {
		t.Fatal("LatestRunnerVersion is empty")
	}
	for _, version := range RunnerCapabilityVersions {
		if !versionAtLeast(LatestRunnerVersion, version) {
			t.Fatalf("LatestRunnerVersion %s is older than capability %s", LatestRunnerVersion, version)
		}
	}
	if got := LatestRunnerVersion; got != RunnerVersionGitHubRepositoryAccounts {
		t.Fatalf("LatestRunnerVersion = %s, want the newest capability %s", got, RunnerVersionGitHubRepositoryAccounts)
	}
	// The newest capability must gate its own feature on: a runner reporting
	// this module's version always supports everything it ships.
	for _, support := range []struct {
		name string
		ok   bool
	}{
		{"project shared git credentials", Runner{RunnerVersion: LatestRunnerVersion}.SupportsProjectSharedGitCredentials()},
		{"GitHub repository accounts", Runner{RunnerVersion: LatestRunnerVersion}.SupportsGitHubRepositoryAccounts()},
	} {
		if !support.ok {
			t.Fatalf("a runner reporting %s does not support %s", LatestRunnerVersion, support.name)
		}
	}
}
