package opensandbox

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func externalConfig(t *testing.T) *Config {
	t.Helper()
	testConfig(t)
	t.Setenv("AGENTFLOW_OPENSANDBOX_IMAGE", "")
	t.Setenv("AGENTFLOW_OPENSANDBOX_SIZE", "")
	t.Setenv("AGENTFLOW_OPENSANDBOX_ATTACHED_IDS", "sandbox-1@v1,sandbox-2")
	cfg, err := FromEnv()
	if err != nil || cfg == nil || !cfg.attachOnly {
		t.Fatal(err)
	}
	return cfg
}

func TestOpenSandboxOnlyExisting(t *testing.T) {
	cfg := externalConfig(t)
	if !cfg.CanAttach("project1") || cfg.CanAttach("other") {
		t.Fatal("project boundary")
	}
	for _, raw := range []string{"../bad", "a,b,,c", "box,box@new", "box@a@b", "box@", "a/attach", strings.Repeat("A", 129)} {
		t.Setenv("AGENTFLOW_OPENSANDBOX_ATTACHED_IDS", raw)
		if _, err := FromEnv(); err == nil {
			t.Fatalf("accepted %q", raw)
		}
	}
	t.Setenv("AGENTFLOW_OPENSANDBOX_ATTACHED_IDS", "sandbox-1@v1,sandbox-2")
	t.Setenv("AGENTFLOW_OPENSANDBOX_SIZE", "1")
	if _, err := FromEnv(); err == nil {
		t.Fatal("created cloud capacity without an image")
	}
	t.Setenv("AGENTFLOW_OPENSANDBOX_SIZE", "0")
	_, ticket := cfg.issue(time.Now())
	if _, _, ok := cfg.Verify(ticket, time.Now()); ok {
		t.Fatal("managed ticket allowed in attach-only mode")
	}
	t.Setenv("AGENTFLOW_OPENSANDBOX_ENDPOINT", "")
	if _, err := FromEnv(); err == nil {
		t.Fatal("missing endpoint")
	}
}

func TestOpenSandboxReadOnlyAttachment(t *testing.T) {
	cfg := externalConfig(t)
	reads := 0
	box := sandbox{ID: "sandbox-1", Metadata: map[string]string{attachKey: cfg.pool}}
	box.Status.State = "Running"
	c := start(t, cfg, &registry{}, func(w http.ResponseWriter, r *http.Request) {
		reads++
		if r.Method != "GET" || r.RequestURI != "/v1/sandboxes/sandbox-1" || r.Header.Get("OPEN-SANDBOX-API-KEY") != cfg.key {
			t.Error("unexpected provider API call")
		}
		fmt.Fprintf(w, `{"id":%q,"metadata":{"loopforge-attach":%q,"loopforge-pool":%q},"status":{"state":%q},"expiresAt":%q}`, box.ID, box.Metadata[attachKey], box.Metadata[ownerKey], box.Status.State, box.ExpiresAt.Format(time.RFC3339))
	})
	if err := c.Reconcile(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][2]string{{"project2", "sandbox-1"}, {"project1", "box-not-allowed"}, {"project1", "../../"}} {
		if _, err := c.Inspect(t.Context(), args[0], args[1], true); !errors.Is(err, ErrAttachmentDenied) {
			t.Fatal(err)
		}
	}
	if reads != 0 {
		t.Fatal("controller or forbidden input contacted provider")
	}
	inspect := func(allow bool, issue bool) Attachment {
		t.Helper()
		got, err := c.Inspect(t.Context(), "project1", "sandbox-1", issue)
		if allow != (err == nil) || (got.Ticket != "") != (allow && issue) {
			t.Fatalf("admission=%t issue=%t err=%v", allow, issue, err)
		}
		return got
	}
	inspect(true, false)
	box.ExpiresAt = time.Now().Add(time.Hour)
	res := inspect(true, true)
	id, label, ok := cfg.Verify(res.Ticket, time.Now())
	if !ok || id != res.RunnerID || label != cfg.label || !IsAttached(id) || !cfg.AttachmentAllowed(id) || res.Ownership != "external" {
		t.Fatal("bad ticket")
	}
	if _, _, ok := cfg.Verify(res.Ticket, time.Now().Add(startup)); ok {
		t.Fatal("expired")
	}
	if err := c.CheckAttachment(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	box.ID = "another"
	inspect(false, true)
	box.ID = "sandbox-1"
	box.ExpiresAt = time.Now().Add(time.Minute)
	inspect(false, true)
	box.ExpiresAt = time.Now().Add(time.Hour)
	box.Metadata[ownerKey] = cfg.pool
	inspect(false, true)
	delete(box.Metadata, ownerKey)
	box.Status.State = "Paused"
	inspect(false, true)
	box.Status.State = "Running"
	box.Metadata[attachKey] = "other"
	inspect(false, true)
	if err := c.CheckAttachment(t.Context(), id); err == nil {
		t.Fatal("kept revoked lease")
	}
	if err := cfg.configureAttachments("sandbox-1@v2", "project1"); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := cfg.Verify(res.Ticket, time.Now()); ok {
		t.Fatal("old generation resumed")
	}
}

func TestOpenSandboxAttachedManagedConflict(t *testing.T) {
	cfg := testConfig(t)
	if err := cfg.configureAttachments("shared-id", "project1"); err != nil {
		t.Fatal(err)
	}
	id, _ := cfg.issue(time.Now())
	c := start(t, cfg, &registry{online: true}, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Error("attempt to mutate borrowed sandbox")
		}
		fmt.Fprintf(w, `{"items":[{"id":"shared-id","metadata":{"loopforge-pool":%q,"loopforge-runner":%q},"status":{"state":"Running"},"expiresAt":%q}],"pagination":{"page":1,"hasNextPage":false,"totalItems":1}}`, cfg.pool, id, time.Now().Add(time.Minute).Format(time.RFC3339))
	})
	if err := c.Reconcile(t.Context()); err == nil {
		t.Fatal("accepted ambiguous ownership")
	}
}
