package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"agentflow/internal/application"
	"agentflow/internal/domain"
	"agentflow/internal/mcpserver"
)

type assistantExecModeKey struct{}

// assistantExecMode changes how platform write tools behave.
// Chat confirm mode leaves AutoWrite false (writes are blocked and the model
// must submit drafts). Scheduled runs and the assistant auto/assisted approval
// modes set AutoWrite. Assisted mode additionally sets ReviewWrites, so every
// concrete write must pass an independent model review before execution.
// ConfirmDangerous retains the legacy explicit dangerous-tool restriction.
// DeferSOP supports callers that explicitly defer dispatch/start/run tools.
// AI scheduled tasks use the ordinary full-access policy without this flag.
type assistantExecMode struct {
	AutoWrite        bool
	DeferSOP         bool
	ConfirmDangerous bool
	ReviewWrites     bool
	// ReadOnly is the IM Bot read-only policy: platform writes are absent
	// from the catalog and refused by the gateway (AutoWrite is false),
	// external MCP calls that may write and workspace tools are refused
	// outright instead of waiting for an approval nobody can give, and
	// terminal drafts are never executed.
	ReadOnly bool
}

// assistantReadOnlyExecMode is the execution policy of read-only IM Bots.
func assistantReadOnlyExecMode() assistantExecMode { return assistantExecMode{ReadOnly: true} }

// assistantExecModeForApproval maps the assistant approval mode to the
// session gateway write policy. Writes are detected by the gateway itself
// (ReadOnly flag on each operation) — the model never hand-builds drafts.
func assistantExecModeForApproval(mode string) assistantExecMode {
	switch mode {
	case AssistantApprovalAuto:
		return assistantExecMode{AutoWrite: true}
	case AssistantApprovalAssisted:
		return assistantExecMode{AutoWrite: true, ReviewWrites: true}
	default:
		return assistantExecMode{}
	}
}

func withAssistantExecMode(ctx context.Context, mode assistantExecMode) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, assistantExecModeKey{}, mode)
}

func assistantExecModeFrom(ctx context.Context) assistantExecMode {
	if ctx == nil {
		return assistantExecMode{}
	}
	mode, _ := ctx.Value(assistantExecModeKey{}).(assistantExecMode)
	return mode
}

func assistantDeferredSOPTool(name string) bool {
	switch strings.TrimSpace(name) {
	case "issues_dispatch", "runs_start", "runs_retry", "schedule_jobs_run", "schedule_jobs_save", "schedule_jobs_delete", "workflows_publish":
		return true
	default:
		return false
	}
}

func (h *assistantHandlers) mergeIssueSaveBody(body any, path map[string]string) any {
	if h == nil || h.repo == nil {
		return body
	}
	patch := map[string]any{}
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return body
		}
		if json.Unmarshal(raw, &patch) != nil {
			return body
		}
	}
	id := strings.TrimSpace(fmt.Sprint(patch["id"]))
	if id == "" || id == "<nil>" {
		id = strings.TrimSpace(path["id"])
		if id != "" {
			patch["id"] = id
		}
	}
	if id == "" || id == "<nil>" {
		return body
	}
	existing, ok := h.repo.Issue(id)
	if !ok {
		return body
	}
	baseRaw, err := json.Marshal(existing)
	if err != nil {
		return body
	}
	var base map[string]any
	if json.Unmarshal(baseRaw, &base) != nil {
		return body
	}
	for key, value := range patch {
		if value == nil {
			continue
		}
		if s, ok := value.(string); ok && strings.TrimSpace(s) == "" {
			continue
		}
		base[key] = value
	}
	// When the model binds a LOOP (patch carries a non-empty workflowId) for a
	// requirement that was created without one, the existing record holds
	// sopMode="none" / automationState="ignored" (set when the requirement was
	// created in chat without a LOOP). The save handler (issues.go) always
	// inherits a non-empty sopMode from the existing record, so the base's
	// sopMode="none" and automationState="ignored" would survive and block the
	// scheduler. Explicitly promote the pair to sop/eligible so the save
	// handler writes the correct values and the scheduler can claim the
	// requirement. When the model explicitly sets sopMode or automationState in
	// the patch those values take precedence instead.
	//
	// Only a real binding counts: an empty/null workflowId in the patch means
	// "leave unchanged" like every other field. And a requirement that already
	// used a LOOP keeps its own state — one the user paused (automationState
	// "ignored") is unpaused by the user, not by an unrelated edit that merely
	// echoes workflowId back (see internal/repo/issues.go prepareIssueForSave).
	if bindWorkflowID(patch) != "" && existing.WithoutSOP() {
		if _, patchHasSOPMode := patch["sopMode"]; !patchHasSOPMode {
			if s, ok := base["sopMode"].(string); ok && strings.EqualFold(strings.TrimSpace(s), "none") {
				base["sopMode"] = domain.IssueSOPUse
			}
		}
		// Unpause only when the record really ends up bound to a LOOP, so an
		// explicit sopMode="none" in the same patch keeps it out of the
		// scheduler as well.
		if _, patchHasAutomation := patch["automationState"]; !patchHasAutomation {
			if s, ok := base["sopMode"].(string); ok && !strings.EqualFold(strings.TrimSpace(s), "none") {
				if a, ok := base["automationState"].(string); ok && a == "ignored" {
					base["automationState"] = "eligible"
				}
			}
		}
	}
	return base
}

// bindWorkflowID reports the LOOP id the patch explicitly binds, treating
// missing, null and blank values as "not binding" — the same convention the
// merge loop above applies to every other field.
func bindWorkflowID(patch map[string]any) string {
	raw, ok := patch["workflowId"]
	if !ok || raw == nil {
		return ""
	}
	s, ok := raw.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(s)
}

// assistantDraftInvoker runs /mcp tool calls. The workbench executes a draft
// the user confirmed through /mcp with the chat session header, not through
// dispatchAssistantMCPCall, so the partial-body merge auto mode applies to
// issues_save has to happen here too. Models put only the fields they change
// in the draft; without the merge, confirming "switch the LOOP" saved an empty
// description and reset priority and status to their defaults. Calls without
// the header keep the plain PUT /api/issues semantics.
type assistantDraftInvoker struct {
	next mcpserver.Invoker
	asst *assistantHandlers
}

func (i assistantDraftInvoker) Invoke(ctx context.Context, op application.Operation, input mcpserver.ToolInput) (mcpserver.InvokeResult, error) {
	if op.Name == "issues_save" && conversationSessionFrom(ctx) != "" {
		input.Body = i.asst.mergeIssueSaveBody(input.Body, input.Path)
	}
	return i.next.Invoke(ctx, op, input)
}

func (h *assistantHandlers) applyAssistantDrafts(ctx context.Context, user domain.User, projectID string, drafts []assistantDraft) []assistantDraft {
	out := make([]assistantDraft, 0, len(drafts))
	for _, draft := range drafts {
		applied := draft
		args := map[string]any{}
		if draft.Path != nil {
			args["path"] = draft.Path
		}
		if draft.Query != nil {
			args["query"] = draft.Query
		}
		if len(draft.Body) > 0 {
			var body any
			if json.Unmarshal(draft.Body, &body) == nil {
				args["body"] = body
			}
		}
		if result, err := h.dispatchAssistantMCPCall(ctx, user, projectID, assistantMCPCall{Server: "agentflow", Tool: draft.Tool, Arguments: args}); err == nil {
			applied.Saved = true
			applied.Result = result
		} else if assistantExecModeFrom(ctx).DeferSOP && assistantDeferredSOPTool(draft.Tool) {
			applied.Saved = true
		} else {
			// 失败原因随草稿带回前端，供展示并打回给 AI 自动修正。
			applied.SaveError = truncateRunes(err.Error(), 300)
		}
		out = append(out, applied)
	}
	return out
}
