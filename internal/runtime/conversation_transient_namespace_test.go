package runtime

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestConversationProcessRejectsLinkedTransientNamespace(t *testing.T) {
	for _, op := range []string{"prepare", "sync", "resetAssets", "start", "discard"} {
		t.Run(op, func(t *testing.T) {
			base := t.TempDir()
			namespace := filepath.Join(base, ".conversations")
			if err := os.Mkdir(namespace, 0700); err != nil {
				t.Fatal(err)
			}
			// A dangling link has no target that a test operation could modify.
			if err := os.Symlink("uncreated", filepath.Join(namespace, ".transient")); err != nil {
				t.Fatal(err)
			}
			relative := filepath.Join(".conversations", ".transient", "session")
			ctx := WithConversationCleanupRoot(t.Context(), base, relative)
			req := ConversationProcessRequest{Operation: op, Transient: true}
			if op == "start" {
				req.Command = &ConversationCommand{Argv: []string{"unused"}}
			}
			var pool ConversationProcessPool
			_, err := pool.Handle(ctx, filepath.Join(base, relative), "", nil, req, nil,
				func(context.Context, string) (Sandbox, func(), error) {
					t.Fatal("start reached sandbox setup")
					return nil, nil, nil
				})
			// A missing target is incidental. The namespace link itself must
			// be rejected, including when the session does not exist yet.
			if err == nil || errors.Is(err, os.ErrNotExist) || errors.Is(err, os.ErrExist) {
				t.Fatalf("expected rejection of the linked namespace, got %v", err)
			}
		})
	}
}

func TestConversationProcessRejectsExistingLinkedTransientNamespace(t *testing.T) {
	for _, linked := range []int{0, 1, 2} {
		for _, operation := range []string{"prepare", "sync", "resetAssets", "start", "discard"} {
			t.Run([]string{"conversations", "transient", "session"}[linked]+"/"+operation, func(t *testing.T) {
				base, outside := t.TempDir(), t.TempDir()
				parts := []string{".conversations", ".transient", "session"}
				parent := filepath.Join(append([]string{base}, parts[:linked]...)...)
				if err := os.MkdirAll(parent, 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(outside, filepath.Join(parent, parts[linked])); err != nil {
					t.Fatal(err)
				}
				foreignRoot := filepath.Join(append([]string{outside}, parts[linked+1:]...)...)
				prompt := filepath.Join(foreignRoot, "prompt-input", "keep.md")
				if err := os.MkdirAll(filepath.Dir(prompt), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(prompt, []byte("unrelated private test file"), 0600); err != nil {
					t.Fatal(err)
				}
				snapshot := func() map[string]string {
					files := map[string]string{}
					if err := filepath.WalkDir(outside, func(path string, entry fs.DirEntry, err error) error {
						if err != nil {
							return err
						}
						rel, _ := filepath.Rel(outside, path)
						if entry.IsDir() {
							files[rel] = "directory"
							return nil
						}
						data, err := os.ReadFile(path)
						files[rel] = string(data)
						return err
					}); err != nil {
						t.Fatal(err)
					}
					return files
				}
				before := snapshot()
				relative := filepath.Join(parts...)
				ctx := WithConversationCleanupRoot(t.Context(), base, relative)
				req := ConversationProcessRequest{Operation: operation, Transient: true, SourceRoot: "api-assets"}
				if operation == "start" {
					req.Command = &ConversationCommand{Argv: []string{"never-executed"}, Provider: "codex"}
				}
				var pool ConversationProcessPool
				factoryCalled := false
				_, err := pool.Handle(ctx, filepath.Join(base, relative), "", nil, req, nil,
					func(context.Context, string) (Sandbox, func(), error) {
						factoryCalled = true
						return nil, nil, errors.New("sandbox factory must not be reached")
					})
				if err == nil || factoryCalled || !reflect.DeepEqual(snapshot(), before) {
					t.Fatalf("linked namespace was accessed: err=%v sandbox=%v before=%v after=%v", err, factoryCalled, before, snapshot())
				}
			})
		}
	}
}

func TestConversationProcessRejectsMismatchedTransientAnchor(t *testing.T) {
	base := t.TempDir()
	relative := filepath.Join(".conversations", ".transient", "expected")
	other := filepath.Join(base, ".conversations", ".transient", "other")
	var pool ConversationProcessPool
	_, err := pool.Handle(WithConversationCleanupRoot(t.Context(), base, relative), other, "", nil, ConversationProcessRequest{Operation: "prepare", Transient: true}, nil)
	if err == nil {
		t.Fatal("mismatched anchor was accepted")
	}
	if _, err := os.Stat(filepath.Join(base, ".conversations")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("rejected anchor mutated the namespace: %v", err)
	}
}
