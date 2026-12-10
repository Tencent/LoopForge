package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/preview"
	"agentflow/internal/runtime"

	"golang.org/x/net/http2"
)

func (d *Daemon) previewLoop(ctx context.Context, previewConnection string) {
	header := http.Header{}
	header.Set(preview.RunnerTunnelConnection, previewConnection)
	backoff := controlReconnectMin
	for ctx.Err() == nil {
		ws, err := d.client.openSocket(ctx, preview.RunnerTunnelPath, header.Clone())
		if err == nil {
			conn := preview.NewRunnerTunnelConn(ws)
			stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
			server := http2.Server{
				MaxConcurrentStreams: preview.RunnerTunnelConcurrency,
				ReadIdleTimeout:      30 * time.Second,
				WriteByteTimeout:     15 * time.Second,
			}
			server.ServeConn(conn, &http2.ServeConnOpts{
				Context: ctx,
				Handler: http.HandlerFunc(d.servePreviewStream),
			})
			stop()
			_ = conn.Close()
			backoff = controlReconnectMin
		} else if ctx.Err() == nil {
			log.Printf("preview websocket connect: %v", err)
			backoff = min(backoff*2, controlReconnectMax)
		}
		if !waitContext(ctx, backoff) {
			return
		}
	}
}

func (d *Daemon) servePreviewStream(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || r.URL.Path != preview.RunnerTunnelRequestPath {
		http.NotFound(w, r)
		return
	}
	var request domain.RunnerWorkspaceRequest
	r.Body = http.MaxBytesReader(w, r.Body, 20<<20)
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil || !request.IsBrowserPreview() || request.Browser.Ensure {
		http.Error(w, "invalid preview request", http.StatusBadRequest)
		return
	}
	d.updateMu.RLock()
	defer d.updateMu.RUnlock()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Trailer", preview.RunnerTunnelBodyError)

	state, body, err := d.openPreviewStream(r.Context(), request)
	reply := preview.RunnerTunnelReply{State: state}
	if body != nil {
		defer body.Close()
	}
	if err != nil {
		reply.Error = err.Error()
	}
	if err := json.NewEncoder(w).Encode(reply); err != nil || body == nil {
		return
	}
	if _, err := io.Copy(w, io.LimitReader(body, runtime.DevServerTunnelBodyLimit+1)); err != nil {
		w.Header().Set(preview.RunnerTunnelBodyError, "1")
	}
}

func (d *Daemon) openPreviewStream(ctx context.Context, request domain.RunnerWorkspaceRequest) (domain.BrowserState, io.ReadCloser, error) {
	if d.updateReady.Load() {
		return domain.BrowserState{Available: true, Reason: "Runner 即将重启，请稍后重试"}, nil, nil
	}
	ctx = d.withDockerRunnerHelperWait(ctx)
	d.touchRunSandboxes(request.RunID)
	if request.Browser.Operation == "http" {
		return runtime.OpenDevServerHTTP(ctx, request.RunID, request.Browser.HTTP)
	}
	state, err := runtime.HandleBrowser(ctx, request.RunID, *request.Browser)
	if state.HTTP == nil {
		return state, nil, err
	}
	body := bytes.NewReader(state.HTTP.Body)
	state.HTTP.Body = nil
	return state, io.NopCloser(body), err
}
