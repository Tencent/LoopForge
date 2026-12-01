// Package deploy embeds machine-facing deployment assets so the server can
// serve them directly, e.g. curl -fsSL https://host/runners/install.sh.
package deploy

import "embed"

//go:embed bind-cli.sh preview-edge/compose.yaml preview-edge/Caddyfile
var Files embed.FS

// PreviewEdgeFiles returns the compose preview edge stack (compose.yaml and
// Caddyfile) that a runner started with --preview-host writes to its preview
// root and runs itself. The files in preview-edge/ are the single source.
func PreviewEdgeFiles() map[string][]byte {
	out := map[string][]byte{}
	for _, name := range []string{"compose.yaml", "Caddyfile"} {
		data, err := Files.ReadFile("preview-edge/" + name)
		if err != nil {
			panic(err) // embedded at build time
		}
		out[name] = data
	}
	return out
}

// BindCLIScript returns the bind-cli.sh installer content.
func BindCLIScript() []byte {
	data, err := Files.ReadFile("bind-cli.sh")
	if err != nil {
		return nil
	}
	return data
}
