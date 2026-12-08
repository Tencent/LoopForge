package runtime

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"agentflow/internal/domain"
)

// CodeBuddyCredentialRejectionMessage identifies the attempted issuing site
// without repeating provider text or any part of the credential.
func CodeBuddyCredentialRejectionMessage(credential CodeBuddyCredential, status int) string {
	if domain.CodeBuddyUsesEnterpriseEndpoint(strings.TrimSpace(credential.InternetEnvironment)) {
		return fmt.Sprintf("CodeBuddy 企业服务拒绝了 API Key（HTTP %d）。请核对企业版本、服务地址、密钥和模型权限，再测试连接。", status)
	}
	if strings.TrimSpace(credential.BaseURL) != "" {
		return fmt.Sprintf("自定义网关拒绝了 CodeBuddy API Key（HTTP %d）。请核对网关的 Base URL、密钥和模型权限，再测试连接。", status)
	}
	site := "国际站"
	switch strings.TrimSpace(credential.InternetEnvironment) {
	case "internal":
		site = "国内站"
	case "ioa":
		site = "iOA"
	}
	if credential.Sponsored {
		return fmt.Sprintf("%s拒绝平台共享 CodeBuddy API Key（HTTP %d）。请联系管理员检查签发站点与模型权限。", site, status)
	}
	detail := "鉴权失败"
	if status == http.StatusForbidden {
		detail = "拒绝访问，请同时确认 Key 的模型权限"
	}
	return fmt.Sprintf("CodeBuddy API Key 在%s%s（HTTP %d）。Key 只在签发站点有效。请在个人配置核对站点和密钥，再测试连接。", site, detail, status)
}

var codeBuddyCredentialStatus = regexp.MustCompile(`(?i)\b(?:HTTP(?:/[0-9.]+)?\s+|status(?:\s+code)?[\s:=]+)(40[13])\b`)

// ExplainCodeBuddyCredentialRejection normalizes a terminal authentication
// error from a node's CLI. A successful report may cite an HTTP error as
// evidence, so only a bare rejection frame is recognized outside an error.
func ExplainCodeBuddyCredentialRejection(credential CodeBuddyCredential, output string, err error) error {
	status := ""
	if err != nil {
		text := strings.ToLower(err.Error())
		if strings.Contains(text, "codebuddy") || strings.Contains(text, "api key") || strings.Contains(text, "model service") {
			if match := codeBuddyCredentialStatus.FindStringSubmatch(text); len(match) > 1 {
				status = match[1]
			}
		}
	}
	if status == "" {
		text := strings.TrimSpace(output)
		code, _, _ := strings.Cut(text, " ")
		if len(text) < 120 && !strings.ContainsAny(text, "\r\n") && (code == "401" || code == "403") {
			status = code
		}
	}
	if status == "" {
		return err
	}
	code, _ := strconv.Atoi(status)
	return errors.New(CodeBuddyCredentialRejectionMessage(credential, code))
}
