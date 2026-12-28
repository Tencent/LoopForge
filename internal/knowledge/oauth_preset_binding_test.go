package knowledge

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"agentflow/internal/apperr"
	"agentflow/internal/domain"
)

// These tests pin one policy: preset authorization only ever talks to the
// endpoints approved for that preset, and platform application credentials are
// only used by preset authorization. All values are synthetic placeholders.

const (
	bindingMCPEndpoint     = "https://mcp.example.invalid/mcp"
	bindingOtherAuthorize  = "https://override.example.invalid/authorize"
	bindingOtherToken      = "https://override.example.invalid/token"
	bindingPlatformID      = "platform-placeholder-id"
	bindingPlatformSecret  = "platform-placeholder-value"
	bindingUnreadable      = "not-ciphertext" // OpenSecret fails with Unavailable, never Invalid
	bindingConnectorID     = "legacy"
	bindingUser            = int64(1)
	bindingPublicURL       = "https://app.example.invalid"
	bindingCallbackAddress = bindingPublicURL + "/api/knowledge/oauth/mcp/callback"
)

type bindingRequest struct{ url, body, basicSecret string }

type bindingTransport struct {
	mu   sync.Mutex
	seen []bindingRequest
}

func (b *bindingTransport) requests() []bindingRequest {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]bindingRequest(nil), b.seen...)
}

// stubBindingTransport records every OAuth request and answers with a
// synthetic grant, so no request in this file can leave the process.
func stubBindingTransport(t *testing.T) *bindingTransport {
	t.Helper()
	recorder := &bindingTransport{}
	client := oauthHTTPClient()
	original := client.Transport
	client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		var body []byte
		if r.Body != nil {
			body, _ = io.ReadAll(r.Body)
			_ = r.Body.Close()
		}
		_, basic, _ := r.BasicAuth()
		recorder.mu.Lock()
		recorder.seen = append(recorder.seen, bindingRequest{url: r.URL.String(), body: string(body), basicSecret: basic})
		recorder.mu.Unlock()
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"access_token":"at-new","refresh_token":"rt-new","expires_in":3600}`)),
			Request:    r,
		}, nil
	})
	t.Cleanup(func() { client.Transport = original })
	return recorder
}

func bindingPreset(t *testing.T) OAuthProviderPreset {
	t.Helper()
	preset, ok := FindOAuthPreset("notion")
	if !ok {
		t.Fatal("missing built-in preset")
	}
	return preset
}

func bindingConfig(mode, preset, authorize, token string) domain.KnowledgeConnectorConfig {
	extra := map[string]string{"oauthMode": mode}
	for key, value := range map[string]string{
		"oauthPreset": preset, "oauthAuthorizeUrl": authorize, "oauthTokenUrl": token,
	} {
		if value != "" {
			extra[key] = value
		}
	}
	return domain.KnowledgeConnectorConfig{Extra: extra}
}

func withClientID(cfg domain.KnowledgeConnectorConfig, id string) domain.KnowledgeConnectorConfig {
	cfg.Extra["oauthClientId"] = id
	return cfg
}

func bindingInput(cfg domain.KnowledgeConnectorConfig) ConnectorInput {
	return ConnectorInput{Name: "binding", Type: domain.ConnectorTypeMCP, Endpoint: bindingMCPEndpoint, Config: &cfg}
}

// seedBinding stores a row directly, bypassing write validation, the way rows
// saved by an earlier release look.
func seedBinding(t *testing.T, store *memoryConnectorStore, cfg domain.KnowledgeConnectorConfig, sealed string) domain.KnowledgeConnector {
	t.Helper()
	conn := domain.KnowledgeConnector{
		ID: bindingConnectorID, OwnerUserID: bindingUser, Name: "binding", Type: domain.ConnectorTypeMCP,
		Endpoint: bindingMCPEndpoint, Config: cfg, SecretEnc: sealed, SecretConfigured: sealed != "", Enabled: true,
	}
	if err := store.PutKnowledgeConnector(conn); err != nil {
		t.Fatal(err)
	}
	return conn
}

func sealBinding(t *testing.T, secret domain.KnowledgeConnectorSecret) string {
	t.Helper()
	secret.AuthType = domain.ConnectorAuthOAuth
	sealed, err := SealSecret(bindingUser, bindingConnectorID, secret)
	if err != nil {
		t.Fatal(err)
	}
	return sealed
}

func bindingExpiry(d time.Duration) string { return time.Now().Add(d).UTC().Format(time.RFC3339) }

func wantBindingInvalid(t *testing.T, op string, err error) {
	t.Helper()
	if !isAppErrKind(err, apperr.Invalid) || strings.TrimSpace(err.Error()) == "" {
		t.Errorf("%s: want explicit apperr.Invalid, got %v", op, err)
	}
}

func wantNoBindingRequest(t *testing.T, transport *bindingTransport) {
	t.Helper()
	for _, r := range transport.requests() {
		t.Errorf("OAuth request must not be sent, got one to %s", r.url)
	}
}

func wantNoPending(t *testing.T, svc *Service) {
	t.Helper()
	svc.oauthMu.Lock()
	defer svc.oauthMu.Unlock()
	if len(svc.oauthPending) != 0 {
		t.Errorf("rejected start left %d pending authorization(s)", len(svc.oauthPending))
	}
}

func TestOAuthPresetAcceptsApprovedEndpoints(t *testing.T) {
	transport := stubBindingTransport(t)
	for _, preset := range BuiltinOAuthPresets() {
		for _, tc := range []struct{ name, authorize, token string }{
			{"exact", preset.AuthorizeURL, preset.TokenURL},
			{"omitted", "", ""},
			{"surrounding_space", " " + preset.AuthorizeURL + " ", " " + preset.TokenURL + " "},
		} {
			t.Run(preset.Key+"/"+tc.name, func(t *testing.T) {
				svc := NewService(newMemoryConnectorStore(), nil)
				cfg := withClientID(bindingConfig(OAuthModePreset, preset.Key, tc.authorize, tc.token), "own-client")
				created, err := svc.CreateConnector(t.Context(), bindingUser, bindingInput(cfg))
				if err != nil {
					t.Fatalf("CreateConnector: %v", err)
				}
				location, _, err := svc.StartOAuth(t.Context(), bindingUser, created.ID, bindingPublicURL)
				if err != nil {
					t.Fatalf("StartOAuth: %v", err)
				}
				if !strings.HasPrefix(location, preset.AuthorizeURL+"?") {
					t.Fatalf("authorize URL = %q, want approved endpoint", location)
				}
			})
		}
	}
	wantNoBindingRequest(t, transport)
}

func TestOAuthPresetRejectsEndpointOverrides(t *testing.T) {
	preset := bindingPreset(t)
	for _, tc := range []struct{ name, mode, preset, authorize, token string }{
		{"authorize_override", OAuthModePreset, preset.Key, bindingOtherAuthorize, preset.TokenURL},
		{"token_override", OAuthModePreset, preset.Key, preset.AuthorizeURL, bindingOtherToken},
		{"authorize_only", OAuthModePreset, preset.Key, bindingOtherAuthorize, ""},
		{"token_only", OAuthModePreset, preset.Key, "", bindingOtherToken},
		{"same_host_other_path", OAuthModePreset, preset.Key, "", preset.TokenURL + "/other"},
		{"other_scheme", OAuthModePreset, preset.Key, "", strings.Replace(preset.TokenURL, "https://", "http://", 1)},
		{"mode_and_key_case", " PRESET ", strings.ToUpper(preset.Key), "", bindingOtherToken},
		{"unknown_preset", OAuthModePreset, "unknown", "", ""},
		{"unknown_preset_with_urls", OAuthModePreset, "unknown", bindingOtherAuthorize, bindingOtherToken},
		{"missing_preset", OAuthModePreset, "", preset.AuthorizeURL, preset.TokenURL},
	} {
		t.Run(tc.name, func(t *testing.T) {
			transport := stubBindingTransport(t)
			cfg := withClientID(bindingConfig(tc.mode, tc.preset, tc.authorize, tc.token), "own-client")

			t.Run("create", func(t *testing.T) {
				store := newMemoryConnectorStore()
				_, err := NewService(store, nil).CreateConnector(t.Context(), bindingUser, bindingInput(cfg))
				wantBindingInvalid(t, "CreateConnector", err)
				if saved := store.ListKnowledgeConnectors(bindingUser); len(saved) != 0 {
					t.Errorf("rejected create saved %d connector(s)", len(saved))
				}
			})
			t.Run("update", func(t *testing.T) {
				store := newMemoryConnectorStore()
				before := seedBinding(t, store, bindingConfig(OAuthModePreset, preset.Key, "", ""), "")
				_, err := NewService(store, nil).UpdateConnector(t.Context(), bindingUser, bindingConnectorID, bindingInput(cfg))
				wantBindingInvalid(t, "UpdateConnector", err)
				after, _ := store.GetKnowledgeConnector(bindingUser, bindingConnectorID)
				if after.Config.Extra["oauthTokenUrl"] != before.Config.Extra["oauthTokenUrl"] ||
					after.Config.Extra["oauthAuthorizeUrl"] != before.Config.Extra["oauthAuthorizeUrl"] ||
					after.Config.Extra["oauthPreset"] != before.Config.Extra["oauthPreset"] {
					t.Error("rejected update changed the saved configuration")
				}
			})
			// The stored credential is unreadable, so only a check that runs
			// before OpenSecret can answer Invalid.
			t.Run("start", func(t *testing.T) {
				store := newMemoryConnectorStore()
				svc := NewService(store, nil)
				seedBinding(t, store, cfg, bindingUnreadable)
				_, _, err := svc.StartOAuth(t.Context(), bindingUser, bindingConnectorID, bindingPublicURL)
				wantBindingInvalid(t, "StartOAuth", err)
				wantNoPending(t, svc)
			})
			t.Run("renew", func(t *testing.T) {
				store := newMemoryConnectorStore()
				seedBinding(t, store, cfg, bindingUnreadable)
				_, err := NewService(store, nil).EnsureValidSecret(t.Context(), bindingUser, bindingConnectorID, true, "")
				wantBindingInvalid(t, "EnsureValidSecret", err)
			})
			wantNoBindingRequest(t, transport)
		})
	}
}

func TestOAuthPresetRejectsSubmittedSecretTokenURL(t *testing.T) {
	transport := stubBindingTransport(t)
	preset := bindingPreset(t)
	secret := domain.KnowledgeConnectorSecret{RefreshToken: "rt-placeholder", OAuthTokenURL: bindingOtherToken}
	input := bindingInput(bindingConfig(OAuthModePreset, preset.Key, preset.AuthorizeURL, preset.TokenURL))
	input.Secret = secret

	t.Run("validate", func(t *testing.T) {
		_, _, _, err := mcpFactory{}.ValidateAndNormalize(bindingMCPEndpoint, *input.Config, secret, false)
		wantBindingInvalid(t, "ValidateAndNormalize", err)
	})
	t.Run("create", func(t *testing.T) {
		_, err := NewService(newMemoryConnectorStore(), nil).CreateConnector(t.Context(), bindingUser, input)
		wantBindingInvalid(t, "CreateConnector", err)
	})
	t.Run("update", func(t *testing.T) {
		store := newMemoryConnectorStore()
		seedBinding(t, store, *input.Config, "")
		_, err := NewService(store, nil).UpdateConnector(t.Context(), bindingUser, bindingConnectorID, input)
		wantBindingInvalid(t, "UpdateConnector", err)
		if after, _ := store.GetKnowledgeConnector(bindingUser, bindingConnectorID); after.SecretEnc != "" {
			t.Error("rejected update saved the submitted credential")
		}
	})
	t.Run("approved", func(t *testing.T) {
		approved := input
		approved.Secret.OAuthTokenURL = preset.TokenURL
		if _, err := NewService(newMemoryConnectorStore(), nil).CreateConnector(t.Context(), bindingUser, approved); err != nil {
			t.Fatalf("approved token URL rejected: %v", err)
		}
	})
	wantNoBindingRequest(t, transport)
}

func TestOAuthPresetCheckRejectsBeforeContactingServer(t *testing.T) {
	transport := stubBindingTransport(t)
	preset := bindingPreset(t)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusBadRequest)
	}))
	t.Cleanup(srv.Close)

	approved := bindingConfig(OAuthModePreset, preset.Key, "", "")
	mismatch := bindingConfig(OAuthModePreset, preset.Key, "", bindingOtherToken)
	for _, tc := range []struct {
		name        string
		saved       *domain.KnowledgeConnectorConfig
		override    *domain.KnowledgeConnectorConfig
		storedToken string
	}{
		{"unsaved_form", nil, &mismatch, ""},
		{"saved_row", &mismatch, nil, preset.TokenURL},
		{"saved_with_override", &approved, &mismatch, preset.TokenURL},
		{"saved_credential_token_url", &approved, nil, bindingOtherToken},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hits.Store(0)
			store := newMemoryConnectorStore()
			id := ""
			if tc.saved != nil {
				id = bindingConnectorID
				conn := seedBinding(t, store, *tc.saved, sealBinding(t, domain.KnowledgeConnectorSecret{
					Token: "at-placeholder", ExpiresAt: bindingExpiry(time.Hour), OAuthTokenURL: tc.storedToken,
				}))
				conn.Endpoint = srv.URL + "/mcp"
				if err := store.PutKnowledgeConnector(conn); err != nil {
					t.Fatal(err)
				}
			}
			var override *ConnectorInput
			if tc.override != nil {
				in := bindingInput(*tc.override)
				in.Endpoint = srv.URL + "/mcp"
				override = &in
			}
			res := NewService(store, nil).CheckConnector(t.Context(), bindingUser, id, override)
			if res.OK || strings.TrimSpace(res.Error) == "" {
				t.Errorf("CheckConnector = ok %v error %q, want explicit rejection", res.OK, res.Error)
			}
			if n := hits.Load(); n != 0 {
				t.Errorf("mismatched preset contacted the server %d time(s)", n)
			}
		})
	}
	wantNoBindingRequest(t, transport)
}

func TestOAuthPresetRejectsStoredTokenURL(t *testing.T) {
	preset := bindingPreset(t)
	cfg := func() domain.KnowledgeConnectorConfig {
		return withClientID(bindingConfig(OAuthModePreset, preset.Key, preset.AuthorizeURL, preset.TokenURL), "own-client")
	}
	secret := domain.KnowledgeConnectorSecret{
		Token: "at-placeholder", RefreshToken: "rt-placeholder", OAuthClientID: "own-client", OAuthTokenURL: bindingOtherToken,
	}
	t.Run("start", func(t *testing.T) {
		transport := stubBindingTransport(t)
		store := newMemoryConnectorStore()
		svc := NewService(store, nil)
		seedBinding(t, store, cfg(), sealBinding(t, secret))
		_, _, err := svc.StartOAuth(t.Context(), bindingUser, bindingConnectorID, bindingPublicURL)
		wantBindingInvalid(t, "StartOAuth", err)
		wantNoPending(t, svc)
		wantNoBindingRequest(t, transport)
	})
	for _, tc := range []struct {
		name   string
		expiry time.Duration
		force  bool
	}{{"renew_expired", -time.Hour, false}, {"renew_forced", time.Hour, true}, {"use_unexpired", time.Hour, false}} {
		t.Run(tc.name, func(t *testing.T) {
			transport := stubBindingTransport(t)
			store := newMemoryConnectorStore()
			stored := secret
			stored.ExpiresAt = bindingExpiry(tc.expiry)
			sealed := sealBinding(t, stored)
			seedBinding(t, store, cfg(), sealed)
			_, err := NewService(store, nil).EnsureValidSecret(t.Context(), bindingUser, bindingConnectorID, tc.force, "")
			wantBindingInvalid(t, "EnsureValidSecret", err)
			wantNoBindingRequest(t, transport)
			if after, _ := store.GetKnowledgeConnector(bindingUser, bindingConnectorID); after.SecretEnc != sealed {
				t.Error("rejected renewal rewrote the stored credential")
			}
		})
	}
}

// A saved mismatch is refused even while its access token is still usable.
func TestOAuthPresetRejectsUnexpiredTokenOnMismatchedRow(t *testing.T) {
	transport := stubBindingTransport(t)
	preset := bindingPreset(t)
	store := newMemoryConnectorStore()
	seedBinding(t, store, bindingConfig(OAuthModePreset, preset.Key, "", bindingOtherToken),
		sealBinding(t, domain.KnowledgeConnectorSecret{Token: "at-placeholder", ExpiresAt: bindingExpiry(time.Hour)}))
	_, err := NewService(store, nil).EnsureValidSecret(t.Context(), bindingUser, bindingConnectorID, false, "")
	wantBindingInvalid(t, "EnsureValidSecret", err)
	wantNoBindingRequest(t, transport)
}

// The row changes while a renewal waits for the connector lock; the re-read row
// must be checked again, before its credential is opened or sent anywhere.
func TestOAuthPresetRechecksRowAfterWaitingForLock(t *testing.T) {
	preset := bindingPreset(t)
	approved := func() domain.KnowledgeConnectorConfig {
		return withClientID(bindingConfig(OAuthModePreset, preset.Key, "", ""), "own-client")
	}
	expired := domain.KnowledgeConnectorSecret{
		Token: "at-placeholder", RefreshToken: "rt-placeholder", ExpiresAt: bindingExpiry(-time.Hour),
		OAuthClientID: "own-client", OAuthTokenURL: preset.TokenURL,
	}
	moved := expired
	moved.OAuthTokenURL = bindingOtherToken
	for _, tc := range []struct {
		name   string
		cfg    domain.KnowledgeConnectorConfig
		sealed string
	}{
		{"config_changed", withClientID(bindingConfig(OAuthModePreset, preset.Key, "", bindingOtherToken), "own-client"), bindingUnreadable},
		{"credential_changed", approved(), sealBinding(t, moved)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			transport := stubBindingTransport(t)
			store := newMemoryConnectorStore()
			svc := NewService(store, nil)
			seedBinding(t, store, approved(), sealBinding(t, expired))

			lockKey := instanceKey(bindingUser, bindingConnectorID)
			lock := svc.acquireOAuthLock(lockKey)
			done := make(chan error, 1)
			go func() {
				_, err := svc.EnsureValidSecret(t.Context(), bindingUser, bindingConnectorID, false, "")
				done <- err
			}()
			waiting := false
			for deadline := time.Now().Add(5 * time.Second); !waiting && time.Now().Before(deadline); time.Sleep(time.Millisecond) {
				svc.oauthLocksMu.Lock()
				waiting = lock.refs == 2
				svc.oauthLocksMu.Unlock()
			}
			seedBinding(t, store, tc.cfg, tc.sealed)
			svc.releaseOAuthLock(lockKey, lock)
			if !waiting {
				t.Fatal("renewal never waited for the connector lock")
			}
			select {
			case err := <-done:
				wantBindingInvalid(t, "EnsureValidSecret", err)
			case <-time.After(5 * time.Second):
				t.Fatal("renewal did not finish")
			}
			wantNoBindingRequest(t, transport)
		})
	}
}

func TestOAuthPresetCallbackChecksPendingTokenURL(t *testing.T) {
	preset := bindingPreset(t)
	readable := sealBinding(t, domain.KnowledgeConnectorSecret{RefreshToken: "rt-placeholder"})
	for _, tc := range []struct {
		name, configToken, pendingToken, sealed string
		reject                                  bool
	}{
		{"approved", preset.TokenURL, preset.TokenURL, readable, false},
		{"pending_override", preset.TokenURL, bindingOtherToken, readable, true},
		{"pending_override_before_credential", preset.TokenURL, bindingOtherToken, bindingUnreadable, true},
		{"config_and_pending_override", bindingOtherToken, bindingOtherToken, readable, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			transport := stubBindingTransport(t)
			store := newMemoryConnectorStore()
			svc := NewService(store, nil)
			conn := seedBinding(t, store, bindingConfig(OAuthModePreset, preset.Key, preset.AuthorizeURL, tc.configToken), tc.sealed)
			endpointDigest, configDigest := oauthConnectorFingerprint(conn)
			expires := time.Now().Add(time.Minute)
			svc.putPending("binding-nonce", pendingOAuth{
				UID: bindingUser, ConnectorID: conn.ID, RedirectURI: bindingCallbackAddress, CodeVerifier: "verifier-placeholder",
				ClientID: "own-client", TokenURL: tc.pendingToken, AuthMethod: OAuthAuthMethodPost, ExpiresAt: expires,
				ConnectorType: conn.Type, EndpointDigest: endpointDigest, ConfigDigest: configDigest,
			})
			key, err := oauthStateSecret()
			if err != nil {
				t.Fatal(err)
			}
			state := signState(key, oauthStatePayload{Nonce: "binding-nonce", Exp: expires.Unix()})
			_, err = svc.CompleteOAuthCallback(t.Context(), conn.Type, state, "code-placeholder", "")
			if !tc.reject {
				if err != nil {
					t.Fatalf("approved callback: %v", err)
				}
				if seen := transport.requests(); len(seen) != 1 || seen[0].url != preset.TokenURL {
					t.Fatalf("exchange requests = %d, want one to the approved token URL", len(seen))
				}
				return
			}
			wantBindingInvalid(t, "CompleteOAuthCallback", err)
			var callbackErr *OAuthCallbackError
			if !errors.As(err, &callbackErr) || callbackErr.Code != OAuthCallbackCodeFailed {
				t.Errorf("callback error = %v, want code %s", err, OAuthCallbackCodeFailed)
			}
			wantNoBindingRequest(t, transport)
			if after, _ := store.GetKnowledgeConnector(bindingUser, conn.ID); after.SecretEnc != tc.sealed {
				t.Error("rejected callback rewrote the stored credential")
			}
		})
	}
}

func TestOAuthPlatformCredentialsOnlyServePresetMode(t *testing.T) {
	t.Setenv("LOOPFORGE_OAUTH_NOTION_CLIENT_ID", bindingPlatformID)
	t.Setenv("LOOPFORGE_OAUTH_NOTION_CLIENT_SECRET", bindingPlatformSecret)
	preset := bindingPreset(t)

	start := func(t *testing.T, cfg domain.KnowledgeConnectorConfig) (*Service, string, error) {
		t.Helper()
		store := newMemoryConnectorStore()
		svc := NewService(store, nil)
		conn := seedBinding(t, store, cfg, "")
		if oauthMode(cfg) == OAuthModeAuto {
			// Prime discovery so the auto case needs no network.
			endpointDigest, configDigest := oauthConnectorFingerprint(conn)
			svc.cacheDiscovery(instanceKey(bindingUser, conn.ID)+"|"+endpointDigest+"|"+configDigest,
				discoveredOAuth{AuthorizationURL: bindingOtherAuthorize, TokenURL: bindingOtherToken})
		}
		location, _, err := svc.StartOAuth(t.Context(), bindingUser, conn.ID, bindingPublicURL)
		return svc, location, err
	}
	pendingOf := func(t *testing.T, svc *Service) pendingOAuth {
		t.Helper()
		svc.oauthMu.Lock()
		defer svc.oauthMu.Unlock()
		if len(svc.oauthPending) != 1 {
			t.Fatalf("pending authorizations = %d, want 1", len(svc.oauthPending))
		}
		for _, pending := range svc.oauthPending {
			return pending
		}
		return pendingOAuth{}
	}

	t.Run("preset_uses_platform_app", func(t *testing.T) {
		transport := stubBindingTransport(t)
		svc, location, err := start(t, bindingConfig(OAuthModePreset, preset.Key, "", ""))
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := url.Parse(location)
		if err != nil || parsed.Query().Get("client_id") != bindingPlatformID {
			t.Fatal("preset authorization must use the platform client id")
		}
		if pending := pendingOf(t, svc); pending.ClientSecret != bindingPlatformSecret || pending.TokenURL != preset.TokenURL {
			t.Fatal("preset authorization must bind the platform credential to the approved token URL")
		}
		wantNoBindingRequest(t, transport)
	})

	for _, mode := range []string{OAuthModeCustom, OAuthModeAuto} {
		cfg := func() domain.KnowledgeConnectorConfig {
			return bindingConfig(mode, preset.Key, bindingOtherAuthorize, bindingOtherToken)
		}
		t.Run(mode+"/start_without_client", func(t *testing.T) {
			transport := stubBindingTransport(t)
			svc, _, err := start(t, cfg())
			wantBindingInvalid(t, "StartOAuth", err)
			wantNoPending(t, svc)
			wantNoBindingRequest(t, transport)
		})
		t.Run(mode+"/start_with_own_client", func(t *testing.T) {
			transport := stubBindingTransport(t)
			svc, _, err := start(t, withClientID(cfg(), "own-client"))
			if err != nil {
				t.Fatalf("own client id rejected: %v", err)
			}
			pending := pendingOf(t, svc)
			if pending.ClientID != "own-client" {
				t.Errorf("client id = %q, want own-client", pending.ClientID)
			}
			if pending.ClientSecret == bindingPlatformSecret {
				t.Error("platform client secret was paired with a non-preset token URL")
			}
			wantNoBindingRequest(t, transport)
		})
		renew := func(t *testing.T, clientID string) (*bindingTransport, error) {
			t.Helper()
			transport := stubBindingTransport(t)
			store := newMemoryConnectorStore()
			seedBinding(t, store, cfg(), sealBinding(t, domain.KnowledgeConnectorSecret{
				Token: "at-placeholder", RefreshToken: "rt-placeholder", ExpiresAt: bindingExpiry(-time.Hour),
				OAuthClientID: clientID, OAuthTokenURL: bindingOtherToken,
			}))
			_, err := NewService(store, nil).EnsureValidSecret(t.Context(), bindingUser, bindingConnectorID, false, "")
			return transport, err
		}
		t.Run(mode+"/renew_without_client", func(t *testing.T) {
			transport, err := renew(t, "")
			wantBindingInvalid(t, "EnsureValidSecret", err)
			wantNoBindingRequest(t, transport)
		})
		t.Run(mode+"/renew_with_own_client", func(t *testing.T) {
			transport, err := renew(t, "own-client")
			if err != nil {
				t.Fatalf("own client renewal rejected: %v", err)
			}
			seen := transport.requests()
			if len(seen) != 1 || seen[0].url != bindingOtherToken {
				t.Fatalf("renewal requests = %d, want one to the configured token URL", len(seen))
			}
			if strings.Contains(seen[0].body, bindingPlatformSecret) || seen[0].basicSecret == bindingPlatformSecret {
				t.Error("platform client secret was sent to a non-preset token URL")
			}
		})
	}
}

func TestOAuthPresetSwitchRequiresNewCredentials(t *testing.T) {
	transport := stubBindingTransport(t)
	preset := bindingPreset(t)
	base := func() domain.KnowledgeConnectorConfig {
		return bindingConfig(OAuthModePreset, preset.Key, preset.AuthorizeURL, preset.TokenURL)
	}
	grant := domain.KnowledgeConnectorSecret{
		Token: "at-placeholder", RefreshToken: "rt-placeholder", OAuthClientID: "client-placeholder",
		OAuthClientSecret: "client-placeholder-value", OAuthTokenURL: preset.TokenURL,
	}
	update := func(t *testing.T, in ConnectorInput) (before, after domain.KnowledgeConnector, err error) {
		t.Helper()
		store := newMemoryConnectorStore()
		before = seedBinding(t, store, base(), sealBinding(t, grant))
		_, err = NewService(store, nil).UpdateConnector(t.Context(), bindingUser, bindingConnectorID, in)
		after, _ = store.GetKnowledgeConnector(bindingUser, bindingConnectorID)
		return before, after, err
	}
	targets := []struct {
		name string
		cfg  domain.KnowledgeConnectorConfig
	}{
		{"to_auto", bindingConfig(OAuthModeAuto, "", "", "")},
		{"to_auto_keeping_key", bindingConfig(OAuthModeAuto, preset.Key, "", "")},
		{"to_custom", bindingConfig(OAuthModeCustom, "", bindingOtherAuthorize, bindingOtherToken)},
		// Otherwise none would be a stepping stone to auto with the old grant.
		{"to_none", bindingConfig(OAuthModeNone, "", "", "")},
		{"to_other_preset", bindingConfig(OAuthModePreset, "lexiang", "", "")},
	}
	for _, tc := range targets {
		t.Run("reject/"+tc.name, func(t *testing.T) {
			before, after, err := update(t, bindingInput(tc.cfg))
			wantBindingInvalid(t, "UpdateConnector", err)
			if after.SecretEnc != before.SecretEnc || oauthMode(after.Config) != OAuthModePreset ||
				after.Config.Extra["oauthPreset"] != preset.Key {
				t.Error("rejected switch changed the saved connector")
			}
		})
		t.Run("allow_cleared/"+tc.name, func(t *testing.T) {
			in := bindingInput(tc.cfg)
			in.ClearSecret = true
			_, after, err := update(t, in)
			if err != nil {
				t.Fatalf("switch with cleared credential rejected: %v", err)
			}
			if after.SecretEnc != "" {
				t.Error("cleared credential is still stored")
			}
		})
		t.Run("allow_replaced/"+tc.name, func(t *testing.T) {
			in := bindingInput(tc.cfg)
			in.Secret = domain.KnowledgeConnectorSecret{Token: "at-replacement"}
			before, after, err := update(t, in)
			if err != nil {
				t.Fatalf("switch with new credential rejected: %v", err)
			}
			if after.SecretEnc == before.SecretEnc {
				t.Error("old credential is still stored")
			}
		})
	}
	for _, tc := range []struct {
		name string
		cfg  *domain.KnowledgeConnectorConfig
	}{
		{"rename_only", nil},
		{"same_preset_other_case", func() *domain.KnowledgeConnectorConfig {
			cfg := bindingConfig(OAuthModePreset, strings.ToUpper(preset.Key), "", "")
			return &cfg
		}()},
	} {
		t.Run("keep/"+tc.name, func(t *testing.T) {
			before, after, err := update(t, ConnectorInput{Name: "renamed", Config: tc.cfg})
			if err != nil {
				t.Fatalf("update within the same preset rejected: %v", err)
			}
			if after.Name != "renamed" || after.SecretEnc != before.SecretEnc {
				t.Error("update within the same preset must keep the stored credential")
			}
		})
	}
	wantNoBindingRequest(t, transport)
}
