package domain

// SandboxReferences is the read model of everything that uses one sandbox
// asset, grouped by kind. Blockers (Q19) are the references that prevent a
// driver switch: the LOOPs currently bound to the sandbox and the enabled
// schedule jobs that actually depend on it. Repository preferences, chat
// hand-picks and soft preferences are displayed but never block.
type SandboxReferences struct {
	Loops        []SandboxLoopReference        `json:"loops"`
	ScheduleJobs []SandboxScheduleJobReference `json:"scheduleJobs"`
	Repositories []SandboxRepositoryReference  `json:"repositories"`
}

type SandboxLoopReference struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Shared bool   `json:"shared,omitempty"`
}

type SandboxScheduleJobReference struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Kind is trigger (a LOOP dispatch job) or shared (a published shared task).
	Kind string `json:"kind"`
}

type SandboxRepositoryReference struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Total counts every reference of every kind.
func (r SandboxReferences) Total() int {
	return len(r.Loops) + len(r.ScheduleJobs) + len(r.Repositories)
}

// BlockerCount counts the blocking references (Q19): explicitly bound LOOPs
// plus enabled schedule-job dependencies.
func (r SandboxReferences) BlockerCount() int {
	return len(r.Loops) + len(r.ScheduleJobs)
}
