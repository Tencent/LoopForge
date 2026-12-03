package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"agentflow/internal/runner"
	"agentflow/internal/runtime"
)

// agentflow-runner is the CLI Runner daemon (cli-connect.md). It runs on a
// user machine or CVM, connects to the AgentFlow control plane over outbound
// HTTPS only, and executes Agent CLI tasks on that machine. Agent CLI
// credentials stay on this machine.
func main() {
	if runtime.RunMCPCallCLI(os.Args[1:]) {
		return
	}
	if runtime.RunGitHelperCLI(os.Args[1:]) {
		return
	}
	server := flag.String("server", "", "Loopool server URL, e.g. https://workflow.example.com (or AGENTFLOW_SERVER_URL)")
	token := flag.String("token", "", "runner bootstrap token (or AGENTFLOW_RUNNER_BOOTSTRAP_TOKEN)")
	name := flag.String("name", "", "runner display name (default: hostname)")
	statePath := flag.String("state", "", "state file path (default: ~/.agentflow-runner/state.json)")
	workspace := flag.String("workspace", "", "workspace root (defaults to AGENTFLOW_RUNNER_WORKSPACE or ~/.agentflow-runner/workspace)")
	concurrency := flag.Int("concurrency", 1, "maximum concurrent tasks")
	heartbeat := flag.Duration("heartbeat", 30*time.Second, "heartbeat interval")
	longPoll := flag.Duration("long-poll", 35*time.Second, "client-side long-poll timeout; must exceed the server's")
	autoUpdate := flag.Bool("auto-update", true, "check for platform updates before claiming queued work")
	labels := flag.String("labels", "", "comma-separated runner labels")
	reuseSandbox := flag.Bool("reuse-run-sandbox", true, "run all nodes of a run in one sandbox per definition instead of one per task")
	previewHost := flag.Bool("preview-host", false, "serve compose preview environments: run the edge Caddy and wait to be chosen as the preview host (or LOOPFORGE_PREVIEW_HOST=1)")
	flag.Parse()
	loadDotEnv()
	// Docker sandboxes mount this directory read-only for CLIs their image
	// lacks (Kiro CLI); it must be a host path the Docker daemon can bind.
	if strings.TrimSpace(os.Getenv("AGENTFLOW_RUNTIME_CLI_DIR")) == "" {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			os.Setenv("AGENTFLOW_RUNTIME_CLI_DIR", filepath.Join(home, ".agentflow-runner", "cli"))
		}
	}

	workspaceRoot := strings.TrimSpace(os.Getenv("AGENTFLOW_RUNNER_WORKSPACE"))
	if strings.TrimSpace(*workspace) != "" {
		workspaceRoot = *workspace
	}
	cfg := runner.Config{
		ServerURL:              firstNonEmpty(*server, os.Getenv("AGENTFLOW_SERVER_URL")),
		BootstrapToken:         firstNonEmpty(*token, os.Getenv("AGENTFLOW_RUNNER_BOOTSTRAP_TOKEN")),
		StatePath:              firstNonEmpty(*statePath, os.Getenv("AGENTFLOW_RUNNER_STATE_PATH")),
		Name:                   firstNonEmpty(*name, os.Getenv("AGENTFLOW_RUNNER_NAME")),
		DefaultWorkspaceRoot:   workspaceRoot,
		MaxConcurrency:         *concurrency,
		HeartbeatInterval:      *heartbeat,
		LongPollTimeout:        *longPoll,
		DisableAutoUpdate:      !*autoUpdate,
		ManagedCLIRoot:         strings.TrimSpace(os.Getenv("AGENTFLOW_MANAGED_CLI_ROOT")),
		DisableRunSandboxReuse: !*reuseSandbox,
		PreviewRoot:            os.Getenv("LOOPFORGE_PREVIEW_ROOT"),
		PreviewCaddy:           os.Getenv("LOOPFORGE_PREVIEW_CADDY"),
		PreviewAuthAddr:        os.Getenv("LOOPFORGE_PREVIEW_AUTH_ADDR"),
		PreviewSecret:          os.Getenv("LOOPFORGE_PREVIEW_SECRET"),
		PreviewAuthUpstream:    os.Getenv("LOOPFORGE_PREVIEW_AUTH_UPSTREAM"),
		PreviewHost:            *previewHost || os.Getenv("LOOPFORGE_PREVIEW_HOST") == "1",
	}
	if raw := strings.TrimSpace(os.Getenv("LOOPFORGE_PREVIEW_EDGE_PORT")); raw != "" {
		port, err := strconv.Atoi(raw)
		if err != nil || port < 1 || port > 65535 {
			log.Fatalf("LOOPFORGE_PREVIEW_EDGE_PORT=%q is not a TCP port", raw)
		}
		cfg.PreviewEdgePort = port
	}
	cfg.MaxConcurrency = concurrencyFromEnv(cfg.MaxConcurrency)
	cfg.Labels = parseLabels(*labels)

	daemon, err := runner.New(cfg)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("agentflow-runner %s connecting to %s (concurrency=%d)", runner.Version(), cfg.ServerURL, cfg.MaxConcurrency)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := daemon.Run(ctx); errors.Is(err, runner.ErrUpdateReady) {
		binary, exeErr := os.Executable()
		if exeErr != nil {
			log.Fatal("locate updated runner: ", exeErr)
		}
		log.Printf("restarting updated runner")
		if exeErr := syscall.Exec(binary, os.Args, os.Environ()); exeErr != nil {
			log.Fatal("restart updated runner: ", exeErr)
		}
	} else if err != nil {
		log.Fatal(err)
	}
	log.Printf("runner stopped")
}

// concurrencyFromEnv lets AGENTFLOW_RUNNER_CONCURRENCY override the flag value
// when it holds a positive integer; anything else keeps fallback.
func concurrencyFromEnv(fallback int) int {
	if raw := strings.TrimSpace(os.Getenv("AGENTFLOW_RUNNER_CONCURRENCY")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			return parsed
		}
	}
	return fallback
}

// parseLabels splits the comma-separated -labels flag, trimming blanks and
// dropping empty entries. It returns nil when no label remains.
func parseLabels(raw string) []string {
	var labels []string
	for _, label := range strings.Split(raw, ",") {
		if label = strings.TrimSpace(label); label != "" {
			labels = append(labels, label)
		}
	}
	return labels
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// loadDotEnv mirrors cmd/agentflow so a runner machine can keep its bootstrap
// token in .env next to the working directory.
func loadDotEnv() {
	raw, err := os.ReadFile(".env")
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		if k != "" && os.Getenv(k) == "" {
			os.Setenv(k, v)
		}
	}
}
