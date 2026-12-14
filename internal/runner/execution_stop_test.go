package runner

import (
	"context"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestExecutionStopResolvesBeforeFlush(t *testing.T) {
	live := t.Context()
	stopped, cancel := context.WithCancel(live)
	cancel()
	for _, tc := range []struct {
		name string
		task context.Context
		stop executionStop
		err  error
		want string
	}{
		{"child returns before select", stopped, executionStop{}, context.Canceled, domain.RunnerTaskCanceled},
		{"child ignores interrupt", stopped, executionStop{}, nil, domain.RunnerTaskCanceled},
		{"platform cancel", live, executionStop{canceled: true}, nil, domain.RunnerTaskCanceled},
		{"provider abort", live, executionStop{}, context.Canceled, domain.RunnerTaskFailed},
		{"drain keeps protocol success", live, executionStop{drained: true}, nil, domain.RunnerTaskSuccess},
		{"parent stopped during drain", stopped, executionStop{drained: true}, nil, domain.RunnerTaskCanceled},
		{"idle deadline preceded shutdown", stopped, executionStop{stall: time.Minute}, context.Canceled, domain.RunnerTaskFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := tc.stop.resolve(tc.task, tc.err)
			if result.status != tc.want {
				t.Fatalf("got %+v, want %s", result, tc.want)
			}
			if result.status == domain.RunnerTaskCanceled && (result.recoveryState != "" || result.errMsg != "runner stopped") {
				t.Fatalf("cancellation must not request failure recovery: %+v", result)
			}
		})
	}
}
