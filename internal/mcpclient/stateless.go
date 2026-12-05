package mcpclient

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
)

const ModernProtocolVersion = "2026-07-28"

type InitializeResult struct {
	ProtocolMode      string                     `json:"protocolMode,omitempty"`
	DiscoveryMethod   string                     `json:"discoveryMethod,omitempty"`
	SupportedVersions []string                   `json:"supportedVersions,omitempty"`
	Instructions      string                     `json:"instructions,omitempty"`
	ProtocolVersion   string                     `json:"protocolVersion"`
	Capabilities      map[string]json.RawMessage `json:"capabilities"`
	ServerInfo        struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	} `json:"serverInfo"`
}

// Error describes a discovery or stateless protocol failure. The existing
// HTTPError/RPCError remain available via errors.As for OAuth and diagnostics.
type Error struct {
	Stage      string
	Code       string
	HTTPStatus int
	RPCCode    int
	Message    string
	Retryable  bool
	cause      error
	data       json.RawMessage
}

func (e *Error) Error() string { return e.Stage + ": " + e.Message }
func (e *Error) Unwrap() error { return e.cause }
func (e *Error) As(target any) bool {
	switch t := target.(type) {
	case **RPCError:
		if e.RPCCode != 0 {
			*t = &RPCError{Code: e.RPCCode, Message: e.Message, Label: e.Stage}
			return true
		}
	}
	return false
}

type wireResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *struct {
		Code    int             `json:"code"`
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data,omitempty"`
	} `json:"error,omitempty"`
}

func normalizedContext(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	return ctx
}
func supportedVersion(version string) bool {
	switch version {
	case "2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05":
		return true
	}
	return false
}
func (c *Client) Info() InitializeResult {
	c.mu.Lock()
	defer c.mu.Unlock()
	raw, _ := json.Marshal(c.info)
	var info InitializeResult
	_ = json.Unmarshal(raw, &info)
	return info
}

// Initialize remains a compatibility wrapper; stateless peers never receive
// an initialize message on the wire.
func (c *Client) Initialize(ctx context.Context) (InitializeResult, error) { return c.Connect(ctx) }

// Request returns the unmodified JSON-RPC result. Read-only protocol methods
// recover once after an expired session; writes and ambiguous failures never replay.
func (c *Client) Request(ctx context.Context, method string, params any) (json.RawMessage, error) {
	ctx, done := c.operationContext(normalizedContext(ctx))
	defer done()
	if _, err := c.Connect(ctx); err != nil {
		return nil, err
	}
	if method == "initialize" {
		return json.Marshal(c.Info())
	}
	if method == "notifications/initialized" {
		return nil, nil
	}
	return c.request(ctx, method, params, readOnlyMethod(method))
}

// RequestReadOnly permits one session recovery for a call the gateway has
// classified as read-only. Unknown and write calls are never replayed.
func (c *Client) RequestReadOnly(ctx context.Context, method string, params any) (json.RawMessage, error) {
	ctx, done := c.operationContext(normalizedContext(ctx))
	defer done()
	if _, err := c.Connect(ctx); err != nil {
		return nil, err
	}
	return c.request(ctx, method, params, true)
}
func readOnlyMethod(method string) bool {
	switch method {
	case "tools/list", "resources/list", "resources/templates/list", "resources/read", "prompts/list", "prompts/get", "ping":
		return true
	}
	return false
}
func (c *Client) request(ctx context.Context, method string, params any, recoverSession bool) (json.RawMessage, error) {
	if c.Info().ProtocolMode != "stateless" {
		return c.callRPCWithRecovery(ctx, method, params, method, recoverSession)
	}

	if c.Info().ProtocolMode == "stateless" {
		if method == "ping" || strings.HasPrefix(method, "notifications/") {
			return nil, &Error{Stage: method, Code: "unsupported_method", Message: "此 MCP 协议版本不支持该方法"}
		}
		if method == "tools/call" {
			schema, err := c.ensureToolSchema(ctx, params, false)
			if err != nil {
				return nil, err
			}
			ctx = context.WithValue(ctx, toolSchemaContextKey{}, schema)
		}
	}
	raw, _, err := c.exchange(ctx, method, params, strings.HasPrefix(method, "notifications/"))
	var failure *Error
	// A header mismatch is an explicit protocol rejection, but only callers
	// already classified read-only may refresh and retry the tool once.
	if method == "tools/call" && recoverSession && errors.As(err, &failure) && failure.Code == "header_mismatch" && (failure.HTTPStatus == 0 || failure.HTTPStatus == http.StatusBadRequest) && c.Info().ProtocolMode == "stateless" && ctx.Err() == nil {
		schema, refreshErr := c.ensureToolSchema(ctx, params, true)
		if refreshErr != nil {
			return nil, refreshErr
		}
		ctx = context.WithValue(ctx, toolSchemaContextKey{}, schema)
		raw, _, err = c.exchange(ctx, method, params, false)
	}
	return raw, err
}

func (c *Client) exchange(ctx context.Context, method string, params any, notification bool) (json.RawMessage, string, error) {
	c.mu.Lock()
	if !c.operationValidLocked(ctx) {
		c.mu.Unlock()
		return nil, "", context.Canceled
	}
	if !notification {
		c.nextID++
	}
	id := c.nextID
	headers := cloneHeaders(c.hdrs)

	httpClient, lifetime := c.http, c.lifetime
	c.mu.Unlock()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(lifetime, cancel)
	defer stop()
	if lifetime.Err() != nil {
		cancel()
	}
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	version := ModernProtocolVersion
	params, protocolHeaders, err := c.modernRequest(ctx, method, params, version)
	if err != nil {
		return nil, "", err
	}
	request := rpcRequest{JSONRPC: "2.0", ID: id, Method: method, Params: params}
	body, err := json.Marshal(request)
	if err != nil {
		return nil, "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(body))
	if err != nil {
		return nil, "", &Error{Stage: method, Code: "invalid_url", Message: "MCP 服务地址无效"}
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	// Connection state is owned by this client, not user-configurable headers.
	req.Header.Del("Mcp-Session-Id")
	req.Header.Del("MCP-Protocol-Version")
	for key := range req.Header {
		if strings.EqualFold(key, "Mcp-Method") || strings.EqualFold(key, "Mcp-Name") || strings.HasPrefix(strings.ToLower(key), "mcp-param-") {
			req.Header.Del(key)
		}
	}
	for key, values := range protocolHeaders {
		req.Header[key] = values
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		code, message := "connection_failed", "MCP 服务网络连接失败，请检查网络与服务状态"
		if ctx.Err() != nil {
			code = "cancelled"
			message = "MCP 请求已取消或超时"
		} else {
			var netErr interface{ Timeout() bool }
			if errors.As(err, &netErr) && netErr.Timeout() {
				code = "timeout"
				message = "MCP 服务请求超时"
			}
		}
		return nil, "", &Error{Stage: method, Code: code, Message: message, Retryable: true, cause: err}
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
		code := "upstream_http"
		switch resp.StatusCode {
		case 401, 403:
			code = "authentication_failed"
		}
		httpFailure := &HTTPError{StatusCode: resp.StatusCode, WWWAuthenticate: resp.Header.Get("WWW-Authenticate"), RetryAfter: resp.Header.Get("Retry-After"), Body: c.Redact(string(raw))}
		failure := &Error{cause: httpFailure, Stage: method, Code: code, HTTPStatus: resp.StatusCode, Message: fmt.Sprintf("MCP 服务返回 HTTP %d", resp.StatusCode), Retryable: resp.StatusCode == 429 || resp.StatusCode >= 500}
		var reply wireResponse
		if len(raw) <= maxResponseBytes && json.Unmarshal(raw, &reply) == nil && reply.JSONRPC == "2.0" && reply.Error != nil && reply.Result == nil {
			if string(reply.ID) != fmt.Sprint(id) && string(reply.ID) != "null" {
				return nil, "", &Error{Stage: method, Code: "invalid_response", HTTPStatus: resp.StatusCode, Message: "MCP 错误响应的请求 ID 不匹配"}
			}
			failure.RPCCode = reply.Error.Code
			failure.data = append(json.RawMessage(nil), reply.Error.Data...)
			if code == "upstream_http" {
				failure.Code = protocolErrorCode(reply.Error.Code)
			}
			failure.Message += "：" + c.Redact(reply.Error.Message)
		} else if len(raw) <= 8192 {
			failure.Message += "：" + c.Redact(strings.TrimSpace(string(raw)))
		}
		return nil, "", failure
	}
	if notification {
		if resp.StatusCode != http.StatusAccepted {
			return nil, "", &Error{Stage: method, Code: "invalid_notification", Message: "MCP 通知未返回 202 Accepted"}
		}
		return nil, "", nil
	}
	raw, err := c.readResponseID(resp, id)
	if err != nil {
		return nil, "", &Error{Stage: method, Code: "invalid_response", Message: c.Redact(err.Error()), cause: err}
	}
	var reply wireResponse
	if json.Unmarshal(raw, &reply) != nil || reply.JSONRPC != "2.0" || string(reply.ID) != fmt.Sprint(id) || ((reply.Result == nil) == (reply.Error == nil)) {
		var gateway struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(raw, &gateway)
		msg := "MCP 返回无效 JSON-RPC 响应或不匹配的请求 ID"
		if gateway.Error != "" {
			msg = c.Redact(gateway.Error)
		}
		return nil, "", &Error{Stage: method, Code: "invalid_response", Message: msg}
	}
	if reply.Error != nil {
		return nil, "", &Error{Stage: method, Code: protocolErrorCode(reply.Error.Code), RPCCode: reply.Error.Code, Message: c.Redact(reply.Error.Message), data: append(json.RawMessage(nil), reply.Error.Data...)}
	}
	if err := validateModernResult(method, reply.Result); err != nil {
		return nil, "", err
	}
	if method == "tools/list" {
		filtered, err := filterModernToolList(reply.Result)
		return filtered, "", err
	}
	return reply.Result, "", nil
}

// Redact removes configured credential values, including URL parameters, before
// upstream-controlled error strings reach logs, models or browser responses.
func (c *Client) Redact(message string) string {
	c.mu.Lock()
	headers := cloneHeaders(c.hdrs)
	session := c.sessionID
	c.mu.Unlock()
	values := []string{session}
	for _, value := range headers {
		if value != "" {
			values = append(values, value)
			if p := strings.Fields(value); len(p) > 1 {
				values = append(values, p[len(p)-1])
			}
		}
	}
	if u, err := url.Parse(c.url); err == nil {
		for _, vs := range u.Query() {
			values = append(values, vs...)
		}
		if u.User != nil {
			values = append(values, u.User.Username())
			if p, ok := u.User.Password(); ok {
				values = append(values, p)
			}
		}
	}
	sort.Slice(values, func(i, j int) bool { return len(values[i]) > len(values[j]) })
	for _, v := range values {
		if v != "" {
			if len(v) < 6 {
				message = regexp.MustCompile(`\b`+regexp.QuoteMeta(v)+`\b`).ReplaceAllString(message, "[已脱敏]")
			} else {
				message = strings.ReplaceAll(message, v, "[已脱敏]")
			}
			if escaped := url.QueryEscape(v); escaped != v {
				message = strings.ReplaceAll(message, escaped, "[已脱敏]")
			}
		}
	}
	return message
}

func (c *Client) readResponseID(resp *http.Response, id int64) ([]byte, error) {
	if strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream") {
		return c.readSSEID(resp.Body, id)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return nil, errors.New("MCP 响应读取失败")
	}
	if len(raw) > maxResponseBytes {
		return nil, errors.New("MCP 响应超过大小限制")
	}
	return raw, nil
}
func (c *Client) readSSEID(body io.Reader, id int64) ([]byte, error) {
	scanner := bufio.NewScanner(io.LimitReader(body, maxResponseBytes+1))
	scanner.Buffer(make([]byte, 64<<10), 4<<20)
	var lines []string
	total := 0
	event := func() ([]byte, bool) {
		if len(lines) == 0 {
			return nil, false
		}
		raw := []byte(strings.Join(lines, "\n"))
		lines = nil
		var reply wireResponse
		if json.Unmarshal(raw, &reply) == nil && reply.JSONRPC == "2.0" && (reply.Result != nil || reply.Error != nil) && (id == 0 || string(reply.ID) == fmt.Sprint(id)) {
			return raw, true
		}
		return nil, false
	}
	for scanner.Scan() {
		line := scanner.Text()
		total += len(line) + 1
		if total > maxResponseBytes {
			return nil, errors.New("MCP 事件流超过大小限制")
		}
		if line == "" {
			if raw, ok := event(); ok {
				return raw, nil
			}
		} else if strings.HasPrefix(line, "data:") {
			lines = append(lines, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
		}
	}
	if scanner.Err() != nil {
		return nil, errors.New("MCP 事件流读取失败")
	}
	if raw, ok := event(); ok {
		return raw, nil
	}
	return nil, errors.New("MCP 事件流没有返回匹配结果")
}

// Close cancels outstanding operations and clears negotiated state without
// sending session lifecycle requests to stateless services.
func (c *Client) Close() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cancel()
	c.init = false
	c.sessionID = ""
	c.info = InitializeResult{}
	c.catalog = nil
}
func (c *Client) ensureInit(ctx context.Context) error { _, err := c.Connect(ctx); return err }

// CallToolResultContext preserves structured content, media and remote metadata.
func (c *Client) CallToolResultContext(ctx context.Context, name string, args map[string]any) (json.RawMessage, error) {
	if args == nil {
		args = map[string]any{}
	}
	return c.Request(ctx, "tools/call", map[string]any{"name": name, "arguments": args})
}
