package domain

import "time"

// Runner resources are sampled on demand over the authenticated control socket.
// No path, process argument, environment variable or Docker command crosses it.
const RunnerWorkspaceOperationResources = "runner_resources"

type ResourceQuery struct {
	Sizes   bool     `json:"sizes,omitempty"`
	Release string   `json:"release,omitempty"`
	IDs     []string `json:"ids,omitempty"`
}

type ContainerUsage struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	State    string    `json:"state"`
	Created  time.Time `json:"created"`
	CPU      *float64  `json:"cpu,omitempty"`
	Memory   *uint64   `json:"memory,omitempty"`
	Writable *int64    `json:"writable,omitempty"`
}
type WorkspaceUsage struct {
	RunID      string           `json:"runId"`
	Exists     bool             `json:"exists"`
	Bytes      *int64           `json:"bytes,omitempty"`
	Containers []ContainerUsage `json:"containers"`
	LastUsed   *time.Time       `json:"lastUsed,omitempty"`
	Busy       bool             `json:"busy,omitempty"`
}
type MachineUsage struct {
	At         time.Time        `json:"at"`
	Cores      int              `json:"cores"`
	CPU        *float64         `json:"cpu,omitempty"`
	Load       string           `json:"load,omitempty"`
	Memory     uint64           `json:"memory,omitempty"`
	Available  uint64           `json:"available,omitempty"`
	Disk       uint64           `json:"disk,omitempty"`
	Free       uint64           `json:"free,omitempty"`
	Workspaces []WorkspaceUsage `json:"workspaces"`
	Partial    bool             `json:"partial,omitempty"`
}
