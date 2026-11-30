package httpapi

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"agentflow/internal/auth"
	"agentflow/internal/engine"
	"agentflow/internal/runtime"

	"golang.org/x/crypto/ssh"
)

func TestWorkspaceSSHDeviceAuthorization(t *testing.T) {
	t.Setenv("AGENTFLOW_SESSION_SECRET", rand.Text())
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	a, owner, peer, _, _ := sharedWorkbenchFixture(t)
	project, _ := a.repo.Project("workbench")
	for i := range project.Members {
		if project.Members[i].UserID == peer.ID {
			project.Members[i].Role = "viewer"
		}
	}
	if err := a.repo.PutProject(project); err != nil {
		t.Fatal(err)
	}
	g := New(a.repo, engine.New(a.repo, runtime.NewManager(t.TempDir())), nil, "", "")
	auth := auth.NewClientFromEnv()
	ownerCookie, err := auth.SignUser(domainUserToAuth(owner))
	if err != nil {
		t.Fatal(err)
	}
	viewerCookie, err := auth.SignUser(domainUserToAuth(peer))
	if err != nil {
		t.Fatal(err)
	}
	request := func(method, path string, data any, cookie, origin, credential string, want int) map[string]string {
		t.Helper()
		raw, err := json.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, "https://loopforge.test"+path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		if cookie != "" {
			req.AddCookie(&http.Cookie{Name: authCookieName, Value: cookie})
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if credential != "" {
			req.Header.Set("Authorization", "LoopForgeSSH "+credential)
		}
		w := httptest.NewRecorder()
		g.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s status = %d, want %d", method, path, w.Code, want)
		}
		var response map[string]string
		_ = json.Unmarshal(w.Body.Bytes(), &response)
		return response
	}

	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	verifier := base64.RawURLEncoding.EncodeToString(random[:])
	sum := sha256.Sum256([]byte(verifier))
	approval := map[string]string{
		"publicKey": string(ssh.MarshalAuthorizedKey(key)),
		"challenge": base64.RawURLEncoding.EncodeToString(sum[:]),
	}
	exchange := map[string]string{"verifier": verifier}
	const authorizePath = "/api/runs/shared-run/workspace/ssh/authorize"
	const exchangePath = "/api/workspace-ssh/exchange"
	const sessionPath = "/api/workspace-ssh/shared-run/session"
	const origin = "https://loopforge.test"
	request(http.MethodPost, exchangePath, exchange, "", "", "", http.StatusAccepted)
	request(http.MethodPost, authorizePath, approval, "", origin, "", http.StatusUnauthorized)
	request(http.MethodPost, authorizePath, approval, ownerCookie, "", "", http.StatusForbidden)
	request(http.MethodPost, authorizePath, approval, viewerCookie, origin, "", http.StatusForbidden)
	request(http.MethodPost, authorizePath, approval, ownerCookie, origin, "", http.StatusNoContent)
	request(http.MethodPost, exchangePath, exchange, "", origin, "", http.StatusForbidden)
	device := request(http.MethodPost, exchangePath, exchange, "", "", "", http.StatusOK)["device"]
	if device == "" {
		t.Fatal("no device credential")
	}
	request(http.MethodPost, authorizePath, approval, ownerCookie, origin, "", http.StatusConflict)
	request(http.MethodPost, exchangePath, exchange, "", "", "", http.StatusAccepted)

	result := request(http.MethodPost, sessionPath, nil, "", "", device, http.StatusOK)
	grant := result["grant"]
	if grant == "" || result["hostKey"] == "" {
		t.Fatal("no workspace grant or host key")
	}
	// A valid grant reaches the WebSocket-only check on the intended workspace.
	request(http.MethodGet, "/api/workspace-ssh/shared-run/connect", nil, "", "", grant, http.StatusBadRequest)
	request(http.MethodGet, "/api/workspace-ssh/shared-run/connect", nil, "", "", device, http.StatusUnauthorized)
	request(http.MethodGet, "/api/workspace-ssh/other-run/connect", nil, "", "", grant, http.StatusUnauthorized)
	request(http.MethodPost, sessionPath, nil, "", "", grant, http.StatusUnauthorized)
	request(http.MethodGet, "/api/runs/shared-run/workspace", nil, "", "", grant, http.StatusUnauthorized)
}
