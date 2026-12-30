package domain

import (
	"fmt"
	"slices"
	"strings"
)

// MCPRequirement describes an interface, never a connection. ServerID is a
// private, project-local selection, ignored when decoding a public package.
type MCPRequirement struct {
	ID          string               `json:"id"`
	Name        string               `json:"name"`
	Type        string               `json:"type"`
	Description string               `json:"description,omitempty"`
	Required    bool                 `json:"required"`
	Tools       []MCPToolRequirement `json:"tools,omitempty"`
	ServerID    string               `json:"serverId,omitempty"`
}
type MCPToolRequirement struct {
	Name       string            `json:"name"`
	Access     string            `json:"access"`
	Parameters map[string]string `json:"parameters,omitempty"`
}

func (m MCPRequirement) Validate() error {
	if ValidateResourceID(m.ID) != nil || strings.TrimSpace(m.Name) == "" || !slices.Contains([]string{"standard", "business", "private"}, m.Type) {
		return fmt.Errorf("无效的 MCP 依赖 %q", m.ID)
	}
	seen := map[string]bool{}
	for _, tool := range m.Tools {
		if strings.TrimSpace(tool.Name) == "" || seen[tool.Name] || (tool.Access != "read" && tool.Access != "write") {
			return fmt.Errorf("请检查 MCP %q 的工具名和访问方式", m.Name)
		}
		seen[tool.Name] = true
		for key, kind := range tool.Parameters {
			if strings.TrimSpace(key) == "" || !slices.Contains([]string{"string", "boolean", "integer", "number", "array", "object"}, kind) {
				return fmt.Errorf("工具 %q 包含无效的参数声明", tool.Name)
			}
		}
	}
	return nil
}
