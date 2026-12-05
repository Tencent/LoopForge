package preview

import (
	"testing"

	"agentflow/internal/domain"
)

// The preview contract is validated when a workflow is saved or a run starts
// (domain.PreviewContract.Validate). The finalizer sanitizes the same values
// again when it archives the site (SanitizeRelPath). The two must agree:
// before the rule set was shared, sourcePath "." saved fine and then failed
// finalization with "preview path is outside the run workspace: ." after the
// whole run had already executed.
func TestContractValidateAgreesWithFinalizerSanitizer(t *testing.T) {
	corpus := []string{
		"", "  ", ".", "./", "dist", "dist/", "/dist", "./dist", "dist/.", "dist/./x",
		"docs/v2", " dist/ ", "..", "../dist", "dist/..", "dist/../build",
		"%2e%2e", "dist/%2e%2e", "a\\b", "\\", "a\x00b",
	}
	for _, raw := range corpus {
		contract := &domain.PreviewContract{Enabled: true, Kind: "static", SourcePath: raw}
		contractErr := contract.Validate()
		_, finalizerErr := SanitizeRelPath(contract.SourceOrDist())
		if (contractErr == nil) != (finalizerErr == nil) {
			t.Fatalf("sourcePath %q: contract err=%v but finalizer err=%v", raw, contractErr, finalizerErr)
		}
	}

	for _, raw := range corpus {
		contract := &domain.PreviewContract{Enabled: true, Kind: "static", SourcePath: "dist", IndexFile: raw}
		contractErr := contract.Validate()
		_, finalizerErr := SanitizeRelPath(contract.Index())
		if (contractErr == nil) != (finalizerErr == nil) {
			t.Fatalf("indexFile %q: contract err=%v but finalizer err=%v", raw, contractErr, finalizerErr)
		}
	}
}
