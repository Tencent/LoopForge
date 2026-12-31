package runtime

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const WorkspaceFilePreviewLimit = 1 << 20

// ReadWorkspacePreview reads an already resolved workspace-relative file.
// Both the platform and Runner apply their normal path checks before this
// call. Use the same bounded read for text and read-only media.
func ReadWorkspacePreview(root, rel string, media bool) ([]byte, int64, error) {
	file, err := os.OpenInRoot(root, filepath.FromSlash(rel))
	if err != nil {
		return nil, 0, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, 0, err
	}
	if !info.Mode().IsRegular() {
		return nil, 0, fmt.Errorf("workspace path is not a regular file")
	}
	if info.Size() > WorkspaceFilePreviewLimit {
		return nil, info.Size(), fmt.Errorf("file exceeds the 1 MiB preview limit")
	}
	body, err := io.ReadAll(io.LimitReader(file, WorkspaceFilePreviewLimit+1))
	if err != nil {
		return nil, 0, err
	}
	if len(body) > WorkspaceFilePreviewLimit {
		return nil, info.Size(), fmt.Errorf("file exceeds the 1 MiB preview limit")
	}
	if media {
		if WorkspaceMediaType(rel, body) == "" {
			return nil, info.Size(), fmt.Errorf("unsupported workspace media")
		}
	} else if bytes.IndexByte(body, 0) >= 0 {
		return nil, info.Size(), fmt.Errorf("binary files cannot be previewed")
	}
	return body, info.Size(), nil
}

var workspaceMediaTypes = map[string]string{
	".png": "image/png", ".jpeg": "image/jpeg", ".jpg": "image/jpeg", ".jpe": "image/jpeg",
	".gif": "image/gif", ".webp": "image/webp", ".bmp": "image/bmp", ".ico": "image/x-icon",
	".mp4": "video/mp4", ".webm": "video/webm",
}

// WorkspaceMediaType accepts only passive formats whose signatures match
// their file extensions. Never serve arbitrary Runner-provided MIME types.
func WorkspaceMediaType(path string, body []byte) string {
	ext := strings.ToLower(filepath.Ext(path))
	if ext == ".avif" && len(body) >= 12 && (string(body[4:12]) == "ftypavif" || string(body[4:12]) == "ftypavis") {
		return "image/avif"
	}
	if mime := workspaceMediaTypes[ext]; mime != "" && http.DetectContentType(body) == mime {
		return mime
	}
	return ""
}
