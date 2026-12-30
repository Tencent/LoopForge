package deploy

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBindCLIUninstallStaysWithinInstallation(t *testing.T) {
	for _, custom := range []bool{false, true} {
		name := "default"
		if custom {
			name = "custom"
		}
		t.Run(name, func(t *testing.T) {
			home := filepath.Join(t.TempDir(), "Runner A")
			root := filepath.Join(home, ".agentflow-runner")
			bin := filepath.Join(home, ".local", "bin")
			workspace := filepath.Join(root, "workspace")
			if custom {
				bin = filepath.Join(home, "custom path")
				workspace = filepath.Join(home, "custom [workspace]")
			}
			if err := os.MkdirAll(root, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(workspace, 0700); err != nil {
				t.Fatal(err)
			}
			if custom {
				if err := os.WriteFile(filepath.Join(root, "env"), []byte("AGENTFLOW_RUNNER_WORKSPACE="+workspace+"\nAGENTFLOW_GATE_MCP_BINARY="+bin+"/agentflow-gate-mcp-{os}-{arch}\n"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			// The candidates use the same executable but different bindings. Record
			// requests in this shell only. No process or Docker daemon is contacted.
			const testScript = `
set -eu
mkdir -p "$EXPECTED_BIN"
touch "$EXPECTED_BIN/agentflow-runner"
chmod 700 "$EXPECTED_BIN/agentflow-runner"
mkdir -p "$HOME/.agentflow-runner/state.json.workspaces/bindings"
touch "$HOME/.agentflow-runner/state.json.workspaces/bindings/item.root"
if [[ -f "$HOME/.agentflow-runner/env" ]]; then
  printf '{"legacy":"/old","current":"/new"}' > "$HOME/.agentflow-runner/state.json.workspaces/roots.json"
fi
peer="$HOME/.agentflow-runner/state.json.other"
mkdir -p "$HOME/moved" "$peer.workspaces/bindings" "$EXPECTED_ROOT/runs/peer"
printf '%s' other > "$peer"
touch "$peer.workspaces/bindings/peer.root" "$EXPECTED_ROOT/runs/peer/keep"
printf '%s' "$HOME/moved" > "$HOME/.agentflow-runner/state.json.workspaces/bindings/moved.root"
record() { echo "$@" >> "$HOME/actions"; }
uname() { if [[ "$1" == -s ]]; then echo Darwin; else echo arm64; fi; }
launchctl() { record launchctl; }
pkill() { record pkill; }
kill() { record kill "$@"; }
pgrep() { printf '1001\n1002\n1003\n1004\n1005\n'; }
ps() {
  case " $* " in
    *" -p 1001 "*) echo "$BINARY -server https://local.invalid -name example -state $STATE_FILE -concurrency 2${WORKSPACE_ARG:-} -auto-update=false";;
    *" -p 1002 "*) echo "$BINARY -server https://local.invalid -state $STATE_FILE.other";;
    *" -p 1003 "*) echo "$HOME/other/agentflow-runner -server https://local.invalid -state $STATE_FILE";;
    *" -p 1004 "*) echo "$BINARY -server https://local.invalid -state $STATE_FILE other -concurrency 2";;
    *) exit 1;;
  esac
}
docker() {
  case "$1" in
    ps) printf 'aa11\nbb11\ncc11\ndd11\nee11\nff11\naa22\nbb22\n';;
    inspect)
      case "${!#}" in
        aa11) path="$EXPECTED_ROOT/runs/item"; tag=own;;
        bb11) path="$EXPECTED_ROOT-more/runs/item"; tag=neighbor;;
        cc11) path="$HOME/other/runs/item"; tag=other;;
        ee11) path="$HOME/moved/runs/moved/checkout"; tag=moved;;
        ff11) path="$HOME/moved/runs/unbound/checkout"; tag=unbound;;
        aa22) path="$EXPECTED_ROOT/runs/peer/checkout"; tag=peer;;
        bb22) path="$EXPECTED_ROOT/rt-unbound"; tag=legacy;;
        *) return 1;;
      esac
      case "$*" in *Mounts*) echo "$path";; *Config.Image*) echo "agentflow-tmp-rt-$tag";; *) return 1;; esac;;
    images) echo "agentflow-tmp-rt-unowned";;
    *) record docker "$@";;
  esac
}
source ./bind-cli.sh --uninstall
`
			cmd := exec.Command("/bin/bash", "-c", testScript)
			cmd.Env = []string{"HOME=" + home, "PATH=/usr/bin:/bin", "EXPECTED_ROOT=" + workspace, "EXPECTED_BIN=" + bin}
			if custom {
				cmd.Env = append(cmd.Env, "WORKSPACE_ARG= --workspace "+workspace)
			}
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("uninstall: %v\n%s", err, out)
			}
			if _, err := os.Stat(filepath.Join(bin, "agentflow-runner")); err != nil {
				t.Fatalf("shared runner removed: %v", err)
			}
			data, err := os.ReadFile(filepath.Join(home, "actions"))
			if err != nil {
				t.Fatal(err)
			}
			want := "kill -TERM 1001\n"
			if !custom {
				// Without saved roots, an empty binding refers to the startup path.
				want += "docker rm -f -v aa11\ndocker rmi agentflow-tmp-rt-own\n"
			}
			want += "docker rm -f -v ee11\ndocker rmi agentflow-tmp-rt-moved"
			if strings.TrimSpace(string(data)) != want {
				t.Errorf("uninstall actions = %q, want %q", data, want)
			}
			peer := filepath.Join(root, "state.json.other")
			if got, err := os.ReadFile(peer); err != nil || string(got) != "other" {
				t.Errorf("other instance lost state: %q, %v", got, err)
			}
			for _, path := range []string{filepath.Join(peer+".workspaces", "bindings", "peer.root"), filepath.Join(workspace, "runs", "peer", "keep")} {
				if _, err := os.Stat(path); err != nil {
					t.Errorf("other instance lost data: %v", err)
				}
			}
			for _, path := range []string{filepath.Join(root, "env"), filepath.Join(root, "state.json.workspaces")} {
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Errorf("own configuration not removed: %s (%v)", path, err)
				}
			}
		})
	}
}
