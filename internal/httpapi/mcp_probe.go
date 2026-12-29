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

	"agentflow/internal/domain"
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
	var req struct {
		Tools []domain.MCPToolRequirement `json:"tools"`
	}
	if !decodeOptional(c, &req) {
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
	endpoint := mcpProbeEndpoint(bound.URL)
	if err != nil {
		out := mcpProbeFailure(err)
		out["endpoint"] = endpoint
		c.JSON(http.StatusOK, out)
		return
	}
	result := gin.H{"code": "ok", "toolCount": len(tools), "endpoint": endpoint}
	if len(req.Tools) > 0 {
		result["checks"] = checkMCPToolContracts(req.Tools, tools)
	}
	c.JSON(http.StatusOK, result)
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

// Return only positional results for the caller's declarations. A remote
// tool name, description or schema can contain private deployment details.
func checkMCPToolContracts(want []domain.MCPToolRequirement, tools []mcpclient.Tool) []string {
	byName := make(map[string]mcpclient.Tool, len(tools))
	for _, tool := range tools {
		byName[tool.Name] = tool
	}
	out := make([]string, len(want))
	for i, need := range want {
		tool, found := byName[need.Name]
		if !found {
			out[i] = "missing"
			continue
		}
		out[i] = "name"
		if len(need.Parameters) == 0 {
			continue
		}
		var schema struct {
			Properties map[string]struct {
				Type string `json:"type"`
			} `json:"properties"`
			Required []string `json:"required"`
		}
		if json.Unmarshal(tool.InputSchema, &schema) != nil || schema.Properties == nil {
			out[i] = "unknown"
			continue
		}
		out[i] = "match"
		for k, t := range need.Parameters {
			if p, ok := schema.Properties[k]; !ok || p.Type != t {
				out[i] = "parameters"
			}
		}
		for _, k := range schema.Required {
			if _, ok := need.Parameters[k]; !ok {
				out[i] = "parameters"
			}
		}
	}
	return out
}
