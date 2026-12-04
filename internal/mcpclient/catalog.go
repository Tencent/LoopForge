package mcpclient

import (
	"context"
	"encoding/json"
	"time"
)

// ToolsSnapshot carries the aggregate freshness of a complete paginated list.
// Cacheable is never true beyond any individual page's server-provided TTL.
type ToolsSnapshot struct {
	Tools      []Tool
	Cacheable  bool
	ExpiresAt  time.Time
	CacheScope string
}

func cloneSnapshot(in ToolsSnapshot) ToolsSnapshot {
	out := in
	out.Tools = nil
	raw, _ := json.Marshal(in.Tools)
	_ = json.Unmarshal(raw, &out.Tools)
	return out
}

func (c *Client) ListToolsSnapshotContext(ctx context.Context) (ToolsSnapshot, error) {
	ctx, done := c.operationContext(normalizedContext(ctx))
	defer done()
	info, err := c.Connect(ctx)
	if err != nil {
		return ToolsSnapshot{}, err
	}
	if _, ok := info.Capabilities["tools"]; !ok && info.ProtocolMode == "stateless" {
		return ToolsSnapshot{}, &Error{Stage: "tools/list", Code: "unsupported_capability", Message: "MCP 服务未声明工具能力"}
	}
	out := ToolsSnapshot{Tools: []Tool{}, Cacheable: true, CacheScope: "private"}
	cursor := ""
	seen := map[string]bool{}
	for page := 0; page < 1000; page++ {
		params := map[string]any{}
		if cursor != "" {
			params["cursor"] = cursor
		}
		// Going through request retains legacy session recovery. This method does
		// not consult its own catalog so explicit list operations can refresh it.
		raw, err := c.request(ctx, "tools/list", params, true)
		if err != nil {
			return ToolsSnapshot{}, err
		}
		currentInfo := c.Info()
		if page > 0 && currentInfo.ProtocolVersion != info.ProtocolVersion {
			return ToolsSnapshot{}, &Error{Stage: "tools/list", Code: "catalog_changed", Message: "MCP 工具分页期间协议发生变化，请重新读取目录"}
		}
		// Session recovery may upgrade a legacy peer. Apply the actual page's
		// cache contract rather than retaining the previous connection's TTL.
		info = currentInfo
		var result struct {
			Tools      []Tool `json:"tools"`
			NextCursor string `json:"nextCursor"`
			TTLMS      *int64 `json:"ttlMs"`
			CacheScope string `json:"cacheScope"`
		}
		if json.Unmarshal(raw, &result) != nil || result.Tools == nil {
			return ToolsSnapshot{}, &Error{Stage: "tools/list", Code: "invalid_response", Message: "MCP 工具列表格式无效"}
		}
		received := time.Now()
		expiry := received.Add(time.Minute)
		if info.ProtocolMode == "stateless" {
			if result.TTLMS == nil || *result.TTLMS <= 0 {
				out.Cacheable = false
				expiry = received
			} else {
				// Bound the duration before converting milliseconds to avoid overflow.
				ttl := *result.TTLMS
				if ttl > int64((24*time.Hour)/time.Millisecond) {
					ttl = int64((24 * time.Hour) / time.Millisecond)
				}
				expiry = received.Add(time.Duration(ttl) * time.Millisecond)
			}
			if result.CacheScope != "private" && result.CacheScope != "public" {
				out.Cacheable = false
			}
			if page == 0 {
				out.CacheScope = result.CacheScope
			} else if out.CacheScope != result.CacheScope {
				return ToolsSnapshot{}, &Error{Stage: "tools/list", Code: "invalid_response", Message: "MCP 工具列表分页缓存作用域不一致"}
			}
		}
		if out.ExpiresAt.IsZero() || expiry.Before(out.ExpiresAt) {
			out.ExpiresAt = expiry
		}
		for _, tool := range result.Tools {
			if info.ProtocolMode == "stateless" {
				if _, err := toolHeaderBindings(tool.InputSchema); err != nil {
					continue
				}
			}
			out.Tools = append(out.Tools, tool)
		}
		if result.NextCursor == "" {
			if err := ctx.Err(); err != nil {
				return ToolsSnapshot{}, err
			}
			c.mu.Lock()
			if !c.operationValidLocked(ctx) {
				c.mu.Unlock()
				return ToolsSnapshot{}, context.Canceled
			}
			snapshot := cloneSnapshot(out)
			c.catalog = &snapshot
			c.mu.Unlock()
			return out, nil
		}
		if seen[result.NextCursor] {
			return ToolsSnapshot{}, &Error{Stage: "tools/list", Code: "invalid_cursor", Message: "MCP 工具分页游标重复"}
		}
		seen[result.NextCursor] = true
		cursor = result.NextCursor
	}
	return ToolsSnapshot{}, &Error{Stage: "tools/list", Code: "too_many_pages", Message: "MCP 工具分页超过限制"}
}

type toolSchemaContextKey struct{}

func (c *Client) ensureToolSchema(ctx context.Context, params any, force bool) (json.RawMessage, error) {
	value, err := decodeParams(params)
	if err != nil {
		return nil, err
	}
	name, _ := value["name"].(string)
	if name == "" {
		return nil, &Error{Stage: "tools/call", Code: "invalid_params", Message: "MCP 工具名称不能为空"}
	}
	c.mu.Lock()
	snapshot := c.catalog
	fresh := snapshot != nil && snapshot.Cacheable && time.Now().Before(snapshot.ExpiresAt)
	if fresh && !force {
		snapshotCopy := cloneSnapshot(*snapshot)
		snapshot = &snapshotCopy
	}
	c.mu.Unlock()
	if force || !fresh {
		refreshed, err := c.ListToolsSnapshotContext(ctx)
		if err != nil {
			return nil, err
		}
		snapshot = &refreshed
	}
	for _, tool := range snapshot.Tools {
		if tool.Name == name {
			return append(json.RawMessage(nil), tool.InputSchema...), nil
		}
	}
	return nil, &Error{Stage: "tools/call", Code: "unknown_tool", Message: "MCP 工具未在当前有效目录中声明或其 HTTP 头注解无效"}
}

// Preserve unknown result/tool fields while excluding invalid HTTP annotations
// from the raw Request API as well as the typed list API.
func filterModernToolList(raw json.RawMessage) (json.RawMessage, error) {
	var result map[string]json.RawMessage
	if json.Unmarshal(raw, &result) != nil {
		return nil, &Error{Stage: "tools/list", Code: "invalid_response", Message: "MCP 工具列表格式无效"}
	}
	var tools []json.RawMessage
	if json.Unmarshal(result["tools"], &tools) != nil || tools == nil {
		return nil, &Error{Stage: "tools/list", Code: "invalid_response", Message: "MCP 工具列表格式无效"}
	}
	kept := make([]json.RawMessage, 0, len(tools))
	for _, rawTool := range tools {
		var tool Tool
		if json.Unmarshal(rawTool, &tool) != nil {
			return nil, &Error{Stage: "tools/list", Code: "invalid_response", Message: "MCP 工具定义格式无效"}
		}
		if _, err := toolHeaderBindings(tool.InputSchema); err == nil {
			kept = append(kept, rawTool)
		}
	}
	result["tools"], _ = json.Marshal(kept)
	return json.Marshal(result)
}
