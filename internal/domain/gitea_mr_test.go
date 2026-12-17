package domain

import "testing"

func TestGiteaMRProjectFromRepositoryAddress(t *testing.T) {
	for _, c := range []struct {
		url, project, host string
	}{
		{"https://gitea.example.com/team/app.git", "gitea:gitea.example.com/team/app", "gitea.example.com"},
		{"https://Gitea.Example.com:443/team/app/", "gitea:gitea.example.com/team/app", "gitea.example.com"},
		{"https://gitea.example.com:3000/team/app", "gitea:gitea.example.com:3000/team/app", "gitea.example.com:3000"},
		{"http://gitea.example.com/team/app.git", "", ""},
		{"https://user:secret@gitea.example.com/team/app.git", "", ""},
		{"https://gitea.example.com/team", "", ""},
		{"https://gitea.example.com/group/sub/app.git", "", ""},
		{"https://gitea.example.com/team/../app.git", "", ""},
		{"https://github.com/team/app.git", "", ""},
	} {
		project, host, ok := GiteaMRProject(c.url)
		if project != c.project || host != c.host || ok != (c.project != "") {
			t.Errorf("GiteaMRProject(%q) = %q, %q, %v", c.url, project, host, ok)
		}
	}
}

func TestGiteaPullRequestLinks(t *testing.T) {
	project, iid, url, ok := ParseDeliveryMRURL("https://gitea.example.com/team/app/pulls/57")
	if !ok || project != "gitea:gitea.example.com/team/app" || iid != 57 || url != "https://gitea.example.com/team/app/pulls/57" {
		t.Fatalf("Gitea PR = %q %d %q %v", project, iid, url, ok)
	}
	if got := GongfengMRURL(project, 58); got != "https://gitea.example.com/team/app/pulls/58" {
		t.Fatalf("Gitea PR URL = %q", got)
	}
	if platform, host, path, ok := ExternalMRProject(project); !ok || platform != GitPlatformGitea || host != "gitea.example.com" || path != "team/app" {
		t.Fatalf("Gitea project = %q %q %q %v", platform, host, path, ok)
	}
	if _, _, _, ok := ExternalMRProject("gitea:gitea.example.com/group/sub/app"); ok {
		t.Fatal("a Gitea repository is owner/name")
	}
	// The other hosts keep their own link shapes.
	if project, _, _, ok := ParseDeliveryMRURL("https://ghe.example.com/team/svc/pull/4"); !ok || project != "ghe:ghe.example.com/team/svc" {
		t.Fatalf("GHE PR = %q %v", project, ok)
	}
	if project, _, _, ok := ParseDeliveryMRURL("https://gitlab.example.org/group/sub/app/-/merge_requests/3"); !ok || project != "gitlab:gitlab.example.org/group/sub/app" {
		t.Fatalf("GitLab MR = %q %v", project, ok)
	}
	if _, _, _, ok := ParseDeliveryMRURL("https://gitea.example.com/team/app/pulls"); ok {
		t.Fatal("a pull request list is not a delivery")
	}
}

func TestGiteaCredentialAPI(t *testing.T) {
	cred := GitHTTPCredentialSecret{GitHTTPCredential: GitHTTPCredential{Platform: GitPlatformGitea, Host: "gitea.example.com:3000"}, Token: "t0k"}
	if got := cred.APIBase(); got != "https://gitea.example.com:3000/api/v1" {
		t.Fatalf("APIBase = %q", got)
	}
	if name, value := cred.APIAuthHeader(); name != "Authorization" || value != "token t0k" {
		t.Fatalf("APIAuthHeader = %q %q", name, value)
	}
	if platform, ok := NormalizeGitPlatform(" Gitea "); !ok || platform != GitPlatformGitea {
		t.Fatalf("NormalizeGitPlatform = %q %v", platform, ok)
	}
	plain := GitHTTPCredential{Platform: GitPlatformGitea, Host: "http://gitea.example.com:3000"}
	if got := plain.APIBase(); got != "" {
		t.Fatalf("plain HTTP API base = %q", got)
	}
}
