package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
)

func TestInventoryPreservesDecodedTextAndPhysicalByteOffsets(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "internal")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	src := []byte("package example\n// 中文 comment\nconst greeting = \"你好\"\nfunc sample() string {\nreturn \"ошибка: %s\"\n}\nvar x=map[string]string{\"description\":\"中文描述\"}\n")
	if err := os.WriteFile(filepath.Join(dir, "fixture.go"), src, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "fixture_test.go"), []byte("package example\nconst ignored=\"中文测试\"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "fixture.go"), filepath.Join(dir, "link.go")); err != nil {
		t.Fatal(err)
	}
	result, err := inventory(root, regexp.MustCompile(`\p{Han}`))
	if err != nil {
		t.Fatal(err)
	}
	if result.Files != 1 || len(result.Records) != 2 {
		t.Fatalf("unexpected report: %+v", result)
	}
	for _, r := range result.Records {
		got, err := strconv.Unquote(string(src[r.Start:r.End]))
		if err != nil || got != r.Text || r.FileSHA256 != fmt.Sprintf("%x", sha256.Sum256(src)) {
			t.Fatalf("invalid source receipt: %+v", r)
		}
	}
	if result.Records[0].Scope != "greeting" || result.Records[1].Context != "field:description" {
		t.Fatalf("incorrect source scope: %+v", result.Records)
	}
	other, err := inventory(root, regexp.MustCompile(`\p{Cyrillic}`))
	if err != nil || len(other.Records) != 1 || other.Records[0].Scope != "sample" || other.Records[0].Text != "ошибка: %s" {
		t.Fatalf("locale-specific inventory: %+v %v", other, err)
	}
}

func TestInventoryRejectsInvalidSource(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "cmd")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bad.go"), []byte("package broken\nfunc"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := inventory(root, regexp.MustCompile(".")); err == nil {
		t.Fatal("parse failure was ignored")
	}
}
