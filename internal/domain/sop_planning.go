package domain

// The delivery planner and the engine exchange the same read-only preflight
// view. Keep this contract free of execution and persistence dependencies.
type SOPRunPreflight struct {
	WorkflowID        string                   `json:"workflowId"`
	ResponsibleUser   string                   `json:"responsibleUser,omitempty"`
	Steps             []SOPPreflightStep       `json:"steps,omitempty"`
	Edges             []SOPPreflightEdge       `json:"edges,omitempty"`
	Target            string                   `json:"target,omitempty"`
	Machine           string                   `json:"machine,omitempty"`
	Sandbox           string                   `json:"sandbox,omitempty"`
	AutoSandbox       bool                     `json:"autoSandbox,omitempty"`
	Executors         []SOPExecutorRequirement `json:"executors,omitempty"`
	Repositories      []string                 `json:"repositories"`
	RequirementChecks []SOPRequirementCheck    `json:"requirementChecks,omitempty"`
	Warnings          []string                 `json:"warnings,omitempty"`
	Blocker           string                   `json:"blocker,omitempty"`
}

type SOPPreflightStep struct {
	ID       string                  `json:"id"`
	Name     string                  `json:"name"`
	Type     string                  `json:"type"`
	Role     string                  `json:"role,omitempty"`
	Executor *SOPExecutorRequirement `json:"executor,omitempty"`
}

type SOPPreflightEdge struct {
	Source string `json:"source"`
	Target string `json:"target"`
}

type SOPRequirementCheck struct {
	Key    string `json:"key"`
	NodeID string `json:"nodeId,omitempty"`
	Status string `json:"status"` // configured, missing, pending
}

// SOPPlanAssets only exposes labels. In particular a caller may have permission
// to start a lane without owning its assignee's credentials or private tools.
type SOPPlanAssets struct {
	Roles              []string `json:"roles,omitempty"`
	Rules              []string `json:"rules,omitempty"`
	Skills             []string `json:"skills,omitempty"`
	Tools              []string `json:"tools,omitempty"`
	Gates              []string `json:"gates,omitempty"`
	Scripts            []string `json:"scripts,omitempty"`
	Knowledge          bool     `json:"knowledge,omitempty"`
	ProjectCredentials int      `json:"projectCredentials,omitempty"`
	Notifications      bool     `json:"notifications,omitempty"`
	Missing            []string `json:"missing,omitempty"`
	Fingerprint        string   `json:"-"`
}

type SOPExecutorRequirement struct {
	Kind             string `json:"kind,omitempty"`
	Name             string `json:"name"`
	Configured       bool   `json:"configured"`
	CredentialSource string `json:"credentialSource,omitempty"`
}
