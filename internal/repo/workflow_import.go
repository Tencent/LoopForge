package repo

import (
	"fmt"

	"agentflow/internal/domain"

	"gorm.io/gorm"
)

// CreateWorkflowPackage commits the new private draft and all of its new
// dependencies together. IDs have already been allocated by the importer.
func (r *CatalogRepo) CreateWorkflowPackage(pkg GenericTemplate, sandbox *domain.SandboxProfile) (domain.WorkflowDefinition, error) {
	var saved domain.WorkflowDefinition
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		catalog := *r
		catalog.deps = &deps{DB: tx}
		if _, exists := catalog.Workflow(pkg.Workflow.ID); exists {
			return fmt.Errorf("LOOP ID already exists")
		}
		if sandbox != nil {
			if _, exists := catalog.Sandbox(sandbox.ID); exists || sandbox.ProjectID != pkg.Workflow.ProjectID || sandbox.ID != pkg.Workflow.SandboxProfileID {
				return fmt.Errorf("invalid project sandbox")
			}
			if err := catalog.PutSandbox(*sandbox); err != nil {
				return err
			}
		}
		for _, rule := range pkg.Rules {
			if _, exists := catalog.Rule(rule.ID); exists {
				return fmt.Errorf("rule ID already exists")
			}
			if err := catalog.PutRule(rule); err != nil {
				return err
			}
		}
		for _, skill := range pkg.Skills {
			if len(skill.Files) > 0 {
				files := make([]SkillFileInput, 0, len(skill.Files))
				for path, content := range skill.Files {
					files = append(files, SkillFileInput{Path: path, Content: []byte(content)})
				}
				skill.Files = nil
				if err := catalog.PutSkillSnapshot(skill, files, true); err != nil {
					return err
				}
			} else if err := catalog.CreateSkill(skill); err != nil {
				return err
			}
		}
		for _, role := range pkg.Agents {
			if _, exists := catalog.Agent(role.ID); exists {
				return fmt.Errorf("role ID already exists")
			}
			if err := catalog.PutAgent(role); err != nil {
				return err
			}
		}
		if err := catalog.ValidateWorkflowAgentScopes(pkg.Workflow); err != nil {
			return err
		}
		if err := catalog.PutWorkflow(pkg.Workflow); err != nil {
			return err
		}
		var ok bool
		saved, ok = catalog.storedWorkflow(pkg.Workflow.ID)
		if !ok {
			return fmt.Errorf("could not read imported LOOP")
		}
		return nil
	})
	return saved, err
}
