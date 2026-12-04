package runtime

import (
	"errors"
	"strings"
	"testing"
)

func TestCodeBuddyNodeCredentialErrorsIdentifyTheAttemptedSite(t *testing.T) {
	credential := CodeBuddyCredential{InternetEnvironment: "ioa"}
	if err := ExplainCodeBuddyCredentialRejection(credential, "401 Unauthorized", nil); err == nil || !strings.Contains(err.Error(), "iOA鉴权失败（HTTP 401）") {
		t.Fatalf("terminal rejection = %v", err)
	}
	cliErr := errors.New("CodeBuddy provider returned status code 403")
	if err := ExplainCodeBuddyCredentialRejection(credential, "", cliErr); err == nil || !strings.Contains(err.Error(), "iOA拒绝访问") {
		t.Fatalf("failed invocation = %v", err)
	}
	gitErr := errors.New("git fetch failed with HTTP 403")
	if err := ExplainCodeBuddyCredentialRejection(credential, "", gitErr); err != gitErr {
		t.Fatalf("an unrelated failure was relabeled: %v", err)
	}
	if err := ExplainCodeBuddyCredentialRejection(credential, "The endpoint returned HTTP 401 in the test.", nil); err != nil {
		t.Fatalf("output was incorrectly treated as an auth failure: %v", err)
	}
}
