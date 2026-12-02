package engine

import (
	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"fmt"
	"path/filepath"
	"strings"
)

func readyNodes(wf domain.WorkflowDefinition, r domain.Run) []domain.WorkflowNode {
	out := []domain.WorkflowNode{}
	for _, n := range wf.Nodes {
		if r.Nodes[n.ID] == nil || r.Nodes[n.ID].Status != "pending" {
			continue
		}
		ready, _, _ := nodeReadiness(wf, r, n)
		if ready {
			out = append(out, n)
		}
	}
	return out
}

func latestWorkflowDefinition(st *repo.Store, id string) (domain.WorkflowDefinition, bool) {
	if st == nil || strings.TrimSpace(id) == "" {
		return domain.WorkflowDefinition{}, false
	}
	return st.Workflow(id)
}

func workflowForRun(s *repo.Store, run domain.Run) domain.WorkflowDefinition {
	if run.WorkflowSnapshot.ID != "" {
		// Compatibility: runs created before sandbox ownership moved to the
		// workflow may have a frozen snapshot without sandboxProfileId. Keep
		// the frozen graph and use the default sandbox so retries and
		// approvals do not depend on later workflow edits.
		return defaultWorkflowSandboxProfile(run.WorkflowSnapshot)
	}
	wf, _ := latestWorkflowDefinition(s, run.WorkflowID)
	return defaultWorkflowSandboxProfile(wf)
}

func defaultWorkflowSandboxProfile(wf domain.WorkflowDefinition) domain.WorkflowDefinition {
	if strings.TrimSpace(wf.SandboxProfileID) == "" {
		wf.SandboxProfileID = repo.DefaultSandboxProfileID
	}
	return wf
}

func ancestors(wf domain.WorkflowDefinition, start string) map[string]bool {
	incoming := map[string][]string{}
	for _, edge := range wf.Edges {
		incoming[edge.Target] = append(incoming[edge.Target], edge.Source)
	}
	out := map[string]bool{}
	var walk func(string)
	walk = func(id string) {
		for _, src := range incoming[id] {
			if !out[src] {
				out[src] = true
				walk(src)
			}
		}
	}
	walk(start)
	return out
}

func descendants(wf domain.WorkflowDefinition, start string) map[string]bool {
	out := map[string]bool{}
	changed := true
	for changed {
		changed = false
		for _, e := range wf.Edges {
			if e.Source == start || out[e.Source] {
				if !out[e.Target] {
					out[e.Target] = true
					changed = true
				}
			}
		}
	}
	return out
}

func replayUpstreamSucceeded(run domain.Run, nodeID string) bool {
	return workflowUpstreamSucceeded(run.WorkflowSnapshot, run, nodeID)
}

func workflowUpstreamSucceeded(wf domain.WorkflowDefinition, run domain.Run, nodeID string) bool {
	for _, n := range wf.Nodes {
		if n.ID == nodeID {
			ready, _, _ := nodeReadiness(wf, run, n)
			if !ready {
				return false
			}
			break
		}
	}
	seen := map[string]bool{nodeID: true}
	queue := []string{nodeID}
	for len(queue) > 0 {
		target := queue[0]
		queue = queue[1:]
		for _, edge := range wf.Edges {
			if edge.Target != target || seen[edge.Source] {
				continue
			}
			upstream := run.Nodes[edge.Source]
			if upstream == nil || (upstream.Status != "succeeded" && upstream.Status != "skipped") {
				return false
			}
			seen[edge.Source] = true
			queue = append(queue, edge.Source)
		}
	}
	return true
}

func allSucceeded(wf domain.WorkflowDefinition, r domain.Run) bool {
	successfulSink := false
	hasOutgoing := map[string]bool{}
	for _, edge := range wf.Edges {
		hasOutgoing[edge.Source] = true
	}
	for _, definition := range wf.Nodes {
		n := r.Nodes[definition.ID]
		if n == nil || (n.Status != "succeeded" && n.Status != "skipped") {
			return false
		}
		if n.Status == "succeeded" && !hasOutgoing[definition.ID] {
			successfulSink = true
		}
	}
	return len(wf.Nodes) == 0 || successfulSink
}

func allRoutingFinished(wf domain.WorkflowDefinition, r domain.Run) bool {
	if len(wf.Nodes) == 0 {
		return false
	}
	for _, node := range wf.Nodes {
		nr := r.Nodes[node.ID]
		if nr == nil || (nr.Status != "succeeded" && nr.Status != "skipped") {
			return false
		}
	}
	return true
}

// firstNodeWithStatus returns the first node, in workflow definition order,
// whose run state has the given status. Run nodes absent from the definition
// are ignored.
func firstNodeWithStatus(wf domain.WorkflowDefinition, r domain.Run, status string) (domain.WorkflowNode, bool) {
	for _, definition := range wf.Nodes {
		if n := r.Nodes[definition.ID]; n != nil && n.Status == status {
			return definition, true
		}
	}
	return domain.WorkflowNode{}, false
}

func hasWaiting(wf domain.WorkflowDefinition, r domain.Run) bool {
	_, ok := firstNodeWithStatus(wf, r, "waiting_approval")
	return ok
}

// cancelledNode returns a node stopped by a cancel that nothing will run
// again unless an operator resumes it.
func cancelledNode(wf domain.WorkflowDefinition, r domain.Run) (domain.WorkflowNode, bool) {
	return firstNodeWithStatus(wf, r, "cancelled")
}

func hasFailed(wf domain.WorkflowDefinition, r domain.Run) bool {
	_, ok := firstNodeWithStatus(wf, r, "failed")
	return ok
}

func validate(wf domain.WorkflowDefinition) error {
	return validateWithStore(nil, wf)
}

// ValidateWorkflowForSave is the save-time validator HTTP handlers call: it
// checks roles against the store and the whole graph, exactly as a run does.
// ValidateWorkflowRoutingWithStore alone checks only routing rules.
func ValidateWorkflowForSave(st *repo.Store, wf domain.WorkflowDefinition) error {
	return validateGraphAndRouting(st, wf)
}

func validateWithStore(st *repo.Store, wf domain.WorkflowDefinition) error {
	if err := domain.ValidateWorkflowKnowledge(wf); err != nil {
		return err
	}
	if err := domain.ValidateWorkflowPreparation(wf); err != nil {
		return err
	}
	if strings.TrimSpace(wf.SandboxProfileID) == "" {
		return fmt.Errorf("workflow sandbox profile is required")
	}
	ids := map[string]bool{}
	for _, n := range wf.Nodes {
		if n.ID == "" {
			return fmt.Errorf("node id is required")
		}
		if ids[n.ID] {
			return fmt.Errorf("duplicate node %s", n.ID)
		}
		ids[n.ID] = true
		if err := validateNode(wf.ID, n); err != nil {
			return err
		}
	}
	for _, n := range wf.Nodes {
		if n.RejectTo != "" && !ids[n.RejectTo] {
			return fmt.Errorf("node %s reject target not found", n.ID)
		}
		if n.OnFailure == "reject" && n.RejectTo == "" {
			return fmt.Errorf("node %s reject target is required", n.ID)
		}
	}
	var routingErr error
	if st != nil {
		routingErr = ValidateWorkflowRoutingWithStore(st, wf)
	} else {
		routingErr = validateRouting(wf)
	}
	if routingErr != nil {
		return routingErr
	}
	return validateDAG(ids, wf.Edges)
}

// validateGraphAndRouting checks the graph shape before routing. Routing only
// inspects edges that carry a condition, so a dangling or duplicated edge
// would otherwise be saved as long as no conditional edge pointed at the
// missing node.
func validateGraphAndRouting(st *repo.Store, wf domain.WorkflowDefinition) error {
	if err := validateDAG(wfNodeIDs(wf), wf.Edges); err != nil {
		return err
	}
	if st != nil {
		return ValidateWorkflowRoutingWithStore(st, wf)
	}
	return validateRouting(wf)
}

func wfNodeIDs(wf domain.WorkflowDefinition) map[string]bool {
	ids := make(map[string]bool, len(wf.Nodes))
	for _, n := range wf.Nodes {
		ids[n.ID] = true
	}
	return ids
}

// validateNode checks one node's own fields: its type-specific settings, the
// onFailure/executionScope/retryStrategy enums and its artifact contracts.
// workflowID guards sop nodes against referencing their own workflow.
func validateNode(workflowID string, n domain.WorkflowNode) error {
	switch n.Type {
	case "agent", "approval":
	case "sop":
		if strings.TrimSpace(n.SOPWorkflowID) == "" {
			return fmt.Errorf("node %s sopWorkflowId is required", n.ID)
		}
		if strings.TrimSpace(n.SOPWorkflowID) == strings.TrimSpace(workflowID) {
			return fmt.Errorf("node %s cannot reference its own workflow", n.ID)
		}
	case "script", "command":
		language := n.ScriptLanguage
		script := n.Script
		if n.Type == "command" {
			language, script = "shell", n.Command
		}
		if language == "" {
			language = "shell"
		}
		if language != "shell" && language != "python" {
			return fmt.Errorf("node %s has invalid scriptLanguage %q", n.ID, language)
		}
		if strings.TrimSpace(script) == "" {
			return fmt.Errorf("node %s script is required", n.ID)
		}
	default:
		return fmt.Errorf("node %s has invalid type %q", n.ID, n.Type)
	}
	if n.OnFailure != "" && n.OnFailure != "fail" && n.OnFailure != "reject" && n.OnFailure != "human" && n.OnFailure != "loop" {
		return fmt.Errorf("node %s has invalid onFailure %q", n.ID, n.OnFailure)
	}
	if scope := strings.TrimSpace(n.ExecutionScope); scope != "" && scope != domain.ExecutionScopeRun && scope != domain.ExecutionScopeRepositories {
		return fmt.Errorf("node %s has invalid executionScope %q", n.ID, scope)
	}
	if n.RetryStrategy != "" && n.RetryStrategy != "targeted_fix" && n.RetryStrategy != "full_redo" {
		return fmt.Errorf("node %s has invalid retryStrategy %q", n.ID, n.RetryStrategy)
	}
	if err := validateJoinRule(n); err != nil {
		return err
	}
	artifactNames := map[string]bool{}
	for _, contract := range n.ArtifactOutputs {
		clean := filepath.Clean(contract.Path)
		if contract.Name == "" || clean == "." || filepath.IsAbs(clean) || strings.HasPrefix(clean, "..") {
			return fmt.Errorf("node %s has invalid artifact contract %q", n.ID, contract.Name)
		}
		if artifactNames[contract.Name] {
			return fmt.Errorf("node %s has duplicate artifact %s", n.ID, contract.Name)
		}
		artifactNames[contract.Name] = true
	}
	return nil
}

// validateDAG rejects edges that reference unknown node ids and, via Kahn's
// topological sort, any cycle among the nodes in ids.
func validateDAG(ids map[string]bool, edges []domain.WorkflowEdge) error {
	indegree := map[string]int{}
	adj := map[string][]string{}
	for _, e := range edges {
		if !ids[e.Source] || !ids[e.Target] {
			return fmt.Errorf("edge references missing node")
		}
		indegree[e.Target]++
		adj[e.Source] = append(adj[e.Source], e.Target)
	}
	q := []string{}
	for id := range ids {
		if indegree[id] == 0 {
			q = append(q, id)
		}
	}
	seen := 0
	for len(q) > 0 {
		x := q[0]
		q = q[1:]
		seen++
		for _, v := range adj[x] {
			indegree[v]--
			if indegree[v] == 0 {
				q = append(q, v)
			}
		}
	}
	if seen != len(ids) {
		return fmt.Errorf("workflow must be a DAG; use rejectTo for controlled rework")
	}
	return nil
}
