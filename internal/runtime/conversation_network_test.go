package runtime

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestConversationNetworkMatchesDaemonInterface(t *testing.T) {
	data := `{"unrelated":{"IPAddress":"172.17.0.2"}}
{"compose-app":{"IPAddress":"172.20.0.5"},"bridge":{"IPAddress":"172.17.0.3"}}`
	addresses := map[string]bool{"172.20.0.5": true}
	if host, network := matchConversationNetwork(data, addresses, ""); host != "172.20.0.5" || network != "compose-app" {
		t.Fatalf("workspace would not join the daemon network: %s %s", host, network)
	}
	if host, _ := matchConversationNetwork(data, addresses, "unrelated"); host != "" {
		t.Fatal("selected a network without the daemon's interface")
	}
}

func TestParseContainerID(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	cases := []struct {
		name string
		text string
		want string
	}{
		{
			name: "docker mountinfo",
			text: "123 45 8:1 /var/lib/docker/containers/" + id + "/resolv.conf /etc/resolv.conf rw - ext4 /dev/sda1 rw\n",
			want: id,
		},
		{
			name: "systemd docker scope cgroup",
			text: "0::/system.slice/docker-" + id + ".scope\n",
			want: id,
		},
		{
			name: "cri-containerd cgroup",
			text: "0::/kubepods.slice/cri-containerd-" + id + ".scope\n",
			want: id,
		},
		{
			name: "plain host cgroup",
			text: "0::/user.slice/user-1000.slice/session-1.scope\n",
			want: "",
		},
	}
	for _, tc := range cases {
		if got := parseContainerID(tc.text); got != tc.want {
			t.Errorf("%s: got %q want %q", tc.name, got, tc.want)
		}
	}
}

func localUnicastIPv4(t *testing.T) string {
	t.Helper()
	interfaces, err := net.Interfaces()
	if err != nil {
		t.Skipf("net.Interfaces: %v", err)
	}
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		items, _ := iface.Addrs()
		for _, item := range items {
			if ip, _, err := net.ParseCIDR(item.String()); err == nil && ip.To4() != nil && ip.IsGlobalUnicast() {
				return ip.String()
			}
		}
	}
	t.Skip("no unicast IPv4 address")
	return ""
}

// installConversationDockerStub answers network inspection with a platform
// network joined at the caller's own address plus a sandbox-only network the
// platform container does not join.
func installConversationDockerStub(t *testing.T, platformIP string) {
	t.Helper()
	bin := t.TempDir()
	script := `#!/bin/sh
case "$*" in
  "inspect --format {{json .NetworkSettings.Networks}}"*)
    printf '{"loopforge_default":{"IPAddress":"%s"},"sandbox-net":{"IPAddress":"10.99.0.5"}}\n' "${CVR_TEST_NET_IP}"
    exit 0 ;;
  "ps -q") printf 'deadbeef\n'; exit 0 ;;
  *) echo "unsupported: $*" >&2; exit 1 ;;
esac
`
	path := filepath.Join(bin, "docker")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("CVR_TEST_NET_IP", platformIP)
}

// AGENTFLOW_DOCKER_NETWORK configures the platform container's network. When
// it names a network this container does not join (e.g. a sandbox-only
// network), the conversation workspace must still auto-detect the reachable
// network instead of failing the self-check — only an explicit
// AGENTFLOW_CONVERSATION_DOCKER_NETWORK is a hard requirement.
func TestConversationDockerAccessTreatsPlatformNetworkAsPreference(t *testing.T) {
	t.Setenv("KUBERNETES_SERVICE_HOST", "10.96.0.1") // force the in-container discovery path
	installConversationDockerStub(t, localUnicastIPv4(t))

	t.Setenv("AGENTFLOW_DOCKER_NETWORK", "sandbox-net")
	host, network, err := conversationDockerAccess(context.Background())
	if err != nil || network != "loopforge_default" || host == "" {
		t.Fatalf("sandbox-only platform hint: host=%q network=%q err=%v (want the reachable loopforge_default)", host, network, err)
	}

	t.Setenv("AGENTFLOW_DOCKER_NETWORK", "loopforge_default")
	host, network, err = conversationDockerAccess(context.Background())
	if err != nil || network != "loopforge_default" || host == "" {
		t.Fatalf("joined platform hint: host=%q network=%q err=%v (want loopforge_default)", host, network, err)
	}
}
