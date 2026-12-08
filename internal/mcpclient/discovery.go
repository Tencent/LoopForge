package mcpclient

import (
	"context"
	"encoding/json"
	"errors"
)

// Connect negotiates once per credential lifetime. Discovery failures never
// turn into a connected state. Waiting callers can cancel independently.
func (c *Client) Connect(ctx context.Context) (InitializeResult, error) {
	ctx, done := c.operationContext(normalizedContext(ctx))
	defer done()
	select {
	case c.initGate <- struct{}{}:
	case <-ctx.Done():
		return InitializeResult{}, ctx.Err()
	}
	defer func() { <-c.initGate }()
	if err := ctx.Err(); err != nil {
		return InitializeResult{}, err
	}
	c.mu.Lock()
	ready := c.init
	valid := c.operationValidLocked(ctx)
	c.mu.Unlock()
	if !valid {
		return InitializeResult{}, context.Canceled
	}
	if ready {
		return c.Info(), nil
	}
	legacyVersion := ""
	raw, _, err := c.exchange(ctx, "server/discover", map[string]any{}, false)
	if err == nil {
		var result struct {
			SupportedVersions []string                   `json:"supportedVersions"`
			Capabilities      map[string]json.RawMessage `json:"capabilities"`
			Meta              map[string]json.RawMessage `json:"_meta"`
			Instructions      string                     `json:"instructions"`
		}
		if json.Unmarshal(raw, &result) != nil || len(result.SupportedVersions) == 0 || result.Capabilities == nil {
			return InitializeResult{}, &Error{Stage: "server/discover", Code: "invalid_discovery", Message: "MCP 服务发现响应缺少有效版本或能力"}
		}
		if containsVersion(result.SupportedVersions, ModernProtocolVersion) {
			info := InitializeResult{ProtocolVersion: ModernProtocolVersion, ProtocolMode: "stateless", DiscoveryMethod: "server/discover", SupportedVersions: result.SupportedVersions, Capabilities: result.Capabilities, Instructions: result.Instructions}
			if value, ok := result.Meta[metaServerInfo]; ok && json.Unmarshal(value, &info.ServerInfo) != nil {
				return InitializeResult{}, &Error{Stage: "server/discover", Code: "invalid_discovery", Message: "MCP 服务身份格式无效"}
			}
			if err := ctx.Err(); err != nil {
				return InitializeResult{}, err
			}
			c.mu.Lock()
			if !c.operationValidLocked(ctx) {
				c.mu.Unlock()
				return InitializeResult{}, context.Canceled
			}
			c.info = info
			c.init = true
			c.sessionID = ""
			c.mu.Unlock()
			return c.Info(), nil
		}
		legacyVersion = preferredLegacyVersion(result.SupportedVersions)
		if legacyVersion == "" {
			return InitializeResult{}, unsupportedVersionError()
		}
	} else {
		if !discoveryAllowsLegacy(err) {
			return InitializeResult{}, err
		}
		var failure *Error
		if errors.As(err, &failure) && failure.Code == "unsupported_version" {
			var data struct {
				Supported []string `json:"supported"`
			}
			_ = json.Unmarshal(failure.data, &data)
			legacyVersion = preferredLegacyVersion(data.Supported)
		}
	}
	if err := ctx.Err(); err != nil {
		return InitializeResult{}, err
	}
	return c.connectLegacy(ctx, legacyVersion)
}

func (c *Client) connectLegacy(ctx context.Context, version string) (InitializeResult, error) {
	if err := c.ensureLegacyInit(ctx, version); err != nil {
		return InitializeResult{}, err
	}
	return c.Info(), nil
}

func containsVersion(versions []string, want string) bool {
	for _, v := range versions {
		if v == want {
			return true
		}
	}
	return false
}
func preferredLegacyVersion(versions []string) string {
	for _, version := range []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"} {
		if containsVersion(versions, version) {
			return version
		}
	}
	return ""
}
func hasLegacyVersion(versions []string) bool { return preferredLegacyVersion(versions) != "" }
func unsupportedVersionError() *Error {
	return &Error{Stage: "server/discover", Code: "unsupported_version", Message: "MCP 服务与平台没有共同支持的协议版本"}
}

func discoveryAllowsLegacy(err error) bool {
	var e *Error
	if !errors.As(err, &e) {
		return false
	}
	// Authentication, throttling and ambiguous network failures are never probes
	// for legacy support, even if they include a JSON-RPC method error.
	if e.HTTPStatus == 401 || e.HTTPStatus == 403 || e.HTTPStatus == 429 || e.HTTPStatus >= 500 {
		return false
	}
	if e.Code == "unsupported_version" {
		var data struct {
			Supported []string `json:"supported"`
		}
		return json.Unmarshal(e.data, &data) == nil && hasLegacyVersion(data.Supported)
	}
	if e.RPCCode == -32020 || e.RPCCode == -32021 || e.RPCCode == -32022 {
		return false
	}
	if e.Code == "rpc_error" && e.RPCCode == -32601 {
		return true
	}
	return e.Code == "upstream_http" && (e.HTTPStatus == 400 || e.HTTPStatus == 404 || e.HTTPStatus == 405)
}

// Bind a whole logical operation to its starting credential lifetime, not only
// each HTTP round trip. Header changes cannot redirect an old operation to a
// new principal between connect, catalog loading and tool execution.
func (c *Client) operationContext(ctx context.Context) (context.Context, func()) {
	c.mu.Lock()
	lifetime := c.lifetime
	c.mu.Unlock()
	if original, ok := ctx.Value(operationLifetimeKey{}).(context.Context); ok {
		lifetime = original
	} else {
		ctx = context.WithValue(ctx, operationLifetimeKey{}, lifetime)
	}
	child, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(lifetime, cancel)
	if lifetime.Err() != nil {
		cancel()
	}
	return child, func() { stop(); cancel() }
}

func protocolErrorCode(code int) string {
	switch code {
	case -32020:
		return "header_mismatch"
	case -32021:
		return "missing_client_capability"
	case -32022:
		return "unsupported_version"
	}
	return "rpc_error"
}
func validateModernResult(method string, raw json.RawMessage) error {
	var result struct {
		ResultType string `json:"resultType"`
	}
	if json.Unmarshal(raw, &result) != nil || result.ResultType == "" {
		return &Error{Stage: method, Code: "invalid_response", Message: "MCP 新版响应缺少有效 resultType"}
	}
	switch result.ResultType {
	case "complete":
		return nil
	case "input_required":
		return &Error{Stage: method, Code: "unsupported_interaction", Message: "MCP 服务需要当前调用链未支持的追加输入，本次调用未完成"}
	default:
		return &Error{Stage: method, Code: "unsupported_result_type", Message: "MCP 服务返回当前调用链未支持的结果类型"}
	}
}

// The context lifetime check also closes the small interval before an
// AfterFunc cancellation callback runs following SetHeaders or Close.
type operationLifetimeKey struct{}

func (c *Client) operationValidLocked(ctx context.Context) bool {
	original, _ := ctx.Value(operationLifetimeKey{}).(context.Context)
	return ctx.Err() == nil && c.lifetime.Err() == nil && (original == nil || original == c.lifetime)
}
