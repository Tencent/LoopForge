package runtime

import (
	"errors"
	"testing"

	"agentflow/internal/domain"
)

func TestDSHExitAfterPartialOutput(t *testing.T) {
	exit := errors.New("exit status 1")
	for _, tc := range []struct {
		name     string
		complete bool
		exit     error
		want     string
		wantErr  error
	}{
		{"abnormal exit", false, exit, "progress", exit},
		{"clean exit defers to verification", false, nil, "progress", nil},
		{"completed before exit", true, exit, "answer", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sb := &cvRProtocolSandbox{workspace: t.TempDir(), driver: "runner", err: tc.exit,
				lines: []domain.TelemetryEvent{{Name: "process.stdout", Message: `{"type":"text","text":"progress"}`}}}
			if tc.complete {
				sb.lines = append(sb.lines, domain.TelemetryEvent{Name: "process.stdout", Message: `{"type":"final","reason":{"kind":"completed"},"text":"answer"}`})
			}
			ex := domain.ExecutorDefinition{Kind: AgentCLIDeepSeek, Binary: "dsh", Protocol: "stream-json"}
			got, err := NewExecutorRunner().Run(t.Context(), sb, "check", ex, domain.AgentDefinition{ID: "reviewer"}, domain.AgentAssetBundle{}, "check", InvocationOptions{DisableBrowser: true}, nil)
			if got != tc.want || !errors.Is(err, tc.wantErr) {
				t.Fatalf("output %q, error %v; want %q, %v", got, err, tc.want, tc.wantErr)
			}
		})
	}
}
