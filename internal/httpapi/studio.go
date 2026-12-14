package httpapi

import (
	"bytes"
	"crypto/sha256"
	"embed"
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

// Only preload the entry points listed by Vite for the native chat document.
var studioChatEntryAsset = regexp.MustCompile(`(?:src|href)="(/chatbot/assets/[a-zA-Z0-9_-]+\.(?:js|css))"`)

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
	const entryAssets = `<meta name="loopforge-chat-assets" content="`
	if strings.Contains(html, entryAssets+`">`) {
		if entry, err := fs.ReadFile(static, "native-chat/index.html"); err == nil {
			var urls []string
			for _, match := range studioChatEntryAsset.FindAllSubmatch(entry, -1) {
				urls = append(urls, string(match[1]))
			}
			html = strings.Replace(html, entryAssets+`">`, entryAssets+strings.Join(urls, " ")+`">`, 1)
		}
	}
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

type studioEntry struct {
	html []byte
	tag  string
}

func readStudioEntry(static fs.FS, name string) (studioEntry, error) {
	raw, err := fs.ReadFile(static, name)
	if err != nil {
		return studioEntry{}, err
	}
	html := stampStudioIndex(static, raw)
	digest := sha256.Sum256(html)
	return studioEntry{html: html, tag: fmt.Sprintf("W/\"%x\"", digest[:16])}, nil
}

func studioFileServer(static fs.FS) http.Handler {
	const chatPath = "/chatbot/"
	// Embedded JS and CSS cannot change during this process. Fingerprint
	// them once per router. Development filesystems must still hot reload.
	entries := make(map[string]studioEntry, 2)
	if _, immutable := static.(embed.FS); immutable {
		for _, name := range []string{"index.html", "vscode.html"} {
			if entry, err := readStudioEntry(static, name); err == nil {
				entries[name] = entry
			}
		}
	}
	files := http.FileServer(http.FS(static))
	native, _ := fs.Sub(static, "native-chat")
	nativeFiles := http.StripPrefix(chatPath, http.FileServer(http.FS(native)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if name, ok := strings.CutPrefix(r.URL.Path, chatPath); ok {
			w.Header().Set("Cache-Control", "no-store")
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
			name := "index.html"
			if r.URL.Path == "/vscode.html" {
				name = "vscode.html"
			}
			entry, ok := entries[name]
			if !ok {
				var err error
				entry, err = readStudioEntry(static, name)
				if err != nil {
					files.ServeHTTP(w, r)
					return
				}
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Set("ETag", entry.tag)
			http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(entry.html))
			return
		}
		if strings.HasPrefix(r.URL.Path, "/extensions/agentflow-workspace/") ||
			r.URL.Path == "/vscode.js" || r.URL.Path == "/vscode.css" {
			w.Header().Set("Cache-Control", "no-store")
		}
		files.ServeHTTP(w, r)
	})
}
