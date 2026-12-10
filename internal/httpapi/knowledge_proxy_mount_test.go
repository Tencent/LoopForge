package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/knowledge"

	"github.com/gin-gonic/gin"
)

// A proxy token minted for the executor's personal connector must be refused
// when the run's explicit override selected different refs: resolveNodeAssets
// never mounted that connector, so the proxy must not serve it either.
func TestProxyMCPRefusesConnectorOutsideRunOverride(t *testing.T) {
	s, _, _, _ := newKnowledgeTestServer(t)
	ale := domain.TelemetryContext{ProjectID: "default", ResponsibleUserID: 7, KnowledgeUserID: 7}
	override := []domain.KnowledgeRef{{ConnectorID: "wk-mine", Mode: "all"}}
	ale.KnowledgeRefs = &override
	_ = s.PutRun(domain.Run{
		ID:               "run-proxy-override",
		Status:           "running",
		ExecutionContext: ale,
		Nodes:            map[string]*domain.NodeRun{"n1": {NodeID: "n1", Status: "running", Attempt: 1}},
	})
	call := func(connectorID string) *httptest.ResponseRecorder {
		tok, err := knowledge.SignProxyToken(knowledge.ProxyClaims{
			RunID: "run-proxy-override", NodeID: "n1", Attempt: 1, ProjectID: "default", UserID: 7,
			Ref: &domain.KnowledgeRef{ConnectorID: connectorID, Mode: "all"},
		}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		gc, _ := gin.CreateTestContext(rec)
		gc.Request = httptest.NewRequest(http.MethodPost, knowledge.ProxyPath, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
		gc.Request.Header.Set("Authorization", "Bearer "+tok)
		kh := &knowledgeHandlers{deps: &deps{repo: s}}
		kh.proxyMCP(gc)
		return rec
	}
	if rec := call("wk-other"); rec.Code != http.StatusForbidden {
		t.Fatalf("connector outside the run override must be rejected, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec := call("wk-mine"); rec.Code != http.StatusOK {
		t.Fatalf("connector in the run override must pass the mount check, got %d (%s)", rec.Code, rec.Body.String())
	}

	// Without consent at all the existing gate rejects every connector.
	noConsent := domain.TelemetryContext{ProjectID: "default", ResponsibleUserID: 7}
	_ = s.PutRun(domain.Run{
		ID:               "run-proxy-no-consent",
		Status:           "running",
		ExecutionContext: noConsent,
		Nodes:            map[string]*domain.NodeRun{"n1": {NodeID: "n1", Status: "running", Attempt: 1}},
	})
	tok, err := knowledge.SignProxyToken(knowledge.ProxyClaims{
		RunID: "run-proxy-no-consent", NodeID: "n1", Attempt: 1, ProjectID: "default", UserID: 7,
		Ref: &domain.KnowledgeRef{ConnectorID: "wk-mine", Mode: "all"},
	}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	gc, _ := gin.CreateTestContext(rec)
	gc.Request = httptest.NewRequest(http.MethodPost, knowledge.ProxyPath, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	gc.Request.Header.Set("Authorization", "Bearer "+tok)
	kh := &knowledgeHandlers{deps: &deps{repo: s}}
	kh.proxyMCP(gc)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("run without the executor's consent must reject the proxy, got %d (%s)", rec.Code, rec.Body.String())
	}
}

// Without a run-level override the proxy follows the same union the asset
// bundle uses: the node's own references plus, when the role has its knowledge
// base on, every enabled connector of the executor. A connector outside that
// set was never mounted, so the proxy must refuse it.
func TestProxyMCPRefusesConnectorTheNodeDidNotMount(t *testing.T) {
	s, _, _, _ := newKnowledgeTestServer(t)
	ale := domain.TelemetryContext{ProjectID: "default", ResponsibleUserID: 7, KnowledgeUserID: 7}
	wf := domain.WorkflowDefinition{ID: "wf-mount", Name: "mount", ProjectID: "default", Nodes: []domain.WorkflowNode{
		{ID: "n1", Type: "agent", AgentID: "role-node-refs", KnowledgeRefs: []domain.KnowledgeRef{{ConnectorID: "wk-b", Mode: "all"}}},
		{ID: "n2", Type: "agent", AgentID: "role-with-role-refs", KnowledgeRefs: []domain.KnowledgeRef{{ConnectorID: "wk-b", Mode: "all"}}},
		{ID: "n3", Type: "agent", AgentID: "role-with-knowledge-base", KnowledgeRefs: []domain.KnowledgeRef{{ConnectorID: "wk-b", Mode: "all"}}},
	}}
	_ = s.PutRun(domain.Run{
		ID: "run-proxy-mount", Status: "running", WorkflowSnapshot: wf,
		ExecutionContext: ale,
		Nodes: map[string]*domain.NodeRun{
			"n1": {NodeID: "n1", Status: "running", Attempt: 1},
			"n2": {NodeID: "n2", Status: "running", Attempt: 1},
			"n3": {NodeID: "n3", Status: "running", Attempt: 1},
		},
	})
	call := func(nodeID, connectorID string) int {
		tok, err := knowledge.SignProxyToken(knowledge.ProxyClaims{
			RunID: "run-proxy-mount", NodeID: nodeID, Attempt: 1, ProjectID: "default", UserID: 7,
			Ref: &domain.KnowledgeRef{ConnectorID: connectorID, Mode: "all"},
		}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		gc, _ := gin.CreateTestContext(rec)
		gc.Request = httptest.NewRequest(http.MethodPost, knowledge.ProxyPath, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
		gc.Request.Header.Set("Authorization", "Bearer "+tok)
		kh := &knowledgeHandlers{deps: &deps{repo: s}}
		kh.proxyMCP(gc)
		return rec.Code
	}
	for _, c := range []struct {
		node, connector string
		want            int
	}{
		{"n1", "wk-b", http.StatusOK},                     // the node's own reference
		{"n1", "wk-not-referenced", http.StatusForbidden}, // never mounted for this node
		{"n3", "wk-not-referenced", http.StatusForbidden}, // role toggle off: node refs only
	} {
		if got := call(c.node, c.connector); got != c.want {
			t.Fatalf("node %s connector %s: got %d, want %d", c.node, c.connector, got, c.want)
		}
	}
}
