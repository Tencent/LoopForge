package httpapi

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"agentflow/internal/runtime"

	"github.com/gin-gonic/gin"
)

// A CLI install outlives the browser request. Closing the page cancels the
// request context, and the download must keep going on the server.
const cliInstallTimeout = 10 * time.Minute

type cliInstallJob struct {
	done  chan struct{}
	state cliInstallResponse
}

type cliInstallResponse struct {
	Engine    string    `json:"engine"`
	Status    string    `json:"status"`
	Error     string    `json:"error,omitempty"`
	StartedAt time.Time `json:"startedAt,omitzero"`
	UpdatedAt time.Time `json:"updatedAt,omitzero"`
	runtime.CLIInstallProgress
}

var (
	// The lock protects the job registry and the snapshots served to clients.
	cliInstallJobsMu sync.Mutex
	cliInstallJobs   = map[string]*cliInstallJob{}
)

// installCLI downloads one allowlisted CLI onto this server after a conversation
// failed because it was missing. The body selects an engine id, not a package.
func (h *assistantHandlers) installCLI(c *gin.Context) {
	if _, ok := h.requestUser(c.Request, true); !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录后再安装 CLI"})
		return
	}
	var body struct {
		Engine string `json:"engine"`
	}
	if !decode(c, &body) {
		return
	}
	engine := assistantInstallEngine(body.Engine)
	if !runtime.OnDemandInstallable(engine) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "这个 CLI 不能从对话里安装"})
		return
	}
	c.Header("Cache-Control", "private, no-store")
	job := h.startCLIInstall(engine)
	if strings.EqualFold(strings.TrimSpace(c.GetHeader("Prefer")), "respond-async") {
		c.Header("Preference-Applied", "respond-async")
		if job == nil {
			c.JSON(http.StatusOK, cliInstallResponse{Engine: engine, Status: "installed"})
		} else {
			cliInstallJobsMu.Lock()
			state := job.state
			cliInstallJobsMu.Unlock()
			c.JSON(http.StatusAccepted, state)
		}
		return
	}

	// Older clients treat a successful POST as a completed installation.
	if job != nil {
		select {
		case <-job.done:
			if job.state.Error != "" {
				c.JSON(http.StatusBadGateway, gin.H{"error": job.state.Error})
				return
			}
		case <-c.Request.Context().Done():
			return
		}
	}
	c.JSON(http.StatusOK, gin.H{"engine": engine, "installed": true})
}

// cliInstallStatus reports an install that continues after the page is closed
// or reloaded. The button reads this instead of remembering the click locally.
func (h *assistantHandlers) cliInstallStatus(c *gin.Context) {
	if _, ok := h.requestUser(c.Request, true); !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录后再安装 CLI"})
		return
	}
	engine := assistantInstallEngine(c.Query("engine"))
	if !runtime.OnDemandInstallable(engine) && engine != runtime.AgentCLIZCode {
		c.JSON(http.StatusBadRequest, gin.H{"error": "这个 CLI 不能从对话里安装"})
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.JSON(http.StatusOK, h.cliInstallState(engine))
}

// cliInstallState is what a reloaded page should show for engine.
func (h *assistantHandlers) cliInstallState(engine string) cliInstallResponse {
	state := cliInstallResponse{Engine: engine, Status: "missing"}
	cliInstallJobsMu.Lock()
	if job := cliInstallJobs[engine]; job != nil {
		state = job.state
	}
	cliInstallJobsMu.Unlock()
	if state.Status == "installing" {
		return state
	}
	if _, err := resolveAssistantEngineBin(engine); err == nil {
		if state.Status == "installed" {
			return state
		}
		return cliInstallResponse{Engine: engine, Status: "installed"}
	}
	if state.Status == "failed" {
		return state
	}
	return cliInstallResponse{Engine: engine, Status: "missing"}
}

// startCLIInstall returns the in-flight install for engine, starting one when
// none is running. A finished attempt does not block the next click. The work
// uses a background context, so a disconnected browser does not stop npm or
// the provider installer.
func (h *assistantHandlers) startCLIInstall(engine string) *cliInstallJob {
	cliInstallJobsMu.Lock()
	defer cliInstallJobsMu.Unlock()
	if job := cliInstallJobs[engine]; job != nil && job.state.Status == "installing" {
		return job
	}
	if _, err := resolveAssistantEngineBin(engine); err == nil {
		return nil
	}
	now := time.Now().UTC()
	job := &cliInstallJob{
		done: make(chan struct{}),
		state: cliInstallResponse{
			Engine: engine, Status: "installing", StartedAt: now, UpdatedAt: now,
			CLIInstallProgress: runtime.CLIInstallProgress{Phase: runtime.CLIInstallWaiting},
		},
	}
	cliInstallJobs[engine] = job
	go h.runCLIInstall(engine, job)
	return job
}

func (h *assistantHandlers) runCLIInstall(engine string, job *cliInstallJob) {
	ctx, cancel := context.WithTimeout(context.Background(), cliInstallTimeout)
	defer cancel()
	_, err := runtime.InstallOnDemandCLIWithProgress(ctx, engine, job.report)
	if err == nil {
		job.report(runtime.CLIInstallProgress{Phase: runtime.CLIInstallVerifying})
		if _, resolveErr := resolveAssistantEngineBin(engine); resolveErr != nil {
			err = fmt.Errorf("安装结束后，会话仍无法找到 %s 可执行文件", assistantEngineLabel(engine))
		}
	}
	if err != nil {
		log.Printf("assistant CLI install %s: %v", engine, err)
	} else {
		if engine == assistantEngineCodeBuddy {
			// Discovery before the install cached an empty catalog.
			forgetCLIModels()
		}
		h.noteCLIInstalled(engine)
	}
	cliInstallJobsMu.Lock()
	job.state.Status = "installed"
	job.state.UpdatedAt = time.Now().UTC()
	if err != nil {
		job.state.Status = "failed"
		job.state.Error = err.Error()
	}
	close(job.done)
	cliInstallJobsMu.Unlock()
}

func (job *cliInstallJob) report(progress runtime.CLIInstallProgress) {
	cliInstallJobsMu.Lock()
	defer cliInstallJobsMu.Unlock()
	if job.state.CLIInstallProgress != progress {
		job.state.CLIInstallProgress = progress
		job.state.UpdatedAt = time.Now().UTC()
	}
}

// noteCLIInstalled replaces the failure the conversation stored before the
// CLI existed, including the generic generation message for that engine.
func (h *assistantHandlers) noteCLIInstalled(engine string) {
	if h == nil || h.repo == nil {
		return
	}
	missing := (assistantCLIMissingError{engine: engine}).Error()
	notice := assistantCLIInstalledNotice(engine)
	if err := h.repo.ReplaceInstalledCLIFailure(engine, missing, assistantGenerationFailedMessage, notice); err != nil {
		log.Printf("assistant CLI install notice %s: %v", engine, err)
	}
}

func assistantCLIInstalledNotice(engine string) string {
	return assistantEngineLabel(engine) + " 已安装，请重新发送。"
}

func assistantInstallEngine(id string) string {
	switch strings.TrimSpace(id) {
	case "claude", assistantEngineClaude:
		return assistantEngineClaude
	default:
		return strings.TrimSpace(id)
	}
}
