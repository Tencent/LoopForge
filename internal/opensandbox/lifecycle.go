package opensandbox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

type sandbox struct {
	ID       string            `json:"id"`
	Metadata map[string]string `json:"metadata"`
	Status   struct {
		State string `json:"state"`
	} `json:"status"`
	ExpiresAt time.Time `json:"expiresAt"`
}

func (c *Controller) call(ctx context.Context, path string, payload, dst any) error {
	method := http.MethodGet
	var body bytes.Buffer
	if payload != nil {
		method = http.MethodPost
		if err := json.NewEncoder(&body).Encode(payload); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, c.cfg.endpoint+"/sandboxes"+path, &body)
	if err != nil {
		return errors.New("invalid OpenSandbox request")
	}
	req.Header.Set("OPEN-SANDBOX-API-KEY", c.cfg.key)
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("OpenSandbox %s: %w", method, err)
	}
	defer resp.Body.Close()
	// Provider error bodies may echo environment values and registry details.
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("OpenSandbox %s HTTP %d", method, resp.StatusCode)
	}
	const maxBody = 4 << 20
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil || len(b) > maxBody || json.Unmarshal(b, dst) != nil {
		return errors.New("OpenSandbox malformed or oversized response")
	}
	return nil
}

const ownerKey = "loopforge-pool"
const runnerKey = "loopforge-runner"

func (c *Controller) list(ctx context.Context) ([]sandbox, error) {
	var out []sandbox
	seen := map[string]bool{}
	for page := 1; page <= 20; page++ {
		q := url.Values{"metadata": {url.Values{ownerKey: {c.cfg.pool}}.Encode()}, "page": {strconv.Itoa(page)}, "pageSize": {"100"}}
		var result struct {
			Items      []sandbox
			Pagination struct {
				Page        int
				HasNextPage *bool
				TotalItems  *int
			}
		}
		if err := c.call(ctx, "?"+q.Encode(), nil, &result); err != nil {
			return nil, err
		}
		p := result.Pagination
		if result.Items == nil || p.Page != page || p.HasNextPage == nil || p.TotalItems == nil {
			return nil, errors.New("OpenSandbox incomplete pagination")
		}
		for _, s := range result.Items {
			if s.Metadata[ownerKey] != c.cfg.pool || s.Metadata[attachKey] != "" || c.cfg.attached[s.ID] != "" || !runnerID.MatchString(s.Metadata[runnerKey]) || !sandboxID.MatchString(s.ID) || seen[s.ID] || s.Status.State == "" {
				return nil, errors.New("OpenSandbox untrusted or duplicate pool record")
			}
			seen[s.ID] = true
			out = append(out, s)
		}
		if !*p.HasNextPage {
			if *p.TotalItems != len(out) {
				return nil, errors.New("OpenSandbox inventory changed during pagination")
			}
			return out, nil
		}
	}
	return nil, errors.New("OpenSandbox inventory limit exceeded")
}

func (c *Controller) create(ctx context.Context, now time.Time) error {
	cfg := c.cfg
	id, token := cfg.issue(now)
	req := map[string]any{
		"image":          map[string]string{"uri": cfg.image},
		"timeout":        int(startup.Seconds()),
		"entrypoint":     []string{"/usr/local/bin/agentflow-runner", "-auto-update=false", "-concurrency=1", "-state", "/tmp/loopforge-private/state.json", "-workspace", "/tmp/loopforge-work", "-name", id, "-labels", cfg.label},
		"metadata":       map[string]string{ownerKey: cfg.pool, runnerKey: id},
		"resourceLimits": map[string]string{"cpu": cfg.cpu, "memory": cfg.memory},
		"env":            map[string]string{"AGENTFLOW_BWRAP_PROC": cfg.procMode, "AGENTFLOW_SERVER_URL": cfg.server, "AGENTFLOW_RUNNER_BOOTSTRAP_TOKEN": token},
	}
	var result sandbox
	if err := c.call(ctx, "", req, &result); err != nil {
		return err
	}
	if !sandboxID.MatchString(result.ID) || result.Metadata[ownerKey] != cfg.pool || result.Metadata[runnerKey] != id || !result.ExpiresAt.After(now) || (result.Status.State != "Pending" && result.Status.State != "Running") {
		return errors.New("OpenSandbox invalid creation receipt, awaiting inventory")
	}
	return nil
}

func (c *Controller) renew(ctx context.Context, s sandbox, now time.Time) error {
	target := now.UTC().Add(c.cfg.ttl).Truncate(time.Second)
	var result struct{ ExpiresAt time.Time }
	if err := c.call(ctx, "/"+s.ID+"/renew-expiration", map[string]time.Time{"expiresAt": target}, &result); err != nil {
		return err
	}
	if result.ExpiresAt.Before(target) {
		return errors.New("OpenSandbox renewal did not extend lease")
	}
	return nil
}
