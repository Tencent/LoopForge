package locale

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
)

func TestVietnamesePreferenceFromHeaderCookieAndAcceptLanguage(t *testing.T) {
	for _, tc := range []struct {
		name, override, cookie, accept string
		contextLang                    Language
		want                           Language
	}{
		{name: "explicit Vietnamese overrides English browser", override: "vi", cookie: "zh", accept: "en-US", want: Vietnamese},
		{name: "saved Vietnamese preference overrides English browser", cookie: "vi", accept: "en-US", want: Vietnamese},
		{name: "Vietnamese browser language", accept: "vi-VN,vi;q=0.9,en;q=0.8", want: Vietnamese},
		{name: "English preferred ahead of Vietnamese", accept: "en;q=0.9,vi;q=0.8", want: English},
		{name: "context Vietnamese without browser language", contextLang: Vietnamese, accept: "*", want: Vietnamese},
		{name: "unsupported explicit language does not mask Vietnamese cookie", override: "unknown", cookie: "vi", accept: "zh-CN", want: Vietnamese},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/bootstrap", nil)
			if tc.override != "" {
				req.Header.Set("X-LoopForge-Language", tc.override)
			}
			if tc.cookie != "" {
				req.AddCookie(&http.Cookie{Name: Cookie, Value: tc.cookie})
			}
			if tc.accept != "" {
				req.Header.Set("Accept-Language", tc.accept)
			}
			if tc.contextLang != "" {
				req = req.WithContext(WithContext(req.Context(), tc.contextLang))
			}
			if got := Request(req); got != tc.want {
				t.Fatalf("language = %q, want %q", got, tc.want)
			}
		})
	}
	if got := FromContext(WithContext(context.Background(), Vietnamese)); got != Vietnamese {
		t.Fatalf("context Vietnamese lost: %q", got)
	}
}

func TestVietnameseTextAndMessagesRespectUserContentAndLegacyCallers(t *testing.T) {
	if got := Vietnamese.Text("中文", "English", "Tiếng Việt"); got != "Tiếng Việt" {
		t.Fatalf("explicit Vietnamese copy = %q", got)
	}
	if got := Vietnamese.Text("中文", "English"); got != "English" {
		t.Fatalf("untranslated Vietnamese copy must fall back to English, got %q", got)
	}
	const knownPlatform = "只有平台管理员可以修改平台级配置"
	const knownVietnamese = "Chỉ quản trị viên nền tảng có thể thay đổi cài đặt toàn nền tảng"
	if got := Vietnamese.Text(knownPlatform, "Only admins can change settings"); got != knownVietnamese {
		t.Fatalf("existing two-argument platform copy did not use the Vietnamese catalog: %q", got)
	}
	if got := Vietnamese.Text(knownPlatform, "Only admins can change settings", "Nhãn tùy chỉnh"); got != "Nhãn tùy chỉnh" {
		t.Fatalf("explicit Vietnamese copy must have priority over dictionary fallback: %q", got)
	}
	if got := Chinese.Text("中文", "English", "Tiếng Việt"); got != "中文" {
		t.Fatalf("Chinese changed: %q", got)
	}
	if got := English.Text("中文", "English", "Tiếng Việt"); got != "English" {
		t.Fatalf("English changed: %q", got)
	}
	const platform = "只有平台管理员可以修改平台级配置"
	vi := Vietnamese.Message(platform)
	if vi == platform || vi == English.Message(platform) || strings.TrimSpace(vi) == "" || ContainsHan(vi) {
		t.Fatalf("known platform message was not translated into Vietnamese: %q", vi)
	}
	const rawUserData = "Tên vai trò 自定义角色 · custom provider-error"
	if got := Vietnamese.Message(rawUserData); got != rawUserData {
		t.Fatalf("unknown user-provided text changed: %q", got)
	}
}

var viTemplateTokens = regexp.MustCompile("(?m)\\{\\{[^}]+\\}\\}|\\$\\{[A-Za-z_][A-Za-z0-9_]*[^}]*\\}|\\$[A-Za-z_][A-Za-z0-9_]*|%[0-9$]*[sdqv]")

// The English dictionary is the stable set of platform-owned message keys.
// Every Vietnamese value must retain executable placeholders and shell vars.
func TestVietnameseMessageCatalogCoversEnglishKeysAndTemplateTokens(t *testing.T) {
	if len(vietnameseMessages) != len(englishMessages) {
		t.Fatalf("Vietnamese catalog has %d entries; English catalog has %d", len(vietnameseMessages), len(englishMessages))
	}
	for key, en := range englishMessages {
		vi, ok := vietnameseMessages[key]
		if !ok || strings.TrimSpace(vi) == "" {
			t.Errorf("missing Vietnamese translation for platform message key %q", key)
			continue
		}
		enTokens := viTemplateTokens.FindAllString(en, -1)
		viTokens := viTemplateTokens.FindAllString(vi, -1)
		sort.Strings(enTokens)
		sort.Strings(viTokens)
		if !reflect.DeepEqual(enTokens, viTokens) {
			t.Errorf("placeholder mismatch for key %q: English=%q Vietnamese=%q", key, enTokens, viTokens)
		}
	}
}
func TestClaudeCredentialPlatformErrorsAreKnownWithoutChangingRawProviderText(t *testing.T) {
	for _, tt := range []struct {
		source, english, vietnamese string
	}{
		{"请选择有效的 Claude Code 认证方式", "Please choose a valid Claude Code authentication method.", "Vui lòng chọn phương thức xác thực Claude Code hợp lệ."},
		{"请填写有效的 Claude Code Bearer Token", "Enter a valid Claude Code Bearer token.", "Vui lòng nhập Bearer token Claude Code hợp lệ."},
		{"请先填写 Claude Code API Key 或 Bearer Token", "Configure a Claude Code API key or Bearer token first.", "Vui lòng nhập API key Claude Code hoặc Bearer token trước."},
		{"请填写有效的 Claude Code API Key", "Enter a valid Claude Code API key.", "Vui lòng nhập API key Claude Code hợp lệ."},
	} {
		if got := English.Message(tt.source); got != tt.english {
			t.Errorf("English credential error %q translated as %q", tt.source, got)
		}
		if got := Vietnamese.Message(tt.source); got != tt.vietnamese {
			t.Errorf("Vietnamese credential error %q translated as %q", tt.source, got)
		}
		if got := Chinese.Message(tt.source); got != tt.source {
			t.Errorf("Chinese credential error must keep canonical text %q, got %q", tt.source, got)
		}
	}
	const providerData = "Claude provider stderr: 用户原始内容 401"
	if got := Vietnamese.Message(providerData); got != providerData {
		t.Fatalf("raw provider diagnostic changed: %q", got)
	}
}

func TestForMessageDetectsVietnameseEnglishAndChinese(t *testing.T) {
	if got := ForMessage("xin chào, kiểm tra tiến độ"); got != Vietnamese {
		t.Fatalf("Vietnamese message detected as %q", got)
	}
	if got := ForMessage("hello, check status"); got != English {
		t.Fatalf("English message detected as %q", got)
	}
	if got := ForMessage("查看项目进度"); got != Chinese {
		t.Fatalf("Chinese message detected as %q", got)
	}
	if got := ForMessage(""); got != Chinese {
		t.Fatalf("Empty message detected as %q", got)
	}
}
