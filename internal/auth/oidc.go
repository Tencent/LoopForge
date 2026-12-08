package auth

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

const (
	OIDCStartPath    = "/api/auth/oidc/start"
	OIDCCallbackPath = "/api/auth/oidc/callback"
)

type OIDCClient struct {
	issuer     string
	redirect   *url.URL
	oauth      oauth2.Config
	authStyle  oauth2.AuthStyle
	httpClient *http.Client
	mu         sync.Mutex
	endpoints  *oidcEndpoints
}

type oidcEndpoints struct {
	oauth    oauth2.Config
	verifier *oidc.IDTokenVerifier
}

// NewOIDCClientFromEnv leaves enterprise login disabled when no OIDC settings are present.
func NewOIDCClientFromEnv() (*OIDCClient, error) {
	issuer := strings.TrimSpace(os.Getenv("AGENTFLOW_OIDC_ISSUER"))
	clientID := strings.TrimSpace(os.Getenv("AGENTFLOW_OIDC_CLIENT_ID"))
	secret := os.Getenv("AGENTFLOW_OIDC_CLIENT_SECRET")
	callback := strings.TrimSpace(os.Getenv("AGENTFLOW_OIDC_REDIRECT_URL"))
	method := strings.TrimSpace(os.Getenv("AGENTFLOW_OIDC_TOKEN_AUTH_METHOD"))
	if issuer == "" && clientID == "" && secret == "" && callback == "" && method == "" {
		return nil, nil
	}
	allowHTTP := oidcHTTPAllowed()
	if !validOIDCURL(issuer, allowHTTP) || len(issuer) > 512 || clientID == "" || secret == "" || !validOIDCURL(callback, allowHTTP) {
		return nil, errors.New("OIDC requires a valid issuer, client ID, client secret and redirect URL")
	}
	redirect, _ := url.Parse(callback)
	if redirect.EscapedPath() != OIDCCallbackPath {
		return nil, errors.New("OIDC redirect URL must end in " + OIDCCallbackPath)
	}
	style := oauth2.AuthStyleInHeader
	switch method {
	case "", "client_secret_basic":
	case "client_secret_post":
		style = oauth2.AuthStyleInParams
	default:
		return nil, errors.New("unsupported OIDC token authentication method")
	}
	return &OIDCClient{
		issuer: issuer, redirect: redirect, authStyle: style,
		oauth: oauth2.Config{ClientID: clientID, ClientSecret: secret, RedirectURL: callback, Scopes: []string{oidc.ScopeOpenID}},
		httpClient: &http.Client{
			Timeout: DefaultTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

// oidcHTTPAllowed reports whether plain HTTP endpoints beyond loopback are
// accepted. HTTPS stays the default; an operator on a trusted LAN can turn it
// on with AGENTFLOW_OIDC_ALLOW_HTTP=true instead of issuing certificates for
// every internal host.
func oidcHTTPAllowed() bool {
	enabled, err := strconv.ParseBool(strings.TrimSpace(os.Getenv("AGENTFLOW_OIDC_ALLOW_HTTP")))
	return err == nil && enabled
}

func validOIDCURL(raw string, allowHTTP bool) bool {
	return !strings.ContainsAny(raw, "?#") && validOIDCEndpoint(raw, allowHTTP)
}

func validOIDCEndpoint(raw string, allowHTTP bool) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || strings.Contains(raw, "#") {
		return false
	}
	if u.Scheme == "https" {
		return true
	}
	ip := net.ParseIP(u.Hostname())
	if strings.EqualFold(u.Hostname(), "localhost") || ip.IsLoopback() {
		return true
	}
	return allowHTTP && u.Scheme == "http"
}

func (c *OIDCClient) Origin() string {
	return c.redirect.Scheme + "://" + c.redirect.Host
}

func (c *OIDCClient) MatchesHost(host string) bool {
	return c != nil && strings.EqualFold(c.redirect.Host, host)
}

func (c *OIDCClient) Secure() bool {
	return c.redirect.Scheme == "https"
}

func (c *OIDCClient) discover(ctx context.Context) (*oidcEndpoints, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.endpoints != nil {
		return c.endpoints, nil
	}
	provider, err := oidc.NewProvider(oidc.ClientContext(ctx, c.httpClient), c.issuer)
	if err != nil {
		return nil, err
	}
	config := c.oauth
	config.Endpoint = provider.Endpoint()
	config.Endpoint.AuthStyle = c.authStyle
	var metadata struct {
		JWKSURL string `json:"jwks_uri"`
	}
	if err := provider.Claims(&metadata); err != nil {
		return nil, err
	}
	allowHTTP := strings.HasPrefix(c.issuer, "http://")
	for _, endpoint := range []string{config.Endpoint.AuthURL, config.Endpoint.TokenURL, metadata.JWKSURL} {
		if !validOIDCEndpoint(endpoint, allowHTTP) {
			return nil, errors.New("OIDC discovery returned an invalid endpoint")
		}
	}
	c.endpoints = &oidcEndpoints{oauth: config, verifier: provider.Verifier(&oidc.Config{ClientID: config.ClientID})}
	return c.endpoints, nil
}

func (c *OIDCClient) AuthorizationURL(ctx context.Context, state, nonce, verifier string) (string, error) {
	endpoints, err := c.discover(ctx)
	if err != nil {
		return "", err
	}
	return endpoints.oauth.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier)), nil
}

// OIDCClaims is the verified identity a sign-in produces. Only Issuer and
// Subject identify the account; the rest is display data that a caller may use
// to label a newly provisioned account and must never key one on.
type OIDCClaims struct {
	Issuer      string
	Subject     string
	LoginName   string
	DisplayName string
}

func (c *OIDCClient) Exchange(ctx context.Context, code, nonce, verifier string) (OIDCClaims, error) {
	endpoints, err := c.discover(ctx)
	if err != nil {
		return OIDCClaims{}, err
	}
	token, err := endpoints.oauth.Exchange(oidc.ClientContext(ctx, c.httpClient), code, oauth2.VerifierOption(verifier))
	if err != nil {
		return OIDCClaims{}, err
	}
	raw, _ := token.Extra("id_token").(string)
	if raw == "" {
		return OIDCClaims{}, errors.New("OIDC response did not include an ID token")
	}
	idToken, err := endpoints.verifier.Verify(ctx, raw)
	if err != nil {
		return OIDCClaims{}, err
	}
	var claims struct {
		AuthorizedParty string `json:"azp"`
		PreferredUser   string `json:"preferred_username"`
		Name            string `json:"name"`
	}
	if err := idToken.Claims(&claims); err != nil {
		return OIDCClaims{}, err
	}
	if idToken.Issuer != c.issuer || idToken.Nonce != nonce || idToken.Subject == "" || len(idToken.Subject) > 255 ||
		len(idToken.Audience) != 1 || (claims.AuthorizedParty != "" && claims.AuthorizedParty != c.oauth.ClientID) {
		return OIDCClaims{}, errors.New("OIDC ID token identity or login transaction did not match")
	}
	return OIDCClaims{
		Issuer: idToken.Issuer, Subject: idToken.Subject,
		LoginName: claims.PreferredUser, DisplayName: claims.Name,
	}, nil
}
