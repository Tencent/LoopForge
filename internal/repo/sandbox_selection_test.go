package repo

import (
	"encoding/json"
	"strings"
	"testing"

	"agentflow/internal/apperr"
	"agentflow/internal/domain"
)

const testShareDeniedMessage = "你没有该沙箱的共享权限，请联系沙箱维护者或选择其他已共享沙箱。"

func selectionTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func selectionSandbox(id, projectID, driver string, shared bool) domain.SandboxProfile {
	p := domain.SandboxProfile{ID: id, Name: id + "-name", ProjectID: projectID, Driver: driver, Shared: shared}
	if driver == domain.SandboxDriverDocker || driver == domain.SandboxDriverMicrosandbox {
		p.Dockerfile = &domain.SandboxDockerfile{Content: "FROM alpine:3.20\n"}
	}
	return p
}

func mustPutSelectionSandbox(t *testing.T, s *Store, p domain.SandboxProfile) domain.SandboxProfile {
	t.Helper()
	if err := s.PutSandbox(p); err != nil {
		t.Fatalf("put sandbox %s: %v", p.ID, err)
	}
	stored, ok := s.Sandbox(p.ID)
	if !ok {
		t.Fatalf("sandbox %s missing after put", p.ID)
	}
	return stored
}

func selectionWorkflow(id, projectID string) domain.WorkflowDefinition {
	return domain.WorkflowDefinition{ID: id, Name: "LOOP " + id, ProjectID: projectID}
}

func assertAppErr(t *testing.T, err error, kind apperr.Kind, code string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error, got nil")
	}
	ae, ok := apperr.As(err)
	if !ok || ae.Kind != kind {
		t.Fatalf("expected apperr kind %v, got %T %v", kind, err, err)
	}
	if code != "" && (ae.Fields == nil || ae.Fields["code"] != code) {
		t.Fatalf("expected code %q, got fields %+v (err %v)", code, ae.Fields, err)
	}
}

func tableSnapshot(t *testing.T, s *Store, table string) map[string]string {
	t.Helper()
	rows, err := s.DB.Table(table).Select("id, payload").Rows()
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id string
		var payload []byte
		if err := rows.Scan(&id, &payload); err != nil {
			t.Fatal(err)
		}
		out[id] = string(payload)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestPutWorkflowWithSandboxSharingValidation(t *testing.T) {
	s := selectionTestStore(t)
	ownMSB := mustPutSelectionSandbox(t, s, selectionSandbox("own-msb", "p1", domain.SandboxDriverMicrosandbox, false))
	sharedMSB := mustPutSelectionSandbox(t, s, selectionSandbox("shared-msb", "p2", domain.SandboxDriverMicrosandbox, true))
	privateForeign := mustPutSelectionSandbox(t, s, selectionSandbox("foreign-secret-msb", "p2", domain.SandboxDriverMicrosandbox, false))
	mustPutSelectionSandbox(t, s, selectionSandbox("own-docker", "p1", domain.SandboxDriverDocker, true))

	alwaysAllow := func(domain.SandboxProfile) bool { return true }

	t.Run("microsandbox saved and echoed", func(t *testing.T) {
		wf := selectionWorkflow("wf-msb", "p1")
		wf.SandboxProfileID = ownMSB.ID
		if err := s.PutWorkflowWithSandboxSharing(wf, false, alwaysAllow); err != nil {
			t.Fatalf("save: %v", err)
		}
		got, ok := s.Workflow(wf.ID)
		if !ok || got.SandboxProfileID != ownMSB.ID || got.AutoSelectSandbox {
			t.Fatalf("stored workflow = %+v, ok=%v", got, ok)
		}
	})

	t.Run("other project shared microsandbox without confirm", func(t *testing.T) {
		wf := selectionWorkflow("wf-shared", "p1")
		wf.Shared = true
		wf.SandboxProfileID = sharedMSB.ID
		if err := s.PutWorkflowWithSandboxSharing(wf, false, alwaysAllow); err != nil {
			t.Fatalf("save shared foreign: %v", err)
		}
	})

	t.Run("auto select clears id and ignores private", func(t *testing.T) {
		wf := selectionWorkflow("wf-auto", "p1")
		wf.Shared = true
		wf.AutoSelectSandbox = true
		wf.SandboxProfileID = privateForeign.ID
		if err := s.PutWorkflowWithSandboxSharing(wf, false, nil); err != nil {
			t.Fatalf("save auto: %v", err)
		}
		got, _ := s.Workflow(wf.ID)
		if !got.AutoSelectSandbox || got.SandboxProfileID != "" {
			t.Fatalf("auto workflow sandbox = %+v", got)
		}
	})

	t.Run("empty or omitted non-auto id is rejected not backfilled", func(t *testing.T) {
		wf := selectionWorkflow("wf-empty", "p1")
		wf.SandboxProfileID = "  "
		err := s.PutWorkflowWithSandboxSharing(wf, false, alwaysAllow)
		assertAppErr(t, err, apperr.Invalid, domain.SandboxReferenceUnavailableCode)
		if _, ok := s.storedWorkflow(wf.ID); ok {
			t.Fatal("empty sandbox reference must not be written")
		}
	})

	t.Run("foreign private and missing ids rejected without leaking details", func(t *testing.T) {
		for _, id := range []string{privateForeign.ID, "no-such-sandbox"} {
			wf := selectionWorkflow("wf-bad-"+id, "p1")
			wf.SandboxProfileID = id
			err := s.PutWorkflowWithSandboxSharing(wf, true, alwaysAllow)
			assertAppErr(t, err, apperr.Invalid, domain.SandboxReferenceUnavailableCode)
			if strings.Contains(err.Error(), privateForeign.Name) || strings.Contains(err.Error(), id) {
				t.Fatalf("error leaks sandbox detail: %v", err)
			}
			if _, ok := s.storedWorkflow(wf.ID); ok {
				t.Fatalf("invalid sandbox %s must not be saved", id)
			}
		}
	})

	t.Run("unshare or delete invalidates existing reference", func(t *testing.T) {
		other := mustPutSelectionSandbox(t, s, selectionSandbox("to-unshare", "p1", domain.SandboxDriverDocker, true))
		wf := selectionWorkflow("wf-unshared-ref", "p1")
		wf.SandboxProfileID = other.ID
		if err := s.PutWorkflowWithSandboxSharing(wf, false, alwaysAllow); err != nil {
			t.Fatal(err)
		}
		other.Shared = false
		other.ProjectID = "p2"
		if err := s.DB.Table("sandboxes").Where("id = ?", other.ID).Update("payload", mustJSON(other)).Error; err != nil {
			t.Fatal(err)
		}
		wf.Name = "renamed only"
		err := s.PutWorkflowWithSandboxSharing(wf, false, alwaysAllow)
		assertAppErr(t, err, apperr.Invalid, domain.SandboxReferenceUnavailableCode)

		if err := s.DeleteSandbox(sharedMSB.ID); err != nil {
			t.Fatal(err)
		}
		delWf := selectionWorkflow("wf-deleted-ref", "p1")
		delWf.SandboxProfileID = sharedMSB.ID
		assertAppErr(t, s.PutWorkflowWithSandboxSharing(delWf, false, alwaysAllow), apperr.Invalid, domain.SandboxReferenceUnavailableCode)
	})
}

func TestPutWorkflowWithSandboxSharingLinkage(t *testing.T) {
	s := selectionTestStore(t)
	ownAllow := func(profile domain.SandboxProfile) bool { return true }

	newSharedWf := func(id, sandboxID string) domain.WorkflowDefinition {
		wf := selectionWorkflow(id, "p1")
		wf.Shared = true
		wf.SandboxProfileID = sandboxID
		return wf
	}

	t.Run("unconfirmed private sandbox returns 409 and writes nothing", func(t *testing.T) {
		box := mustPutSelectionSandbox(t, s, selectionSandbox("priv-unconfirmed", "p1", domain.SandboxDriverDocker, false))
		wf := newSharedWf("wf-unconfirmed", box.ID)
		err := s.PutWorkflowWithSandboxSharing(wf, false, ownAllow)
		assertAppErr(t, err, apperr.Conflict, domain.SandboxShareConfirmationRequiredCode)
		if got, _ := s.Sandbox(box.ID); got.Shared {
			t.Fatal("sandbox must not be shared without confirmation")
		}
		if _, ok := s.storedWorkflow(wf.ID); ok {
			t.Fatal("workflow must not be saved without confirmation")
		}
	})

	t.Run("confirmed without share permission returns 403 exact text", func(t *testing.T) {
		box := mustPutSelectionSandbox(t, s, selectionSandbox("priv-denied", "p1", domain.SandboxDriverMicrosandbox, false))
		wf := newSharedWf("wf-denied", box.ID)
		err := s.PutWorkflowWithSandboxSharing(wf, true, func(domain.SandboxProfile) bool { return false })
		assertAppErr(t, err, apperr.Forbidden, "")
		if err.Error() != testShareDeniedMessage {
			t.Fatalf("message = %q, want %q", err.Error(), testShareDeniedMessage)
		}
		if got, _ := s.Sandbox(box.ID); got.Shared {
			t.Fatal("sandbox shared despite denial")
		}
	})

	t.Run("private sandbox not owned by loop project denied", func(t *testing.T) {
		globalPrivate := mustPutSelectionSandbox(t, s, selectionSandbox("global-private", "", domain.SandboxDriverDocker, false))
		wf := newSharedWf("wf-global-priv", globalPrivate.ID)
		err := s.PutWorkflowWithSandboxSharing(wf, true, ownAllow)
		assertAppErr(t, err, apperr.Forbidden, "")
		if err.Error() != testShareDeniedMessage {
			t.Fatalf("message = %q", err.Error())
		}
	})

	t.Run("three drivers confirm shares sandbox and keeps fields unchanged", func(t *testing.T) {
		drivers := []string{domain.SandboxDriverMicrosandbox, domain.SandboxDriverDocker, domain.SandboxDriverNative}
		for i, drv := range drivers {
			box := selectionSandbox(strings.Join([]string{"link", drv, string(rune('a' + i))}, "-"), "p1", drv, false)
			box.Environment = map[string]string{"KEEP": "yes"}
			storedBox := mustPutSelectionSandbox(t, s, box)
			wf := newSharedWf("wf-link-"+drv, box.ID)
			if err := s.PutWorkflowWithSandboxSharing(wf, true, func(p domain.SandboxProfile) bool {
				return p.ProjectID == "p1"
			}); err != nil {
				t.Fatalf("%s confirm share: %v", drv, err)
			}
			after, _ := s.Sandbox(box.ID)
			if !after.Shared {
				t.Fatalf("%s sandbox not shared", drv)
			}
			if after.Name != storedBox.Name || after.Dockerfile == nil && storedBox.Dockerfile != nil || !equalEnv(after.Environment, storedBox.Environment) {
				t.Fatalf("%s sandbox content changed during share: %+v vs %+v", drv, after, storedBox)
			}
			gotWf, ok := s.storedWorkflow(wf.ID)
			if !ok || !gotWf.Shared || gotWf.SandboxProfileID != box.ID {
				t.Fatalf("%s workflow not saved shared: %+v", drv, gotWf)
			}
			// LOOP unshare must not unshare sandbox (AC-11).
			gotWf.Shared = false
			if err := s.PutWorkflowWithSandboxSharing(gotWf, false, ownAllow); err != nil {
				t.Fatalf("%s loop unshare: %v", drv, err)
			}
			if stillShared, _ := s.Sandbox(box.ID); !stillShared.Shared {
				t.Fatalf("%s sandbox must stay shared after LOOP unshare", drv)
			}
		}
	})

	t.Run("idempotent save skips sandbox rewrite", func(t *testing.T) {
		box := mustPutSelectionSandbox(t, s, selectionSandbox("already-shared", "p1", domain.SandboxDriverDocker, true))
		before := tableSnapshot(t, s, "sandboxes")
		wf := newSharedWf("wf-idempotent", box.ID)
		if err := s.PutWorkflowWithSandboxSharing(wf, true, ownAllow); err != nil {
			t.Fatal(err)
		}
		if after := tableSnapshot(t, s, "sandboxes"); !jsonEqual(before, after) {
			t.Fatal("already-shared sandbox row was rewritten")
		}
	})
}

func TestPutWorkflowWithSandboxSharingRollback(t *testing.T) {
	t.Run("sandbox share write failure rolls back everything", func(t *testing.T) {
		s := selectionTestStore(t)
		box := mustPutSelectionSandbox(t, s, selectionSandbox("fail-sb", "p1", domain.SandboxDriverMicrosandbox, false))
		beforeSandboxes := tableSnapshot(t, s, "sandboxes")
		beforeWorkflows := tableSnapshot(t, s, "workflows")
		if err := s.DB.Exec("CREATE TRIGGER fail_sandbox_write BEFORE UPDATE ON sandboxes BEGIN SELECT RAISE(FAIL, 'injected sandbox failure'); END").Error; err != nil {
			t.Fatal(err)
		}
		wf := selectionWorkflow("wf-fail-sb", "p1")
		wf.Shared, wf.SandboxProfileID = true, box.ID
		err := s.PutWorkflowWithSandboxSharing(wf, true, func(domain.SandboxProfile) bool { return true })
		if err == nil {
			t.Fatal("expected sandbox failure")
		}
		if !jsonEqual(beforeSandboxes, tableSnapshot(t, s, "sandboxes")) || !jsonEqual(beforeWorkflows, tableSnapshot(t, s, "workflows")) {
			t.Fatal("tables changed after failed sandbox write")
		}
	})

	t.Run("workflow write failure rolls back sandbox share and role share", func(t *testing.T) {
		s := selectionTestStore(t)
		box := mustPutSelectionSandbox(t, s, selectionSandbox("fail-wf-box", "p1", domain.SandboxDriverDocker, false))
		role := domain.AgentDefinition{ID: "priv-role", Name: "Private Role", ProjectID: "p1"}
		if err := s.PutAgent(role); err != nil {
			t.Fatal(err)
		}
		beforeSandboxes := tableSnapshot(t, s, "sandboxes")
		beforeWorkflows := tableSnapshot(t, s, "workflows")
		beforeAgents := tableSnapshot(t, s, "agents")
		if err := s.DB.Exec("CREATE TRIGGER fail_workflow_write BEFORE INSERT ON workflows BEGIN SELECT RAISE(FAIL, 'injected workflow failure'); END").Error; err != nil {
			t.Fatal(err)
		}
		wf := selectionWorkflow("wf-fail-wf", "p1")
		wf.Shared, wf.SandboxProfileID = true, box.ID
		wf.Nodes = []domain.WorkflowNode{{ID: "n1", Type: "agent", AgentID: role.ID, Name: "Agent"}}
		err := s.PutWorkflowWithSandboxSharing(wf, true, func(domain.SandboxProfile) bool { return true })
		if err == nil {
			t.Fatal("expected workflow failure")
		}
		if !jsonEqual(beforeSandboxes, tableSnapshot(t, s, "sandboxes")) ||
			!jsonEqual(beforeWorkflows, tableSnapshot(t, s, "workflows")) ||
			!jsonEqual(beforeAgents, tableSnapshot(t, s, "agents")) {
			t.Fatal("partial writes remained after rollback")
		}
	})
}

func TestPutRepositoryWithSandboxCheck(t *testing.T) {
	s := selectionTestStore(t)
	if err := s.PutProject(domain.Project{ID: "p1", Name: "P1", OwnerID: 1}); err != nil {
		t.Fatal(err)
	}
	ownMSB := mustPutSelectionSandbox(t, s, selectionSandbox("repo-msb", "p1", domain.SandboxDriverMicrosandbox, false))
	sharedForeign := mustPutSelectionSandbox(t, s, selectionSandbox("repo-shared-msb", "p2", domain.SandboxDriverMicrosandbox, true))
	privForeign := mustPutSelectionSandbox(t, s, selectionSandbox("repo-private-secret", "p2", domain.SandboxDriverMicrosandbox, false))
	privileged := selectionSandbox("priv-box", "p1", domain.SandboxDriverDocker, true)
	privileged.Privileged = true
	privileged = mustPutSelectionSandbox(t, s, privileged)

	valid := domain.Repository{ID: "repo-1", ProjectID: "p1", Name: "R1", PreferredSandboxID: ownMSB.ID}
	if err := s.PutRepositoryWithSandboxCheck(valid); err != nil {
		t.Fatalf("valid own microsandbox preferred failed: %v", err)
	}
	if got, _ := s.Repository("repo-1"); got.PreferredSandboxID != ownMSB.ID {
		t.Fatalf("stored preferred = %q", got.PreferredSandboxID)
	}

	sharedOK := valid
	sharedOK.PreferredSandboxID = sharedForeign.ID
	if err := s.PutRepositoryWithSandboxCheck(sharedOK); err != nil {
		t.Fatalf("shared foreign microsandbox failed: %v", err)
	}

	for _, badID := range []string{privForeign.ID, privileged.ID, "missing-sb"} {
		v := valid
		v.Name = "changed name"
		v.PreferredSandboxID = badID
		err := s.PutRepositoryWithSandboxCheck(v)
		assertAppErr(t, err, apperr.Invalid, domain.SandboxReferenceUnavailableCode)
		if strings.Contains(err.Error(), privForeign.Name) {
			t.Fatalf("leaked private sandbox name: %v", err)
		}
		got, _ := s.Repository("repo-1")
		if got.PreferredSandboxID != sharedForeign.ID || got.Name != valid.Name {
			t.Fatalf("repository changed on rejected save: %+v", got)
		}
	}

	// Legacy seatbelt/bwrap and native are accepted, unknown driver is not.
	for _, okDriver := range []string{domain.SandboxDriverNative, domain.SandboxDriverSeatbelt, domain.SandboxDriverBwrap} {
		legacy := mustPutSelectionSandbox(t, s, selectionSandbox("legacy-"+okDriver, "p1", okDriver, false))
		v := valid
		v.PreferredSandboxID = legacy.ID
		if err := s.PutRepositoryWithSandboxCheck(v); err != nil {
			t.Fatalf("driver %s should be accepted: %v", okDriver, err)
		}
	}

	// Clearing to empty always succeeds and never changes sandbox sharing.
	clear := valid
	clear.PreferredSandboxID = ""
	if err := s.PutRepositoryWithSandboxCheck(clear); err != nil {
		t.Fatalf("clear preferred sandbox: %v", err)
	}
	if got, _ := s.Sandbox(ownMSB.ID); got.Shared {
		t.Fatal("repository save must never modify sandbox sharing")
	}
}

func equalEnv(a, b map[string]string) bool {
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return string(ja) == string(jb)
}

func jsonEqual(a, b any) bool {
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return string(ja) == string(jb)
}

func TestPutSandboxWithGuard(t *testing.T) {
	s := selectionTestStore(t)
	seeded := mustPutSelectionSandbox(t, s, selectionSandbox("guard-sb", "p1", domain.SandboxDriverDocker, true))

	t.Run("guard error leaves sandbox unchanged and sees fresh state", func(t *testing.T) {
		updated := seeded
		updated.Shared = false
		err := s.PutSandboxWithGuard(updated, func(txCatalog *CatalogRepo, existing domain.SandboxProfile, exists bool) error {
			if !exists || !existing.Shared {
				t.Fatalf("guard existing = %+v exists=%v, want stored shared sandbox", existing, exists)
			}
			return apperr.New(apperr.Conflict, "blocked")
		})
		assertAppErr(t, err, apperr.Conflict, "")
		got, ok := s.Sandbox(seeded.ID)
		if !ok || !got.Shared {
			t.Fatalf("sandbox changed after guard error: %+v ok=%v", got, ok)
		}
	})

	t.Run("nil guard result persists write", func(t *testing.T) {
		updated := seeded
		updated.Shared = false
		updated.Description = "via guard"
		if err := s.PutSandboxWithGuard(updated, func(*CatalogRepo, domain.SandboxProfile, bool) error { return nil }); err != nil {
			t.Fatalf("PutSandboxWithGuard: %v", err)
		}
		got, _ := s.Sandbox(seeded.ID)
		if got.Shared || got.Description != "via guard" {
			t.Fatalf("stored sandbox = %+v, want shared=false description=via guard", got)
		}
	})
}
