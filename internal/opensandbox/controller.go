package opensandbox

import (
	"cmp"
	"context"
	"crypto/tls"
	"errors"
	"log"
	"net/http"
	"slices"
	"time"
)

type Registry interface {
	WithRunnerPoolLock(context.Context, string, func() error) error
	OnlinePoolIDs(context.Context, []string) (map[string]bool, error)
	PoolTaskLoads(context.Context, []string) (map[string]int64, error)
}

type Controller struct {
	cfg        *Config
	db         Registry
	http       *http.Client
	nextCreate time.Time
}

func New(cfg *Config, db Registry) *Controller {
	client := &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if cfg != nil && cfg.roots != nil {
		tr := &http.Transport{Proxy: http.ProxyFromEnvironment, IdleConnTimeout: 60 * time.Second}
		if base, ok := http.DefaultTransport.(*http.Transport); ok {
			tr = base.Clone()
		}
		tr.TLSClientConfig = &tls.Config{RootCAs: cfg.roots, MinVersion: tls.VersionTLS12}
		client.Transport = tr
	}
	return &Controller{cfg: cfg, db: db, http: client}
}

func (c *Controller) Run(ctx context.Context) {
	if c.cfg.attachOnly {
		log.Printf("OpenSandbox pool=%s external attachments only", c.cfg.pool)
		return
	}
	log.Printf("OpenSandbox pool=%s size=%d ceiling=%d ttl=%s", c.cfg.pool, c.cfg.size, max(c.cfg.size, c.cfg.maxSize), c.cfg.ttl)
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		round, cancel := context.WithTimeout(ctx, 25*time.Second)
		err := c.Reconcile(round)
		cancel()
		if err != nil && ctx.Err() == nil {
			log.Printf("OpenSandbox pool=%s: %v", c.cfg.pool, err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// target keeps a single spare for new assignments once a managed pool is
// saturated. Count occupied Runners once, regardless of their queue lengths.
// Pinned tasks stay on their original machine. Draining (SIZE=0) wins over
// the ceiling and never provisions capacity, even with outstanding work.
func (c *Config) target(live []sandbox, online map[string]bool, loads map[string]int64) int {
	if c.size == 0 || c.maxSize <= c.size {
		return c.size
	}
	busy := 0
	for _, s := range live {
		id := s.Metadata[runnerKey]
		if s.Status.State == "Running" && online[id] && loads[id] > 0 {
			busy++
		}
	}
	return min(c.maxSize, max(c.size, busy+1))
}

// Reconcile is invoked serially. Observe before issuing a POST, including
// after ambiguous HTTP failures. Deletion is exclusively by provider TTL.
func (c *Controller) Reconcile(ctx context.Context) error {
	if c.cfg.attachOnly {
		return nil
	}
	return c.db.WithRunnerPoolLock(ctx, c.cfg.pool, func() error {
		boxes, err := c.list(ctx)
		if err != nil {
			return err
		}
		var ids []string
		live := boxes[:0]
		active := map[string]bool{}
		for _, s := range boxes {
			switch s.Status.State {
			case "Terminated", "Failed":
				continue
			case "Running", "Pending", "Pausing", "Paused", "Resuming", "Stopping":
			default:
				return errors.New("OpenSandbox unknown lifecycle state")
			}
			if s.ExpiresAt.IsZero() {
				return errors.New("OpenSandbox pool requires expiring sandboxes")
			}
			if active[s.Metadata[runnerKey]] {
				return errors.New("OpenSandbox duplicate live Runner ID")
			}
			active[s.Metadata[runnerKey]] = true
			live = append(live, s)
			ids = append(ids, s.Metadata[runnerKey])
		}
		online, err := c.db.OnlinePoolIDs(ctx, ids)
		if err != nil {
			return err
		}
		loads, err := c.db.PoolTaskLoads(ctx, ids)
		if err != nil {
			return err
		}
		target := c.cfg.target(live, online, loads)
		// Stable selection avoids rotating replicas on every reordered list.
		slices.SortFunc(live, func(a, b sandbox) int {
			// Busy machines already consume target capacity. Count them first
			// so an earlier idle ID cannot defeat scale-down.
			busyA, busyB := loads[a.Metadata[runnerKey]] > 0, loads[b.Metadata[runnerKey]] > 0
			if busyA != busyB {
				if busyA {
					return -1
				}
				return 1
			}
			return cmp.Compare(a.ID, b.ID)
		})
		now := time.Now().UTC()
		var problems []error
		kept := 0
		for _, s := range live {
			id := s.Metadata[runnerKey]
			// Missing means there is no resumable session. An orphaned queue
			// cannot keep a dead pod alive forever. A recent disconnect with
			// a valid session can still be resumed.
			if _, registered := online[id]; !registered && loads[id] > 0 {
				log.Printf("OpenSandbox pool=%s runner=%s session expired with outstanding work", c.cfg.pool, id)
				continue
			}
			if s.Status.State != "Running" || !online[id] {
				if s.Status.State == "Running" && loads[id] == 0 {
					log.Printf("OpenSandbox pool=%s runner=%s has no heartbeat, expires=%v", c.cfg.pool, id, s.ExpiresAt)
				}
				if s.Status.State != "Running" || loads[id] == 0 {
					continue
				}
			}
			// Never withdraw a lease from a Runner with a backlog or active task.
			kept++
			if kept > target && loads[id] == 0 {
				continue
			}
			if s.ExpiresAt.Sub(now) <= c.cfg.ttl/2 {
				if err := c.renew(ctx, s, now); err != nil {
					problems = append(problems, err)
				}
			}
		}
		if len(problems) > 0 {
			return errors.Join(problems...)
		}
		if len(live) >= target || now.Before(c.nextCreate) {
			return nil
		}
		// At most one new Pod per pass, even on repeated provision failures.
		c.nextCreate = now.Add(time.Minute)
		if err := c.create(ctx, now); err != nil {
			return err
		}
		c.nextCreate = now.Add(30 * time.Second)
		return nil
	})
}
