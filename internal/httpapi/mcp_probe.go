package httpapi

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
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
	// The probe dials exactly like the assistant and the agent tool gateway do
	// when they call this MCP, so its verdict matches real use: private and
	// plain-HTTP endpoints are reachable, special-use addresses are not. It
	// only initializes a session and lists tools, with no tool calls.
	client := mcpclient.New(bound.URL, bound.Headers).WithTimeout(mcpProbeTimeout)
	tools, err := client.VerifyToolsContext(ctx)
	out := gin.H{"code": "ok", "toolCount": len(tools)}
	if err != nil {
		out = mcpProbeFailure(err)
	}
	// Saved URLs may contain credentials in path components. Only the
	// existing settings UI needs the endpoint in its diagnostic response.
	if c.FullPath() == "/api/mcp-servers/:id/probe" {
		out["endpoint"] = mcpProbeEndpoint(bound.URL)
	}
	c.JSON(http.StatusOK, out)
}

// mcpProbeEndpoint names the dialed endpoint without query, fragment or
// userinfo, where bound credentials could live.
func mcpProbeEndpoint(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return ""
	}
	return (&url.URL{Scheme: u.Scheme, Host: u.Host, Path: strings.TrimRight(u.Path, "/")}).String()
}

// Neither headers nor the remote response body belong in a diagnostic sent
// to the browser. A remote may echo credentials in an error or in tool names,
// so failures carry only a stage and a fixed classification.
func mcpProbeFailure(err error) gin.H {
	stage := "tools/list"
	if errors.Is(err, mcpclient.ErrInit) {
		stage = "initialize"
	}
	var httpErr *mcpclient.HTTPError
	var rpcErr *mcpclient.RPCError
	var netErr net.Error
	switch {
	case errors.Is(err, mcpclient.ErrAddressNotAllowed):
		return gin.H{"code": "egress", "stage": stage}
	case errors.As(err, &httpErr):
		return gin.H{"code": "http", "stage": stage, "httpStatus": httpErr.StatusCode}
	case errors.As(err, &rpcErr):
		return gin.H{"code": "protocol", "stage": stage, "rpcCode": rpcErr.Code}
	case errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout()):
		return gin.H{"code": "timeout", "stage": stage}
	case mcpProbeBadResponse(err):
		return gin.H{"code": "response", "stage": stage}
	}
	out := gin.H{"code": "connection", "stage": stage}
	if reason := mcpProbeConnectionReason(err); reason != "" {
		out["reason"] = reason
	}
	return out
}

func mcpProbeBadResponse(err error) bool {
	var syntaxErr *json.SyntaxError
	var typeErr *json.UnmarshalTypeError
	return errors.Is(err, mcpclient.ErrNotToolList) || errors.As(err, &syntaxErr) || errors.As(err, &typeErr) ||
		strings.Contains(err.Error(), "no data in SSE stream")
}

func mcpProbeConnectionReason(err error) string {
	var dnsErr *net.DNSError
	var certErr *tls.CertificateVerificationError
	var recordErr tls.RecordHeaderError
	var unknownAuthority x509.UnknownAuthorityError
	var hostnameErr x509.HostnameError
	var invalidCert x509.CertificateInvalidError
	switch {
	case errors.Is(err, mcpclient.ErrCrossOriginRedirect):
		return "redirect"
	case errors.As(err, &dnsErr):
		return "dns"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "refused"
	case errors.As(err, &certErr) || errors.As(err, &recordErr) || errors.As(err, &unknownAuthority) ||
		errors.As(err, &hostnameErr) || errors.As(err, &invalidCert):
		return "tls"
	case errors.Is(err, syscall.ECONNRESET):
		return "reset"
	}
	return ""
}
