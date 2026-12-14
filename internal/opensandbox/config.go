// Package opensandbox manages a pool of ordinary LoopForge Runners via the
// OpenSandbox Lifecycle API. Only its server needs Kubernetes credentials.
package opensandbox

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"io"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const TicketPrefix = "osb1."
const startup = 10 * time.Minute

var poolName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,38}[a-z0-9]$`)
var runnerID = regexp.MustCompile(`^runner-osb-[a-f0-9]{32}$`)
var sandboxID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,127}$`)

type Config struct {
	procMode                                               string
	roots                                                  *x509.CertPool
	attached                                               map[string]string
	projects                                               []string
	attachOnly                                             bool
	endpoint, key, pool, server, label, image, cpu, memory string
	size, maxSize                                          int
	ttl                                                    time.Duration
}

func get(name string) string { return strings.TrimSpace(os.Getenv("AGENTFLOW_OPENSANDBOX_" + name)) }
func validURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.RawQuery == "" && u.Fragment == "" && !u.ForceQuery
}

// FromEnv returns nil when disabled. An explicit size of zero drains the pool.
func FromEnv() (*Config, error) {
	if get("ENDPOINT") == "" {
		if get("ATTACHED_IDS") != "" {
			return nil, errors.New("OpenSandbox ATTACHED_IDS requires ENDPOINT")
		}
		return nil, nil
	}
	c := &Config{endpoint: strings.TrimRight(get("ENDPOINT"), "/"), server: strings.TrimRight(get("RUNNER_SERVER"), "/"), key: get("API_KEY"), pool: get("POOL"), image: get("IMAGE"), cpu: get("CPU"), memory: get("MEMORY"), label: strings.TrimSpace(os.Getenv("AGENTFLOW_CLOUD_RUNNER_LABEL")), ttl: time.Hour}
	c.procMode = get("BWRAP_PROC")
	if c.procMode == "" {
		c.procMode = "private"
	}
	if c.procMode != "empty" && c.procMode != "private" {
		return nil, errors.New("OpenSandbox BWRAP_PROC must be private or empty")
	}
	if !validURL(c.endpoint) || !validURL(c.server) {
		return nil, errors.New("OpenSandbox ENDPOINT and RUNNER_SERVER require HTTPS base URLs without credentials, queries or fragments")
	}
	// Private endpoints may use their own trust root. Scope it to this
	// transport; do not change process-wide roots or disable host checks.
	if file := get("CA_FILE"); file != "" {
		f, err := os.Open(file)
		if err != nil {
			return nil, errors.New("OpenSandbox cannot read CA_FILE")
		}
		defer f.Close()
		pem, err := io.ReadAll(io.LimitReader(f, 1<<20+1))
		c.roots = x509.NewCertPool()
		if err != nil || len(pem) > 1<<20 || !c.roots.AppendCertsFromPEM(pem) {
			return nil, errors.New("OpenSandbox CA_FILE must be a PEM certificate bundle up to 1 MiB")
		}
	}
	if !poolName.MatchString(c.pool) || len(c.key) < 32 || strings.ContainsAny(c.key, "\r\n") || (c.image == "" && get("ATTACHED_IDS") == "") || strings.ContainsAny(c.image, "\t\r\n ") {
		return nil, errors.New("OpenSandbox requires POOL (2-40 lowercase DNS characters), API_KEY (at least 32 bytes) and IMAGE or ATTACHED_IDS")
	}
	if c.label == "" || strings.ContainsAny(c.label, ",\r\n") || strings.Trim(os.Getenv("AGENTFLOW_CLOUD_RUNNER_PROJECTS"), ", \t\r\n") == "" || !strings.EqualFold(strings.TrimSpace(os.Getenv("AGENTFLOW_LOCAL_EXECUTION")), "false") {
		return nil, errors.New("OpenSandbox requires AGENTFLOW_CLOUD_RUNNER_LABEL, AGENTFLOW_CLOUD_RUNNER_PROJECTS and AGENTFLOW_LOCAL_EXECUTION=false")
	}
	for _, id := range strings.Split(os.Getenv("AGENTFLOW_CLOUD_RUNNER_PROJECTS"), ",") {
		if strings.TrimSpace(id) == "*" {
			return nil, errors.New("OpenSandbox requires explicit project IDs, not a wildcard")
		}
	}
	if err := c.configureAttachments(get("ATTACHED_IDS"), os.Getenv("AGENTFLOW_CLOUD_RUNNER_PROJECTS")); err != nil {
		return nil, err
	}
	if len(c.attached) > 0 && c.image == "" {
		if (get("SIZE") != "" && get("SIZE") != "0") || get("MAX_SIZE") != "" {
			return nil, errors.New("OpenSandbox requires IMAGE for a managed pool")
		}
		c.attachOnly = true
		return c, nil
	}
	var err error
	if c.size, err = strconv.Atoi(get("SIZE")); err != nil || c.size < 0 || c.size > 32 {
		return nil, errors.New("OpenSandbox SIZE must be 0..32")
	}
	if v := get("MAX_SIZE"); v != "" {
		if c.maxSize, err = strconv.Atoi(v); err != nil || c.maxSize < c.size || c.maxSize > 32 || c.maxSize < 0 {
			return nil, errors.New("OpenSandbox MAX_SIZE must be between SIZE and 32")
		}
	}
	if v := get("TTL"); v != "" {
		if c.ttl, err = time.ParseDuration(v); err != nil || c.ttl < 20*time.Minute || c.ttl > 24*time.Hour {
			return nil, errors.New("OpenSandbox TTL must be 20m..24h")
		}
	}
	if c.cpu == "" {
		c.cpu = "1"
	}
	if c.memory == "" {
		c.memory = "2Gi"
	}
	if !regexp.MustCompile(`^[1-9][0-9]*m?$`).MatchString(c.cpu) || !regexp.MustCompile(`^[1-9][0-9]*(Mi|Gi)$`).MatchString(c.memory) {
		return nil, errors.New("OpenSandbox CPU and MEMORY should use e.g. 1000m and 2Gi")
	}
	return c, nil
}

func (c *Config) ticket(id string, expires int64) string {
	msg := TicketPrefix + id + "." + strconv.FormatInt(expires, 10)
	mac := hmac.New(sha256.New, []byte(c.key))
	mac.Write([]byte("loopforge-runner-v1\x00" + c.pool + "\x00" + c.label + "\x00" + c.server + "\x00" + msg))
	return msg + "." + hex.EncodeToString(mac.Sum(nil))
}

func (c *Config) issue(now time.Time) (string, string) {
	var b [16]byte
	rand.Read(b[:])
	id := "runner-osb-" + hex.EncodeToString(b[:])
	return id, c.ticket(id, now.Add(startup).Unix())
}

// Verify binds the ID and pool label on the server. The registration handler
// must INSERT only: replays must never renew an existing session.
func (c *Config) Verify(token string, now time.Time) (string, string, bool) {
	if c == nil || len(token) > 160 {
		return "", "", false
	}
	fields := strings.Split(token, ".")
	if len(fields) != 4 || !((!c.attachOnly && runnerID.MatchString(fields[1])) || c.AttachmentAllowed(fields[1])) {
		return "", "", false
	}
	until, err := strconv.ParseInt(fields[2], 10, 64)
	if err != nil || until <= now.Unix() || !hmac.Equal([]byte(c.ticket(fields[1], until)), []byte(token)) {
		return "", "", false
	}
	return fields[1], c.label, true
}
