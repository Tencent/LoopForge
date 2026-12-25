package httpapi

import (
	"encoding/json"
	"io"
	"net/http"

	"agentflow/internal/repo"
	"github.com/gin-gonic/gin"
)

func (h *projectsHandlers) patchMembers(c *gin.Context) {
	var uid int64
	admin := !authRequired()
	if !admin {
		user, ok := h.requestUser(c.Request, true)
		if !ok {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
			return
		}
		if !requireWriteOrigin(c) {
			return
		}
		uid, admin = user.ID, h.isPlatformAdmin(c.Request)
	}
	var patch repo.ProjectMemberPatch
	dec := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, defaultJSONBodyLimit))
	dec.DisallowUnknownFields()
	if dec.Decode(&patch) != nil || dec.Decode(new(any)) != io.EOF {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid project member patch"})
		return
	}
	p, err := h.repo.PatchProjectMembers(c.Param("id"), uid, admin, patch)
	if err != nil {
		respond(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"projectId": p.ID, "ownerId": p.OwnerID, "members": p.Members, "membersVersion": p.MembersVersion})
}
