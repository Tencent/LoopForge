package engine

import (
	"agentflow/internal/domain"
	"agentflow/internal/opensandbox"
	"agentflow/internal/runtime"
)

// ExecutionResource reports placement and ownership independently of sandbox
// profiles. Drivers indicate compatibility, not a successful launch probe.
type ExecutionResource struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Kind         string   `json:"kind"`
	Ownership    string   `json:"ownership"`
	Online       bool     `json:"online"`
	Drivers      []string `json:"drivers"`
	Conversation bool     `json:"conversation"`
	Required     bool     `json:"required,omitempty"`
}

// ProjectPool returns only the active policy for this project. Never advertise
// global pool capacity or another project's machines as a fallback.
func (e *Engine) ProjectPool(project string) CloudRunnerPool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.cloudPool.serves(project) {
		return CloudRunnerPool{}
	}
	return CloudRunnerPool{Label: e.cloudPool.Label, Projects: []string{project}, Required: e.cloudPool.Required}
}

func resourceForRunner(r domain.Runner, kind, owner string) ExecutionResource {
	d := []string{}
	for _, driver := range []string{domain.SandboxDriverDocker, domain.SandboxDriverNative} {
		if r.SupportsRunnerSandbox(driver) {
			d = append(d, driver)
		}
	}
	return ExecutionResource{ID: r.ID, Name: r.Name, Kind: kind, Ownership: owner, Online: r.Status == domain.RunnerStatusOnline, Drivers: d, Conversation: r.SupportsConversationCLI()}
}

// ExecutionResources must be called after project read authorization. Runner
// visibility follows the same grants used for assignment. Never return paths,
// runtime inventory, credentials, internal labels or cross-project grants.
func (e *Engine) ExecutionResources(project string, user int64) []ExecutionResource {
	pool := e.ProjectPool(project)
	out := []ExecutionResource{}
	if !pool.Required {
		d := []string{domain.SandboxDriverDocker}
		if e.executes() && runtime.NativeSandboxAvailable(domain.SandboxDriverNative) {
			d = append(d, domain.SandboxDriverNative)
		}
		out = append(out, ExecutionResource{ID: "platform", Name: domain.PlatformRunnerName, Kind: "platform", Ownership: "platform", Drivers: d, Online: e.localPlatformOnline(), Conversation: true})
	}
	if pool.Label != "" {
		machines := e.eligiblePoolRunners(pool.Label)
		if len(machines) == 0 {
			out = append(out, ExecutionResource{ID: "cloud_pool", Name: "Cloud Runner", Kind: "cloud_pool", Ownership: "platform", Required: pool.Required, Drivers: []string{}})
		}
		for _, m := range machines {
			kind, owner := "cloud_pool", "external"
			if domain.IsOpenSandboxRunner(m.ID) {
				kind = "opensandbox"
				if !opensandbox.IsAttached(m.ID) {
					owner = "managed"
				}
			}
			res := resourceForRunner(m, kind, owner)
			res.Required = pool.Required
			out = append(out, res)
		}
	}
	for _, view := range e.repo.RunnersForUser(user, project) {
		owner := "shared"
		if view.OwnerUserID == user {
			owner = "personal"
		}
		res := resourceForRunner(view.Runner, "runner", owner)
		res.Conversation = res.Conversation && view.CanUseInConversation
		if view.CanUseInProject || res.Conversation {
			out = append(out, res)
		}
	}
	return out
}

// ProjectAvailability derives platform and chat status from the same eligible
// runners. A worker that can run a LOOP need not support a conversation.
type ProjectAvailability struct {
	Concurrency                              int
	Online, Configured, Required, NativeOnly bool
	Runners, Conversations                   int
}

func (e *Engine) ProjectAvailability(projectID string) ProjectAvailability {
	pool := e.ProjectPool(projectID)
	result := ProjectAvailability{Configured: pool.Label != "", Required: pool.Required}
	if result.Configured {
		allManaged := true
		for _, r := range e.eligiblePoolRunners(pool.Label) {
			result.Runners++
			result.Concurrency += max(1, r.MaxConcurrency)
			if r.SupportsConversationCLI() {
				result.Conversations++
				allManaged = allManaged && domain.IsOpenSandboxRunner(r.ID)
			}
		}
		result.NativeOnly = allManaged && result.Conversations > 0
	}
	result.Online = result.Runners > 0 || (!pool.Required && e.localPlatformOnline())
	return result
}
