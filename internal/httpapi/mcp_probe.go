package httpapi

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"agentflow/internal/mcpclient"

	"github.com/gin-gonic/gin"
)

const mcpProbeTimeout = 8 * time.Second

func (h *mcpHandlers) probeMCPServer(c *gin.Context) {
	actor, ok := h.requestUser(c.Request, true)
	if !ok || actor.ID <= 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录后测试 MCP"})
		return
	}
	server, found := h.repo.MCPServer(strings.TrimSpace(c.Param("id")))
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"error": "MCP 不存在"})
		return
	}
	if !h.allowMCPServerWrite(c, server) {
		return
	}
	if !strings.EqualFold(strings.TrimSpace(server.Transport), "http") {
		c.JSON(http.StatusOK, gin.H{"code": "transport"})
		return
	}
	target, err := url.Parse(strings.TrimSpace(server.URL))
	if err != nil || target.Hostname() == "" || target.User != nil || (target.Scheme != "https" && target.Scheme != "http") {
		c.JSON(http.StatusOK, gin.H{"code": "url"})
		return
	}
	user, ok := h.repo.User(actor.ID)
	if !ok || user.Disabled() {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录后测试 MCP"})
		return
	}
	bound, err := bindAssistantMCP(h.repo, server, user)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"code": "credential"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), mcpProbeTimeout)
	defer cancel()
	// A probe runs on the control plane. Apply the existing control-plane
	// egress policy and keep MCP's same-origin redirect policy. This endpoint
	// only initializes a session and lists tools, with no tool calls.
	client := mcpclient.New(bound.URL, bound.Headers).WithTimeout(mcpProbeTimeout).
		WithTransport(newApprovalEgressClient(mcpProbeTimeout).Transport)
	tools, err := client.ListToolsContext(ctx)
	if err != nil {
		c.JSON(http.StatusOK, mcpProbeFailure(err))
		return
	}
	c.JSON(http.StatusOK, gin.H{"code": "ok", "toolCount": len(tools)})
}

// Neither headers nor the remote response body belong in a diagnostic sent
// to the browser. A remote may echo credentials in an error or in tool names.
func mcpProbeFailure(err error) gin.H {
	var policy errApprovalPolicyBlocked
	var httpErr *mcpclient.HTTPError
	var rpcErr *mcpclient.RPCError
	var netErr net.Error
	switch {
	case errors.As(err, &policy):
		return gin.H{"code": "egress"}
	case errors.As(err, &httpErr):
		return gin.H{"code": "http", "httpStatus": httpErr.StatusCode}
	case errors.As(err, &rpcErr):
		return gin.H{"code": "protocol", "rpcCode": rpcErr.Code}
	case errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout()):
		return gin.H{"code": "timeout"}
	default:
		return gin.H{"code": "connection"}
	}
}
