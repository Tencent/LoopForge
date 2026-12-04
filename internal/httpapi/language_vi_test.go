package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/locale"

	"github.com/gin-gonic/gin"
)

func TestVietnameseAPIErrorTranslatesOnlyKnownPlatformCopy(t *testing.T) {
	const known = "只有平台管理员可以修改平台级配置"
	const raw = "Provider 自定义错误 at /workspace/用户目录"
	for _, tc := range []struct {
		lang, wantHeader string
		wantKnown        string
	}{
		{lang: "vi", wantHeader: "vi", wantKnown: locale.Vietnamese.Message(known)},
		{lang: "en", wantHeader: "en", wantKnown: locale.English.Message(known)},
		{lang: "zh", wantHeader: "zh-CN", wantKnown: known},
	} {
		t.Run(tc.lang, func(t *testing.T) {
			router := gin.New()
			router.Use(requestLanguage())
			router.GET("/api/known", func(c *gin.Context) {
				c.JSON(http.StatusForbidden, gin.H{
					"error": known, "code": "forbidden_writer",
					"label": raw, "userInput": "用户提供 原始內容",
				})
			})
			router.GET("/api/unknown", func(c *gin.Context) {
				c.JSON(http.StatusBadGateway, gin.H{"error": raw, "code": "provider_error", "label": known})
			})
			router.GET("/api/success", func(c *gin.Context) {
				c.JSON(http.StatusOK, gin.H{"error": known, "label": raw})
			})
			for _, path := range []string{"/api/known", "/api/unknown", "/api/success"} {
				req := httptest.NewRequest(http.MethodGet, path, nil)
				req.Header.Set("X-LoopForge-Language", tc.lang)
				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, req)
				if got := rec.Header().Get("Content-Language"); got != tc.wantHeader {
					t.Errorf("%s Content-Language=%q want %q", path, got, tc.wantHeader)
				}
				var payload map[string]string
				if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
					t.Fatalf("%s invalid JSON: %v (%s)", path, err, rec.Body)
				}
				switch path {
				case "/api/known":
					if rec.Code != http.StatusForbidden || payload["error"] != tc.wantKnown ||
						payload["code"] != "forbidden_writer" || payload["label"] != raw ||
						payload["userInput"] != "用户提供 原始內容" {
						t.Errorf("known error rewrote contract or user data: code=%d payload=%v", rec.Code, payload)
					}
				case "/api/unknown":
					if rec.Code != http.StatusBadGateway || payload["code"] != "provider_error" || payload["label"] != known {
						t.Errorf("unknown provider response lost fields: code=%d payload=%v", rec.Code, payload)
					}
					if tc.lang != "en" && payload["error"] != raw {
						t.Errorf("%s unknown provider diagnostic was rewritten: %q", tc.lang, payload["error"])
					}
					if tc.lang == "en" && (payload["error"] == raw || locale.ContainsHan(payload["error"])) {
						t.Errorf("English legacy generic recovery behavior changed: %q", payload["error"])
					}
				case "/api/success":
					if rec.Code != http.StatusOK || payload["error"] != known || payload["label"] != raw {
						t.Errorf("successful user response was rewritten: code=%d payload=%v", rec.Code, payload)
					}
				}
			}
		})
	}
}

func TestVietnameseAPIErrorKeepsDynamicCredentialNameWithoutExposingUserFields(t *testing.T) {
	const provider = "DeepSeek"
	const original = "请先在个人配置中配置 DeepSeek API Key 后再使用 deepseek-flash 模型"
	router := gin.New()
	router.Use(requestLanguage())
	router.GET("/api/credential", func(c *gin.Context) {
		c.JSON(http.StatusBadRequest, gin.H{"error": original, "code": "credential_missing", "submittedUserText": "原始秘钥不存在"})
	})
	req := httptest.NewRequest(http.MethodGet, "/api/credential", nil)
	req.Header.Set("Accept-Language", "vi-VN,vi;q=0.9")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	var payload map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusBadRequest || rec.Header().Get("Content-Language") != "vi" ||
		!strings.Contains(payload["error"], provider) || !strings.Contains(payload["error"], "API Key") ||
		!strings.Contains(payload["error"], "cấu hình") || locale.ContainsHan(payload["error"]) ||
		payload["code"] != "credential_missing" || payload["submittedUserText"] != "原始秘钥不存在" {
		t.Fatalf("Vietnamese credential recovery changed provider or user data: headers=%v body=%v", rec.Header(), payload)
	}
}

func TestVietnameseAssistantFailureTranslatesKnownCopyAndPreservesRawDiagnostics(t *testing.T) {
	const platform = "CLI 异常退出，未完成本轮回复"
	const dynamic = "Provider 原始 lỗi code=XYZ path=/workspace/秘密"
	for _, lang := range []locale.Language{locale.Vietnamese, locale.English, locale.Chinese} {
		input := domain.AssistantFailure{
			Code: "CLI_EXIT_NONZERO", Phase: "execution", StatusCode: 503,
			Message: platform, Suggestion: dynamic,
		}
		got := localizeAssistantFailure(lang, input)
		if got.Code != input.Code || got.Phase != input.Phase || got.StatusCode != input.StatusCode {
			t.Fatalf("%s lost diagnostic identity: %+v", lang, got)
		}
		if lang != locale.English && got.Suggestion != dynamic {
			t.Fatalf("%s raw suggestion changed: %q", lang, got.Suggestion)
		}
		if got.Message != lang.Message(platform) {
			t.Fatalf("%s known platform failure = %q; expected %q", lang, got.Message, lang.Message(platform))
		}
		unknown := input
		unknown.Message = dynamic
		unknown.Code = "UNRECOGNIZED"
		actual := localizeAssistantFailure(lang, unknown)
		if lang != locale.English && actual != unknown {
			t.Fatalf("%s unknown provider diagnostic must stay exact: %+v", lang, actual)
		}
		if lang == locale.English && (actual.Message == dynamic || locale.ContainsHan(actual.Message)) {
			t.Fatalf("English legacy fallback unexpectedly changed: %+v", actual)
		}
	}
}
