package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"agentflow/internal/domain"
	"agentflow/internal/preview"

	"github.com/gorilla/websocket"
)

// Client talks to the AgentFlow control plane over outbound HTTPS. It never
// opens a listener; the runner is unreachable from the network by design.

var ErrUnauthorized = errors.New("runner session rejected by server")
var ErrTaskLeaseLost = errors.New("task lease lost")

type Client struct {
	base    string
	http    *http.Client
	mu      sync.RWMutex
	session string
}

func NewClient(serverURL string) *Client {
	return &Client{
		base: strings.TrimRight(strings.TrimSpace(serverURL), "/"),
		http: &http.Client{Timeout: 60 * time.Second},
	}
}

func (c *Client) SetSession(token string) {
	c.mu.Lock()
	c.session = token
	c.mu.Unlock()
}

func (c *Client) sessionToken() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.session
}

// ---------- request plumbing ----------

const runnerTaskClaimPath = "/runners/tasks/claim"

func (c *Client) do(ctx context.Context, method, path string, body any, out any) error {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, reader)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if path == runnerTaskClaimPath {
		req.Header.Set(domain.RunnerPrivilegedSandboxHeader, "1")
	}
	if session := c.sessionToken(); session != "" {
		req.Header.Set("Authorization", "Bearer "+session)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		return ErrUnauthorized
	}
	if resp.StatusCode == http.StatusNoContent {
		return nil
	}
	responseLimit := int64(8 << 20)
	if path == runnerTaskClaimPath {
		responseLimit += domain.RunnerSSHKnownHostsWireLimit + domain.RunnerTaskAssetWireLimit
	}
	payload, _ := io.ReadAll(io.LimitReader(resp.Body, responseLimit))
	if resp.StatusCode >= 400 {
		return runnerResponseError(method, path, resp.StatusCode, payload)
	}
	if out != nil && len(payload) > 0 {
		if err := json.Unmarshal(payload, out); err != nil {
			return fmt.Errorf("decode %s %s response: %w", method, path, err)
		}
	}
	return nil
}

type runnerHTTPError struct {
	status int
	detail string
}

func (e *runnerHTTPError) Error() string { return e.detail }

func runnerResponseError(method, path string, status int, payload []byte) error {
	if status == http.StatusUnauthorized {
		return ErrUnauthorized
	}
	var detail struct {
		Error string `json:"error"`
	}
	if status == http.StatusConflict && json.Unmarshal(payload, &detail) == nil && detail.Error == ErrTaskLeaseLost.Error() {
		return ErrTaskLeaseLost
	}
	return &runnerHTTPError{status: status, detail: fmt.Sprintf("%s %s (HTTP %d): %s", method, path, status, strings.TrimSpace(string(payload)))}
}

// ---------- endpoints ----------

type RegisterRequest struct {
	RunnerID               string                 `json:"runnerId,omitempty"`
	Name                   string                 `json:"name"`
	OS                     string                 `json:"os"`
	Arch                   string                 `json:"arch"`
	Version                string                 `json:"version"`
	Labels                 []string               `json:"labels,omitempty"`
	MaxConcurrency         int                    `json:"maxConcurrency"`
	Runtimes               []domain.RunnerRuntime `json:"runtimes,omitempty"`
	NativeSandboxAvailable bool                   `json:"nativeSandboxAvailable"`
}

type RegisterResponse struct {
	RunnerID          string    `json:"runnerId"`
	SessionToken      string    `json:"sessionToken"`
	RunLimit          *int      `json:"runLimit,omitempty"`
	ExpiresAt         time.Time `json:"expiresAt"`
	HeartbeatInterval int       `json:"heartbeatInterval"`
	LeaseTTL          int       `json:"leaseTTL"`
}

func (c *Client) Register(ctx context.Context, bootstrapToken string, req RegisterRequest) (*RegisterResponse, error) {
	var out RegisterResponse
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/runners/register", nil)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	request.Body = io.NopCloser(bytes.NewReader(raw))
	request.ContentLength = int64(len(raw))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Bootstrap-Token", bootstrapToken)
	resp, err := c.http.Do(request)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	payload, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		// Registration can fail at a reverse proxy. Keep the status for
		// startup retry decisions without logging an arbitrary response body.
		detail := fmt.Sprintf("runner registration failed (HTTP %d)", resp.StatusCode)
		switch resp.StatusCode {
		case http.StatusUnauthorized:
			detail += ": check the bootstrap token or rebind with a fresh runner binding code"
		case http.StatusForbidden:
			detail += ": check runner registration permissions before rebinding"
		}
		return nil, &runnerHTTPError{status: resp.StatusCode, detail: detail}
	}
	if err := json.Unmarshal(payload, &out); err != nil {
		return nil, fmt.Errorf("decode register response: %w", err)
	}
	return &out, nil
}

type HeartbeatRequest = domain.RunnerHeartbeat

type HeartbeatResponse struct {
	DiscardCheckpoints []string  `json:"discardCheckpoints,omitempty"`
	ExpiresAt          time.Time `json:"expiresAt"`
	RunLimit           *int      `json:"runLimit,omitempty"`
}

func (c *Client) Heartbeat(ctx context.Context, req HeartbeatRequest) (*HeartbeatResponse, error) {
	var out *HeartbeatResponse
	if err := c.do(ctx, http.MethodPost, "/runners/heartbeat", req, &out); err != nil {
		return nil, err
	}
	// An empty or null body cannot confirm that the server uses the old
	// protocol. A legacy heartbeat still returns a JSON object.
	if out == nil {
		return nil, errors.New("empty runner heartbeat response")
	}
	return out, nil
}

func (c *Client) privilegedSandboxSetting(ctx context.Context) (bool, error) {
	var setting struct {
		Allowed bool `json:"allowed"`
	}
	err := c.do(ctx, http.MethodGet, "/runners/privileged-sandbox", nil, &setting)
	return setting.Allowed, err
}

// Deregister permanently removes this machine from the platform. It is used
// by explicit uninstall, not by an ordinary daemon stop or service restart.
func (c *Client) Deregister(ctx context.Context) error {
	return c.do(ctx, http.MethodPost, "/runners/deregister", map[string]any{}, nil)
}

// Disconnect marks the machine offline but preserves its registration. It is
// used for ordinary daemon shutdown; uninstall uses Deregister instead.
func (c *Client) Disconnect(ctx context.Context) error {
	return c.do(ctx, http.MethodPost, "/runners/disconnect", map[string]any{}, nil)
}

type ClaimRequest struct {
	AvailableRuntimes           []string `json:"availableRuntimes"`
	Capacity                    int      `json:"capacity"`
	Preflight                   bool     `json:"preflight,omitempty"`
	NoWait                      bool     `json:"noWait,omitempty"`
	SupportsGitSSHKnownHosts    bool     `json:"supportsGitSshKnownHosts,omitempty"`
	SupportsDockerSandboxLimits bool     `json:"supportsDockerSandboxLimits,omitempty"`
}

// WaitForTask long-polls without leasing work. Older servers ignore preflight
// and return a leased task, which the daemon can still execute.
func (c *Client) WaitForTask(ctx context.Context, req ClaimRequest) (bool, *domain.RunnerTask, error) {
	req.Preflight = true
	req.SupportsGitSSHKnownHosts = true
	req.SupportsDockerSandboxLimits = true
	var out struct {
		TaskAvailable bool              `json:"taskAvailable"`
		Task          domain.RunnerTask `json:"task"`
	}
	if err := c.do(ctx, http.MethodPost, runnerTaskClaimPath, req, &out); err != nil {
		return false, nil, err
	}
	if out.Task.ID != "" {
		return true, &out.Task, nil
	}
	return out.TaskAvailable, nil, nil
}

// Claim long-polls the server. A 204 response means "no task right now" and
// is reported as (nil, false, nil); the caller simply polls again. The
// context deadline must exceed the server long-poll timeout.
func (c *Client) Claim(ctx context.Context, req ClaimRequest) (*domain.RunnerTask, bool, error) {
	req.SupportsGitSSHKnownHosts = true
	req.SupportsDockerSandboxLimits = true
	var out struct {
		Task domain.RunnerTask `json:"task"`
	}
	if err := c.do(ctx, http.MethodPost, runnerTaskClaimPath, req, &out); err != nil {
		return nil, false, err
	}
	if out.Task.ID == "" {
		return nil, false, nil
	}
	return &out.Task, true, nil
}

func (c *Client) StartTask(ctx context.Context, taskID string) error {
	// Start is idempotent for the lease owner. The server checks cancellation
	// on every call. A rejected lease or session must stop retries immediately.
	return retryTaskTransfer(ctx, func() error {
		return c.do(ctx, http.MethodPost, "/runners/tasks/"+taskID+"/start", map[string]any{}, nil)
	})
}

type RenewResponse struct {
	LeaseUntil   time.Time `json:"leaseUntil"`
	DesiredState string    `json:"desiredState"`
}

func (c *Client) RenewLease(ctx context.Context, taskID string) (*RenewResponse, error) {
	var out RenewResponse
	if err := c.do(ctx, http.MethodPost, "/runners/tasks/"+taskID+"/lease/renew", map[string]any{}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) TaskControl(ctx context.Context, taskID string) (*RenewResponse, error) {
	var out RenewResponse
	if err := c.do(ctx, http.MethodGet, "/runners/tasks/"+taskID+"/control", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// OpenControl opens the runner's single server-push control channel. All
// task/event data remains on the durable HTTP API; this socket carries only
// low-latency signals whose state is also persisted in the task table.
func (c *Client) OpenControl(ctx context.Context) (*websocket.Conn, error) {
	return c.openControl(ctx, "")
}

func (c *Client) openControl(ctx context.Context, previewConnection string) (*websocket.Conn, error) {
	header := http.Header{}
	header.Set(domain.RunnerSSHHostKeyProbeHeader, "1")
	header.Set(domain.RunnerDockerSandboxLimitsHeader, "1")
	header.Set(domain.RunnerPrivilegedSandboxHeader, "1")
	if previewConnection != "" {
		header.Set("Sec-WebSocket-Protocol", preview.RunnerTunnelProtocol)
		header.Set(preview.RunnerTunnelConnection, previewConnection)
	}
	return c.openSocket(ctx, "/runners/connect", header)
}

func (c *Client) openSocket(ctx context.Context, resource string, header http.Header) (*websocket.Conn, error) {
	u, err := url.Parse(c.base)
	if err != nil {
		return nil, err
	}
	switch u.Scheme {
	case "http":
		u.Scheme = "ws"
	case "https":
		u.Scheme = "wss"
	default:
		return nil, fmt.Errorf("unsupported runner server scheme %q", u.Scheme)
	}
	u.Path = strings.TrimRight(u.Path, "/") + resource
	if session := c.sessionToken(); session != "" {
		header.Set("Authorization", "Bearer "+session)
	}
	conn, resp, err := websocket.DefaultDialer.DialContext(ctx, u.String(), header)
	if err != nil {
		if resp != nil {
			defer resp.Body.Close()
			if resp.StatusCode == http.StatusUnauthorized {
				return nil, ErrUnauthorized
			}
			payload, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
			return nil, fmt.Errorf("runner websocket handshake (%s): %s", resp.Status, strings.TrimSpace(string(payload)))
		}
		return nil, err
	}
	return conn, nil
}

func (c *Client) SendEvents(ctx context.Context, taskID string, events []domain.RunnerTaskEvent) error {
	const envelopeBytes = len(`{"events":[]}`)
	path := "/runners/tasks/" + taskID + "/events"
	batch := make([]json.RawMessage, 0, min(len(events), domain.RunnerTaskEventBatchLimit))
	used := envelopeBytes
	flush := func() error {
		err := c.do(ctx, http.MethodPost, path, map[string]any{"events": batch}, nil)
		batch = batch[:0]
		used = envelopeBytes
		return err
	}
	for _, event := range events {
		raw, err := json.Marshal(event)
		if err != nil {
			return err
		}
		// Include space for a separator, using the encoded size so
		// control characters and HTML escaping can't exceed the budget.
		size := len(raw) + 1
		if envelopeBytes+size > domain.RunnerTaskEventBodyLimit {
			raw, err = marshalTruncatedRunnerEvent(event)
			if err != nil {
				return err
			}
			size = len(raw) + 1
		}
		if len(batch) == domain.RunnerTaskEventBatchLimit || used+size > domain.RunnerTaskEventBodyLimit {
			if err := flush(); err != nil {
				return err
			}
		}
		batch = append(batch, raw)
		used += size
	}
	if len(batch) == 0 {
		return nil
	}
	return flush()
}

type CompleteRequest struct {
	Status    string                    `json:"status"`
	ExitCode  *int                      `json:"exitCode"`
	Result    string                    `json:"result"`
	Error     string                    `json:"error"`
	Artifacts map[string]string         `json:"artifacts,omitempty"`
	Outputs   *domain.RunnerTaskOutputs `json:"outputs,omitempty"`
}

func (c *Client) Complete(ctx context.Context, taskID string, req CompleteRequest) error {
	return c.do(ctx, http.MethodPost, "/runners/tasks/"+taskID+"/complete", req, nil)
}

func (c *Client) UploadPreview(ctx context.Context, previewID, token string, body io.Reader) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, c.base+"/runners/previews/"+previewID+"/content", body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("X-Preview-Upload-Token", token)
	if session := c.sessionToken(); session != "" {
		req.Header.Set("Authorization", "Bearer "+session)
	}
	httpClient := &http.Client{Timeout: 15 * time.Minute}
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	payload, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode >= 400 {
		return fmt.Errorf("upload preview: %s", strings.TrimSpace(string(payload)))
	}
	return nil
}

func (c *Client) CompletePreview(ctx context.Context, previewID string) error {
	return c.do(ctx, http.MethodPost, "/runners/previews/"+previewID+"/complete", map[string]any{}, nil)
}

// An oversized record must not permanently block the batcher's retry queue.
// Keep one bounded record with the original sequence for task/sequence deduplication.
func marshalTruncatedRunnerEvent(event domain.RunnerTaskEvent) ([]byte, error) {
	data := truncateRunnerOutput(event.Data)
	if event.Type == "observation" {
		// Data is a nested TelemetryEvent, not plain log text. Slicing its JSON
		// would make the engine silently discard the observation. Replace it
		// with an explicit warning that the ordinary observation consumer accepts.
		observation := domain.TelemetryEvent{
			Timestamp: event.Ts, Category: "process", Name: "process.output_truncated",
			Phase: "progress", Level: "warning", Message: data,
			Source: domain.TelemetrySource{Layer: "executor", Adapter: "runner-v1"},
		}
		raw, err := json.Marshal(observation)
		if err != nil {
			return nil, err
		}
		data = string(raw)
	} else if len(event.Type) > 256 {
		// Real producers use fixed event kinds. Keep even malformed metadata
		// from turning a record into an upload that can never succeed.
		event.Type = "system"
	}
	event.Data = data
	return json.Marshal(event)
}

func truncateRunnerOutput(data string) string {
	// This budget leaves ample room for both JSON escaping layers used by
	// observations, even if every retained byte needs an escape sequence.
	const retainedBytes = 64 << 10
	const marker = "\n[runner output truncated]\n"
	if len(data) <= retainedBytes {
		return data + marker
	}
	head := retainedBytes / 2
	tail := len(data) - retainedBytes/2
	for head > 0 && !utf8.RuneStart(data[head]) {
		head--
	}
	for tail < len(data) && !utf8.RuneStart(data[tail]) {
		tail++
	}
	return data[:head] + marker + data[tail:]
}
