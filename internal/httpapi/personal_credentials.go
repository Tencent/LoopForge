package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"github.com/gin-gonic/gin"
)

type personalCredentialTarget struct {
	ProjectID   string                             `json:"projectId"`
	ProjectName string                             `json:"projectName"`
	WorkflowID  string                             `json:"workflowId"`
	Name        string                             `json:"name"`
	Revision    int                                `json:"revision"`
	Scope       string                             `json:"scope"`
	Bindings    []domain.PersonalCredentialBinding `json:"bindings"`
}

// Return only declarations the caller can use. The browser sends back the
// selected scope fingerprints, never a user ID to authorize on someone else's behalf.
func (h *usersHandlers) personalCredentialTargets(userID int64, admin bool) []personalCredentialTarget {
	projects := make(map[string]string)
	for _, project := range h.repo.Projects() {
		if use, _ := domain.ProjectCredentialAccess(project, userID, admin); use {
			projects[project.ID] = project.Name
		}
	}
	targets := []personalCredentialTarget{}
	for _, wf := range h.repo.Workflows() {
		name, ok := projects[wf.ProjectID]
		if !ok || wf.Generic || wf.Status == "archived" || len(wf.PersonalCredentialEnv) == 0 {
			continue
		}
		targets = append(targets, personalCredentialTarget{ProjectID: wf.ProjectID, ProjectName: name, WorkflowID: wf.ID, Name: wf.Name,
			Revision: wf.Revision, Scope: wf.PersonalCredentialScope(), Bindings: wf.PersonalCredentialEnv})
	}
	return targets
}

func validatePersonalGrants(input repo.PersonalCredentialInput, targets []personalCredentialTarget) error {
	available := make(map[string]bool)
	for _, target := range targets {
		for _, binding := range target.Bindings {
			if binding.Group != input.Name {
				continue
			}
			if _, found := input.Fields[binding.Field]; !found {
				available[target.Scope] = false
				break
			}
			available[target.Scope] = true
		}
	}
	for _, scope := range input.Scopes {
		if !available[scope] {
			return errors.New("请确认 LOOP 版本、项目权限和所需的凭据字段")
		}
	}
	return nil
}

func (h *usersHandlers) personalCredentials(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	user, ok := h.requestUser(c.Request, false)
	_, bearer := bearerToken(c.Request)
	if err != nil || id <= 0 || !ok || user.ID != id || bearer {
		c.JSON(http.StatusForbidden, gin.H{"error": "请登录后管理自己的个人凭据"})
		return
	}
	ctx := c.Request.Context()
	switch c.Request.Method {
	case http.MethodGet:
		var items []repo.PersonalCredential
		items, err = h.repo.PersonalCredentials(ctx, id)
		if err == nil {
			c.JSON(http.StatusOK, gin.H{"credentials": items, "targets": h.personalCredentialTargets(id, h.isPlatformAdmin(c.Request))})
			return
		}
	case http.MethodPut:
		var input repo.PersonalCredentialInput
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 512*1024)
		if c.ShouldBindJSON(&input) != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "个人凭据格式无效或超过大小限制"})
			return
		}
		if len(input.Scopes) > 0 {
			if err := validatePersonalGrants(input, h.personalCredentialTargets(id, h.isPlatformAdmin(c.Request))); err != nil {
				c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
				return
			}
		}
		var item repo.PersonalCredential
		item, err = h.repo.SavePersonalCredential(ctx, id, input)
		if err == nil {
			c.JSON(http.StatusOK, item)
			return
		}
	case http.MethodDelete:
		err = h.repo.DeletePersonalCredential(ctx, id, c.Param("name"), c.Query("version"))
		if err == nil {
			c.Status(http.StatusNoContent)
			return
		}
	}
	status := http.StatusBadRequest
	switch {
	case errors.Is(err, repo.ErrPersonalCredentialConflict):
		status = http.StatusConflict
	case errors.Is(err, repo.ErrPersonalCredentialStorage), errors.Is(err, repo.ErrProjectCredentialKey):
		status = http.StatusServiceUnavailable
	}
	c.JSON(status, gin.H{"error": err.Error()})
}
