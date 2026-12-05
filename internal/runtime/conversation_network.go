package runtime

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"time"
)

var containerIDPattern = regexp.MustCompile(`(?:docker/containers/|containers/|docker-|cri-containerd-|libpod-)([0-9a-f]{64})\b`)

// Daemons using docker.sock listen in their own network namespace. Join
// native workspaces to that same network and advertise its reachable IP.
func conversationDockerAccess(ctx context.Context) (string, string, error) {
	host := strings.TrimSpace(os.Getenv("AGENTFLOW_CONVERSATION_RELAY_HOST"))
	network := strings.TrimSpace(os.Getenv("AGENTFLOW_CONVERSATION_DOCKER_NETWORK"))
	// AGENTFLOW_DOCKER_NETWORK configures the platform container's network
	// (regular Docker LOOP sandboxes). When it points at a network this
	// container does not join, e.g. a sandbox-only network, it must stay a
	// preference: auto-detect the reachable network like an unset value
	// instead of failing the conversation workspace self-check.
	networkPreferred := false
	if network == "" {
		network = strings.TrimSpace(os.Getenv("AGENTFLOW_DOCKER_NETWORK"))
		networkPreferred = network != ""
	}
	if strings.ContainsAny(host, "/\\\r\n\x00") || strings.ContainsAny(network, "\r\n\x00") {
		return "", "", fmt.Errorf("invalid conversation network configuration")
	}
	if host != "" && network != "" {
		return host, network, nil
	}
	_, dockerErr := os.Stat("/.dockerenv")
	_, podmanErr := os.Stat("/run/.containerenv")
	if dockerErr != nil && podmanErr != nil && os.Getenv("KUBERNETES_SERVICE_HOST") == "" {
		if host == "" {
			host = "host.docker.internal"
		}
		return host, network, nil
	}
	addresses := map[string]bool{}
	interfaces, err := net.Interfaces()
	if err != nil {
		return "", "", err
	}
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		items, _ := iface.Addrs()
		for _, item := range items {
			ip, _, err := net.ParseCIDR(item.String())
			if err == nil && ip.To4() != nil && ip.IsGlobalUnicast() {
				addresses[ip.String()] = true
			}
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	inspect := func(ids []string) (string, string) {
		filtered := make([]string, 0, len(ids))
		for _, id := range ids {
			if id = strings.TrimSpace(id); id != "" {
				filtered = append(filtered, id)
			}
		}
		if len(filtered) == 0 {
			return "", ""
		}
		args := append([]string{"inspect", "--format", "{{json .NetworkSettings.Networks}}"}, filtered...)
		var stdout bytes.Buffer
		cmd := exec.CommandContext(ctx, "docker", args...)
		cmd.Stdout = &stdout
		// docker inspect prints JSON for every existing container even when
		// another container in the batch exited concurrently (exit status 1).
		_ = cmd.Run()
		if stdout.Len() == 0 {
			return "", ""
		}
		ip, name := matchConversationNetwork(stdout.String(), addresses, network)
		if ip == "" && networkPreferred {
			// The platform network hint does not match (e.g. it is a
			// sandbox-only network this container does not join); fall back
			// to auto-detecting the reachable network.
			ip, name = matchConversationNetwork(stdout.String(), addresses, "")
		}
		return ip, name
	}
	var ip, selected string
	if selfID := currentContainerID(); selfID != "" {
		ip, selected = inspect([]string{selfID})
	}
	if ip == "" {
		hostname, _ := os.Hostname()
		ip, selected = inspect([]string{hostname})
	}
	if ip == "" {
		ids, err := exec.CommandContext(ctx, "docker", "ps", "-q").Output()
		if err == nil && len(strings.Fields(string(ids))) > 0 {
			ip, selected = inspect(strings.Fields(string(ids)))
		}
	}
	if ip == "" {
		return "", "", fmt.Errorf("无法确定工作区可访问的容器网络，请设置 AGENTFLOW_CONVERSATION_RELAY_HOST 和 AGENTFLOW_CONVERSATION_DOCKER_NETWORK")
	}
	if host == "" {
		host = ip
	}
	return host, selected, nil
}

func currentContainerID() string {
	for _, procPath := range []string{"/proc/self/mountinfo", "/proc/self/cgroup"} {
		data, err := os.ReadFile(procPath)
		if err != nil {
			continue
		}
		if id := parseContainerID(string(data)); id != "" {
			return id
		}
	}
	return ""
}

func parseContainerID(text string) string {
	if m := containerIDPattern.FindStringSubmatch(text); len(m) == 2 {
		return m[1]
	}
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Split(strings.TrimSpace(line), "/")
		for i := len(fields) - 1; i >= 0; i-- {
			token := strings.TrimSuffix(fields[i], ".scope")
			if len(token) == 64 && isLowerHex(token) {
				return token
			}
		}
	}
	return ""
}

func isLowerHex(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return len(s) > 0
}

func matchConversationNetwork(data string, addresses map[string]bool, requested string) (string, string) {
	for _, line := range strings.Split(data, "\n") {
		var networks map[string]struct{ IPAddress string }
		if json.Unmarshal([]byte(line), &networks) != nil {
			continue
		}
		names := make([]string, 0, len(networks))
		for name := range networks {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			if (requested == "" || requested == name) && addresses[networks[name].IPAddress] {
				return networks[name].IPAddress, name
			}
		}
	}
	return "", ""
}
