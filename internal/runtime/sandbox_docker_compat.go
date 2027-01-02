package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/netip"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// Browser and isolated containers inherit the workspace's init policy.
// Never retry a docker run based on output from the workload itself.
func (s *dockerSandbox) dockerRunArgs(options ...string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	args := append([]string{"run"}, options...)
	if !s.withoutInit {
		args = append(args, "--init")
	}
	return args
}

// Probe the daemon with the real workspace options. The CLI can be newer
// than the daemon, and some installations omit docker-init entirely.
// Each retry removes or replaces one option before any user command runs.
func (s *dockerSandbox) createAndStartWorkspace(ctx context.Context, args []string, relayHost, cachePath string, skipStorage bool) (bool, error) {
	gateway := ""
	if relayHost != "" {
		gateway = "host-gateway"
	}
	useInit := true
	for {
		var opts []string
		if useInit {
			opts = append(opts, "--init")
		}
		if gateway != "" {
			opts = append(opts, "--add-host", "host.docker.internal:"+gateway)
		}
		if cachePath != "" {
			opts = append(opts, "--mount", "type=bind,src="+cachePath+",dst="+dependencyCacheMount)
		}
		err := s.limits.createContainer(ctx, s.name, append(opts, args...), skipStorage)
		created := err == nil
		if created {
			if s.limits != (dockerSandboxLimits{}) {
				metadata, inspectErr := inspectDockerWorkspace(ctx, s.name)
				if inspectErr == nil && !s.limits.matches(metadata) {
					inspectErr = errors.New("Docker daemon did not apply the configured sandbox resource limits")
				}
				if inspectErr != nil {
					return false, errors.Join(inspectErr, s.removeFailedWorkspace(ctx))
				}
			}
			out, startErr := exec.CommandContext(ctx, "docker", "start", s.name).CombinedOutput()
			if startErr == nil {
				s.withoutInit = !useInit
				return cachePath != "", nil
			}
			err = fmt.Errorf("docker start: %w: %s", startErr, strings.TrimSpace(string(out)))
			if cleanupErr := s.removeFailedWorkspace(ctx); cleanupErr != nil {
				return false, errors.Join(err, cleanupErr)
			}
		}
		switch {
		case ctx.Err() != nil:
			return false, err
		case useInit && DockerInitUnavailable(err.Error()):
			useInit = false
			log.Printf("Docker sandbox %s: docker-init unavailable, retrying without --init", s.name)
		case !created && gateway == "host-gateway" && DockerHostGatewayUnsupported(err.Error()):
			// A configured or discovered relay address needs no host alias.
			gateway = ""
			if strings.EqualFold(relayHost, "host.docker.internal") {
				ip, lookupErr := dockerBridgeGateway(ctx)
				if lookupErr != nil {
					return false, fmt.Errorf("%w: %w. Set AGENTFLOW_CONVERSATION_RELAY_HOST and AGENTFLOW_CONVERSATION_DOCKER_NETWORK", err, lookupErr)
				}
				gateway = ip
			}
			log.Printf("Docker sandbox %s: host-gateway unsupported, retrying with legacy relay settings", s.name)
		case !created && cachePath != "":
			// A remote daemon may not share the optional cache directory.
			cachePath = ""
		default:
			return false, err
		}
	}
}

func (s *dockerSandbox) removeFailedWorkspace(ctx context.Context) error {
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), dockerTeardownTimeout)
	defer cancel()
	return removeDockerContainer(cleanupCtx, s.name)
}

var (
	dockerInitMissing     = regexp.MustCompile(`(?im)(?:^|: |[/"'])docker-init["']?:? (?:executable file )?(?:not found|no such file or directory)\b`)
	dockerInitFlagUnknown = regexp.MustCompile(`(?i)(?:unknown flag: --init|flag provided but not defined: -{1,2}init)(?:$|[\s.:])`)
)

// DockerInitUnavailable recognizes the missing daemon binary and older
// clients that reject the flag. Other startup errors must keep --init.
func DockerInitUnavailable(output string) bool {
	return dockerInitMissing.MatchString(output) || dockerInitFlagUnknown.MatchString(output)
}

// DockerHostGatewayUnsupported matches the add-host validation error from
// older Docker clients and daemons, including errors sent by a remote Runner.
func DockerHostGatewayUnsupported(output string) bool {
	msg := strings.ToLower(output)
	return strings.Contains(msg, "host-gateway") && strings.Contains(msg, "invalid ip address in add-host")
}

// Docker's host-gateway defaults to the daemon's default bridge address,
// even when the workspace joins a user-defined network.
func dockerBridgeGateway(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "docker", "network", "inspect", "--format", "{{json .IPAM.Config}}", "bridge").Output()
	if err != nil {
		return "", fmt.Errorf("inspect Docker bridge gateway: %w", err)
	}
	var configs []struct{ Gateway string }
	if err := json.Unmarshal(out, &configs); err != nil {
		return "", fmt.Errorf("decode Docker bridge gateway: %w", err)
	}
	for _, config := range configs {
		ip, err := netip.ParseAddr(config.Gateway)
		if err == nil && ip.Is4() && ip.IsGlobalUnicast() {
			return ip.String(), nil
		}
	}
	return "", errors.New("Docker bridge has no usable IPv4 gateway")
}
