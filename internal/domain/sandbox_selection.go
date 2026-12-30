package domain

const (
	// SandboxReferenceUnavailableCode marks a LOOP or repository sandbox
	// reference that is missing, invisible to the project or otherwise invalid.
	SandboxReferenceUnavailableCode = "sandbox-reference-unavailable"
	// SandboxShareConfirmationRequiredCode asks the caller to confirm sharing a
	// private sandbox together with a shared LOOP.
	SandboxShareConfirmationRequiredCode = "sandbox-share-confirmation-required"
)

// RepositoryPreferredSandboxAllowed reports whether a sandbox profile may be
// stored as a project repository's preferred sandbox: visible to the project,
// non-privileged and one of the LOOP/repository supported drivers.
func RepositoryPreferredSandboxAllowed(profile SandboxProfile, projectID string) bool {
	if !CatalogVisible(profile.ProjectID, profile.Shared, projectID) || profile.Privileged {
		return false
	}
	switch SandboxDriverKey(profile.Driver) {
	case SandboxDriverDocker, SandboxDriverNative, SandboxDriverMicrosandbox:
		return true
	default:
		return false
	}
}
