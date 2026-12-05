package main

import (
	"strings"
	"testing"

	"agentflow/internal/repo"
)

// -disable / -enable change an existing account and never create one.
// The password and the rest of the row stay, so 启用 restores the same login.
func TestSetDisabledRefusesMissingAccountsAndKeepsThePassword(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)

	if _, err := setDisabled(st, "missing", true); err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("missing account: %v", err)
	}
	if _, err := st.CreateLocalAccount("cli-user", "cli-password", false); err != nil {
		t.Fatal(err)
	}
	msg, err := setDisabled(st, "cli-user", true)
	if err != nil || !strings.Contains(msg, "cli-user is disabled") {
		t.Fatalf("disable: %q %v", msg, err)
	}
	disabled, ok := st.UserByLoginName("cli-user")
	if !ok || !disabled.Disabled() || disabled.DisabledBy != "loopforge-account" {
		t.Fatalf("stored account: %+v %v", disabled, ok)
	}
	if !st.CheckLocalPassword(disabled.ID, "cli-password") {
		t.Fatal("停用 removed the password")
	}

	msg, err = setDisabled(st, "cli-user", false)
	if err != nil || msg != "Account cli-user is enabled." {
		t.Fatalf("enable: %q %v", msg, err)
	}
	enabled, _ := st.UserByLoginName("cli-user")
	if enabled.Disabled() || !st.CheckLocalPassword(enabled.ID, "cli-password") {
		t.Fatalf("启用 did not restore the same login: %+v", enabled)
	}
}
