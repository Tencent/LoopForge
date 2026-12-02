package gitwork

import (
	"context"
	"net/url"
	"os"
	"strings"

	"agentflow/internal/domain"
)

// HTTPCredential authenticates exactly one HTTP(S) endpoint. The map containing it
// belongs to a live execution; it is never written to a checkout or git config.
type HTTPCredential struct {
	Username string
	Token    string
}

type httpCredentialsKey struct{}
type httpRemoteKey struct{}

// WithHTTPCredentials binds the only HTTP(S) credentials this execution may use.
// Empty and nil maps deliberately provide no credentials.
func WithHTTPCredentials(ctx context.Context, credentials map[string]HTTPCredential) context.Context {
	return context.WithValue(ctx, httpCredentialsKey{}, credentials)
}

// WithHTTPRemote identifies the repository for commands such as fetch origin,
// whose arguments do not contain its URL. Explicit URL arguments take priority.
func WithHTTPRemote(ctx context.Context, remote string) context.Context {
	return context.WithValue(ctx, httpRemoteKey{}, remote)
}

func httpCredentialForCommand(ctx context.Context, args []string) (credential HTTPCredential, endpoint domain.GitHTTPEndpoint, remoteURL *url.URL) {
	credentials, _ := ctx.Value(httpCredentialsKey{}).(map[string]HTTPCredential)
	if len(credentials) == 0 {
		return HTTPCredential{}, domain.GitHTTPEndpoint{}, nil
	}
	remote, _ := ctx.Value(httpRemoteKey{}).(string)
	for _, arg := range args {
		lower := strings.ToLower(arg)
		if strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "http://") {
			remote = arg
			break
		}
		// A refspec such as HEAD:refs/heads/topic is also accepted by Git's
		// loose scp syntax. Use only explicit, managed SSH addresses here.
		if strings.Contains(arg, "://") && IsSSHReference(arg) {
			return
		}
		if strings.Contains(arg, "@") {
			if _, err := ParseSSHRemote(arg); err == nil {
				return
			}
		}
	}
	u, err := url.Parse(remote)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return HTTPCredential{}, domain.GitHTTPEndpoint{}, nil
	}
	endpoint, err = domain.ParseGitHTTPEndpoint(u.Scheme + "://" + u.Host)
	if err != nil {
		return HTTPCredential{}, domain.GitHTTPEndpoint{}, nil
	}
	credential = credentials[endpoint.Scope()]
	// A GitHub remote may name the account chosen for exactly that
	// repository. The host entry stays the fallback for repositories without
	// a choice, so the same map serves both.
	if host, repoPath, ok := domain.GitHubRepositoryKey(u.String()); ok {
		if repositoryCredential, found := credentials[domain.GitRepositoryCredentialKey(host, repoPath)]; found {
			credential = repositoryCredential
		}
	}
	if credential.Username == "" {
		credential.Username = "x-access-token"
	}
	return credential, endpoint, u
}

const (
	gitHTTPHostEnv    = "AGENTFLOW_GIT_HTTP_HOST"
	gitHTTPURLHostEnv = "AGENTFLOW_GIT_HTTP_URL_HOST"
	gitHTTPSchemeEnv  = "AGENTFLOW_GIT_HTTP_SCHEME"
)

// scopedCredentialHelper accepts Git's protocol, rather than returning a
// password to every host a redirect, submodule or checkout might request.
func scopedCredentialHelper() string {
	return `!f() {
		test "$1" = get || exit 0
		protocol= host=
		while IFS= read -r line && test -n "$line"; do
			case "$line" in
				protocol=*) protocol=${line#protocol=} ;;
				host=*) host=${line#host=} ;;
			esac
		done
		test "$protocol" = "$` + gitHTTPSchemeEnv + `" || exit 0
		host=$(printf '%s' "$host" | tr '[:upper:]' '[:lower:]')
		case "$protocol" in
			http) port=80 ;;
			https) port=443 ;;
			*) exit 0 ;;
		esac
		urlhost=$` + gitHTTPURLHostEnv + `
		case "${host%:$port}" in
			"$` + gitHTTPHostEnv + `"|"${urlhost%:$port}")
				printf 'username=%s\npassword=%s\n' "$` + gitHTTPUserEnv + `" "$` + gitHTTPPassEnv + `" ;;
		esac
	}; f`
}

func scopedHTTPAuthArgs(credential HTTPCredential) []string {
	args := []string{"-c", "credential.helper="}
	if credential.Token != "" {
		args = append(args, "-c", "credential.helper="+scopedCredentialHelper())
	}
	return args
}

func privateHTTPHome(ctx context.Context) (string, func(), error) {
	if UsesSSH(ctx) {
		return "", func() {}, nil
	}
	home, err := os.MkdirTemp("", "loopforge-git-home-")
	return home, func() { _ = os.RemoveAll(home) }, err
}

func redactContextGitSecrets(ctx context.Context, text string) string {
	credentials, _ := ctx.Value(httpCredentialsKey{}).(map[string]HTTPCredential)
	for _, credential := range credentials {
		text = Redact(text, credential.Token)
	}
	return text
}
