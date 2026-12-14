package domain

import (
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// PluginManifest describes a user-opened page or an existing MCP reference.
// No script, command, credentials or access to project data are granted.
type PluginManifest struct {
	API         string `json:"api"`
	ID          string `json:"id"`
	Version     string `json:"version"`
	Name        string `json:"name"`
	Description string `json:"description"`
	UI          string `json:"ui"`
	MCPServerID string `json:"mcpServerId"`
}

// Project entries deliberately exclude grants to other projects.
type PluginEntry struct {
	PluginManifest
	Enabled   bool      `json:"enabled"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type PluginVersion struct {
	PluginEntry
	ProjectIDs []string `json:"projectIds"`
}

type PluginChange struct {
	PluginVersion
	Action  string `json:"action"`
	ActorID int64  `json:"actorId"`
}

const PluginAPI = "loopforge/v1"

// Canonical lower-case keys also compare unambiguously under MySQL's
// case-insensitive collations. Both keys are literal URL path segments.
var pluginID = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`)
var pluginVersion = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[a-z0-9-]+(\.[a-z0-9-]+)*)?$`)

func ValidPluginID(id string) bool { return pluginID.MatchString(id) }
func ValidPluginVersion(version string) bool {
	return len(version) <= 64 && pluginVersion.MatchString(version)
}

func (m PluginManifest) Validate() error {
	if m.API != PluginAPI {
		return errors.New("仅支持 loopforge/v1 插件清单")
	}
	if !ValidPluginID(m.ID) {
		return errors.New("插件标识须以小写字母开头，只能包含小写字母、数字、短横线或下划线，最长 64 位")
	}
	if !ValidPluginVersion(m.Version) {
		return errors.New("插件版本应使用 1.0.0 或 1.0.0-beta.1 格式")
	}
	if strings.TrimSpace(m.Name) == "" || utf8.RuneCountInString(m.Name) > 128 || strings.IndexFunc(m.Name, unicode.IsControl) >= 0 {
		return errors.New("请输入不超过 128 个字符的插件名称")
	}
	if utf8.RuneCountInString(m.Description) > 2048 {
		return errors.New("插件说明不能超过 2048 个字符")
	}
	if m.UI == "" && m.MCPServerID == "" {
		return errors.New("请提供 HTTPS 页面地址或已有的 MCP 服务标识")
	}
	if m.MCPServerID != "" && ValidateResourceID(m.MCPServerID) != nil {
		return errors.New("MCP 服务标识无效")
	}
	if m.UI != "" {
		u, err := url.Parse(m.UI)
		if err != nil || len(m.UI) > 2048 || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Opaque != "" ||
			u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.ContainsAny(m.UI, "\\<>\"") || strings.IndexFunc(m.UI, unicode.IsSpace) >= 0 ||
			strings.IndexFunc(u.Path, unicode.IsControl) >= 0 {
			return errors.New("插件页面须使用 HTTPS 地址，不能包含账号、查询参数或片段")
		}
		if port := u.Port(); port != "" {
			if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
				return errors.New("插件页面端口无效")
			}
		}
	}
	return nil
}
