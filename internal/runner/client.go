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
	RunnerID               string                     `json:"runnerId,omitempty"`
	Name                   string                     `json:"name"`
	OS                     string                     `json:"os"`
	Arch                   string                     `json:"arch"`
	Version                string                     `json:"version"`
	Labels                 []string                   `json:"labels,omitempty"`
	MaxConcurrency         int                        `json:"maxConcurrency"`
	Runtimes               []domain.RunnerRuntime     `json:"runtimes,omitempty"`
	NativeSandboxAvailable bool                       `json:"nativeSandboxAvailable"`
	Microsandbox           *domain.MicrosandboxReport `json:"microsandbox,omitempty"`
}

type RegisterResponse struct {
	RunnerID          string    `json:"runnerId"`
	SessionToken      string    `json:"sessionToken"`
	RunLimit          *int      `json:"runLimit,omitempty"`
	ExpiresAt         time.Time `json:"expiresAt"`
	HeartbeatInterval int       `json:"heartbeatInterval"`
	LeaseTTL          int       `json:"leaseTTL"`
	OnlineSeq         int64     `json:"onlineSeq"`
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
	OnlineSeq          int64     `json:"onlineSeq"`
}

// ReportMicrosandbox sends a partial Microsandbox readiness or version report
// using session Bearer auth. Errors carry only status/category, never command output.
func (c *Client) ReportMicrosandbox(ctx context.Context, token string, report domain.MicrosandboxReport) error {
	ctx, cancel := context.WithTimeout(ctx, microsandboxReportTimeout)
	defer cancel()
	raw, err := json.Marshal(report)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/runners/microsandbox/report", bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if token == "" {
		token = c.sessionToken()
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode == http.StatusUnauthorized {
		return ErrUnauthorized
	}
	if resp.StatusCode != http.StatusOK {
		return &runnerHTTPError{status: resp.StatusCode, detail: fmt.Sprintf("microsandbox report failed (HTTP %d)", resp.StatusCode)}
	}
	return nil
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
	return c.do(ctx, http.MethodPost, "/runners/tasks/"+taskID+"/events", map[string]any{"events": events}, nil)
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
