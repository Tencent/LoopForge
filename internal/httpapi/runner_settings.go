package httpapi

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"agentflow/internal/repo"
	"github.com/gin-gonic/gin"
)

type runnerSettingEdit struct {
	repo.RunnerSetting
	Apply     bool   `json:"apply"`
	PreviewID string `json:"previewId"`
}

// The signature ties confirmation to the authenticated user, the operation,
// the current project membership and the exact before and after values.
func runnerSettingToken(secret string, actor int64, sharing bool, change repo.RunnerSettingChange, expires int64) string {
	mac := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(mac, "runner-settings/v1:%d:%t:%d:", actor, sharing, expires)
	_ = json.NewEncoder(mac).Encode(change)
	return strconv.FormatInt(expires, 10) + "." + hex.EncodeToString(mac.Sum(nil))
}

func (h *runnersHandlers) runnerSharingSave(c *gin.Context) { h.editRunnerSetting(c, true) }
func (h *runnersHandlers) runnerDefaultSave(c *gin.Context) { h.editRunnerSetting(c, false) }

func (h *runnersHandlers) editRunnerSetting(c *gin.Context, sharing bool) {
	c.Header("Cache-Control", "private, no-store")
	user, ok := h.requestUser(c.Request, true)
	if !ok || user == nil || user.ID <= 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录后管理执行机器"})
		return
	}
	if manualRunnerActor(c.Request, user.ID) == 0 {
		c.JSON(http.StatusForbidden, gin.H{"error": "不允许定时任务修改执行机器设置"})
		return
	}
	var edit runnerSettingEdit
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&edit) != nil || decoder.Decode(new(any)) != io.EOF {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请检查执行机器设置字段"})
		return
	}
	edit.ProjectID = strings.TrimSpace(edit.ProjectID)
	edit.RunnerID = strings.TrimSpace(edit.RunnerID)
	secret := h.getAuthClient().Config().SessionSecret
	var result struct {
		repo.RunnerSettingChange
		Applied   bool     `json:"applied"`
		PreviewID string   `json:"previewId,omitempty"`
		Warnings  []string `json:"warnings"`
	}
	err := h.repo.ReviewRunnerSetting(user.ID, sharing, edit.RunnerSetting, func(change repo.RunnerSettingChange) (bool, error) {
		result.RunnerSettingChange = change
		result.Warnings = []string{}
		if change.Changed && sharing {
			if change.After.Scope == "project" {
				result.Warnings = append(result.Warnings, "项目当前及以后新增的全部可写成员都可在此机器上执行代码")
			}
			if change.After.Scope == "members" {
				result.Warnings = append(result.Warnings, "指定的可写成员可在此机器上执行代码")
			}
			if change.ClearedDefaults > 0 {
				result.Warnings = append(result.Warnings, fmt.Sprintf("将清除 %d 个被撤权成员的项目默认机器，恢复共享不会自动恢复这些偏好", change.ClearedDefaults))
			}
		}
		now := time.Now().Unix()
		if !edit.Apply {
			if change.Changed {
				result.PreviewID = runnerSettingToken(secret, user.ID, sharing, change, now+600)
			}
			return false, nil
		}
		stamp, _, _ := strings.Cut(edit.PreviewID, ".")
		expires, err := strconv.ParseInt(stamp, 10, 64)
		if err != nil || expires <= now || !change.Changed || !hmac.Equal([]byte(edit.PreviewID), []byte(runnerSettingToken(secret, user.ID, sharing, change, expires))) {
			return false, HTTPError{http.StatusConflict, "预览已失效，请重新预览并确认设置"}
		}
		result.Applied = true
		return true, nil
	})
	if err != nil {
		var he HTTPError
		switch {
		case errors.As(err, &he):
			respond(c, err)
		case errors.Is(err, repo.ErrInvalidRunnerSetting):
			c.JSON(400, gin.H{"error": err.Error()})
		case errors.Is(err, repo.ErrRunnerUnavailable):
			c.JSON(409, gin.H{"error": err.Error()})
		default:
			runnerPreferenceError(c, err)
		}
		return
	}
	c.JSON(http.StatusOK, result)
}
