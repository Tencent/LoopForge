package runtime

import (
	"errors"
	"fmt"
	"strings"

	"agentflow/internal/domain"
)

// Validate the original address before trimming trailing slashes. In
// particular, "/" must not select the CLI's official service. Keep the URL
// out of errors because a malformed one may itself contain a credential.
func providerBaseURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if !domain.ValidCLIBaseURL(raw) || strings.ContainsAny(raw, "?#") {
		return "", errors.New("Base URL 必须是有效的 HTTP(S) 服务地址，不能包含账号、密码、查询参数或片段")
	}
	return raw, nil
}

// AgentCLIProtocolOptions defines the supported protocols and defaults.
// These names translate each protocol into the individual CLI's config.
type gatewayWireNames struct {
	openCode, kimi, pi, zcode string
}

var gatewayWires = map[string]gatewayWireNames{
	AgentCLIProtocolChat:      {openCode: "@ai-sdk/openai-compatible", kimi: "openai", pi: "openai-completions", zcode: "openai-chat-completions"},
	AgentCLIProtocolResponses: {openCode: "@ai-sdk/openai", kimi: "openai_responses", pi: "openai-responses", zcode: "openai-responses"},
	AgentCLIProtocolMessages:  {openCode: "@ai-sdk/anthropic", kimi: "anthropic", pi: "anthropic-messages", zcode: "anthropic-messages"},
}

// Unlike the settings display, an invocation must never silently reinterpret
// an explicit protocol or send a custom gateway key to a vendor-only CLI.
func agentCLIEndpoint(kind string, cred ProviderCredential) (baseURL, protocol string, err error) {
	raw := strings.TrimSpace(cred.BaseURL)
	if kind == AgentCLICursor && raw != "" {
		return "", "", errors.New("Cursor CLI 不支持自定义 Base URL，请使用 Cursor API Key")
	}
	protocol = AgentCLIProtocol(kind, cred.Protocol)
	if requested := strings.TrimSpace(cred.Protocol); requested != "" && requested != protocol {
		return "", "", fmt.Errorf("%s 不支持所选协议", AgentCLILabel(kind))
	}
	if kind == AgentCLIAntigravity && protocol == AgentCLIProtocolGemini {
		baseURL, err = domain.NormalizeAntigravityGeminiBaseURL(raw)
	} else {
		baseURL, err = providerBaseURL(raw)
		baseURL = strings.TrimRight(baseURL, "/")
	}
	if err != nil {
		return "", "", err
	}
	if baseURL == "" && AgentCLINeedsBaseURL(kind, protocol) {
		return "", "", fmt.Errorf("%s 需要在个人配置中填写 Base URL", AgentCLILabel(kind))
	}
	return baseURL, protocol, nil
}
