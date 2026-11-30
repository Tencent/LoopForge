package httpapi

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"

	"agentflow/internal/workspacessh"

	"github.com/gin-gonic/gin"
)

const (
	workspaceSSHDeviceScope = "device"
	workspaceSSHGrantScope  = "workspace"
	workspaceSSHDeviceTTL   = 30 * 24 * time.Hour
	workspaceSSHGrantTTL    = 2 * time.Hour
	workspaceSSHPairingTTL  = 5 * time.Minute
)

type workspaceSSHPairing struct {
	claims   workspaceSSHClaims
	expires  time.Time
	consumed bool
}

type workspaceSSHClaims struct {
	Host  string `json:"host"`
	User  int64  `json:"user"`
	Key   []byte `json:"key"`
	RunID string `json:"run,omitempty"`
	Until int64  `json:"until"`
}

func isWorkspaceSSHClientPath(path string) bool {
	if path == "/api/workspace-ssh/exchange" {
		return true
	}
	rest, found := strings.CutPrefix(path, "/api/workspace-ssh/")
	id, operation, ok := strings.Cut(rest, "/")
	return found && ok && id != "" && (operation == "session" || operation == "connect")
}

func workspaceSSHCredential(r *http.Request) (string, bool) {
	scheme, raw, found := strings.Cut(r.Header.Get("Authorization"), " ")
	return raw, found && strings.EqualFold(scheme, "LoopForgeSSH")
}

func workspaceSSHMAC(secret, scope, payload string) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("loopforge:workspace-ssh:authorization:v1\x00" + scope + "\x00" + payload))
	return mac.Sum(nil)
}

func signWorkspaceSSHCredential(secret, scope string, claims workspaceSSHClaims) string {
	raw, _ := json.Marshal(claims)
	payload := base64.RawURLEncoding.EncodeToString(raw)
	return payload + "." + base64.RawURLEncoding.EncodeToString(workspaceSSHMAC(secret, scope, payload))
}

// These credentials are only recognized by the desktop SSH handlers. The
// ordinary API and runner control plane retain their own authentication.
func (h *runsHandlers) workspaceSSHRequest(r *http.Request, scope string) (*http.Request, workspaceSSHClaims, bool) {
	var claims workspaceSSHClaims
	secret := workspaceSSHSecret()
	raw, ok := workspaceSSHCredential(r)
	if !ok || secret == "" || r.Header.Get("Origin") != "" || len(raw) > 4096 {
		return r, claims, false
	}
	payload, signature, found := strings.Cut(raw, ".")
	mac, err := base64.RawURLEncoding.DecodeString(signature)
	if !found || err != nil || !hmac.Equal(mac, workspaceSSHMAC(secret, scope, payload)) {
		return r, claims, false
	}
	data, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil || json.Unmarshal(data, &claims) != nil || claims.Until <= time.Now().Unix() ||
		!strings.EqualFold(claims.Host, r.Host) || len(claims.Key) == 0 {
		return r, claims, false
	}
	user, exists := h.repo.User(claims.User)
	if !exists {
		return r, claims, false
	}
	ctx := context.WithValue(r.Context(), requestUserContextKey{}, domainUserToAuth(user))
	return r.WithContext(ctx), claims, true
}

// The local connector keeps the random verifier. Only its SHA-256 challenge and
// SSH public key travel through the browser authorization page.
func (h *runsHandlers) approveWorkspaceSSHDevice(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	origin, err := url.Parse(c.GetHeader("Origin"))
	if err != nil || (origin.Scheme != "http" && origin.Scheme != "https") ||
		!strings.EqualFold(origin.Host, c.Request.Host) || c.GetHeader("Authorization") != "" {
		c.JSON(http.StatusForbidden, gin.H{"error": "请在已登录的 LoopForge 页面授权"})
		return
	}
	if _, ok := h.requestUser(c.Request, false); !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录 LoopForge"})
		return
	}
	_, actor, ok := h.editableWorkspaceSSHActor(c)
	if !ok {
		return
	}
	var data struct {
		Challenge string `json:"challenge"`
		PublicKey string `json:"publicKey"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8<<10)
	if !decode(c, &data) {
		return
	}
	challenge, err := base64.RawURLEncoding.Strict().DecodeString(data.Challenge)
	key, keyErr := workspacessh.ClientPublicKey([]byte(data.PublicKey))
	if err != nil || len(challenge) != sha256.Size || keyErr != nil || len(key) > 512 || actor <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的设备授权请求"})
		return
	}

	now := time.Now()
	mapKey := strings.ToLower(c.Request.Host) + "/" + base64.RawURLEncoding.EncodeToString(challenge)
	relay := h.workspaceSSH
	relay.mu.Lock()
	for k, pending := range relay.pairings {
		if !now.Before(pending.expires) {
			delete(relay.pairings, k)
		}
	}
	_, exists := relay.pairings[mapKey]
	full := len(relay.pairings) >= 512
	if !exists && !full {
		relay.pairings[mapKey] = workspaceSSHPairing{
			claims:  workspaceSSHClaims{Host: c.Request.Host, User: actor, Key: key, Until: now.Add(workspaceSSHDeviceTTL).Unix()},
			expires: now.Add(workspaceSSHPairingTTL),
		}
	}
	relay.mu.Unlock()
	if exists {
		c.JSON(http.StatusConflict, gin.H{"error": "这个链接已经确认，请返回 VS Code"})
		return
	}
	if full {
		c.JSON(http.StatusTooManyRequests, gin.H{"error": "正在处理的授权过多，请稍后重试"})
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *runsHandlers) exchangeWorkspaceSSHDevice(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	secret := workspaceSSHSecret()
	if secret == "" || h.workspaceSSH == nil || c.GetHeader("Origin") != "" {
		c.JSON(http.StatusForbidden, gin.H{"error": "需要 LoopForge 本机连接器"})
		return
	}
	var data struct {
		Verifier string `json:"verifier"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1024)
	if !decode(c, &data) {
		return
	}
	verifier, err := base64.RawURLEncoding.Strict().DecodeString(data.Verifier)
	if err != nil || len(verifier) != sha256.Size {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的设备授权验证值"})
		return
	}
	challenge := sha256.Sum256([]byte(data.Verifier))
	key := strings.ToLower(c.Request.Host) + "/" + base64.RawURLEncoding.EncodeToString(challenge[:])
	relay := h.workspaceSSH
	relay.mu.Lock()
	pending, found := relay.pairings[key]
	available := found && !pending.consumed && time.Now().Before(pending.expires)
	if available {
		pending.consumed = true
		relay.pairings[key] = pending
	}
	relay.mu.Unlock()
	if !available {
		c.Status(http.StatusAccepted)
		return
	}
	c.JSON(http.StatusOK, gin.H{"device": signWorkspaceSSHCredential(secret, workspaceSSHDeviceScope, pending.claims)})
}

func (h *runsHandlers) issueWorkspaceSSHGrant(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	request, claims, ok := h.workspaceSSHRequest(c.Request, workspaceSSHDeviceScope)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请重新授权 LoopForge 桌面连接"})
		return
	}
	c.Request = request
	run, _, ok := h.editableWorkspaceSSHActor(c)
	if !ok {
		return
	}
	secret := workspaceSSHSecret()
	hostKey, err := workspacessh.HostPublicKey(workspacessh.HostSeed(secret, run.ID))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "无法生成工作区主机密钥"})
		return
	}
	claims.RunID = run.ID
	claims.Until = min(claims.Until, time.Now().Add(workspaceSSHGrantTTL).Unix())
	c.JSON(http.StatusOK, gin.H{
		"grant": signWorkspaceSSHCredential(secret, workspaceSSHGrantScope, claims), "hostKey": hostKey,
	})
}

func (h *runsHandlers) connectManagedWorkspaceSSH(c *gin.Context) {
	request, claims, ok := h.workspaceSSHRequest(c.Request, workspaceSSHGrantScope)
	if !ok || claims.RunID != c.Param("id") {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "桌面连接授权无效或已过期"})
		return
	}
	c.Request = request
	run, actor, ok := h.editableWorkspaceSSHActor(c)
	if ok {
		h.relayWorkspaceSSH(c, run, actor, claims.Key)
	}
}
