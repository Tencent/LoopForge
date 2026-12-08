package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/preview"
	"agentflow/internal/runtime"

	"github.com/gin-gonic/gin"
	"golang.org/x/net/http2"
)

type runnerPreviewTunnel struct {
	*preview.RunnerTunnelConn
	client *http2.ClientConn
	queue  runnerPreviewQueue
}

const runnerPreviewBusyCode = "preview_busy"

var runnerPreviewBusyResponse = domain.RunnerWorkspaceResponse{
	Status: http.StatusServiceUnavailable, Code: runnerPreviewBusyCode, Error: errRunnerPreviewBusy.Error(),
}

func (h *runnersHandlers) runnerPreviewConnect(c *gin.Context) {
	runner, ok := h.runnerSessionAuth(c)
	if !ok {
		return
	}
	hub := h.runnerControls
	hub.mu.Lock()
	control := hub.conns[runner.ID]
	matchesControl := control != nil && !control.closed() && control.ownerUserID == runner.OwnerUserID &&
		control.previewConnection != "" && control.previewConnection == c.GetHeader(preview.RunnerTunnelConnection)
	hub.mu.Unlock()
	if !matchesControl || hub.handedOver.Load() {
		c.Status(http.StatusConflict)
		return
	}

	ws, err := runnerWSUpgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	conn := preview.NewRunnerTunnelConn(ws)
	defer conn.Close()
	transport := http2.Transport{
		AllowHTTP:          true,
		DisableCompression: true,
		ReadIdleTimeout:    30 * time.Second,
		WriteByteTimeout:   15 * time.Second,
	}
	client, err := transport.NewClientConn(conn)
	if err != nil {
		return
	}
	tunnel := &runnerPreviewTunnel{RunnerTunnelConn: conn, client: client}
	hub.mu.Lock()
	if hub.conns[runner.ID] != control || control.closed() || hub.handedOver.Load() {
		hub.mu.Unlock()
		return
	}
	old := control.preview
	control.preview = tunnel
	hub.mu.Unlock()
	if old != nil {
		_ = old.Close()
	}
	defer func() {
		hub.mu.Lock()
		if control.preview == tunnel {
			control.preview = nil
		}
		hub.mu.Unlock()
	}()

	select {
	case <-control.done:
	case <-tunnel.Done():
	case <-c.Request.Context().Done():
	}
}

func (h *runnerControlHub) previewTunnel(runnerID string) *runnerPreviewTunnel {
	h.mu.Lock()
	defer h.mu.Unlock()
	conn := h.conns[runnerID]
	if conn == nil || conn.closed() || h.handedOver.Load() || conn.preview == nil {
		return nil
	}
	select {
	case <-conn.preview.Done():
		return nil
	default:
		return conn.preview
	}
}

func (t *runnerPreviewTunnel) request(ctx context.Context, request domain.RunnerWorkspaceRequest) (domain.BrowserState, string, error) {
	release, err := t.queue.acquire(ctx, t.Done(), previewWorkspace(request), previewRequestSize(request), preview.RunnerTunnelConcurrency)
	if err != nil {
		return domain.BrowserState{}, "", err
	}
	defer release()
	data, err := json.Marshal(request)
	if err != nil {
		return domain.BrowserState{}, "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://runner"+preview.RunnerTunnelRequestPath, bytes.NewReader(data))
	if err != nil {
		return domain.BrowserState{}, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	response, err := t.client.RoundTrip(req)
	if err != nil {
		return domain.BrowserState{}, "", err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return domain.BrowserState{}, "", fmt.Errorf("runner preview returned HTTP %d", response.StatusCode)
	}
	reply, body, err := preview.ReadRunnerTunnelReply(response.Body)
	if err != nil {
		return domain.BrowserState{}, "", err
	}
	if reply.State.HTTP != nil {
		reply.State = runtime.ReadDevServerResponse(reply.State, body)
		if response.Trailer.Get(preview.RunnerTunnelBodyError) != "" {
			reply.State.HTTP = nil
			reply.State.Reason = "读取开发服务器响应失败"
		}
	}
	return reply.State, reply.Error, nil
}

func (h *runnerControlHub) sendLegacyPreview(ctx context.Context, conn *runnerControlConn, request domain.RunnerWorkspaceRequest) (domain.RunnerWorkspaceResponse, bool, error) {
	release, err := conn.legacyPreview.acquire(ctx, conn.done, previewWorkspace(request), previewRequestSize(request), legacyPreviewConcurrency)
	if err == errRunnerPreviewBusy {
		return runnerPreviewBusyResponse, false, nil
	}
	if err != nil {
		return domain.RunnerWorkspaceResponse{}, false, err
	}
	defer release()
	retry := time.NewTimer(5 * time.Second)
	defer retry.Stop()
	for {
		response, sent, err := h.send(ctx, conn, request)
		if err != nil || response.Status != http.StatusTooManyRequests || response.Error != "too many workspace requests" {
			return response, sent, err
		}
		// Legacy runners reject this request before handling it. Only that
		// explicit rejection is safe to retry, including for preview POSTs.
		timer := time.NewTimer(200 * time.Millisecond)
		select {
		case <-timer.C:
			continue
		case <-retry.C:
			timer.Stop()
			return runnerPreviewBusyResponse, true, nil
		case <-conn.done:
			timer.Stop()
			return domain.RunnerWorkspaceResponse{}, false, errRunnerWorkspaceUnavailable
		case <-ctx.Done():
			timer.Stop()
			return domain.RunnerWorkspaceResponse{}, true, ctx.Err()
		}
	}
}

func previewWorkspace(request domain.RunnerWorkspaceRequest) string {
	if request.WorkspaceLayout == domain.RunnerWorkspaceLayoutShared && request.WorkspaceRunID != "" {
		return request.WorkspaceRunID
	}
	return request.RunID
}

func previewRequestSize(request domain.RunnerWorkspaceRequest) int {
	if request.Browser.HTTP != nil {
		return len(request.Browser.HTTP.Body)
	}
	return 0
}
