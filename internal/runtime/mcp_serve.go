package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/mcpbridge"
	"agentflow/internal/mcpclient"
)

func mcpCallServe(args []string) error {
	if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
		return fmt.Errorf("%s", mcpCallUsage)
	}
	cfg, err := loadMCPCallConfig()
	if err != nil {
		return err
	}
	// The compatibility command accepts an exact immutable asset ID, not a
	// URL, fuzzy name, alias or arbitrary command supplied by a CLI.
	var bound *mcpCallServer
	for i := range cfg.Servers {
		if cfg.Servers[i].ID == args[0] {
			if bound != nil {
				return fmt.Errorf("MCP 资产标识重复")
			}
			bound = &cfg.Servers[i]
		}
	}
	if bound == nil || bound.Transport != "http" || strings.TrimSpace(bound.URL) == "" {
		return fmt.Errorf("当前任务没有指定的 HTTP MCP 资产")
	}
	if strings.TrimSpace(bound.AuthType) != "" && authorizationHeader(bound.Headers) == "" {
		return fmt.Errorf("MCP requires a bound personal credential")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	return serveBoundHTTPMCP(ctx, *bound, os.Stdin, os.Stdout)
}

func serveBoundHTTPMCP(ctx context.Context, bound mcpCallServer, input io.Reader, output io.Writer) error {
	client := mcpclient.New(bound.URL, bound.Headers)
	if bound.TimeoutSec > 0 {
		client.WithTimeout(time.Duration(bound.TimeoutSec) * time.Second)
	}
	defer client.Close()
	session := mcpbridge.ToolSession{
		Name: "agentflow-" + bound.ID, Version: "1.0.0",
		Initialize: func(ctx context.Context) (json.RawMessage, error) {
			info, err := client.Connect(ctx)
			if err != nil {
				return nil, err
			}
			return json.Marshal(info)
		},
	}
	return mcpbridge.Serve(ctx, input, output, func(ctx context.Context, request mcpbridge.Message) (json.RawMessage, error) {
		return session.Handle(ctx, request, func(ctx context.Context, request mcpbridge.Message) (json.RawMessage, error) {
			// mcpclient owns discovery, schema headers, result validation and
			// retry policy. Keep raw results, cursors and structured content.
			return client.Request(ctx, request.Method, request.Params)
		})
	})
}

// prepareHTTPMCPForCLI adapts runtime delivery only. The original HTTP asset
// snapshot is never rewritten, and secrets stay in its private bound config.
// BindMCP installs the existing workspace helper before the provider starts.
func prepareHTTPMCPForCLI(workspace, configRoot, driver string, servers []domain.MCPServerDefinition) ([]domain.MCPServerDefinition, error) {
	var upstreams []domain.MCPServerDefinition
	for _, server := range servers {
		if server.Transport == "http" {
			headers, err := httpMCPHeaders(server)
			if err != nil {
				return nil, err
			}
			server.Headers = headers
			upstreams = append(upstreams, server)
		}
	}
	if len(upstreams) == 0 {
		return servers, nil
	}
	configHost := filepath.Join(configRoot, "mcp-upstreams.json")
	raw, err := json.MarshalIndent(mcpCallConfigFile{Servers: mcpCallConfigServers(upstreams)}, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := writeManagedFile(workspace, configHost, raw, 0o600); err != nil {
		return nil, err
	}
	configPath := configHost
	helperPath := filepath.Join(mcpCallHostDir(workspace), "bin", "agentflow-helper")
	if driver == "docker" {
		rel, err := filepath.Rel(workspace, configHost)
		if err != nil || !filepath.IsLocal(rel) {
			return nil, fmt.Errorf("MCP 配置不属于当前工作区")
		}
		configPath = filepath.ToSlash(filepath.Join("/workspace", rel))
		helperPath = mcpCallGuestPath("bin/agentflow-helper")
	}
	out := append([]domain.MCPServerDefinition(nil), servers...)
	for i := range out {
		if out[i].Transport != "http" {
			continue
		}
		out[i] = domain.MCPServerDefinition{
			ID: out[i].ID, Name: out[i].Name, Description: out[i].Description,
			Transport: "stdio", Command: helperPath, Args: []string{"mcp", "serve", out[i].ID},
			Environment: map[string]string{mcpCallConfigEnv: configPath}, TimeoutSec: out[i].TimeoutSec,
		}
	}
	return out, nil
}
