package runtime

import "testing"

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
