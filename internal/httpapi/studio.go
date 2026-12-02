package httpapi

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	htmlpkg "html"
	"io/fs"
	"net/http"
	"os"
	"regexp"
	"runtime/debug"
	"strings"
	"time"
)

var studioReleaseVersion = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$`)

var studioAssetRef = regexp.MustCompile(`((?:href|src)=")(/[^"]+\.(?:js|css))(\?v=[^"]*)?(")`)

// Vite emits content-hashed files in assets/ using eight-character URL-safe hashes.
var studioHashedChatAsset = regexp.MustCompile(`^assets/[^/]+-[A-Za-z0-9_-]{8}\.[A-Za-z0-9]+$`)
var studioChatSessionID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
var studioViewStylesheet = regexp.MustCompile(`rel="stylesheet" (href="[^"]+" data-studio-view)`)

func stampStudioIndex(static fs.FS, raw []byte) []byte {
	html := string(raw)
	html = studioAssetRef.ReplaceAllStringFunc(html, func(m string) string {
		sub := studioAssetRef.FindStringSubmatch(m)
		if len(sub) < 5 {
			return m
		}
		name := strings.TrimPrefix(sub[2], "/")
		body, err := fs.ReadFile(static, name)
		if err != nil {
			return m
		}
		sum := sha256.Sum256(body)
		return sub[1] + sub[2] + "?v=" + hex.EncodeToString(sum[:8]) + sub[4]
	})
	domain := strings.TrimSpace(os.Getenv("AGENTFLOW_APP_DOMAIN"))
	if domain == "" {
		domain = strings.TrimSpace(os.Getenv("APP_DOMAIN"))
	}
	// A meta tag, not an inline script: the CSP is script-src 'self', so an
	// inline assignment would be blocked. app.js copies it onto window.
	if domain != "" && strings.Contains(html, "</head>") {
		tag := fmt.Sprintf(`<meta name="agentflow-app-domain" content="%s"></head>`, htmlpkg.EscapeString(domain))
		html = strings.Replace(html, "</head>", tag, 1)
	}
	if version := studioVersion(); version != "" {
		meta := fmt.Sprintf(`<meta name="loopforge-release-version" content="%s"></head>`, version)
		html = strings.Replace(html, "</head>", meta, 1)
	}
	if date := studioBuildDate(); date != "" {
		meta := fmt.Sprintf(`<meta name="loopforge-build-date" content="%s"></head>`, date)
		html = strings.Replace(html, "</head>", meta, 1)
	}
	html = injectBuildCommit(html)
	return []byte(html)
}

func studioVersion() string {
	if version := strings.TrimSpace(os.Getenv("LOOPFORGE_RELEASE_VERSION")); studioReleaseVersion.MatchString(version) {
		return version
	}
	return ""
}

func studioBuildDate() string {
	if date, err := time.Parse(time.DateOnly, strings.TrimSpace(os.Getenv("LOOPFORGE_BUILD_DATE"))); err == nil {
		return date.Format(time.DateOnly)
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, setting := range info.Settings {
			if setting.Key == "vcs.time" {
				if date, err := time.Parse(time.RFC3339, setting.Value); err == nil {
					return date.UTC().Format(time.DateOnly)
				}
				break
			}
		}
	}
	return ""
}

// defaultBuildCommitFile is written by docker build from the LOOPFORGE_COMMIT
// build-arg, or from git HEAD when none was passed.
const defaultBuildCommitFile = "/app/loopforge-commit"

// buildCommit is the git SHA baked into a published image. A short label in
// the corner is enough to tell two images apart.
func buildCommit() (short, full string) {
	raw := strings.ToLower(strings.TrimSpace(commitSource()))
	// 64 covers SHA-256 repositories.
	if len(raw) < 7 || len(raw) > 64 {
		return "", ""
	}
	for _, r := range raw {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return "", ""
		}
	}
	return raw[:7], raw
}

func commitSource() string {
	if raw := strings.TrimSpace(os.Getenv("LOOPFORGE_COMMIT")); raw != "" {
		return raw
	}
	path := strings.TrimSpace(os.Getenv("LOOPFORGE_COMMIT_FILE"))
	if path == "" {
		path = defaultBuildCommitFile
	}
	body, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(body))
}

func injectBuildCommit(html string) string {
	short, full := buildCommit()
	if short == "" || !strings.Contains(html, "</body>") {
		return html
	}
	// Inline style: login and vscode pages do not share the workbench stylesheet.
	// The CSP allows style-src 'unsafe-inline' and forbids inline scripts.
	label := fmt.Sprintf(
		`<style>.loopforge-build{position:fixed;right:12px;bottom:8px;z-index:35;margin:0;font:11px/1 ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;letter-spacing:.02em;color:#7c7c82;user-select:text}</style><span class="loopforge-build" title="%s">%s</span></body>`,
		htmlpkg.EscapeString("镜像版本 "+full),
		htmlpkg.EscapeString(short),
	)
	return strings.Replace(html, "</body>", label, 1)
}

func studioFileServer(static fs.FS) http.Handler {
	const chatPath = "/chatbot/"
	files := http.FileServer(http.FS(static))
	native, _ := fs.Sub(static, "native-chat")
	nativeFiles := http.StripPrefix(chatPath, http.FileServer(http.FS(native)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if name, ok := strings.CutPrefix(r.URL.Path, chatPath); ok {
			w.Header().Set("Cache-Control", "no-store")
			if name == "" {
				if id := r.URL.Query().Get("session"); studioChatSessionID.MatchString(id) {
					// Start the same authenticated read the chat consumes, before its
					// scripts and background catalogs compete for browser connections.
					w.Header().Add("Link", "</api/assistant/sessions/"+id+"?view=recent>; rel=preload; as=fetch; crossorigin=anonymous; fetchpriority=high")
				}
			}
			if studioHashedChatAsset.MatchString(name) {
				info, err := fs.Stat(native, name)
				if errors.Is(err, fs.ErrNotExist) {
					// FileServer removes Cache-Control from its error responses.
					http.NotFound(w, r)
					return
				}
				if err == nil && info.Mode().IsRegular() {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
			}
			nativeFiles.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/login.html" {
			raw, err := fs.ReadFile(static, "login.html")
			if err != nil {
				files.ServeHTTP(w, r)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-cache")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(injectBuildCommit(string(raw))))
			return
		}
		if r.URL.Path == "/" || r.URL.Path == "/index.html" || r.URL.Path == "/vscode.html" {
			// 每次请求实时读取并重新计算版本哈希，
			// 保证前端文件修改后无需重启服务即可生效。
			name := "index.html"
			if r.URL.Path == "/vscode.html" {
				name = "vscode.html"
			}
			raw, err := fs.ReadFile(static, name)
			if err != nil {
				files.ServeHTTP(w, r)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-cache")
			body := stampStudioIndex(static, raw)
			if name == "index.html" && studioChatSessionID.MatchString(r.URL.Query().Get("chatSession")) {
				// Template contents stay out of the browser's speculative preload
				// scanner. The studio loads these scripts in order after the chat opens.
				body = bytes.Replace(body, []byte("<!-- studio modules -->"), []byte(`<template id="studioModules">`), 1)
				body = bytes.Replace(body, []byte("<!-- end studio modules -->"), []byte("</template>"), 1)
				body = studioViewStylesheet.ReplaceAll(body, []byte("$1"))
			}
			// Revalidate the final HTML, including asset hashes and deployment metadata.
			// The same weak tag applies to the gzip and identity representations.
			w.Header().Set("ETag", fmt.Sprintf(`W/"%x"`, sha256.Sum256(body)))
			http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(body))
			return
		}
		if strings.HasPrefix(r.URL.Path, "/extensions/agentflow-workspace/") ||
			r.URL.Path == "/vscode.js" || r.URL.Path == "/vscode.css" {
			w.Header().Set("Cache-Control", "no-store")
		}
		files.ServeHTTP(w, r)
	})
}
