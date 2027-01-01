package engine

import (
	"context"
	"fmt"
	"strings"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/observability"
)

type pendingObservation struct {
	runID, nodeID string
	event         domain.TelemetryEvent
	execution     *observationExecution
}

type observationExecution struct{ generation, attempt int }
type observationLoad struct{ count, messageBytes int }

func (p pendingObservation) stale(r domain.Run) bool {
	// Discard late observations before deciding whether to write the run.
	// Even an empty write advances its revision during checkpoint export.
	if domain.TerminalRunStatus(r.Status) && p.event.Name != "sandbox.closed" {
		return true
	}
	if p.execution == nil {
		return false
	}
	node := r.Nodes[p.nodeID]
	return p.execution.generation != r.Generation || node == nil || node.Attempt != p.execution.attempt
}

// Local and Runner execution streams already have a generation and attempt.
// Check both against the run snapshot at flush, avoiding a status query for
// each token. Apply backpressure outside obsMu if a burst outruns the worker.
func (e *Engine) executionSink(runID, nodeID string, generation, attempt int) func(domain.TelemetryEvent) {
	execution := &observationExecution{generation: generation, attempt: attempt}
	return func(event domain.TelemetryEvent) {
		load := e.queueObservation(pendingObservation{runID: runID, nodeID: nodeID, event: event, execution: execution})
		if load.count >= 512 || load.messageBytes >= 2<<20 {
			e.flushRunObservations(runID)
		}
	}
}

const (
	observationFlushInterval = 50 * time.Millisecond
	observationFlushKickSize = 32
)

func (e *Engine) enqueueObservation(runID, nodeID string, observation domain.TelemetryEvent) {
	if e == nil {
		return
	}
	e.queueObservation(pendingObservation{runID: runID, nodeID: nodeID, event: observation})
}

// Caller holds obsMu, including when restoring a rolled-back batch.
func (e *Engine) trackObservation(item pendingObservation) observationLoad {
	if e.obsLoad == nil {
		e.obsLoad = make(map[string]observationLoad)
	}
	load := e.obsLoad[item.runID]
	load.count++
	load.messageBytes += len(item.event.Message)
	e.obsLoad[item.runID] = load
	return load
}

func (e *Engine) queueObservation(item pendingObservation) observationLoad {
	e.obsMu.Lock()
	load := e.trackObservation(item)
	e.obsPending = append(e.obsPending, item)
	n := len(e.obsPending)
	e.obsMu.Unlock()
	if n >= observationFlushKickSize {
		e.signalObservationFlush()
	}
	return load
}

func (e *Engine) signalObservationFlush() {
	if e == nil || e.obsKick == nil {
		return
	}
	select {
	case e.obsKick <- struct{}{}:
	default:
	}
}

func (e *Engine) observationFlushLoop(ctx context.Context) {
	if e == nil || e.obsKick == nil {
		return
	}
	ticker := time.NewTicker(observationFlushInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			e.flushAllObservations()
			return
		case <-e.obsKick:
			e.flushAllObservations()
		case <-ticker.C:
			e.flushAllObservations()
		}
	}
}

// A task completion must wait for its own in-flight flush, even when the
// background worker has already removed that batch from the queue.
func (e *Engine) flushRunObservations(id string) {
	if id != "" {
		_, _ = e.updateRunAfterCheck(id, runUpdateOptions{flushOnly: true}, nil, nil)
	}
}

func (e *Engine) flushAllObservations() {
	if e == nil {
		return
	}
	for _, runID := range e.pendingObservationRunIDs() {
		e.flushRunObservations(runID)
	}
}

func (e *Engine) pendingObservationRunIDs() []string {
	e.obsMu.Lock()
	defer e.obsMu.Unlock()
	seen := make(map[string]struct{}, 4)
	ids := make([]string, 0, 4)
	for _, item := range e.obsPending {
		if _, ok := seen[item.runID]; ok {
			continue
		}
		seen[item.runID] = struct{}{}
		ids = append(ids, item.runID)
	}
	return ids
}

// Put a failed batch ahead of observations that arrived during the write.
func (e *Engine) restoreObservations(pending []pendingObservation) {
	e.obsMu.Lock()
	defer e.obsMu.Unlock()
	for _, item := range pending {
		e.trackObservation(item)
	}
	e.obsPending = append(pending, e.obsPending...)
}

func (e *Engine) takePendingObservations(runID string) []pendingObservation {
	e.obsMu.Lock()
	defer e.obsMu.Unlock()
	if len(e.obsPending) == 0 {
		return nil
	}
	taken := make([]pendingObservation, 0, e.obsLoad[runID].count)
	delete(e.obsLoad, runID)
	kept := e.obsPending[:0]
	for _, item := range e.obsPending {
		if item.runID == runID {
			taken = append(taken, item)
			continue
		}
		kept = append(kept, item)
	}
	clear(e.obsPending[len(kept):])
	e.obsPending = kept
	return taken
}

func (e *Engine) applyObservation(r *domain.Run, nodeID string, observation domain.TelemetryEvent) {
	e.applyBatchObservation(r, nodeID, observation, nil)
}

func (e *Engine) applyBatchObservation(r *domain.Run, nodeID string, observation domain.TelemetryEvent, contexts map[string]domain.TelemetryContext) {
	if domain.TerminalRunStatus(r.Status) && observation.Name != "sandbox.closed" {
		return
	}
	// Worker/OTLP retries must be idempotent. Preserve a producer supplied ID
	// and ignore it when the same Run has already accepted that observation.
	// Internal observations have no ID and continue to receive one here.
	if id := strings.TrimSpace(observation.ID); id != "" {
		if e.repo.TelemetryEventExists(r.ID, id) {
			return
		}
		for _, existing := range r.Telemetry {
			if existing.ID == id {
				return
			}
		}
	}
	now := time.Now().UTC()
	if strings.TrimSpace(observation.ID) == "" {
		observation.ID = fmt.Sprintf("obs-%d", now.UnixNano())
	}
	observation.RunID = r.ID
	observation.NodeID = nodeID
	r.TelemetrySequence++
	observation.Sequence = r.TelemetrySequence
	if observation.Timestamp.IsZero() || (observation.Source.Adapter != observability.AdapterHooks && observation.Source.Adapter != observability.AdapterOTEL) {
		observation.Timestamp = now
	}
	observation.SpecVersion = domain.ObservabilitySpecVersion
	if observation.Level == "" {
		observation.Level = "info"
	}
	clarifyProcessLog(&observation)
	nr := r.Nodes[nodeID]
	// The run snapshot and node attempts are fixed only for this flush.
	ctx, ok := contexts[nodeID]
	if !ok {
		ctx = e.observationContext(*r, nodeID, nr, observation)
		if contexts != nil {
			contexts[nodeID] = ctx
		}
	}
	ctx.SessionID, ctx.ParentSpanID = observation.SessionID, observation.ParentID
	observation.Context = ctx
	if observation.Source.Layer == "" {
		layer := "orchestrator"
		if observation.Category == "sandbox" || observation.Category == "process" {
			layer = "sandbox"
		}
		if observation.Category == "verification" {
			layer = "verification"
		}
		observation.Source = domain.TelemetrySource{Layer: layer, Adapter: "agentflow-control-plane", Provider: observation.Provider}
	}
	if shouldRecordLog(observation) {
		r.LogSequence++
		stream := "worker"
		if observation.Name == "process.stdout" {
			stream = "stdout"
		}
		if observation.Name == "process.stderr" {
			stream = "stderr"
		}
		if observation.Source.Layer != "executor" && observation.Category != "process" {
			stream = "platform"
		}
		r.Logs = append(r.Logs, domain.LogRecord{SpecVersion: domain.ObservabilitySpecVersion, ID: fmt.Sprintf("log-%d", now.UnixNano()), Sequence: r.LogSequence, Timestamp: now, Level: observation.Level, Stream: stream, Body: boundedLogBody(observation.Message), Source: observation.Source, Context: observation.Context, Attributes: logAttributes(observation)})
		if len(r.Logs) > 8000 {
			r.Logs = append([]domain.LogRecord(nil), r.Logs[len(r.Logs)-8000:]...)
		}
	}
	if nr != nil {
		if observation.Provider != "" {
			nr.Provider = observation.Provider
		}
		if observation.Model != "" {
			nr.Model = observation.Model
		}
		if observation.SessionID != "" {
			nr.SessionID = observation.SessionID
			nr.ResumeSessionID = ""
		}
		metricsSideChannel := observation.Source.Adapter == observability.AdapterHooks || observation.Source.Adapter == observability.AdapterOTEL
		if !metricsSideChannel {
			if activity, ok := observationActivity(observation); ok {
				nr.Activity = activity
			}
			if observation.Category == "tool" && observation.Name == "tool.call" && observation.Phase == "finish" {
				nr.ToolCalls++
				r.ToolCalls++
			}
			// Pi starts a fresh usage counter on each invocation, even when
			// resuming the same session. Keep the accumulated run and node usage.
			if nr.Provider == "pi" && observation.Name == "agent.initialized" && observation.Phase == "start" {
				nr.UsageCursor = domain.TokenUsage{}
			}
			// Anthropic-compatible message_delta usage belongs to one model
			// message, while result usage is cumulative across the session.
			// Mixing their cursors rebills prior turns at the next result.
			messageUsage := observation.Name == "usage.update" && (observation.Source.Adapter == "anthropic-stream-v1" || observation.Source.Adapter == "codebuddy-stream-json-v1")
			if observation.Name == "model.request" && observation.Phase == "start" {
				delete(nr.UsageStreamCursors, messageUsageKey(nr.SessionID, observation.ParentID))
			}
			if observation.Usage != nil {
				if messageUsage {
					applyMessageUsage(r, nr, observation.SessionID, observation.ParentID, *observation.Usage)
				} else {
					if observation.Name == "usage.final" {
						applyFinalUsage(r, nr, observation)
					} else {
						applyUsage(r, nr, observation.SessionID, *observation.Usage)
					}
				}
			}
		}
	}
	coalesced := coalesceProgressTelemetry(&r.Telemetry, observation)
	if !coalesced {
		r.Telemetry = append(r.Telemetry, observation)
	}
	if len(r.Telemetry) > 4000 {
		r.Telemetry = append([]domain.TelemetryEvent(nil), r.Telemetry[len(r.Telemetry)-4000:]...)
	}
}

// observationActivity derives the node activity text shown for an observation.
// ok is false when the observation must leave the current activity unchanged:
// a finished, successful tool call or a closed sandbox.
func observationActivity(observation domain.TelemetryEvent) (activity string, ok bool) {
	switch observation.Category {
	case "reasoning":
		return "模型正在推理", true
	case "output":
		return "模型正在生成输出", true
	case "tool":
		if observation.Name == "tool.call" && (observation.Phase != "finish" || observation.Level == "error") {
			return "调用工具：" + observation.Message, true
		}
		return "", false
	case "sandbox":
		if observation.Name != "sandbox.closed" {
			return observation.Message, true
		}
		return "", false
	case "process":
		if observation.Name != "process.started" {
			return observation.Message, true
		}
		label := observation.Provider
		if label == "" {
			label = "执行器"
		}
		if observation.Model != "" {
			label += " · " + observation.Model
		}
		return label + " 已启动", true
	default:
		if observation.Message != "" {
			return observation.Message, true
		}
		return observation.Name, true
	}
}
