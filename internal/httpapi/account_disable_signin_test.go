package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"agentflow/internal/auth"
	"agentflow/internal/domain"
	"agentflow/internal/repo"

	"github.com/gin-gonic/gin"
)

// 停用 blocks the sign-in paths that do not use the password form: the SSO
// code exchange, a gateway identity header, and the loopback acceptance
// login. None of them mint a session, and exchanging a code does not clear
// the 停用 flag.
func TestDisabledAccountSignInPaths(t *testing.T) {
	t.Setenv("AGENTFLOW_TRUST_IDENTITY_HEADERS", "true")
	mockSSO := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(auth.IOAAuthResponse{
			Ret:  0,
			Data: &auth.IOAAuthData{StaffId: 7, LoginName: "disabled-member", ChineseName: "已停用"},
		})
	}))
	t.Cleanup(mockSSO.Close)
	client := auth.NewClient(auth.Config{
		PaaSID: "test_paas", AppToken: "test_token", AuthHost: mockSSO.URL,
		AuthURI: "/sso/access-token", AppDomain: "loopforge.example.com", SessionSecret: "secret123",
	})
	client.SetHTTPClient(mockSSO.Client())
	handler, st := newTestAuthServer(t, client)
	if err := st.PutUser(domain.User{LoginName: "disabled-member", ChineseName: "已停用", StaffID: 7}); err != nil {
		t.Fatal(err)
	}
	member, ok := st.UserByLoginName("disabled-member")
	if !ok {
		t.Fatal("member was not stored")
	}
	if _, err := st.SetUserDisabled(member.ID, true, "owner"); err != nil {
		t.Fatal(err)
	}

	exchange := httptest.NewRequest(http.MethodGet, "/api/auth/exchange?code=disabled-code", nil)
	exchange.Host = "loopforge.example.com"
	exchangeRec := httptest.NewRecorder()
	handler.ServeHTTP(exchangeRec, exchange)
	if exchangeRec.Code != http.StatusOK || !strings.Contains(exchangeRec.Body.String(), `"accountDisabled":true`) || !strings.Contains(exchangeRec.Body.String(), "账号已停用") {
		t.Fatalf("exchange: %d %s", exchangeRec.Code, exchangeRec.Body.String())
	}
	if login := signedSessionLogin(client, exchangeRec); login != "" {
		t.Fatalf("exchange minted a session for %s", login)
	}
	if stored, _ := st.UserByLoginName("disabled-member"); !stored.Disabled() || stored.DisabledBy != "owner" {
		t.Fatalf("exchange cleared 停用: %+v", stored)
	}

	current := httptest.NewRequest(http.MethodGet, "/api/auth/current", nil)
	current.RemoteAddr = "127.0.0.1:40000"
	current.Header.Set("Staffname", "disabled-member")
	currentRec := httptest.NewRecorder()
	handler.ServeHTTP(currentRec, current)
	if currentRec.Code != http.StatusOK || !strings.Contains(currentRec.Body.String(), `"accountDisabled":true`) {
		t.Fatalf("gateway: %d %s", currentRec.Code, currentRec.Body.String())
	}
	if login := signedSessionLogin(client, currentRec); login != "" {
		t.Fatalf("gateway minted a session for %s", login)
	}

	t.Setenv("AGENTFLOW_LOCAL_LOGIN_USER", "disabled-member")
	localHandler := &authHandlers{deps: &deps{repo: st, authClient: client}}
	localEngine := gin.New()
	localEngine.POST("/api/auth/local", localHandler.authLocal)
	local := httptest.NewRequest(http.MethodPost, "http://localhost:8088/api/auth/local", nil)
	local.RemoteAddr = "127.0.0.1:1234"
	local.Host = "localhost:8088"
	local.Header.Set("Origin", "http://localhost:8088")
	localRec := httptest.NewRecorder()
	localEngine.ServeHTTP(localRec, local)
	if localRec.Code != http.StatusForbidden || !strings.Contains(localRec.Body.String(), "account_disabled") || len(localRec.Result().Cookies()) != 0 {
		t.Fatalf("local login: %d %s", localRec.Code, localRec.Body.String())
	}
}

// The preview auto-login must not sign a 停用 account back in.
func TestPreviewLocalLoginSkipsDisabledAccount(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.PutUser(domain.User{LoginName: "preview-user", ChineseName: "预览"}); err != nil {
		t.Fatal(err)
	}
	user, _ := st.UserByLoginName("preview-user")
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "false")
	t.Setenv("AGENTFLOW_PREVIEW_LOCAL_LOGIN", "1")
	t.Setenv("AGENTFLOW_LOCAL_LOGIN_USER", user.LoginName)
	got, ok := (deps{repo: st}).previewLocalAuthUser()
	if !ok || got.LoginName != user.LoginName {
		t.Fatalf("preview before disable: %+v %v", got, ok)
	}
	if _, err := st.SetUserDisabled(user.ID, true, "owner"); err != nil {
		t.Fatal(err)
	}
	if _, ok := (deps{repo: st}).previewLocalAuthUser(); ok {
		t.Fatal("preview signed in a disabled account")
	}
	if _, err := st.SetUserDisabled(user.ID, false, "owner"); err != nil {
		t.Fatal(err)
	}
	if _, ok := (deps{repo: st}).previewLocalAuthUser(); !ok {
		t.Fatal("preview did not return after 启用")
	}
}

func signedSessionLogin(client *auth.Client, rec *httptest.ResponseRecorder) string {
	for _, c := range rec.Result().Cookies() {
		if c.Name != authCookieName || c.Value == "" || c.MaxAge < 0 {
			continue
		}
		user, err := client.ParseSignedUser(c.Value)
		if err != nil || user == nil || user.IsGuest {
			continue
		}
		return user.LoginName
	}
	return ""
}

// A legacy job with no saved run-as member must not fall back to a 停用
// project owner, even when that owner still has a key.
func TestLegacyScheduleSkipsDisabledOwner(t *testing.T) {
	st, err := repo.OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.PutUser(domain.User{LoginName: "legacy-owner", CodeBuddyAPIKey: "owner-key"}); err != nil {
		t.Fatal(err)
	}
	owner, _ := st.UserByLoginName("legacy-owner")
	if err := st.PutProject(domain.Project{ID: "legacy-proj", Name: "Legacy", OwnerID: owner.ID}); err != nil {
		t.Fatal(err)
	}
	a := &assistantHandlers{deps: &deps{repo: st}}
	job := domain.ScheduleJob{ProjectID: "legacy-proj", OwnerUserID: owner.ID, AssistantModel: "glm-5.1"}
	user, _, err := a.scheduleJobAssistantUser(job, job.AssistantModel)
	if err != nil || user.ID != owner.ID {
		t.Fatalf("enabled owner = %+v %v", user, err)
	}
	if _, err := st.SetUserDisabled(owner.ID, true, "admin"); err != nil {
		t.Fatal(err)
	}
	if user, _, err = a.scheduleJobAssistantUser(job, job.AssistantModel); err == nil || user.ID == owner.ID || !strings.Contains(err.Error(), "凭据") {
		t.Fatalf("disabled owner still runs the legacy job: user=%d err=%v", user.ID, err)
	}
}
