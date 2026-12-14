package httpapi

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"agentflow/internal/auth"
	"agentflow/internal/domain"
	"agentflow/internal/repo"
)

// Issue #11: a platform administrator can 停用 an account. Its sessions and
// API tokens stop working at once, password sign-in is refused with a clear
// reason, no data is removed, and 启用 restores access.
func TestPlatformAdminsDisableAndEnableAccounts(t *testing.T) {
	s, client, owner, member := platformSettingsFixture(t)
	const origin = "http://localhost"
	memberUser, _ := s.UserByLoginName("member")
	ownerUser, _ := s.UserByLoginName("owner")
	path := "/api/platform/accounts/" + itoa(memberUser.ID) + "/disabled"

	const rawToken = "af_disable_test_token"
	sum := sha256.Sum256([]byte(rawToken))
	if err := s.PutAPIToken(domain.APIToken{ID: "tok-member", UserID: memberUser.ID, Name: "ci", Prefix: "af_disa", TokenHash: hex.EncodeToString(sum[:]), CreatedAt: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	bearer := func() int {
		r := httptest.NewRequest("GET", "http://localhost/api/bootstrap", nil)
		r.Header.Set("Authorization", "Bearer "+rawToken)
		w := httptest.NewRecorder()
		client.h.ServeHTTP(w, r)
		return w.Code
	}
	if code := client.call(member, "GET", "/api/bootstrap", "", "").Code; code != 200 {
		t.Fatalf("member session before disable: %d", code)
	}
	if code := bearer(); code == 401 {
		t.Fatalf("member token before disable: %d", code)
	}

	// Only administrators, same-origin, with an explicit value.
	if w := client.call(member, "PUT", path, origin, `{"disabled":true}`); w.Code != 403 {
		t.Fatalf("member disable: %d", w.Code)
	}
	if w := client.call(owner, "PUT", path, "https://attacker.invalid", `{"disabled":true}`); w.Code != 403 {
		t.Fatalf("cross-origin disable: %d", w.Code)
	}
	if w := client.call(owner, "PUT", path, origin, `{}`); w.Code != 400 {
		t.Fatalf("missing disabled: %d", w.Code)
	}
	if w := client.call(owner, "PUT", "/api/platform/accounts/999999/disabled", origin, `{"disabled":true}`); w.Code != 404 {
		t.Fatalf("missing account: %d", w.Code)
	}
	if w := client.call(owner, "PUT", "/api/platform/accounts/nope/disabled", origin, `{"disabled":true}`); w.Code != 400 {
		t.Fatalf("invalid id: %d %s", w.Code, w.Body.String())
	}
	if w := client.call(owner, "PUT", "/api/platform/accounts/"+itoa(ownerUser.ID)+"/disabled", origin, `{"disabled":true}`); w.Code != 400 || !strings.Contains(w.Body.String(), "自己") {
		t.Fatalf("self disable: %d %s", w.Code, w.Body.String())
	}

	w := client.call(owner, "PUT", path, origin, `{"disabled":true}`)
	var account repo.PlatformAccount
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &account) != nil || !account.Disabled || account.DisabledBy != "owner" || account.DisabledAt == nil {
		t.Fatalf("disable: %d %s", w.Code, w.Body.String())
	}

	// The existing session and API token stop working at once.
	if code := client.call(member, "GET", "/api/bootstrap", "", "").Code; code != 401 {
		t.Fatalf("disabled member session still works: %d", code)
	}
	if code := bearer(); code != 401 {
		t.Fatalf("disabled member token still works: %d", code)
	}
	current := client.call(member, "GET", "/api/auth/current", "", "")
	if !strings.Contains(current.Body.String(), `"accountDisabled":true`) || !strings.Contains(current.Body.String(), `"isGuest":true`) {
		t.Fatalf("auth/current for a disabled session: %s", current.Body.String())
	}

	// Password sign-in is refused with the reason; a wrong password still
	// answers the generic error, so the status is not revealed to guessers.
	signIn := func(password string) *httptest.ResponseRecorder {
		return client.call(nil, "POST", "/api/auth/password", origin, `{"login":"member","password":"`+password+`"}`)
	}
	if w := signIn("member-password"); w.Code != 403 || !strings.Contains(w.Body.String(), "账号已停用") || !strings.Contains(w.Body.String(), "account_disabled") || len(w.Result().Cookies()) != 0 {
		t.Fatalf("disabled sign-in: %d %s", w.Code, w.Body.String())
	}
	if w := signIn("wrong-password"); w.Code != 401 {
		t.Fatalf("wrong password: %d", w.Code)
	}

	// The list shows the status; no data was removed.
	listed := client.call(owner, "GET", "/api/platform/accounts", "", "")
	if !strings.Contains(listed.Body.String(), `"disabled":true`) {
		t.Fatalf("list: %s", listed.Body.String())
	}
	if !s.CheckLocalPassword(memberUser.ID, "member-password") || len(s.APITokens(memberUser.ID)) != 1 {
		t.Fatal("disabling must keep the password and tokens")
	}

	// 启用 restores sign-in with the same password, and the token.
	if w := client.call(owner, "PUT", path, origin, `{"disabled":false}`); w.Code != 200 || strings.Contains(w.Body.String(), `"disabled":true`) {
		t.Fatalf("enable: %d %s", w.Code, w.Body.String())
	}
	again := client.signIn("member", "member-password")
	if code := client.call(again, "GET", "/api/bootstrap", "", "").Code; code != 200 {
		t.Fatalf("re-enabled member session: %d", code)
	}
	if code := bearer(); code == 401 {
		t.Fatalf("re-enabled member token: %d", code)
	}
}

// A disabled administrator loses administration with its session, and an
// administrator can never disable their own account, so at least one
// administrator who can sign in always remains.
func TestDisabledAdminCannotAdminister(t *testing.T) {
	s, client, owner, _ := platformSettingsFixture(t)
	const origin = "http://localhost"
	if _, err := s.CreateLocalAccount("ops", "ops-password", true); err != nil {
		t.Fatal(err)
	}
	ops := client.signIn("ops", "ops-password")
	ownerUser, _ := s.UserByLoginName("owner")
	opsUser, _ := s.UserByLoginName("ops")
	if w := client.call(owner, "PUT", "/api/platform/accounts/"+itoa(opsUser.ID)+"/disabled", origin, `{"disabled":true}`); w.Code != 200 {
		t.Fatalf("disable ops: %d %s", w.Code, w.Body.String())
	}
	if w := client.call(ops, "PUT", "/api/platform/accounts/"+itoa(ownerUser.ID)+"/disabled", origin, `{"disabled":true}`); w.Code != 401 && w.Code != 403 {
		t.Fatalf("a disabled admin still administers: %d", w.Code)
	}
	if w := client.call(owner, "PUT", "/api/platform/accounts/"+itoa(ownerUser.ID)+"/disabled", origin, `{"disabled":true}`); w.Code != 400 {
		t.Fatalf("the last active admin disabled itself: %d", w.Code)
	}
	if u, _ := s.UserByLoginName("owner"); u.Disabled() {
		t.Fatal("owner must stay enabled")
	}
}

// The last administrator who can still sign in cannot be 停用, including by
// an allowlisted administrator who has no account row of their own. That is
// the only way the actor is not themselves the last active admin.
func TestCannotDisableTheLastActiveAdmin(t *testing.T) {
	t.Setenv("AGENTFLOW_SESSION_SECRET", "disable-last-admin")
	t.Setenv("AGENTFLOW_PLATFORM_ADMINS", "ghost-admin")
	s, client, _, _ := platformSettingsFixture(t)
	ownerUser, _ := s.UserByLoginName("owner")
	token, err := auth.NewClientFromEnv().SignUser(&auth.User{LoginName: "ghost-admin", AuthTime: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	ghost := &http.Cookie{Name: authCookieName, Value: token}
	const origin = "http://localhost"
	w := client.call(ghost, "PUT", "/api/platform/accounts/"+itoa(ownerUser.ID)+"/disabled", origin, `{"disabled":true}`)
	if w.Code != 400 || !strings.Contains(w.Body.String(), "最后一个") {
		t.Fatalf("last admin: %d %s", w.Code, w.Body.String())
	}
	if u, _ := s.UserByLoginName("owner"); u.Disabled() {
		t.Fatal("the last active admin was disabled")
	}
}

func TestOldBrowserSessionsCannotResumeAfterReactivationOrPasswordReset(t *testing.T) {
	store, client, owner, member := platformSettingsFixture(t)
	u, _ := store.UserByLoginName("member")
	path := "/api/platform/accounts/" + itoa(u.ID) + "/disabled"
	const origin = "http://localhost"
	for _, disabled := range []string{`{"disabled":true}`, `{"disabled":false}`} {
		if w := client.call(owner, "PUT", path, origin, disabled); w.Code != 200 {
			t.Fatalf("change account state: %d", w.Code)
		}
	}
	checkRevoked := func(cookie *http.Cookie) {
		t.Helper()
		if res := client.call(cookie, "GET", "/api/bootstrap", "", ""); res.Code != 401 {
			t.Fatalf("old browser session still accepted: %d", res.Code)
		}
		current := client.call(cookie, "GET", "/api/auth/current", "", "")
		if !strings.Contains(current.Body.String(), `"isGuest":true`) {
			t.Fatal("stale browser session refreshed")
		}
		for _, c := range current.Result().Cookies() {
			if c.Name == authCookieName && c.Value != "" {
				t.Fatal("cookie refreshed after revocation")
			}
		}
	}
	checkRevoked(member)
	fresh := client.signIn("member", "member-password")
	if res := client.call(fresh, "GET", "/api/bootstrap", "", ""); res.Code != 200 {
		t.Fatalf("new browser session rejected: %d", res.Code)
	}
	if err := store.SetLocalPassword(u.ID, "updated-local-password"); err != nil {
		t.Fatal(err)
	}
	checkRevoked(fresh)
	after := client.signIn("member", "updated-local-password")
	if res := client.call(after, "GET", "/api/bootstrap", "", ""); res.Code != 200 {
		t.Fatalf("new password session rejected: %d", res.Code)
	}
	if res := client.call(owner, "GET", "/api/bootstrap", "", ""); res.Code != 200 {
		t.Fatal("unrelated account affected")
	}
}

func TestPasswordWriteFailurePreservesBrowserSession(t *testing.T) {
	store, client, _, member := platformSettingsFixture(t)
	u, _ := store.UserByLoginName("member")
	if err := store.DB.Exec(`CREATE TRIGGER fail_password BEFORE UPDATE ON local_accounts BEGIN SELECT RAISE(ABORT,'simulated password write failure'); END`).Error; err != nil {
		t.Fatal(err)
	}
	if err := store.SetLocalPassword(u.ID, "changed-password"); err == nil {
		t.Fatal("expected simulated write failure")
	}
	if !store.CheckLocalPassword(u.ID, "member-password") {
		t.Fatal("password changed after rollback")
	}
	if res := client.call(member, "GET", "/api/bootstrap", "", ""); res.Code != 200 {
		t.Fatal("session revoked despite rollback")
	}
}

func TestBrowserSessionRequiresAvailableIdentityStore(t *testing.T) {
	store, client, _, member := platformSettingsFixture(t)
	if err := store.DB.Exec("ALTER TABLE users RENAME TO unavailable_users").Error; err != nil {
		t.Fatal(err)
	}
	if res := client.call(member, "GET", "/api/bootstrap", "", ""); res.Code != 401 {
		t.Fatalf("session accepted without identity store: %d", res.Code)
	}
	if res := client.call(member, "GET", "/api/auth/current", "", ""); res.Code != 503 {
		t.Fatalf("unexpected identity lookup status: %d", res.Code)
	}
}
