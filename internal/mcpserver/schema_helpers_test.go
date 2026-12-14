package mcpserver

import (
	"agentflow/internal/application"
	"encoding/json"
	"reflect"
	"testing"
)

func TestContractOperationMatchesRenamedPathParameter(t *testing.T) {
	ToolInputSchema(application.Operation{}) // load the contract
	route, method := contractOperation(application.Operation{Method: "GET", Path: "/api/assistant/tasks"})
	if route == nil || method == nil {
		t.Fatalf("documented route not found: route=%v method=%v", route != nil, method != nil)
	}
	if got := method["operationId"]; got != "listAssistantTasks" {
		t.Fatalf("operationId = %v", got)
	}
	route, method = contractOperation(application.Operation{Method: "GET", Path: "/api/no-such-route/{id}"})
	if route != nil || method != nil {
		t.Fatalf("undocumented route matched: %v %v", route, method)
	}
}

func TestQueryParameterSchemaMergesRouteAndMethodParameters(t *testing.T) {
	route := map[string]any{"parameters": []any{
		map[string]any{"name": "path", "in": "query", "required": true},
		map[string]any{"name": "id", "in": "path", "required": true},
	}}
	method := map[string]any{"parameters": []any{
		map[string]any{"name": "limit", "in": "query", "description": "page size"},
		map[string]any{"name": "", "in": "query", "required": true},
	}}
	fields, required := queryParameterSchema(route, method)
	want := map[string]any{
		"path":  map[string]any{"type": "string"},
		"limit": map[string]any{"type": "string", "description": "page size"},
	}
	if !reflect.DeepEqual(fields, want) {
		t.Fatalf("fields = %#v", fields)
	}
	if !reflect.DeepEqual(required, []string{"path"}) {
		t.Fatalf("required = %#v", required)
	}
}

func TestQueryParameterSchemaWithoutContract(t *testing.T) {
	fields, required := queryParameterSchema(nil, nil)
	if len(fields) != 0 || len(required) != 0 {
		t.Fatalf("fields=%v required=%v", fields, required)
	}
}

func TestContractOperationIgnoresPathParameterNames(t *testing.T) {
	ToolInputSchema(application.Operation{}) // load the contract
	// The contract documents /api/issues/{issueId}; manifests may use {id}.
	route, method := contractOperation(application.Operation{Method: "GET", Path: "/api/issues/{id}"})
	if route == nil || method == nil {
		t.Fatalf("renamed path parameter not matched: route=%v method=%v", route != nil, method != nil)
	}
	if got := method["operationId"]; got != "getIssue" {
		t.Fatalf("operationId = %v", got)
	}
	if _, ok := route["parameters"].([]any); !ok {
		t.Fatalf("route-level parameters missing: %#v", route["parameters"])
	}
}

func TestContractOperationUndocumentedMethod(t *testing.T) {
	ToolInputSchema(application.Operation{}) // load the contract
	// The route exists but has no PATCH operation: keep the route, drop the method.
	route, method := contractOperation(application.Operation{Method: "PATCH", Path: "/api/issues/{id}"})
	if route == nil {
		t.Fatal("documented route not found")
	}
	if method != nil {
		t.Fatalf("undocumented method matched: %#v", method)
	}
}

func TestQueryParameterSchemaResolvesContractRefs(t *testing.T) {
	ToolInputSchema(application.Operation{}) // load the contract
	// deleteRepository declares its required id query parameter through $ref.
	route, method := contractOperation(application.Operation{Method: "DELETE", Path: "/api/repositories"})
	fields, required := queryParameterSchema(route, method)
	if !reflect.DeepEqual(fields, map[string]any{"id": map[string]any{"type": "string"}}) {
		t.Fatalf("fields = %#v", fields)
	}
	if !reflect.DeepEqual(required, []string{"id"}) {
		t.Fatalf("required = %#v", required)
	}
	// Path parameters referenced at the route level must not leak into query.
	route, method = contractOperation(application.Operation{Method: "GET", Path: "/api/issues/{id}/runs"})
	fields, required = queryParameterSchema(route, method)
	if len(fields) != 0 || len(required) != 0 {
		t.Fatalf("path parameter leaked into query: fields=%v required=%v", fields, required)
	}
}

func TestToolInputSchemaRequiresRefQueryParameter(t *testing.T) {
	op := application.Operation{Method: "DELETE", Path: "/api/repositories"}
	schema := ToolInputSchema(op)
	if !reflect.DeepEqual(schema["required"], []string{"query"}) {
		t.Fatalf("required = %#v", schema["required"])
	}
	if err := ValidateToolInput(op, map[string]any{}); err == nil {
		t.Fatal("missing required query parameter accepted")
	}
	if err := ValidateToolInput(op, map[string]any{"query": map[string]any{"id": "repo-1"}}); err != nil {
		t.Fatalf("valid input rejected: %v", err)
	}
}

func TestNormalizeToolArgumentsMovesTopLevelParameters(t *testing.T) {
	ops := map[string]application.Operation{}
	for _, op := range application.PublicOperations() {
		ops[op.Name] = op
	}
	cases := []struct {
		name string
		op   string
		in   map[string]any
		want map[string]any
	}{
		{
			name: "read tool folds every scalar into query",
			op:   "workflows_list",
			in:   map[string]any{"projectId": "p1", "includeShared": true, "fields": []any{"id", "name"}},
			want: map[string]any{"query": map[string]any{"projectId": "p1", "includeShared": "true", "fields": "id,name"}},
		},
		{
			name: "explicit query wins and values become strings",
			op:   "issues_list",
			in:   map[string]any{"projectId": "top", "query": map[string]any{"projectId": "p1", "limit": json.Number("20")}},
			want: map[string]any{"query": map[string]any{"projectId": "p1", "limit": "20"}},
		},
		{
			name: "path parameter moves into path",
			op:   "runs_get",
			in:   map[string]any{"id": "run-1"},
			want: map[string]any{"path": map[string]any{"id": "run-1"}},
		},
		{
			name: "blank nested path parameter falls back to top level",
			op:   "runs_get",
			in:   map[string]any{"id": "run-1", "path": map[string]any{"id": ""}},
			want: map[string]any{"path": map[string]any{"id": "run-1"}},
		},
		{
			name: "nested path parameter wins when set",
			op:   "runs_get",
			in:   map[string]any{"id": "run-top", "path": map[string]any{"id": "run-1"}},
			want: map[string]any{"path": map[string]any{"id": "run-1"}},
		},
		{
			name: "integral numbers become decimal integers",
			op:   "issues_list",
			in:   map[string]any{"limit": json.Number("20.0"), "query": map[string]any{"offset": json.Number("2e1")}},
			want: map[string]any{"query": map[string]any{"limit": "20", "offset": "20"}},
		},
		{
			name: "body tool keeps undocumented top-level fields",
			op:   "issues_save",
			in:   map[string]any{"title": "t", "body": map[string]any{"title": "t"}},
			want: map[string]any{"title": "t", "body": map[string]any{"title": "t"}},
		},
		{
			name: "non-object query is left for validation",
			op:   "issues_list",
			in:   map[string]any{"query": "projectId=p1", "status": "open"},
			want: map[string]any{"query": "projectId=p1", "status": "open"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := NormalizeToolArguments(ops[tc.op], tc.in)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("NormalizeToolArguments(%s) = %#v, want %#v", tc.op, got, tc.want)
			}
			if tc.op != "issues_save" && tc.name != "non-object query is left for validation" {
				if err := ValidateToolInput(ops[tc.op], got); err != nil {
					t.Fatalf("normalized input rejected: %v", err)
				}
			}
		})
	}
}

func TestQueryArgumentStringRejectsNestedValues(t *testing.T) {
	for _, value := range []any{nil, map[string]any{"a": "b"}, []any{"a", map[string]any{}}} {
		if _, ok := queryArgumentString(value); ok {
			t.Fatalf("queryArgumentString(%#v) accepted a non-scalar", value)
		}
	}
	for value, want := range map[any]string{1.5: "1.5", 3: "3", int64(4): "4", false: "false"} {
		if got, ok := queryArgumentString(value); !ok || got != want {
			t.Fatalf("queryArgumentString(%#v) = %q, %v", value, got, ok)
		}
	}
	if got, _ := queryArgumentString([]string{"a", "b"}); got != "a,b" {
		t.Fatalf("string list = %q", got)
	}
}

func TestQueryArgumentStringJSONNumbers(t *testing.T) {
	for literal, want := range map[string]string{
		"20":                   "20",
		"20.0":                 "20",
		"2e1":                  "20",
		"-3E0":                 "-3",
		"9007199254740993":     "9007199254740993",
		"20.5":                 "20.5",
		"1e100":                "1e100",
		"123456789012345678e0": "123456789012345678",
		"100e-2":               "1",
		"1.5e1":                "15",
		"0.0e-5":               "0",
		"20.000000000000001":   "20.000000000000001",
		"1e-400":               "1e-400",
		"150e-2":               "150e-2",
		"-2.5e0":               "-2.5e0",
		"9223372036854775808":  "9223372036854775808",
		"9.3e18":               "9.3e18",
		"1e1000000":            "1e1000000",
	} {
		if got, ok := queryArgumentString(json.Number(literal)); !ok || got != want {
			t.Fatalf("queryArgumentString(%s) = %q, %v; want %q", literal, got, ok, want)
		}
	}
}
