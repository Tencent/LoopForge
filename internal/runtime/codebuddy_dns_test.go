package runtime

import (
	"errors"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

const (
	cbDNSLine      = "502 网络连接失败：无法解析服务器地址，请检查网络连接是否正常（getaddrinfo ENOTFOUND synthetic.invalid） (target: suppressed) (private detail)"
	cbDNSAssistant = `{"type":"assistant","message":{"content":[{"type":"text","text":"` + cbDNSLine + `"}]}}`
	cbEmptyFailure = `{"type":"result","is_error":true,"result":""}`
	cbFailureFrame = `{"type":"result","subtype":"error_during_execution","is_error":true,"errors":["` + cbDNSLine + `"],"errors_info":[{"status":502,"category":"network","code":3002,"details":"` + cbDNSLine + `"}]}`
	cbDNSZh        = "CodeBuddy 无法解析服务地址。请核对服务地址，并检查执行机器的 DNS 和网络连接。"
	cbDNSEn        = "CodeBuddy could not resolve the service address. Check the address and the execution machine's DNS and network connection."
)

func TestCodeBuddyDNSFailedResult(t *testing.T) {
	ex := domain.ExecutorDefinition{Kind: "codebuddy", Binary: "codebuddy", Protocol: "stream-json"}
	for _, tc := range []struct {
		name, lang, want string
	}{
		{"default", "", cbDNSZh},
		{"English", "en", cbDNSEn},
	} {
		t.Run(tc.name, func(t *testing.T) {
			options := InvocationOptions{DisableBrowser: true, Language: tc.lang}
			sb := &cvRProtocolSandbox{workspace: t.TempDir(), driver: "runner", lines: []domain.TelemetryEvent{
				{Name: "process.stdout", Message: cbDNSAssistant},
				{Name: "process.stdout", Message: `{"type":"system","subtype":"init"}`},
				{Name: "process.stdout", Message: cbFailureFrame},
			}}
			out, err := NewExecutorRunner().Run(t.Context(), sb, "check", ex, domain.AgentDefinition{ID: "check"}, domain.AgentAssetBundle{}, "check", options, nil)
			if err == nil || err.Error() != "executor reported an error: "+tc.want || out != tc.want {
				t.Error("local failure did not use the fixed, localized DNS diagnostic")
			}
			observer := NewProtocolObserver(ex, nil)
			_, closeInput, err := observer.OpenSOPInput(sb.command)
			if err != nil {
				t.Fatal(err)
			}
			defer closeInput()
			for _, event := range sb.lines {
				observer.Handle(event)
			}
			for _, err := range []error{observer.SOPResultError(), observer.CodeBuddySOPResultError()} {
				if err == nil || err.Error() != "executor reported an error: "+tc.want || observer.VisibleOutput() != tc.want {
					t.Error("remote failure did not use the fixed, localized DNS diagnostic")
				}
			}
		})
	}
}

func TestCodeBuddyDNSRequiresRootFailure(t *testing.T) {
	const generic = "executor reported an error"
	for _, tc := range []struct {
		name, kind string
		lines      []string
		want       string
	}{
		{"temporary DNS error", "codebuddy", []string{strings.ReplaceAll(cbFailureFrame, "ENOTFOUND", "EAI_AGAIN")}, generic + ": " + cbDNSZh},
		{"errors array only", "codebuddy", []string{`{"type":"result","is_error":true,"errors":["` + cbDNSLine + `"]}`}, generic + ": " + cbDNSZh},
		{"no diagnostic in result", "codebuddy", []string{cbDNSAssistant, cbEmptyFailure}, generic},
		{"success with errors", "codebuddy", []string{strings.Replace(cbFailureFrame, "true", "false", 1)}, ""},
		{"unrelated 502 detail", "codebuddy", []string{strings.ReplaceAll(cbFailureFrame, "ENOTFOUND", "ECONNRESET")}, generic},
		{"different category", "codebuddy", []string{strings.Replace(cbFailureFrame, "network", "other", 1)}, generic},
		{"other executor frame", "claude-code", []string{cbFailureFrame}, generic},
		{"mixed errors", "codebuddy", []string{`{"type":"result","is_error":true,"errors":["` + cbDNSLine + `","other"]}`}, generic},
		{"user request failed", "codebuddy", []string{`{"type":"result","is_error":true,"result":"other","errors":["` + cbDNSLine + `"]}`}, generic + ": other"},
		{"direct result", "codebuddy", []string{`{"type":"result","is_error":true,"result":"` + cbDNSLine + `"}`}, generic + ": " + cbDNSZh},
		{"direct error", "codebuddy", []string{`{"type":"error","error":"` + cbDNSLine + `"}`}, generic + ": " + cbDNSZh},
		{"success", "codebuddy", []string{cbDNSAssistant, `{"type":"result","is_error":false,"result":""}`}, ""},
		{"assistant only", "codebuddy", []string{cbDNSAssistant}, ""},
		{"child result", "codebuddy", []string{cbDNSAssistant, `{"type":"result","is_error":true,"parent_tool_use_id":"child"}`}, ""},
		{"child message", "codebuddy", []string{`{"type":"assistant","parent_tool_use_id":"child","message":{"content":[{"type":"text","text":"` + cbDNSLine + `"}]}}`, cbEmptyFailure}, generic},
		{"another executor", "claude-code", []string{cbDNSAssistant, cbEmptyFailure}, generic},
		{"other error", "codebuddy", []string{cbDNSAssistant, `{"type":"result","is_error":true,"result":"other"}`}, generic + ": other"},
		{"ordinary report", "codebuddy", []string{`{"type":"assistant","message":{"content":[{"type":"text","text":"Example ` + cbDNSLine + `"}]}}`, cbEmptyFailure}, generic},
		{"unrelated 502", "codebuddy", []string{`{"type":"assistant","message":{"content":[{"type":"text","text":"502 Bad Gateway"}]}}`, cbEmptyFailure}, generic},
		{"later output", "codebuddy", []string{cbDNSAssistant, `{"type":"assistant","message":{"content":[{"type":"text","text":"later"}]}}`, cbEmptyFailure}, generic},
		{"mixed content", "codebuddy", []string{`{"type":"assistant","message":{"content":[{"type":"text","text":"` + cbDNSLine + `"},{"type":"text","text":"analysis"}]}}`, cbEmptyFailure}, generic},
		{"intervening event", "codebuddy", []string{cbDNSAssistant, `{"type":"user","message":{"content":[]}}`, cbEmptyFailure}, generic},
		{"turn budget", "codebuddy", []string{cbDNSAssistant, `{"type":"result","is_error":true,"result":"maximum turns reached"}`}, ErrMaxTurns.Error()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			observer := NewProtocolObserver(domain.ExecutorDefinition{Kind: tc.kind, Protocol: "stream-json"}, nil)
			if tc.kind == "codebuddy" {
				_, closeInput, err := observer.OpenSOPInput(CommandSpec{codeBuddySOPInput: []byte("{}\n")})
				if err != nil {
					t.Fatal(err)
				}
				defer closeInput()
			}
			for _, line := range tc.lines {
				observer.Handle(domain.TelemetryEvent{Name: "process.stdout", Message: line})
			}
			err := observer.SOPResultError()
			if (err == nil) != (tc.want == "") || err != nil && err.Error() != tc.want {
				t.Fatal("unexpected change to the reported outcome")
			}
			if tc.want == ErrMaxTurns.Error() && !errors.Is(err, ErrMaxTurns) {
				t.Fatal("lost max-turns classification")
			}
		})
	}
}
