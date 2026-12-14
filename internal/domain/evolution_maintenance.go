package domain

import "time"

// MaintenanceCatalog is a request-local dependency graph. It never loads
// skill files, rule bodies or MCP connection details into the reader's view.
type MaintenanceCatalog struct {
	Workflows            map[string]WorkflowDefinition
	Roles                map[string]AgentDefinition
	Rules, Skills, Tools map[string]DependencyInfo
	Globals              map[string][]string
}

type DependencyInfo struct {
	ID, Name  string
	UpdatedAt time.Time
}
