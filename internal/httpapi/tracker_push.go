package httpapi

import (
	"errors"
	"net/http"

	"agentflow/internal/apperr"
	"agentflow/internal/application/trackerpush"
	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/tracker"
	"github.com/gin-gonic/gin"
)

func trackerPushError(c *gin.Context, err error) {
	var access *trackerpush.AccessError
	var finish *trackerpush.FinalizeError
	switch {
	case errors.As(err, &access):
		trackerStoreError(c, access.Err)
		return
	case errors.As(err, &finish):
		if errors.Is(finish, repo.ErrTrackerChanged) {
			c.JSON(409, gin.H{"error": "回写期间需求发生变化，请核对本地和外部工单后重新预览。"})
			return
		}
		err = tracker.ErrPushUnverified
	}
	if _, ok := apperr.As(err); ok {
		respond(c, err)
		return
	}
	status, message := http.StatusBadGateway, "无法读取外部工单，请检查网络和项目配置。"
	switch err {
	case tracker.ErrTrackerUnconfigured:
		status, message = 409, "项目尚未关联外部工单服务。"
	case tracker.ErrTrackerConfig:
		status, message = 503, "服务端连接配置无效，请联系管理员。"
	case tracker.ErrPushDisabled:
		status, message = 409, "当前连接只读。请管理员确认项目授权并开启 writeBack。"
	case tracker.ErrPushConflict, tracker.ErrTrackerChanged, repo.ErrTrackerChanged:
		status, message = 409, "需求或外部工单已变化，请核对两端内容并重新预览。"
	case tracker.ErrPushFormat:
		status, message = 409, "外部正文包含复杂格式，自动替换会丢失内容。请在原工单中修改正文。"
	case tracker.ErrPushUnverified:
		message = "暂时无法确认回写结果。请先核对原工单，再重新导入或预览，避免重复提交。"
	case tracker.ErrPushRejected:
		status, message = 422, "目标字段无法写入，请检查编辑权限、字段格式和长度。"
	case tracker.ErrTrackerAuth:
		message = "外部工单服务拒绝访问，请核对项目账号权限。"
	case tracker.ErrTrackerThrottle:
		status, message = 429, "外部工单服务请求过于频繁，请稍后重试。"
	case repo.ErrTrackerBusy:
		status, message = 409, "该需求正在回写，请稍后刷新。"
	case repo.ErrJiraArchived, repo.ErrJiraPermission:
		trackerStoreError(c, err)
		return
	}
	c.JSON(status, gin.H{"error": message})
}

func (h issuesHandlers) previewTrackerPush(c *gin.Context) { h.trackerPush(c, false) }
func (h issuesHandlers) applyTrackerPush(c *gin.Context)   { h.trackerPush(c, true) }

func (h issuesHandlers) trackerPush(c *gin.Context, apply bool) {
	c.Header("Cache-Control", "private, no-store")
	var in struct {
		ProjectID string `json:"projectId"`
		Revision  string `json:"revision"`
		Confirmed bool   `json:"confirmed"`
	}
	if !decodeLimit(c, &in, 8<<10) {
		return
	}
	target := trackerpush.Target{ProjectID: in.ProjectID, IssueID: c.Param("id")}
	if user, ok := h.requestUser(c.Request, true); ok && user != nil {
		target.Actor = domain.User{ID: user.ID, LoginName: user.LoginName}
	}
	service := trackerpush.Service{Store: h.repo.IssuesRepo, Bind: tracker.BindFields}
	var result any
	var err error
	if apply {
		result, err = service.Apply(c.Request.Context(), target, in.Revision, in.Confirmed)
	} else {
		result, err = service.Preview(c.Request.Context(), target)
	}
	if err != nil {
		trackerPushError(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}
