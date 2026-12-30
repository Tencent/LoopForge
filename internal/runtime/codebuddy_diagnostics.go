package runtime

import (
	"regexp"
	"strings"
)

// A CodeBuddy root result can be empty even when errors_info reports a
// resolver failure. Only inspect the failed terminal frame. Assistant output
// and earlier tool failures are not a reliable source of the final error.
var codeBuddyDNSLine = regexp.MustCompile(`^502 网络连接失败：无法解析服务器地址，请检查网络连接是否正常[（(]getaddrinfo (?:ENOTFOUND|EAI_AGAIN) [^[:space:]）)]+[）)](?:[ \t]+\([^()\r\n]*\))*$`)

func (s *codeBuddyBackgroundStream) failureText(message string, frame map[string]any) string {
	diagnostic := strings.TrimSpace(message)
	if diagnostic == "" {
		if info, ok := frame["errors_info"]; ok {
			entries := sliceValue(info)
			if len(entries) != 1 {
				return message
			}
			err, _ := entries[0].(map[string]any)
			if stringValue(err["category"]) != "network" {
				return message
			}
			diagnostic = stringValue(err["details"])
		} else if entries := sliceValue(frame["errors"]); len(entries) == 1 {
			diagnostic = stringValue(entries[0])
		}
	}
	if !codeBuddyDNSLine.MatchString(strings.TrimSpace(diagnostic)) {
		return message
	}
	// Keep endpoint names and request identifiers out of persisted node errors.
	return s.language.Text("CodeBuddy 无法解析服务地址。请核对服务地址，并检查执行机器的 DNS 和网络连接。",
		"CodeBuddy could not resolve the service address. Check the address and the execution machine's DNS and network connection.")
}
