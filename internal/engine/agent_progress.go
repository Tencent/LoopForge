package engine

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
	"agentflow/internal/runtime"
)

// Track the progress the worker can actually see. The worker can still report
// a gap if the Runner, network or CLI has stopped sending events. Notices go
// straight to the run log and never feed the process inactivity timer.
func watchAgentProgress(ctx context.Context, lang locale.Language, provider string, sink runtime.EventSink) (runtime.EventSink, func()) {
	if sink == nil {
		return nil, func() {}
	}
	now := time.Now()
	p := agentProgress{started: now, progress: now, activity: now, stage: "prepare"}
	watch, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(15 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-watch.Done():
				return
			case now := <-tick.C:
				if notice, ok := p.notice(now, lang, provider); ok && watch.Err() == nil {
					sink(notice)
				}
			}
		}
	}()
	return func(ev domain.TelemetryEvent) {
		p.observe(ev)
		sink(ev)
	}, func() { stop(); <-done }
}

type agentProgress struct {
	mu                                       sync.Mutex
	started, activity, progress, firstOutput time.Time
	stage                                    string
	notices                                  int
}

func (p *agentProgress) observe(ev domain.TelemetryEvent) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	p.activity = now
	// Use a fixed vocabulary only. Never copy tool arguments, provider output,
	// paths, prompts or credentials into diagnostics.
	var stage string
	switch ev.Name {
	case "runner.dispatch":
		stage = "queue"
	case "runner.claimed":
		stage = "workspace"
	case "runner.started", "process.started":
		stage = "startup"
	case "agent.initialized":
		stage = "session"
	case "model.request":
		if ev.Phase == "finish" {
			stage = "model-finish"
		} else {
			stage = "model"
		}
	case "tool.call":
		if ev.Phase == "finish" {
			stage = "tool-finish"
		} else {
			stage = "tool"
		}
	case "agent.output", "agent.output.delta", "process.stdout":
		if strings.TrimSpace(ev.Message) == "" {
			return
		}
		stage = "output"
		if p.firstOutput.IsZero() {
			p.firstOutput = now
		}
	case "agent.completed":
		stage = "drain"
	case "process.finished", "runner.completed":
		stage = "finish"
	default:
		return
	}
	p.stage, p.progress, p.notices = stage, now, 0
}

func (p *agentProgress) notice(now time.Time, lang locale.Language, provider string) (domain.TelemetryEvent, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	schedule := [...]time.Duration{2 * time.Minute, 5 * time.Minute, 15 * time.Minute}
	gap := now.Sub(p.progress)
	if p.notices >= len(schedule) || gap < schedule[p.notices] || now.Before(p.activity) {
		return domain.TelemetryEvent{}, false
	}
	p.notices++
	stage := map[string]string{
		"prepare":      lang.Text("准备执行器", "executor setup"),
		"queue":        lang.Text("等待 Runner 领取", "waiting for Runner claim"),
		"workspace":    lang.Text("Runner 准备工作区", "Runner workspace setup"),
		"startup":      lang.Text("启动执行器", "executor startup"),
		"session":      lang.Text("会话已初始化", "session initialized"),
		"model":        lang.Text("模型请求已发出", "model request started"),
		"model-finish": lang.Text("模型请求已结束", "model request finished"),
		"tool":         lang.Text("工具已开始执行", "tool started"),
		"tool-finish":  lang.Text("工具已结束", "tool finished"),
		"output":       lang.Text("收到执行器输出", "executor output received"),
		"drain":        lang.Text("已收到结果，等待执行器退出", "waiting for process exit after result"),
		"finish":       lang.Text("执行器收尾", "executor cleanup"),
	}[p.stage]
	first := int64(-1)
	if !p.firstOutput.IsZero() {
		first = p.firstOutput.Sub(p.started).Milliseconds()
	}
	age := now.Sub(p.activity)
	return domain.TelemetryEvent{
		Category: "orchestration", Name: "agent.progress.quiet", Phase: "progress", Level: "warn", Provider: provider,
		Message:    fmt.Sprintf(lang.Text("已 %s 未收到新进度。上次进度为%s，距最近事件 %s。任务仍在等待。", "No new progress for %s. Last stage was %s. Last event was %s ago. Still waiting."), gap.Truncate(time.Second), stage, age.Truncate(time.Second)),
		Attributes: map[string]any{"lastStage": p.stage, "elapsedMs": now.Sub(p.started).Milliseconds(), "quietMs": gap.Milliseconds(), "lastEventAgeMs": age.Milliseconds(), "firstOutputMs": first},
	}, true
}
