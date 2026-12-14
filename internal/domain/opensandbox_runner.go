package domain

import "strings"

// Only the server's ticket-based enrollment may allocate an ID in this
// namespace. Managed pods never have a Docker socket or privileged access.
func IsOpenSandboxRunner(id string) bool { return strings.HasPrefix(id, "runner-osb-") }
func (r Runner) SupportsRunnerSandbox(driver string) bool {
	if driver == "" || driver == SandboxDriverDocker {
		return !IsOpenSandboxRunner(r.ID)
	}
	return r.SupportsNativeSandbox(driver)
}
