package mcpclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const modernInfo = `{"resultType":"complete","supportedVersions":["2026-07-28","2025-11-25"],"capabilities":{"tools":{}},"ttlMs":0,"cacheScope":"private","_meta":{"io.modelcontextprotocol/serverInfo":{"name":"fixture","version":"1"}}}`

type modernRPC struct {
	ID     json.RawMessage
	Method string
	Params map[string]json.RawMessage
}

func readModernRPC(t *testing.T, r *http.Request) modernRPC {
	t.Helper()
	var rpc modernRPC
	if err := json.NewDecoder(r.Body).Decode(&rpc); err != nil {
		t.Error(err)
	}
	if r.Header.Get("Mcp-Method") != rpc.Method || r.Header.Get("Mcp-Protocol-Version") != ModernProtocolVersion || r.Header.Get("Mcp-Session-Id") != "" {
		t.Errorf("wrong protocol headers: %v", r.Header)
	}
	var meta map[string]json.RawMessage
	if json.Unmarshal(rpc.Params["_meta"], &meta) != nil || string(meta[metaVersion]) != `"2026-07-28"` || string(meta[metaCapabilities]) != `{}` {
		t.Errorf("wrong metadata: %s", rpc.Params["_meta"])
	}
	return rpc
}

func TestStatelessDiscoveryHeadersSchemaAndRawNumbers(t *testing.T) {
	var discovers, calls, deletes atomic.Int32
	tool := `{"name":"查询","inputSchema":{"type":"object","properties":{"nested":{"type":"object","properties":{"region":{"type":"string","x-mcp-header":"Region"},"count":{"type":"integer","x-mcp-header":"Count"},"flag":{"type":"boolean","x-mcp-header":"Flag"}}}}}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "DELETE" {
			deletes.Add(1)
			return
		}
		rpc := readModernRPC(t, r)
		if r.Header.Get("Authorization") != "Bearer fixture-private" {
			t.Error("authentication lost")
		}
		if r.Header.Get("Mcp-Param-Injected") != "" {
			t.Error("static protocol header injected")
		}
		switch rpc.Method {
		case "server/discover":
			discovers.Add(1)
			fixtureReply(w, rpc.ID, modernInfo)
		case "tools/list":
			fixtureReply(w, rpc.ID, `{"resultType":"complete","tools":[`+tool+`],"ttlMs":5000,"cacheScope":"private"}`)
		case "tools/call":
			calls.Add(1)
			if r.Header.Get("Mcp-Name") != encodeHeaderValue("查询") || r.Header.Get("Mcp-Param-Region") != encodeHeaderValue(" 华东\n") || r.Header.Get("Mcp-Param-Count") != "9007199254740991" || r.Header.Get("Mcp-Param-Flag") != "false" {
				t.Errorf("wrong mirrored headers: %v", r.Header)
			}
			if !strings.Contains(string(rpc.Params["arguments"]), "1125383019005091841") {
				t.Error("large business integer rounded")
			}
			var meta map[string]any
			json.Unmarshal(rpc.Params["_meta"], &meta)
			if meta["progressToken"] != "trace" {
				t.Error("caller metadata lost")
			}
			fixtureReply(w, rpc.ID, `{"resultType":"complete","content":[],"structuredContent":{"qyid":1125383019005091841},"_meta":{"unknown":true}}`)
		default:
			t.Errorf("unexpected modern method %s", rpc.Method)
		}
	}))
	defer srv.Close()
	client := New(srv.URL, map[string]string{"Authorization": "Bearer fixture-private", "Mcp-Method": "forged", "Mcp-Name": "forged", "Mcp-Protocol-Version": "forged", "Mcp-Session-Id": "forged", "Mcp-Param-Injected": "secret"})
	params := map[string]any{"name": "查询", "arguments": map[string]any{"qyid": json.Number("1125383019005091841"), "nested": map[string]any{"region": " 华东\n", "count": json.Number("9007199254740991"), "flag": false}}, "_meta": map[string]any{metaVersion: "forged", metaCapabilities: map[string]any{"roots": true}, "progressToken": "trace"}}
	before, _ := json.Marshal(params)
	for i := 0; i < 2; i++ {
		raw, err := client.RequestReadOnly(context.Background(), "tools/call", params)
		if err != nil || !strings.Contains(string(raw), "1125383019005091841") {
			t.Fatalf("call=%s %v", raw, err)
		}
	}
	after, _ := json.Marshal(params)
	if string(before) != string(after) {
		t.Fatal("mutated caller parameters")
	}
	info := client.Info()
	if info.ProtocolMode != "stateless" || info.DiscoveryMethod != "server/discover" || len(info.SupportedVersions) != 2 {
		t.Fatalf("info=%+v", info)
	}
	if _, err := client.Request(context.Background(), "ping", nil); err == nil {
		t.Fatal("modern ping must be rejected locally")
	}
	client.Close()
	if discovers.Load() != 1 || calls.Load() != 2 || deletes.Load() != 0 {
		t.Fatalf("discover=%d calls=%d deletes=%d", discovers.Load(), calls.Load(), deletes.Load())
	}
}

func TestDiscoverFallbackClassification(t *testing.T) {
	cases := []struct {
		name         string
		status, code int
		body         string
		legacy       bool
	}{
		{"method", 200, -32601, "", true}, {"old400", 400, 0, "old parser", true}, {"old404", 404, 0, "missing", true}, {"old405", 405, 0, "method", true},
		{"header", 400, -32020, "", false}, {"capability", 400, -32021, "", false}, {"version", 400, -32022, `{"supported":["2099-01-01"],"requested":"2026-07-28"}`, false},
		{"version-only-legacy", 400, -32022, `{"supported":["2025-11-25"],"requested":"2026-07-28"}`, true},
		{"auth", 401, -32601, "", false}, {"forbidden", 403, 0, "forbidden", false}, {"throttle", 429, 0, "busy", false}, {"badgateway", 502, -32601, "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var inits atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == "DELETE" {
					w.WriteHeader(204)
					return
				}
				var rpc modernRPC
				json.NewDecoder(r.Body).Decode(&rpc)
				switch rpc.Method {
				case "server/discover":
					w.WriteHeader(tc.status)
					if tc.code == 0 {
						fmt.Fprint(w, tc.body)
					} else {
						data := ""
						if tc.body != "" {
							data = `,"data":` + tc.body
						}
						fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"error":{"code":%d,"message":"fixture failure"%s}}`, rpc.ID, tc.code, data)
					}
				case "initialize":
					inits.Add(1)
					fixtureReply(w, rpc.ID, fixtureInfo)
				case "notifications/initialized":
					w.WriteHeader(202)
				}
			}))
			defer srv.Close()
			client := New(srv.URL, nil)
			defer client.Close()
			info, err := client.Connect(context.Background())
			if tc.legacy {
				if err != nil || inits.Load() != 1 || info.ProtocolMode != "legacy" {
					t.Fatalf("expected fallback: %+v %v inits=%d", info, err, inits.Load())
				}
			} else if err == nil || inits.Load() != 0 {
				t.Fatalf("unexpected fallback: %+v %v", info, err)
			}
		})
	}
}

func TestDiscoveryNoIntersectionAndOptionalServerIdentity(t *testing.T) {
	for _, versions := range []string{`["2026-07-28"]`, `["2099-01-01"]`} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rpc := readModernRPC(t, r)
			fixtureReply(w, rpc.ID, `{"resultType":"complete","supportedVersions":`+versions+`,"capabilities":{},"ttlMs":0,"cacheScope":"private"}`)
		}))
		client := New(srv.URL, nil)
		info, err := client.Connect(context.Background())
		srv.Close()
		if strings.Contains(versions, "2099") {
			if err == nil {
				t.Fatal("unsupported version accepted")
			}
		} else if err != nil || info.ServerInfo.Name != "" {
			t.Fatalf("optional serverInfo: %+v %v", info, err)
		}
	}
}

func TestModernResultTypeAndBusinessFailure(t *testing.T) {
	for _, tc := range []struct{ result, code string }{
		{`{"resultType":"input_required","inputRequests":[]}`, "unsupported_interaction"},
		{`{"resultType":"new-future"}`, "unsupported_result_type"},
		{`{"content":[]}`, "invalid_response"},
		{`{"resultType":"complete","isError":true,"content":[{"type":"text","text":"business denied"}]}`, "tool_error"},
	} {
		t.Run(tc.code, func(t *testing.T) {
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				rpc := readModernRPC(t, r)
				switch rpc.Method {
				case "server/discover":
					fixtureReply(w, rpc.ID, modernInfo)
				case "tools/list":
					fixtureReply(w, rpc.ID, `{"resultType":"complete","tools":[{"name":"run"}],"ttlMs":0,"cacheScope":"private"}`)
				case "tools/call":
					calls.Add(1)
					fixtureReply(w, rpc.ID, tc.result)
				}
			}))
			defer srv.Close()
			client := New(srv.URL, nil)
			_, err := client.CallTool("run", nil)
			var failure *Error
			if !errors.As(err, &failure) || failure.Code != tc.code || calls.Load() != 1 {
				t.Fatalf("err=%v calls=%d", err, calls.Load())
			}
		})
	}
}

func TestModernPaginationFreshnessAndInvalidHeaderTools(t *testing.T) {
	for _, ttl := range []int{0, 2500} {
		t.Run(fmt.Sprint(ttl), func(t *testing.T) {
			var lists atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				rpc := readModernRPC(t, r)
				switch rpc.Method {
				case "server/discover":
					fixtureReply(w, rpc.ID, modernInfo)
				case "tools/list":
					lists.Add(1)
					if string(rpc.Params["cursor"]) == `"opaque+/=="` {
						fixtureReply(w, rpc.ID, fmt.Sprintf(`{"resultType":"complete","tools":[{"name":"second","inputSchema":{"properties":{"bad":{"type":"number","x-mcp-header":"bad"}}}},{"name":"valid-second"}],"ttlMs":%d,"cacheScope":"private"}`, ttl))
					} else {
						fixtureReply(w, rpc.ID, `{"resultType":"complete","tools":[{"name":"first"}],"nextCursor":"opaque+/==","ttlMs":60000,"cacheScope":"private"}`)
					}
				case "tools/call":
					fixtureReply(w, rpc.ID, `{"resultType":"complete","content":[]}`)
				}
			}))
			defer srv.Close()
			c := New(srv.URL, nil)
			start := time.Now()
			snapshot, err := c.ListToolsSnapshotContext(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if len(snapshot.Tools) != 2 || snapshot.Tools[1].Name != "valid-second" || snapshot.Cacheable != (ttl > 0) || snapshot.CacheScope != "private" {
				t.Fatalf("snapshot=%+v", snapshot)
			}
			if snapshot.ExpiresAt.After(start.Add(time.Duration(ttl+500) * time.Millisecond)) {
				t.Fatal("page TTL was extended")
			}
			if _, err = c.CallToolResultContext(context.Background(), "first", nil); err != nil {
				t.Fatal(err)
			}
			want := int32(2)
			if ttl == 0 {
				want = 4
			}
			if lists.Load() != want {
				t.Fatalf("lists=%d want %d", lists.Load(), want)
			}
		})
	}
}

func TestHeaderDefinitionValidationAndValueEncoding(t *testing.T) {
	cases := []struct {
		schema string
		valid  bool
	}{
		{`{"properties":{"nested":{"properties":{"a":{"type":"integer","x-mcp-header":"A"}}}}}`, true},
		{`{"properties":{"a":{"type":"boolean","x-mcp-header":"A"}}}`, true},
		{`{"properties":{"a":{"type":"string","x-mcp-header":"A"},"b":{"type":"string","x-mcp-header":"a"}}}`, false},
		{`{"properties":{"a":{"type":"string","x-mcp-header":"Bad\nX"}}}`, false},
		{`{"properties":{"a":{"type":"number","x-mcp-header":"A"}}}`, false},
		{`{"oneOf":[{"properties":{"a":{"type":"string","x-mcp-header":"A"}}}]}`, false},
		{`{"properties":{"a":{"items":{"type":"string","x-mcp-header":"A"}}}}`, false},
		{`{"type":"string","x-mcp-header":"Root"}`, false},
		{`{"properties":{"a":{"type":"object","default":{"x-mcp-header":"not-a-schema"},"examples":[{"x-mcp-header":42}],"enum":[{"x-mcp-header":"data"}],"const":{"x-mcp-header":false}}}}`, true},
		{`{"$defs":{"a":{"type":"string","x-mcp-header":"Hidden"}}}`, false},
		{`{"properties":{"a":{"type":"string","x-mcp-header":"Valid"}},"examples":[{"x-mcp-header":"Ignored"}]}`, true},
	}
	for _, tc := range cases {
		_, err := toolHeaderBindings(json.RawMessage(tc.schema))
		if (err == nil) != tc.valid {
			t.Errorf("schema=%s err=%v", tc.schema, err)
		}
	}
	for _, value := range []string{"normal", "", " 中文", "line\nnext", "=?base64?abc?=", "trailing "} {
		got := encodeHeaderValue(value)
		encoded := value != "normal" && value != ""
		if strings.HasPrefix(got, "=?base64?") != encoded {
			t.Errorf("encoding %q -> %q", value, got)
		}
	}
	for _, n := range []string{"9007199254740992", "1.5", "-9007199254740992"} {
		if _, err := bindingValue("integer", json.Number(n)); err == nil {
			t.Errorf("unsafe integer %s", n)
		}
	}
	if got, err := bindingValue("integer", json.Number("4.2e1")); err != nil || got != "42" {
		t.Fatalf("integer normalization=%s %v", got, err)
	}
}

func TestModernHeaderMismatchOnlyReplaysExplicitReadOnly(t *testing.T) {
	for _, readOnly := range []bool{false, true} {
		t.Run(fmt.Sprint(readOnly), func(t *testing.T) {
			var calls, lists atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				rpc := readModernRPC(t, r)
				switch rpc.Method {
				case "server/discover":
					fixtureReply(w, rpc.ID, modernInfo)
				case "tools/list":
					lists.Add(1)
					fixtureReply(w, rpc.ID, `{"resultType":"complete","tools":[{"name":"run"}],"ttlMs":5000,"cacheScope":"private"}`)
				case "tools/call":
					if calls.Add(1) == 1 {
						w.WriteHeader(400)
						fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"error":{"code":-32020,"message":"schema changed"}}`, rpc.ID)
					} else {
						fixtureReply(w, rpc.ID, `{"resultType":"complete","content":[]}`)
					}
				}
			}))
			defer srv.Close()
			c := New(srv.URL, nil)
			var err error
			if readOnly {
				_, err = c.RequestReadOnly(context.Background(), "tools/call", map[string]any{"name": "run", "arguments": map[string]any{}})
			} else {
				_, err = c.CallToolResultContext(context.Background(), "run", nil)
			}
			if readOnly {
				if err != nil || calls.Load() != 2 || lists.Load() != 2 {
					t.Fatalf("readonly calls=%d lists=%d err=%v", calls.Load(), lists.Load(), err)
				}
			} else if err == nil || calls.Load() != 1 {
				t.Fatalf("write replayed calls=%d err=%v", calls.Load(), err)
			}
		})
	}
}

func TestModernConcurrentConnectAndHeaderChanges(t *testing.T) {
	var discovers atomic.Int32
	var mu sync.Mutex
	auths := []string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rpc := readModernRPC(t, r)
		if rpc.Method == "server/discover" {
			discovers.Add(1)
			mu.Lock()
			auths = append(auths, r.Header.Get("Authorization"))
			mu.Unlock()
			fixtureReply(w, rpc.ID, modernInfo)
		}
	}))
	defer srv.Close()
	c := New(srv.URL, map[string]string{"Authorization": "old"})
	var wg sync.WaitGroup
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := c.Connect(context.Background()); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if discovers.Load() != 1 {
		t.Fatal("duplicate initial discovery")
	}
	c.SetHeaders(map[string]string{"Authorization": "new"})
	if _, err := c.Connect(context.Background()); err != nil {
		t.Fatal(err)
	}
	clone := c.Clone(time.Second)
	if _, err := clone.Connect(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(auths, []string{"old", "new", "new"}) {
		t.Fatalf("credential/session crossover: %v", auths)
	}
}

// MarshalJSON pauses the operation between directory selection and header encoding.
type stagedParams struct{ marshal func() ([]byte, error) }

func (p stagedParams) MarshalJSON() ([]byte, error) { return p.marshal() }

func TestModernCallUsesSelectedSchemaDuringConcurrentRefresh(t *testing.T) {
	var lists atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rpc := readModernRPC(t, r)
		switch rpc.Method {
		case "server/discover":
			fixtureReply(w, rpc.ID, modernInfo)
		case "tools/list":
			header := "First"
			if lists.Add(1) > 1 {
				header = "Second"
			}
			fixtureReply(w, rpc.ID, fmt.Sprintf(`{"resultType":"complete","tools":[{"name":"run","inputSchema":{"properties":{"x":{"type":"string","x-mcp-header":%q}}}}],"ttlMs":0,"cacheScope":"private"}`, header))
		case "tools/call":
			if r.Header.Get("Mcp-Param-First") != "value" || r.Header.Get("Mcp-Param-Second") != "" {
				t.Errorf("call used refreshed schema: %v", r.Header)
			}
			fixtureReply(w, rpc.ID, `{"resultType":"complete","content":[]}`)
		}
	}))
	defer srv.Close()
	c := New(srv.URL, nil)
	defer c.Close()
	selected, refreshed := make(chan struct{}), make(chan struct{})
	var marshals atomic.Int32
	params := stagedParams{func() ([]byte, error) {
		if marshals.Add(1) == 2 {
			close(selected)
			<-refreshed
		}
		return []byte(`{"name":"run","arguments":{"x":"value"}}`), nil
	}}
	done := make(chan error, 1)
	go func() { _, err := c.Request(context.Background(), "tools/call", params); done <- err }()
	select {
	case <-selected:
	case <-time.After(3 * time.Second):
		t.Fatal("call did not select schema")
	}
	_, err := c.ListToolsSnapshotContext(context.Background())
	close(refreshed)
	if err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestModernHeaderChangeCancelsWholeOperation(t *testing.T) {
	listing, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rpc := readModernRPC(t, r)
		switch rpc.Method {
		case "server/discover":
			fixtureReply(w, rpc.ID, modernInfo)
		case "tools/list":
			if r.Header.Get("Authorization") == "old" {
				close(listing)
				<-release
			}
			fixtureReply(w, rpc.ID, `{"resultType":"complete","tools":[{"name":"run"}],"ttlMs":0,"cacheScope":"private"}`)
		case "tools/call":
			calls.Add(1)
			if r.Header.Get("Authorization") != "new" {
				t.Error("business call used old authorization")
			}
			fixtureReply(w, rpc.ID, `{"resultType":"complete","content":[]}`)
		}
	}))
	defer srv.Close()
	c := New(srv.URL, map[string]string{"Authorization": "old"})
	defer c.Close()
	done := make(chan error, 1)
	go func() {
		_, err := c.Request(context.Background(), "tools/call", map[string]any{"name": "run"})
		done <- err
	}()
	select {
	case <-listing:
	case <-time.After(3 * time.Second):
		t.Fatal("list did not start")
	}
	c.SetHeaders(map[string]string{"Authorization": "new"})
	close(release)
	if err := <-done; err == nil {
		t.Fatal("old operation survived header change")
	}
	if calls.Load() != 0 {
		t.Fatal("old operation reached business call")
	}
	if _, err := c.Request(context.Background(), "tools/call", map[string]any{"name": "run"}); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 1 {
		t.Fatal("new operation did not call exactly once")
	}
}

func TestModernAmbiguousHTTPFailureNeverReplaysTool(t *testing.T) {
	for _, status := range []int{404, 500} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				rpc := readModernRPC(t, r)
				switch rpc.Method {
				case "server/discover":
					fixtureReply(w, rpc.ID, modernInfo)
				case "tools/list":
					fixtureReply(w, rpc.ID, `{"resultType":"complete","tools":[{"name":"run"}],"ttlMs":0,"cacheScope":"private"}`)
				case "tools/call":
					calls.Add(1)
					w.WriteHeader(status)
					fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"error":{"code":-32020,"message":"ambiguous upstream failure"}}`, rpc.ID)
				}
			}))
			defer srv.Close()
			c := New(srv.URL, nil)
			defer c.Close()
			if _, err := c.RequestReadOnly(context.Background(), "tools/call", map[string]any{"name": "run"}); err == nil {
				t.Fatal("upstream failure lost")
			}
			if calls.Load() != 1 {
				t.Fatalf("ambiguous failure replayed %d times", calls.Load())
			}
		})
	}
}

func TestLegacyReadOnlySessionRecoveryCanUpgradeProtocol(t *testing.T) {
	var discovers, calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var rpc modernRPC
		json.NewDecoder(r.Body).Decode(&rpc)
		switch rpc.Method {
		case "server/discover":
			if discovers.Add(1) == 1 {
				fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"error":{"code":-32601,"message":"legacy"}}`, rpc.ID)
			} else {
				fixtureReply(w, rpc.ID, modernInfo)
			}
		case "initialize":
			w.Header().Set("Mcp-Session-Id", "old-session")
			fixtureReply(w, rpc.ID, fixtureInfo)
		case "notifications/initialized":
			w.WriteHeader(202)
		case "tools/list":
			fixtureReply(w, rpc.ID, `{"resultType":"complete","tools":[{"name":"run","inputSchema":{"properties":{"x":{"type":"string","x-mcp-header":"X"}}}}],"ttlMs":0,"cacheScope":"private"}`)
		case "tools/call":
			if calls.Add(1) == 1 {
				w.WriteHeader(404)
				return
			}
			if r.Header.Get("Mcp-Param-X") != "value" || r.Header.Get("Mcp-Session-Id") != "" || r.Header.Get("Mcp-Method") != "tools/call" {
				t.Errorf("missing modern recovery headers: %v", r.Header)
			}
			fixtureReply(w, rpc.ID, `{"resultType":"complete","content":[]}`)
		}
	}))
	defer srv.Close()
	c := New(srv.URL, nil)
	defer c.Close()
	if _, err := c.RequestReadOnly(context.Background(), "tools/call", map[string]any{"name": "run", "arguments": map[string]any{"x": "value"}}); err != nil {
		t.Fatal(err)
	}
	if discovers.Load() != 2 || calls.Load() != 2 || c.Info().ProtocolMode != "stateless" {
		t.Fatalf("discovers=%d calls=%d info=%+v", discovers.Load(), calls.Load(), c.Info())
	}
}

func TestLegacyListRecoveryUsesModernTTL(t *testing.T) {
	var discovers, lists atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var rpc modernRPC
		json.NewDecoder(r.Body).Decode(&rpc)
		switch rpc.Method {
		case "server/discover":
			if discovers.Add(1) == 1 {
				fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"error":{"code":-32601,"message":"legacy"}}`, rpc.ID)
			} else {
				fixtureReply(w, rpc.ID, modernInfo)
			}
		case "initialize":
			w.Header().Set("Mcp-Session-Id", "old")
			fixtureReply(w, rpc.ID, fixtureInfo)
		case "notifications/initialized":
			w.WriteHeader(202)
		case "tools/list":
			if lists.Add(1) == 1 {
				w.WriteHeader(404)
				return
			}
			fixtureReply(w, rpc.ID, `{"resultType":"complete","tools":[],"ttlMs":0,"cacheScope":"private"}`)
		}
	}))
	defer srv.Close()
	c := New(srv.URL, nil)
	defer c.Close()
	snapshot, err := c.ListToolsSnapshotContext(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Cacheable {
		t.Fatal("legacy recovery incorrectly cached modern ttl=0")
	}
}

func TestDiscoverySelectsAdvertisedLegacyVersion(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req modernRPC
		json.NewDecoder(r.Body).Decode(&req)
		switch req.Method {
		case "server/discover":
			fixtureReply(w, req.ID, `{"resultType":"complete","supportedVersions":["2025-11-25"],"capabilities":{"tools":{}}}`)
		case "initialize":
			if string(req.Params["protocolVersion"]) != `"2025-11-25"` {
				t.Errorf("requested unsupported version: %s", req.Params["protocolVersion"])
			}
			fixtureReply(w, req.ID, `{"protocolVersion":"2025-11-25","capabilities":{"tools":{}},"serverInfo":{"name":"legacy","version":"1"}}`)
		case "notifications/initialized":
			w.WriteHeader(http.StatusAccepted)
		default:
			t.Errorf("unexpected %s", req.Method)
		}
	}))
	defer srv.Close()
	info, err := New(srv.URL, nil).Connect(context.Background())
	if err != nil || info.ProtocolVersion != "2025-11-25" || info.ProtocolMode != "legacy" {
		t.Fatalf("info=%+v err=%v", info, err)
	}
}

func TestLegacyWriteDoesNotReplayExpiredSession(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req modernRPC
		json.NewDecoder(r.Body).Decode(&req)
		if req.Method == "server/discover" {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"error":{"code":-32601,"message":"method not found"}}`, req.ID)
			return
		}
		switch req.Method {
		case "initialize":
			w.Header().Set("Mcp-Session-Id", "legacy")
			fixtureReply(w, req.ID, fixtureInfo)
		case "notifications/initialized":
			w.WriteHeader(http.StatusAccepted)
		case "tools/call":
			calls.Add(1)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	_, err := New(srv.URL, nil).CallTool("write", nil)
	if err == nil || calls.Load() != 1 {
		t.Fatalf("calls=%d err=%v", calls.Load(), err)
	}
}

func TestLegacyFailedHandshakeCanReconnect(t *testing.T) {
	for _, invalid := range []string{`not-json`, `{"jsonrpc":"2.0","result":[]}`, `{"jsonrpc":"2.0","result":{"protocolVersion":"2099-01-01"}}`} {
		t.Run(invalid, func(t *testing.T) {
			var initializations atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req modernRPC
				json.NewDecoder(r.Body).Decode(&req)
				switch req.Method {
				case "server/discover":
					w.WriteHeader(http.StatusNotFound)
				case "initialize":
					if initializations.Add(1) == 1 {
						fmt.Fprint(w, invalid)
					} else {
						fixtureReply(w, req.ID, fixtureInfo)
					}
				case "notifications/initialized":
					w.WriteHeader(http.StatusAccepted)
				default:
					t.Errorf("unexpected %s", req.Method)
				}
			}))
			defer srv.Close()
			client := New(srv.URL, nil)
			defer client.Close()
			if _, err := client.Connect(t.Context()); err == nil {
				t.Fatal("invalid handshake marked connected")
			}
			if _, err := client.Connect(t.Context()); err != nil || initializations.Load() != 2 {
				t.Fatalf("could not reconnect: initializations=%d err=%v", initializations.Load(), err)
			}
		})
	}
}
