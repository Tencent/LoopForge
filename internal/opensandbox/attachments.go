package opensandbox

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"time"
)

// Existing sandboxes are owned by the operator. Their registration IDs are
// disjoint from the managed inventory, including during drain or handover.
const attachmentPrefix = "runner-osb-ext-"
const attachKey = "loopforge-attach"

var ErrAttachmentDenied = errors.New("未授权接入此沙箱或项目，请检查外部沙箱清单和项目范围")
var ErrAttachmentUnavailable = errors.New("外部沙箱必须正在运行、允许本池接入，且剩余租期超过 10 分钟")
var ErrAttachmentProvider = errors.New("无法读取外部沙箱，请检查控制面地址、读取权限与网络")

func IsAttached(id string) bool { return strings.HasPrefix(id, attachmentPrefix) }

// The runner ID changes when the trust boundary changes. Explicit generations
// permit re-enrollment after a lost local state without reviving a spent ID.
func (c *Config) configureAttachments(raw, projects string) error {
	c.attached, c.projects = nil, nil
	for _, project := range strings.Split(projects, ",") {
		if project = strings.TrimSpace(project); project != "" {
			c.projects = append(c.projects, project)
		}
	}
	slices.Sort(c.projects)
	c.projects = slices.Compact(c.projects)
	if raw == "" {
		return nil
	}
	c.attached = make(map[string]string)
	for _, entry := range strings.Split(raw, ",") {
		id, revision, specified := strings.Cut(strings.TrimSpace(entry), "@")
		if !sandboxID.MatchString(id) || (specified && !sandboxID.MatchString(revision)) || c.attached[id] != "" || len(c.attached) >= 32 {
			return errors.New("OpenSandbox ATTACHED_IDS requires up to 32 distinct sandbox IDs with optional @generation")
		}
		sum := sha256.Sum256([]byte(strings.Join([]string{c.endpoint, c.server, c.pool, c.label, strings.Join(c.projects, ","), id, revision}, "\x00")))
		c.attached[id] = attachmentPrefix + hex.EncodeToString(sum[:16])
	}
	return nil
}

func (c *Config) CanAttach(project string) bool {
	return c != nil && len(c.attached) > 0 && slices.Contains(c.projects, project)
}

func (c *Config) AttachmentAllowed(runner string) bool {
	if c == nil || !IsAttached(runner) {
		return false
	}
	for _, expected := range c.attached {
		if runner == expected {
			return true
		}
	}
	return false
}

type Attachment struct {
	SandboxID       string     `json:"sandboxId"`
	RunnerID        string     `json:"runnerId"`
	ServerURL       string     `json:"serverUrl"`
	ExpiresAt       *time.Time `json:"expiresAt,omitempty"`
	Pool            string     `json:"pool"`
	ProjectIDs      []string   `json:"projectIds"`
	Ownership       string     `json:"ownership"`
	Ticket          string     `json:"ticket,omitempty"`
	TicketExpiresAt *time.Time `json:"ticketExpiresAt,omitempty"`
}

// Inspect reads one operator-approved ID. Never dereference a provider-returned
// endpoint, upload credentials, execute remote commands or extend a lease.
func (c *Controller) Inspect(ctx context.Context, project, id string, issue bool) (Attachment, error) {
	if !c.cfg.CanAttach(project) || c.cfg.attached[id] == "" {
		return Attachment{}, ErrAttachmentDenied
	}
	var box sandbox
	if err := c.call(ctx, "/"+id, nil, &box); err != nil {
		return Attachment{}, ErrAttachmentProvider
	}
	now := time.Now().UTC()
	if box.ID != id || box.Metadata[attachKey] != c.cfg.pool || box.Metadata[ownerKey] != "" || box.Metadata[runnerKey] != "" || box.Status.State != "Running" || (!box.ExpiresAt.IsZero() && !box.ExpiresAt.After(now.Add(startup))) {
		return Attachment{}, ErrAttachmentUnavailable
	}
	out := Attachment{SandboxID: id, RunnerID: c.cfg.attached[id], ServerURL: c.cfg.server, Pool: c.cfg.pool, ProjectIDs: slices.Clone(c.cfg.projects), Ownership: "external"}
	if !box.ExpiresAt.IsZero() {
		out.ExpiresAt = &box.ExpiresAt
	}
	if issue {
		until := now.Add(startup).Truncate(time.Second)
		out.Ticket = c.cfg.ticket(out.RunnerID, until.Unix())
		out.TicketExpiresAt = &until
	}
	return out, nil
}

func (c *Controller) CheckAttachment(ctx context.Context, runnerID string) error {
	if c.cfg != nil {
		for id, expected := range c.cfg.attached {
			if expected == runnerID {
				_, err := c.Inspect(ctx, c.cfg.projects[0], id, false)
				return err
			}
		}
	}
	return ErrAttachmentDenied
}

func (c *Config) Label() string { return c.label }
