package web

import (
	"os/exec"
	"testing"
)

// 中文界面的浏览器原生校验气泡是浏览器语言决定的（英文），这里锁定按 validity 状态给出的中文文案。
// 接管逻辑在 native-validation.js（index.html 与 login.html 共同加载），不再随 app.js 走。
func TestNativeValidationMessagesAreLocalized(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	if out, err := exec.Command(node, "native_validation_localization_test.js", "native-validation.js").CombinedOutput(); err != nil {
		t.Fatalf("native validation localization: %v\n%s", err, out)
	}
}
