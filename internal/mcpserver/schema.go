package mcpserver

import (
	apidocs "agentflow/docs/api"
	"agentflow/internal/application"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"

	"github.com/goccy/go-yaml"
)

var (
	contractOnce sync.Once
	contract     map[string]any
)

func contractObject(v any) map[string]any { m, _ := v.(map[string]any); return m }
func resolveContract(v any, depth int) any {
	if depth > 12 {
		return map[string]any{}
	}
	switch value := v.(type) {
	case map[string]any:
		if ref, ok := value["$ref"].(string); ok && strings.HasPrefix(ref, "#/") {
			var target any = contract
			for _, key := range strings.Split(strings.TrimPrefix(ref, "#/"), "/") {
				target = contractObject(target)[key]
			}
			return resolveContract(target, depth+1)
		}
		out := map[string]any{}
		for key, item := range value {
			out[key] = resolveContract(item, depth)
		}
		return out
	case []any:
		out := make([]any, len(value))
		for i, item := range value {
			out[i] = resolveContract(item, depth)
		}
		return out
	default:
		return v
	}
}

// ToolInputSchema uses the HTTP contract for both public and session MCP tools.
func ToolInputSchema(op application.Operation) map[string]any {
	contractOnce.Do(func() { _ = yaml.Unmarshal(apidocs.OpenAPI, &contract) })
	schema := map[string]any{"type": "object", "additionalProperties": false}
	properties := map[string]any{}
	required := []string{}
	names := pathParameterNames(op.Path)
	if len(names) > 0 {
		fields := map[string]any{}
		for _, name := range names {
			fields[name] = map[string]any{"type": "string", "minLength": 1}
		}
		properties["path"] = map[string]any{"type": "object", "properties": fields, "required": names, "additionalProperties": false}
		required = append(required, "path")
	}
	properties["query"] = map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}}
	route, method := contractOperation(op)
	queryFields, queryRequired := queryParameterSchema(route, method)
	if len(queryFields) > 0 {
		query := contractObject(properties["query"])
		query["properties"] = queryFields
		if len(queryRequired) > 0 {
			query["required"] = queryRequired
			required = append(required, "query")
		}
	}
	if op.Method == "POST" || op.Method == "PUT" {
		body := contractObject(resolveContract(method["requestBody"], 0))
		content := contractObject(body["content"])
		jsonBody := contractObject(content["application/json"])
		if definition := contractObject(jsonBody["schema"]); len(definition) > 0 {
			properties["body"] = definition
		} else {
			properties["body"] = map[string]any{"description": "JSON request body; read openapi_get for the endpoint contract"}
		}
		if needed, _ := body["required"].(bool); needed {
			required = append(required, "body")
		}
	}
	schema["properties"] = properties
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

// contractOperation finds the OpenAPI route and method objects for op.
// OpenAPI sometimes names a path parameter issueId where the manifest uses id,
// so paths are compared with their parameter names erased.
func contractOperation(op application.Operation) (route, method map[string]any) {
	for path, value := range contractObject(contract["paths"]) {
		if normalizeContractPath(path) == normalizeContractPath(op.Path) {
			route = contractObject(value)
			method = contractObject(route[strings.ToLower(op.Method)])
			break
		}
	}
	return route, method
}

// queryParameterSchema collects the documented query parameters from the
// route-level and method-level parameter lists.
func queryParameterSchema(route, method map[string]any) (fields map[string]any, required []string) {
	fields = map[string]any{}
	required = []string{}
	routeParameters, _ := route["parameters"].([]any)
	methodParameters, _ := method["parameters"].([]any)
	for _, raw := range append(routeParameters, methodParameters...) {
		param := contractObject(resolveContract(raw, 0))
		if param["in"] != "query" {
			continue
		}
		name, _ := param["name"].(string)
		if name == "" {
			continue
		}
		field := map[string]any{"type": "string"}
		if description, ok := param["description"].(string); ok {
			field["description"] = description
		}
		fields[name] = field
		if needed, _ := param["required"].(bool); needed {
			required = append(required, name)
		}
	}
	return fields, required
}

func normalizeContractPath(path string) string {
	parts := strings.Split(path, "/")
	for i, p := range parts {
		if strings.HasPrefix(p, "{") {
			parts[i] = "{}"
		}
	}
	return strings.Join(parts, "/")
}

// NormalizeToolArguments returns args with path and query parameters passed at
// the top level moved into the path and query objects, and query values
// rendered as strings. Tools without a request body treat every other
// top-level scalar as a query parameter; tools with one move only documented
// query parameters, so misplaced body fields still fail validation.
func NormalizeToolArguments(op application.Operation, args map[string]any) map[string]any {
	contractOnce.Do(func() { _ = yaml.Unmarshal(apidocs.OpenAPI, &contract) })
	out := make(map[string]any, len(args))
	for key, value := range args {
		out[key] = value
	}
	path, pathOK := copyArgumentObject(out["path"])
	query, queryOK := copyArgumentObject(out["query"])
	pathNames := pathParameterNames(op.Path)
	route, method := contractOperation(op)
	queryFields, _ := queryParameterSchema(route, method)
	hasBody := op.Method == "POST" || op.Method == "PUT"
	for key, value := range args {
		switch key {
		case "path", "query", "body":
			continue
		}
		if pathOK && containsString(pathNames, key) {
			if argumentBlank(path[key]) {
				path[key] = value
			}
			delete(out, key)
			continue
		}
		_, documented := queryFields[key]
		if !queryOK || (hasBody && !documented) {
			continue
		}
		if s, ok := queryArgumentString(value); ok {
			if argumentBlank(query[key]) {
				query[key] = s
			}
			delete(out, key)
		}
	}
	for key, value := range query {
		if s, ok := queryArgumentString(value); ok {
			query[key] = s
		}
	}
	if pathOK && len(path) > 0 {
		out["path"] = path
	}
	if queryOK && len(query) > 0 {
		out["query"] = query
	}
	return out
}

// copyArgumentObject copies a path or query wrapper; ok is false when the
// caller sent something other than an object, which validation then reports.
func copyArgumentObject(v any) (map[string]any, bool) {
	if v == nil {
		return map[string]any{}, true
	}
	object, ok := v.(map[string]any)
	if !ok {
		return nil, false
	}
	out := make(map[string]any, len(object))
	for key, value := range object {
		out[key] = value
	}
	return out, true
}

// argumentBlank reports whether a nested path or query value is missing or
// empty, so a top-level value can still fill it.
func argumentBlank(v any) bool {
	if v == nil {
		return true
	}
	s, ok := v.(string)
	return ok && strings.TrimSpace(s) == ""
}

// integerNumberString renders an integral JSON number such as 20.0 or 2e1 as
// a plain decimal integer; other numbers keep their literal form so the API
// still rejects non-integer values. The check works on the literal's digits:
// ParseFloat rounds, which would let 20.000000000000001 pass as 20 and
// 1e-400 as 0.
func integerNumberString(n json.Number) string {
	literal := n.String()
	if _, err := strconv.ParseInt(literal, 10, 64); err == nil {
		return literal
	}
	sign, body := "", literal
	if strings.HasPrefix(body, "-") {
		sign, body = "-", body[1:]
	}
	mantissa, exponent := body, 0
	if i := strings.IndexAny(body, "eE"); i >= 0 {
		e, err := strconv.Atoi(body[i+1:])
		if err != nil || e > 1<<20 || e < -(1<<20) {
			return literal
		}
		mantissa, exponent = body[:i], e
	}
	intPart, fracPart, _ := strings.Cut(mantissa, ".")
	if intPart == "" || !decimalDigits(intPart) || !decimalDigits(fracPart) {
		return literal
	}
	// The value is digits × 10^scale; trailing zeros only raise the scale.
	digits := intPart + fracPart
	scale := exponent - len(fracPart)
	trimmed := strings.TrimRight(digits, "0")
	scale += len(digits) - len(trimmed)
	trimmed = strings.TrimLeft(trimmed, "0")
	if trimmed == "" {
		return "0"
	}
	if scale < 0 || len(trimmed)+scale > 19 {
		return literal
	}
	value := sign + trimmed + strings.Repeat("0", scale)
	if _, err := strconv.ParseInt(value, 10, 64); err != nil {
		return literal
	}
	return value
}

func decimalDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// queryArgumentString renders a scalar, or a list of scalars as a
// comma-separated value, the way the HTTP query string carries it.
func queryArgumentString(v any) (string, bool) {
	switch value := v.(type) {
	case string:
		return value, true
	case bool:
		return strconv.FormatBool(value), true
	case json.Number:
		return integerNumberString(value), true
	case float64:
		return strconv.FormatFloat(value, 'f', -1, 64), true
	case int:
		return strconv.Itoa(value), true
	case int64:
		return strconv.FormatInt(value, 10), true
	case []any:
		parts := make([]string, 0, len(value))
		for _, item := range value {
			s, ok := queryArgumentString(item)
			if !ok {
				return "", false
			}
			parts = append(parts, s)
		}
		return strings.Join(parts, ","), true
	case []string:
		return strings.Join(value, ","), true
	}
	return "", false
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

// ValidateToolInput rejects missing contract fields before a draft is accepted.
func ValidateToolInput(op application.Operation, input map[string]any) error {
	return validateInputValue(ToolInputSchema(op), input, "arguments")
}

func validateInputValue(schema map[string]any, value any, path string) error {
	if schema["type"] == nil && (schema["required"] != nil || schema["properties"] != nil) {
		schema["type"] = "object"
	}
	for _, kind := range []string{"allOf", "anyOf", "oneOf"} {
		choices, _ := schema[kind].([]any)
		if len(choices) == 0 {
			continue
		}
		matches := 0
		for _, choice := range choices {
			if err := validateInputValue(contractObject(choice), value, path); err == nil {
				matches++
			} else if kind == "allOf" {
				return err
			}
		}
		if (kind != "allOf" && matches == 0) || (kind == "oneOf" && matches != 1) {
			return fmt.Errorf("%s must satisfy one of the documented input shapes", path)
		}
	}
	switch schema["type"] {
	case "object":
		fields, ok := value.(map[string]any)
		if !ok {
			return fmt.Errorf("%s must be an object", path)
		}
		required := []string{}
		switch names := schema["required"].(type) {
		case []string:
			required = names
		case []any:
			for _, name := range names {
				if n, ok := name.(string); ok {
					required = append(required, n)
				}
			}
		}
		for _, name := range required {
			v, exists := fields[name]
			if !exists || v == nil || func() bool { v, ok := v.(string); return ok && strings.TrimSpace(v) == "" }() {
				return fmt.Errorf("%s.%s is required", path, name)
			}
		}
		for name, definition := range contractObject(schema["properties"]) {
			if v, ok := fields[name]; ok && v != nil {
				if err := validateInputValue(contractObject(definition), v, path+"."+name); err != nil {
					return err
				}
			}
		}
		if extra, ok := schema["additionalProperties"].(map[string]any); ok {
			properties := contractObject(schema["properties"])
			for name, v := range fields {
				if _, declared := properties[name]; !declared {
					if err := validateInputValue(extra, v, path+"."+name); err != nil {
						return err
					}
				}
			}
		}
	case "array":
		if items, ok := value.([]any); ok {
			for i, item := range items {
				if err := validateInputValue(contractObject(schema["items"]), item, fmt.Sprintf("%s[%d]", path, i)); err != nil {
					return err
				}
			}
		} else {
			return fmt.Errorf("%s must be an array", path)
		}
	case "string":
		if _, ok := value.(string); !ok {
			return fmt.Errorf("%s must be a string", path)
		}
	case "integer", "number":
		var number float64
		switch n := value.(type) {
		case float64:
			number = n
		case json.Number:
			parsed, err := n.Float64()
			if err != nil {
				return fmt.Errorf("%s must be numeric", path)
			}
			number = parsed
		default:
			return fmt.Errorf("%s must be numeric", path)
		}
		if schema["type"] == "integer" && math.Trunc(number) != number {
			return fmt.Errorf("%s must be an integer", path)
		}
	case "boolean":
		if _, ok := value.(bool); !ok {
			return fmt.Errorf("%s must be a boolean", path)
		}
	}
	if values, ok := schema["enum"].([]any); ok {
		raw, _ := json.Marshal(value)
		matched := false
		for _, allowed := range values {
			b, _ := json.Marshal(allowed)
			if string(raw) == string(b) {
				matched = true
			}
		}
		if !matched {
			return fmt.Errorf("%s has an undocumented value", path)
		}
	}
	if forbidden, ok := schema["additionalProperties"].(bool); ok && !forbidden {
		fields, _ := value.(map[string]any)
		props := contractObject(schema["properties"])
		for key := range fields {
			if _, ok := props[key]; !ok {
				return fmt.Errorf("%s.%s is not a documented parameter; put HTTP payload fields in body", path, key)
			}
		}
	}

	return nil
}
