package domain

import "testing"

func TestRepositoryPreferredSandboxAllowed(t *testing.T) {
	if SandboxReferenceUnavailableCode != "sandbox-reference-unavailable" {
		t.Fatalf("unexpected reference unavailable code: %q", SandboxReferenceUnavailableCode)
	}
	if SandboxShareConfirmationRequiredCode != "sandbox-share-confirmation-required" {
		t.Fatalf("unexpected share confirmation code: %q", SandboxShareConfirmationRequiredCode)
	}

	cases := []struct {
		name    string
		profile SandboxProfile
		want    bool
	}{
		{"own microsandbox", SandboxProfile{ProjectID: "p1", Driver: SandboxDriverMicrosandbox}, true},
		{"shared microsandbox from another project", SandboxProfile{ProjectID: "p2", Shared: true, Driver: SandboxDriverMicrosandbox}, true},
		{"private microsandbox from another project", SandboxProfile{ProjectID: "p2", Driver: SandboxDriverMicrosandbox}, false},
		{"own docker", SandboxProfile{ProjectID: "p1", Driver: SandboxDriverDocker}, true},
		{"own native", SandboxProfile{ProjectID: "p1", Driver: SandboxDriverNative}, true},
		{"legacy seatbelt", SandboxProfile{ProjectID: "p1", Driver: SandboxDriverSeatbelt}, true},
		{"legacy bwrap", SandboxProfile{ProjectID: "p1", Driver: SandboxDriverBwrap}, true},
		{"global visible docker", SandboxProfile{ProjectID: "", Driver: SandboxDriverDocker}, true},
		{"privileged docker", SandboxProfile{ProjectID: "p1", Driver: SandboxDriverDocker, Privileged: true}, false},
		{"privileged microsandbox", SandboxProfile{ProjectID: "p1", Driver: SandboxDriverMicrosandbox, Privileged: true}, false},
		{"unknown driver", SandboxProfile{ProjectID: "p1", Driver: "custom"}, false},
	}
	for _, tc := range cases {
		if got := RepositoryPreferredSandboxAllowed(tc.profile, "p1"); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}
