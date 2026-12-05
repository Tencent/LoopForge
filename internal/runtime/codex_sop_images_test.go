package runtime

import (
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"agentflow/internal/domain"
)

var codexSOPTestImages = []string{
	".agentflow/inputs/requirement-attachments/a1/checkout.png",
	".agentflow/inputs/requirement-attachments/a2/design v2.png",
}

// Requirement images are appended after `resume <id>` because they belong to
// the resume subcommand of `codex exec`. The Seatbelt app-server rewrite must
// find the resume pair wherever it is and still forward every image.
func TestCodexSeatbeltResumeKeepsRequirementImages(t *testing.T) {
	for _, test := range []struct {
		name   string
		resume string
		images []string
	}{
		{name: "resume without images", resume: "sess-1"},
		{name: "fresh with one image", images: codexSOPTestImages[:1]},
		{name: "resume with one image", resume: "sess-1", images: codexSOPTestImages[:1]},
		{name: "resume with two images", resume: "sess-1", images: codexSOPTestImages},
	} {
		t.Run(test.name, func(t *testing.T) {
			command, err := (codexProvider{}).Prepare(providerInvocation{
				Executor: domain.ExecutorDefinition{Kind: "codex", Binary: "codex", Args: []string{"exec", "--json"}, Effort: "low"},
				Driver:   "seatbelt", SOP: true, Prompt: "do it",
				Options: InvocationOptions{ResumeSessionID: test.resume, ImagePaths: test.images},
			})
			if err != nil {
				t.Fatal(err)
			}
			assertCodexSOPCommand(t, command, test.resume, "do it", test.images)
		})
	}
}

func TestPrepareRemoteCodexSeatbeltResumeKeepsRequirementImages(t *testing.T) {
	for _, images := range [][]string{codexSOPTestImages[:1], codexSOPTestImages} {
		prepared, err := NewExecutorRunner().PrepareRemote(t.TempDir(), RemoteInvocation{
			InvocationID: "seatbelt-resume-images",
			Executor:     domain.ExecutorDefinition{Kind: "codex", Binary: "codex", Args: []string{"exec", "--json"}},
			Agent:        domain.AgentDefinition{ID: "agent", Name: "Agent"},
			Prompt:       "continue",
			Driver:       "seatbelt",
			Options:      InvocationOptions{ResumeSessionID: "sess-remote", ImagePaths: images},
		})
		if err != nil {
			t.Fatalf("%d image(s): %v", len(images), err)
		}
		assertCodexSOPCommand(t, prepared.Command, "sess-remote", "continue", images)
	}
}

// The resumed app-server thread must send the images as localImage inputs of
// the turn, next to the prompt, so they are not silently dropped.
func TestCodexSeatbeltResumeTurnCarriesImages(t *testing.T) {
	command, err := (codexProvider{}).Prepare(providerInvocation{
		Executor: domain.ExecutorDefinition{Kind: "codex", Binary: "codex", Args: []string{"exec", "--json"}},
		Driver:   "seatbelt", SOP: true, Prompt: "do it",
		Options: InvocationOptions{ResumeSessionID: "sess-1", ImagePaths: codexSOPTestImages},
	})
	if err != nil {
		t.Fatal(err)
	}
	workspace := t.TempDir()
	cmd := exec.Command("codex", command.Argv[1:]...)
	cmd.Dir = workspace
	cmd.Env = []string{"CODEX_HOME=" + filepath.Join(workspace, ".codex")}
	client, err := newCodexSOPClient(cmd, command.codexSOP)
	if err != nil {
		t.Fatal(err)
	}
	defer client.cleanup()
	if client.threadMethod != "thread/resume" || client.thread["threadId"] != "sess-1" {
		t.Fatalf("thread = %s %v, want thread/resume of sess-1", client.threadMethod, client.thread)
	}
	input, _ := client.turn["input"].([]map[string]string)
	want := []map[string]string{{"type": "text", "text": "do it"}}
	for _, image := range codexSOPTestImages {
		want = append(want, map[string]string{"type": "localImage", "path": filepath.Join(workspace, image)})
	}
	if !slices.EqualFunc(input, want, func(a, b map[string]string) bool {
		return a["type"] == b["type"] && a["text"] == b["text"] && a["path"] == b["path"]
	}) {
		t.Fatalf("turn input = %v, want %v", input, want)
	}
}

// `resume` reaching the option parser for any other reason (for example a
// session ID that does not match the requested one) is still rejected.
func TestCodexSeatbeltRejectsUnexpectedResume(t *testing.T) {
	command := CommandSpec{Argv: []string{"codex", "exec", "--json", "resume", "other", "--image=a.png", "do it"}}
	for _, resume := range []string{"", "sess-1"} {
		if _, err := prepareCodexSOP(command, resume); err == nil || !strings.Contains(err.Error(), "resume") {
			t.Fatalf("resume=%q: accepted unexpected resume argv, err=%v", resume, err)
		}
	}
	missing := CommandSpec{Argv: []string{"codex", "exec", "--json", "--image=a.png", "do it"}}
	if _, err := prepareCodexSOP(missing, "sess-1"); err == nil {
		t.Fatal("accepted a resume request whose session is missing from argv")
	}
}

// Without the Seatbelt app-server rewrite, `codex exec ... resume <id>
// --image=<FILE>... <prompt>` stays unchanged for every other driver.
func TestCodexExecResumeImageArgvForOtherDrivers(t *testing.T) {
	for _, tc := range []struct {
		driver string
		sop    bool
	}{
		{driver: "seatbelt"}, {driver: "docker", sop: true}, {driver: "bwrap", sop: true},
		{driver: "local", sop: true}, {driver: domain.SandboxDriverNative},
	} {
		for _, images := range [][]string{codexSOPTestImages[:1], codexSOPTestImages} {
			command, err := (codexProvider{}).Prepare(providerInvocation{
				Executor: domain.ExecutorDefinition{Kind: "codex", Binary: "codex", Args: []string{"exec", "--json"}},
				Driver:   tc.driver, SOP: tc.sop, Prompt: "TASKBOOK",
				Options: InvocationOptions{ResumeSessionID: "session-123", ImagePaths: images},
			})
			if err != nil {
				t.Fatalf("driver=%s: %v", tc.driver, err)
			}
			wantEnd := []string{"resume", "session-123"}
			for _, image := range images {
				wantEnd = append(wantEnd, "--image="+image)
			}
			wantEnd = append(wantEnd, "TASKBOOK")
			argv := command.Argv
			if command.codexSOP != nil || argv[1] != "exec" || len(argv) < len(wantEnd) ||
				!slices.Equal(argv[len(argv)-len(wantEnd):], wantEnd) {
				t.Fatalf("driver=%s SOP=%t: argv = %v, want tail %v", tc.driver, tc.sop, argv, wantEnd)
			}
		}
	}
}

func assertCodexSOPCommand(t *testing.T, command CommandSpec, resume, prompt string, images []string) {
	t.Helper()
	sop := command.codexSOP
	if sop == nil || len(command.Argv) < 2 || command.Argv[1] != "app-server" || command.Argv[len(command.Argv)-1] != "--stdio" {
		t.Fatalf("expected Codex app-server command, got %v", command.Argv)
	}
	if slices.Contains(command.Argv, "resume") || slices.Contains(command.Argv, resume) && resume != "" {
		t.Fatalf("resume leaked into app-server argv: %v", command.Argv)
	}
	if sop.resume != resume || sop.prompt != prompt || !slices.Equal(sop.images, images) {
		t.Fatalf("sop resume=%q prompt=%q images=%v, want %q %q %v", sop.resume, sop.prompt, sop.images, resume, prompt, images)
	}
}
