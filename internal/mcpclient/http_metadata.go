package mcpclient

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"regexp"
	"strings"
)

const (
	metaVersion      = "io.modelcontextprotocol/protocolVersion"
	metaCapabilities = "io.modelcontextprotocol/clientCapabilities"
	metaClientInfo   = "io.modelcontextprotocol/clientInfo"
	metaServerInfo   = "io.modelcontextprotocol/serverInfo"
)

// decodeParams copies the request without float64 conversion, preserving both
// caller ownership and exact integers throughout metadata/header generation.
func decodeParams(params any) (map[string]any, error) {
	if params == nil {
		return map[string]any{}, nil
	}
	raw, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	var value map[string]any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if decoder.Decode(&value) != nil || value == nil {
		return nil, &Error{Code: "invalid_params", Message: "MCP 请求参数必须是对象"}
	}
	return value, nil
}

func (c *Client) modernRequest(ctx context.Context, method string, params any, version string) (map[string]any, http.Header, error) {
	value, err := decodeParams(params)
	if err != nil {
		return nil, nil, err
	}
	meta, ok := value["_meta"].(map[string]any)
	if !ok {
		if value["_meta"] != nil {
			return nil, nil, &Error{Stage: method, Code: "invalid_params", Message: "MCP _meta 必须是对象"}
		}
		meta = map[string]any{}
	}
	meta[metaVersion] = version
	meta[metaCapabilities] = map[string]any{}
	meta[metaClientInfo] = map[string]string{"name": "loopforge", "version": "1.0.0"}
	value["_meta"] = meta
	headers := http.Header{}
	headers.Set("Mcp-Protocol-Version", version)
	headers.Set("Mcp-Method", method)
	switch method {
	case "tools/call", "prompts/get", "resources/read":
		key := "name"
		if method == "resources/read" {
			key = "uri"
		}
		name, ok := value[key].(string)
		if !ok || name == "" {
			return nil, nil, &Error{Stage: method, Code: "invalid_params", Message: "MCP 请求缺少有效名称或 URI"}
		}
		headers.Set("Mcp-Name", encodeHeaderValue(name))
		if method == "tools/call" {
			// Bind header encoding to the exact catalog used to authorize this call.
			// A concurrent TTL=0 refresh must not replace its schema.
			schema, selected := ctx.Value(toolSchemaContextKey{}).(json.RawMessage)
			if !selected {
				return nil, nil, &Error{Stage: method, Code: "invalid_tool_schema", Message: "MCP 工具调用缺少已校验目录"}
			}
			bindings, err := toolHeaderBindings(schema)
			if err != nil {
				return nil, nil, &Error{Stage: method, Code: "invalid_tool_schema", Message: "MCP 工具 HTTP 头注解无效"}
			}
			arguments, ok := value["arguments"].(map[string]any)
			if value["arguments"] != nil && !ok {
				return nil, nil, &Error{Stage: method, Code: "invalid_params", Message: "MCP 工具参数必须是对象"}
			}
			for _, binding := range bindings {
				current := any(arguments)
				present := true
				for _, key := range binding.path {
					object, ok := current.(map[string]any)
					if !ok {
						present = false
						break
					}
					current, ok = object[key]
					if !ok {
						present = false
						break
					}
				}
				if !present || current == nil {
					continue
				}
				encoded, err := bindingValue(binding.kind, current)
				if err != nil {
					return nil, nil, &Error{Stage: method, Code: "invalid_params", Message: "MCP HTTP 头参数类型或整数范围无效"}
				}
				headers.Set("Mcp-Param-"+binding.name, encodeHeaderValue(encoded))
			}
		}
	}
	return value, headers, nil
}

func encodeHeaderValue(value string) string {
	safe := strings.TrimSpace(value) == value
	for _, r := range value {
		if r != '\t' && (r < 0x20 || r > 0x7e) {
			safe = false
			break
		}
	}
	if strings.HasPrefix(value, "=?base64?") && strings.HasSuffix(value, "?=") {
		safe = false
	}
	if safe {
		return value
	}
	return "=?base64?" + base64.StdEncoding.EncodeToString([]byte(value)) + "?="
}

type headerBinding struct {
	name, kind string
	path       []string
}

var headerToken = regexp.MustCompile("^[!#$%&'*+.^_`|~0-9A-Za-z-]+$")

// Only properties paths from the schema root are statically reachable. Scan
// schema-bearing keywords as well, so unreachable annotations exclude that
// tool without misinterpreting default/example instance data.
func toolHeaderBindings(raw json.RawMessage) ([]headerBinding, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var schema any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&schema); err != nil {
		return nil, err
	}
	var bindings []headerBinding
	used := map[string]bool{}
	var visit func(any, []string, bool) error
	visit = func(node any, path []string, reachable bool) error {
		switch node := node.(type) {
		case map[string]any:
			if annotation, exists := node["x-mcp-header"]; exists {
				name, ok := annotation.(string)
				kind, _ := node["type"].(string)
				if !reachable || len(path) == 0 || !ok || !headerToken.MatchString(name) || used[strings.ToLower(name)] || (kind != "string" && kind != "integer" && kind != "boolean") {
					return errors.New("invalid x-mcp-header")
				}
				used[strings.ToLower(name)] = true
				bindings = append(bindings, headerBinding{name, kind, append([]string(nil), path...)})
			}
			for key, child := range node {
				switch key {
				case "properties", "$defs", "definitions", "patternProperties", "dependentSchemas":
					children, ok := child.(map[string]any)
					if !ok {
						continue
					}
					for name, property := range children {
						nextReachable := key == "properties" && reachable
						var next []string
						if nextReachable {
							next = append(append([]string(nil), path...), name)
						}
						if err := visit(property, next, nextReachable); err != nil {
							return err
						}
					}
				case "allOf", "anyOf", "oneOf", "prefixItems", "items", "contains", "additionalProperties", "unevaluatedProperties", "unevaluatedItems", "propertyNames", "not", "if", "then", "else", "additionalItems", "contentSchema":
					if err := visit(child, nil, false); err != nil {
						return err
					}
					// default/examples/enum/const and arbitrary annotations contain
					// instance data, not schemas; never interpret them as bindings.
				}
			}
		case []any:
			for _, child := range node {
				if err := visit(child, nil, false); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := visit(schema, nil, true); err != nil {
		return nil, err
	}
	return bindings, nil
}

func bindingValue(kind string, value any) (string, error) {
	switch kind {
	case "string":
		if s, ok := value.(string); ok {
			return s, nil
		}
	case "boolean":
		if b, ok := value.(bool); ok {
			if b {
				return "true", nil
			}
			return "false", nil
		}
	case "integer":
		if n, ok := value.(json.Number); ok {
			rational, ok := new(big.Rat).SetString(n.String())
			if ok && rational.IsInt() {
				integer := rational.Num()
				limit := big.NewInt(9007199254740991)
				if new(big.Int).Abs(integer).Cmp(limit) <= 0 {
					return integer.String(), nil
				}
			}
		}
	}
	return "", errors.New("invalid header value")
}
