package domain

import (
	"strconv"
	"strings"
	"time"

	"agentflow/internal/locale"
)

type Issue struct {
	ID             string `json:"id"`
	ProjectID      string `json:"projectId"`
	Number         int    `json:"number"`
	Title          string `json:"title"`
	Description    string `json:"description"`
	Status         string `json:"status"`                // backlog, todo, in_progress, in_review, done, closed, blocked, cancelled
	CloseSource    string `json:"closeSource,omitempty"` // manual, external; empty on older manually closed issues
	Priority       string `json:"priority"`
	AssigneeType   string `json:"assigneeType,omitempty"` // member, agent
	AssigneeID     string `json:"assigneeId,omitempty"`
	AssigneeUserID int64  `json:"assigneeUserId,omitempty"`
	WorkflowID     string `json:"workflowId,omitempty"`
	// PlaybookID is which named project combo this requirement uses.
	PlaybookID string `json:"playbookId,omitempty"`
	// SOPBindings is an optional per-issue override of the chosen playbook.
	// Nil means inherit that playbook's steps. AssigneeUserID on the issue
	// stays the overall owner / TAPD 跟进人.
	SOPBindings []IssueSOPBinding `json:"sopBindings,omitempty"`
	// SOPMode "none" delivers the requirement without a LOOP (clarified and
	// changed in conversations): no LOOP is bound by default and scheduled LOOPs
	// never claim it. Empty on writes keeps the stored mode; "sop" clears it.
	SOPMode      string `json:"sopMode,omitempty"`
	RepositoryID string `json:"repositoryId,omitempty"`
	// RepositoryIDs lists the repositories open for development. RepositoryID
	// stays the legacy single-repository field (kept in sync with the first
	// entry for display and external sync).
	RepositoryIDs []string `json:"repositoryIds,omitempty"`
	// ReferenceRepositoryIDs adds source context without making it a target
	// of branch naming, delivery or scheduled baseline alignment. Keep this
	// separate so clients using RepositoryIDs never promote a reference.
	ReferenceRepositoryIDs []string `json:"referenceRepositoryIds,omitempty"`
	// SkipDefaultRepository distinguishes a deliberately empty workspace
	// from legacy issues that inherit their project's default repository.
	SkipDefaultRepository bool `json:"skipDefaultRepository,omitempty"`
	// BaseBranch is the legacy API key for an existing work branch to continue.
	// Empty creates a new work branch from the repository configured main branch.
	BaseBranch string `json:"baseBranch,omitempty"`
	// RepositoryBranches selects existing work branches by repository ID. When
	// provided, it replaces BaseBranch; an unlisted repository creates a new branch.
	RepositoryBranches map[string]string `json:"repositoryBranches,omitempty"`
	// ExecutionRunnerID runs this requirement's LOOPs on a project-shared
	// machine, ahead of step and role bindings. Empty follows them.
	ExecutionRunnerID string `json:"executionRunnerId,omitempty"`
	LatestTaskID      string `json:"latestTaskId,omitempty"`
	AutomationState   string `json:"automationState,omitempty"` // ignored means scheduled LOOPs must not claim it
	DeliveryState     string `json:"deliveryState,omitempty"`   // merged, reopened
	DeliveryMRURL     string `json:"deliveryMrUrl,omitempty"`
	DeliveryMRState   string `json:"deliveryMrState,omitempty"` // merged (default branch), integrated (baseline), opened, closed, reopened, unknown
	// DeliveryMRs lists one MR per delivered repository. DeliveryMRURL is its
	// first entry and DeliveryMRState the aggregate (see SetDeliveryMRs).
	DeliveryMRs       []DeliveryMR            `json:"deliveryMrs,omitempty"`
	DeliveryUpdatedAt time.Time               `json:"deliveryUpdatedAt,omitempty"`
	Kind              string                  `json:"kind,omitempty"` // requirement, issue
	Clarification     ClarificationAssessment `json:"clarification"`
	Source            string                  `json:"source,omitempty"` // local, gongfeng, tapd
	// TapdID is an optional metrics-only link for a platform-created requirement.
	// It does not create a tracker binding or authorize TAPD write-back.
	TapdID      string       `json:"tapdId,omitempty"`
	ExternalRef *ExternalRef `json:"externalRef,omitempty"`
	// ParentID places this requirement under a system-level parent in the same
	// project. A parent is the integration acceptance of its children and
	// cannot start a LOOP until every child has completed.
	ParentID string `json:"parentId,omitempty"`
	// DependsOn lists requirements in the same project that must complete
	// before this one may start a LOOP.
	DependsOn []string `json:"dependsOn,omitempty"`
	// AutoDispatch starts the bound LOOP once every prerequisite (DependsOn
	// and, for a parent, its children) has completed.
	AutoDispatch bool `json:"autoDispatch,omitempty"`
	// ConversationSessionID is the conversation that identified and created
	// this requirement while changing code directly, without a LOOP.
	ConversationSessionID string    `json:"conversationSessionId,omitempty"`
	CreatedAt             time.Time `json:"createdAt"`
	UpdatedAt             time.Time `json:"updatedAt"`
	// CompletedAt records an observed transition to done/closed, independent of
	// later edits and MR polling. Older completed issues may have no timestamp.
	CompletedAt time.Time `json:"completedAt,omitempty"`
	// Operations is the requirement's own audit trail: create, edit, close, reopen, dispatch.
	Operations []IssueOperation `json:"operations,omitempty"`
}

func (i Issue) Completed() bool {
	switch strings.ToLower(strings.TrimSpace(i.Status)) {
	case "done", "closed", "completed":
		return true
	}
	return false
}

// RequirementTAPDID returns the authoritative TAPD key for analytics.
// Synced TAPD issues use their tracker identity; platform issues may opt in
// with a metrics-only manual link and remain valid without one.
func (i Issue) RequirementTAPDID() string {
	if i.ExternalRef != nil && (strings.EqualFold(i.Source, "tapd") || strings.EqualFold(i.ExternalRef.Source, "tapd")) {
		if id := strings.TrimSpace(i.ExternalRef.ExternalID); id != "" {
			return id
		}
	}
	if i.ExternalRef != nil || strings.EqualFold(i.Source, "gongfeng") {
		return ""
	}
	return strings.TrimSpace(i.TapdID)
}

// IssueOperation is one user-visible action on a requirement.
type IssueOperation struct {
	At          time.Time `json:"at"`
	Actor       string    `json:"actor,omitempty"`
	ActorUserID int64     `json:"actorUserId,omitempty"`
	// ActorChannel and ActorSender name the IM identity that asked for the
	// action when it came from a chat Bot: the channel kind (wecom, feishu,
	// dingtalk) and the sender ID in that channel. ActorSenderName snapshots
	// the display name known for that sender at the time of the action, when
	// the channel reports one. Actor stays the platform account the sender is
	// bound to and the one whose permissions were used. All three are empty
	// for actions taken on the platform itself.
	ActorChannel    string             `json:"actorChannel,omitempty"`
	ActorSender     string             `json:"actorSender,omitempty"`
	ActorSenderName string             `json:"actorSenderName,omitempty"`
	Action          string             `json:"action"`
	Detail          string             `json:"detail,omitempty"`
	Changes         []IssueFieldChange `json:"changes,omitempty"`
}

type IssueFieldChange struct {
	Field     string `json:"field"`
	Before    string `json:"before"`
	After     string `json:"after"`
	Truncated bool   `json:"truncated,omitempty"`
}

// AppendOperation records an action and keeps the newest 200 entries.
func (i *Issue) AppendOperation(op IssueOperation) {
	if i == nil {
		return
	}
	op.Action = strings.TrimSpace(op.Action)
	if op.Action == "" {
		return
	}
	if op.At.IsZero() {
		op.At = time.Now().UTC()
	}
	i.Operations = append(i.Operations, op)
	const maxOps = 200
	if len(i.Operations) > maxOps {
		i.Operations = append([]IssueOperation(nil), i.Operations[len(i.Operations)-maxOps:]...)
	}
}

// EffectiveRepositoryIDs returns the deduplicated, non-empty list of
// repositories bound to the issue. RepositoryIDs is authoritative;
// RepositoryID (the legacy single-repository field) is appended as fallback.
func (i Issue) EffectiveRepositoryIDs() []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(i.RepositoryIDs)+1)
	for _, id := range append(append([]string(nil), i.RepositoryIDs...), i.RepositoryID) {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

// WorkBranchForRepository resolves the per-repository selection, falling back
// to the legacy branch only for a single repository (including project defaults).
func (i Issue) WorkBranchForRepository(repositoryID string) string {
	if i.RepositoryBranches != nil {
		return strings.TrimSpace(i.RepositoryBranches[repositoryID])
	}
	ids := i.EffectiveRepositoryIDs()
	if len(ids) == 0 || (len(ids) == 1 && ids[0] == repositoryID) {
		return strings.TrimSpace(i.BaseBranch)
	}
	return ""
}

type ClarificationAssessment struct {
	Summary              string                  `json:"summary,omitempty"`
	Status               string                  `json:"status,omitempty"`   // analyzing, in_progress, ready, needs_user
	Language             string                  `json:"language,omitempty"` // language of the latest analysis round
	History              []ClarificationMessage  `json:"history,omitempty"`
	Questions            []ClarificationQuestion `json:"questions,omitempty"`
	SessionID            string                  `json:"sessionId,omitempty"`
	SessionUserID        int64                   `json:"sessionUserId,omitempty"`
	WriteBackStatus      string                  `json:"writeBackStatus,omitempty"` // pending, succeeded, failed, skipped
	WriteBackError       string                  `json:"writeBackError,omitempty"`
	WriteBackFingerprint string                  `json:"writeBackFingerprint,omitempty"`
	WriteBackAt          time.Time               `json:"writeBackAt,omitempty"`
	// StartedAt is the first observed start of clarification, including
	// pre-issue composer analysis when its server timestamp is carried over.
	StartedAt time.Time `json:"startedAt,omitempty"`
	// Gated is legacy: older TAPD imports were marked by it instead of
	// ExternalRef.Imported. It is only read (tracker retention), never set.
	Gated bool `json:"gated,omitempty"`
}

type ClarificationMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ClarificationQuestion struct {
	ID          string   `json:"id"`
	Question    string   `json:"question"`
	Options     []string `json:"options,omitempty"`
	MultiSelect bool     `json:"multiSelect,omitempty"`
	FreeText    bool     `json:"freeText,omitempty"`
}

// ExternalRef links a local Issue to an external tracker issue or story.
type ExternalRef struct {
	// ProviderUpdatedAt is the external edit watermark for generic connectors.
	ProviderUpdatedAt time.Time `json:"providerUpdatedAt,omitzero"`
	// JiraUpdatedAt prevents an older search replica from overwriting a later import.
	JiraUpdatedAt time.Time `json:"jiraUpdatedAt,omitzero"`
	// SourceContentHash records the last imported body so provider adapters can
	// distinguish a remote edit from a locally clarified requirement.
	SourceContentHash string    `json:"sourceContentHash,omitempty"`
	Source            string    `json:"source"`        // gongfeng, tapd
	ExternalID        string    `json:"externalId"`    // gongfeng issue id or tapd story id
	ExternalIID       int       `json:"externalIid"`   // gongfeng issue iid (for URL)
	ExternalURL       string    `json:"externalUrl"`   // clickable URL
	ExternalState     string    `json:"externalState"` // opened/closed for gongfeng, etc.
	ExternalType      string    `json:"externalType"`  // issue, story
	SyncedAt          time.Time `json:"syncedAt"`
	// Imported is set for 导入 TAPD / 新建 TAPD. Iteration sync must not
	// delete these just because they are outside the current TAPD pool.
	Imported bool `json:"imported,omitempty"`
}

// ExternalRevisionTime keeps existing Jira rows readable across upgrades.
func (r ExternalRef) ExternalRevisionTime() time.Time {
	if r.Source == "jira" {
		return r.JiraUpdatedAt
	}
	return r.ProviderUpdatedAt
}

// TrackerNumbered reports whether Number holds the tracker's own iid (工蜂 /
// GitHub issues, shown as #iid) instead of the project's platform sequence
// (shown as <project key>-<number>).
func (i Issue) TrackerNumbered() bool {
	source := strings.ToLower(strings.TrimSpace(i.Source))
	return (source == "gongfeng" || source == "github") && i.ExternalRef != nil && i.ExternalRef.ExternalIID > 0
}

// GongfengClosed reports whether this item is a Gongfeng issue already closed on Gongfeng.
// Local status can lag after a failed sync, so dispatch must use ExternalState, not Status.
func (i Issue) GongfengClosed() bool {
	if !strings.EqualFold(strings.TrimSpace(i.Source), "gongfeng") {
		return false
	}
	if i.ExternalRef == nil {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(i.ExternalRef.ExternalState), "closed")
}

// ManuallyClosed distinguishes an explicit local close from a tracker close.
// Before CloseSource existed, only manual closes used Issue.Status=closed.
func (i Issue) ManuallyClosed() bool {
	return strings.EqualFold(strings.TrimSpace(i.Status), "closed") &&
		!strings.EqualFold(strings.TrimSpace(i.CloseSource), "external")
}

// TrackerClosed reads the tracker's raw state so a lagging local status cannot
// make an externally closed work item executable.
func (i Issue) TrackerClosed() bool {
	if i.ExternalRef == nil || (i.Source != "gongfeng" && i.Source != "tapd" && i.Source != "github") {
		return false
	}
	state := strings.ToLower(strings.TrimSpace(i.ExternalRef.ExternalState))
	return state == "closed" || state == "已关闭"
}

// DeliveryLocked reports whether a merged MR or completed delivery has made this work item final.
// A user can explicitly reopen it to allow a follow-up run.
func (i Issue) DeliveryLocked() bool {
	return strings.EqualFold(strings.TrimSpace(i.DeliveryState), "merged")
}

// DeliveryLockedLabel is the user-facing stage label for a delivery-locked issue.
// MR wording requires a real MR link. Historical manual close stored
// deliveryMrState=closed without a link, and that is not an MR.
func (i Issue) DeliveryLockedLabel() string {
	if i.ManuallyClosed() {
		return "关闭"
	}
	state := strings.ToLower(strings.TrimSpace(i.DeliveryMRState))
	if strings.TrimSpace(i.DeliveryMRURL) == "" {
		if state == "closed" {
			return "已关闭"
		}
		return "交付闭环"
	}
	switch state {
	case "merged":
		return "MR 已合入"
	case "integrated":
		return "已合入基线"
	case "closed":
		return "MR 已关闭"
	default:
		return "交付闭环"
	}
}

const issueIdentityMarker = "需求身份（平台权威，禁止忽略）"

// IdentityBlock is the authoritative tracker identity injected into LOOP input
// and the compiled task prompt. Agents must not guess a TAPD/Gongfeng ID from
// branch names when this block is present.
func (i Issue) IdentityBlock() string {
	return i.IdentityBlockFor(locale.Chinese)
}

const issueEnglishIdentityMarker = "Requirement identity"

func (i Issue) IdentityBlockFor(lang locale.Language) string {
	id := strings.TrimSpace(i.ID)
	if id == "" {
		return ""
	}
	source := strings.ToLower(strings.TrimSpace(i.Source))
	if source == "" {
		source = "local"
	}
	var b strings.Builder
	b.WriteString(lang.Text(issueIdentityMarker, issueEnglishIdentityMarker))
	b.WriteString(lang.Text("：\n", ":\n"))
	b.WriteString(lang.Text("- 平台工作项：", "- Platform work item: "))
	b.WriteString(id)
	b.WriteString(lang.Text("\n- 来源：", "\n- Source: "))
	switch source {
	case "tapd":
		b.WriteString("TAPD")
	case "gongfeng":
		b.WriteString(lang.Text("工蜂", "Gongfeng"))
	case "github":
		b.WriteString("GitHub")
	default:
		b.WriteString(lang.Text("本地", "Local"))
	}
	b.WriteByte('\n')
	ref := i.ExternalRef
	if ref == nil {
		if tapdID := i.RequirementTAPDID(); tapdID != "" {
			b.WriteString(lang.Text("- 统计关联 TAPD ID：", "- TAPD ID for reporting: "))
			b.WriteString(tapdID)
			b.WriteString(lang.Text("（仅用于指标归集，不代表 TAPD 同步关系）\n", " (reporting only; no TAPD sync)\n"))
		} else {
			b.WriteString(lang.Text("- 外部 ID：无\n", "- External ID: None\n"))
		}
		return b.String()
	}
	if kind := strings.TrimSpace(ref.ExternalType); kind != "" {
		b.WriteString(lang.Text("- 类型：", "- Type: "))
		b.WriteString(kind)
		b.WriteByte('\n')
	}
	if extID := strings.TrimSpace(ref.ExternalID); extID != "" {
		b.WriteString(lang.Text("- 外部 ID：", "- External ID: "))
		b.WriteString(extID)
		b.WriteByte('\n')
	}
	if ref.ExternalIID != 0 {
		b.WriteString(lang.Text("- 外部编号：", "- External number: "))
		b.WriteString(strconv.Itoa(ref.ExternalIID))
		b.WriteByte('\n')
	}
	if url := strings.TrimSpace(ref.ExternalURL); url != "" {
		b.WriteString(lang.Text("- 链接：", "- URL: "))
		b.WriteString(url)
		b.WriteByte('\n')
	}
	return b.String()
}

func (i Issue) HasIdentityBlock(text string) bool {
	return strings.Contains(text, issueIdentityMarker) || strings.Contains(text, issueEnglishIdentityMarker+":")
}

const (
	IssueSOPNone = "none"
	IssueSOPUse  = "sop"
)

// WithoutSOP reports whether the requirement opted out of LOOP delivery.
func (i Issue) WithoutSOP() bool {
	return strings.EqualFold(strings.TrimSpace(i.SOPMode), IssueSOPNone)
}

func (i Issue) ExecutionBlockedReason() string {
	if i.ManuallyClosed() {
		return "工作项已关闭，请先重新打开后再触发 LOOP"
	}
	// The tracker may reopen an item into any of its own non-closed states
	// (TAPD uses progressing/new/status_N), so ask TrackerClosed instead of
	// listing the state names the way the reopen endpoint already does.
	if i.CloseSource == "external" && i.ExternalRef != nil && !i.TrackerClosed() {
		return "外部状态已变化，工作项在平台仍为关闭状态。请确认后在平台重新打开，再触发 LOOP"
	}
	if i.TrackerClosed() || (i.Status == "closed" && i.CloseSource == "external") {
		return "外部工作项已关闭，请先在外部系统重新打开"
	}
	if i.DeliveryLocked() {
		switch i.DeliveryLockedLabel() {
		case "已关闭":
			return "工作项已关闭，请先重新打开后再触发 LOOP"
		case "MR 已合入":
			return "关联 MR 已合入，请先重新打开工作项再触发 LOOP"
		case "已合入基线":
			return "已合入基线，请先重新打开工作项再触发 LOOP"
		case "MR 已关闭":
			return "关联 MR 已关闭，请先重新打开工作项再触发 LOOP"
		default:
			return "工作项已交付闭环，请先重新打开后再触发 LOOP"
		}
	}
	return ""
}

type IssueComment struct {
	ID         string    `json:"id"`
	IssueID    string    `json:"issueId"`
	AuthorType string    `json:"authorType"`
	AuthorID   string    `json:"authorId"`
	Body       string    `json:"body"`
	CreatedAt  time.Time `json:"createdAt"`
}

type RejectRequest struct {
	Expected *NodeDecisionExpectation `json:"expected,omitempty"`
	NodeID   string                   `json:"nodeId"`
	TargetID string                   `json:"targetId"`
	Reason   string                   `json:"reason"`
	Context  string                   `json:"context,omitempty"`
}

// HumanDecision is the shared payload for approve / retry so operators can
// attach extra facts (failed test names, links) that later nodes will see.
type HumanDecision struct {
	Expected *NodeDecisionExpectation `json:"expected,omitempty"`
	NodeID   string                   `json:"nodeId"`
	Reason   string                   `json:"reason,omitempty"`
	Context  string                   `json:"context,omitempty"`
}

// NodeDecisionExpectation binds a workbench action to the attempt being viewed.
type NodeDecisionExpectation struct {
	Status      string `json:"status"`
	Attempt     int    `json:"attempt"`
	ReworkCount int    `json:"reworkCount"`
}

// IssuePriorityMedium is the priority of a requirement saved without one.
const IssuePriorityMedium = "medium"

// NormalizeIssuePriority returns the stored form of a requirement priority and
// whether the platform understands it. The list, sorting, filters, the edit
// form and tracker write-back only know urgent, high, medium and low, so
// anything else (for example "P1" written by an API client or an AI draft)
// must be rejected rather than stored.
func NormalizeIssuePriority(raw string) (string, bool) {
	switch p := strings.ToLower(strings.TrimSpace(raw)); p {
	case "urgent", "high", IssuePriorityMedium, "low":
		return p, true
	default:
		return strings.TrimSpace(raw), false
	}
}

// IssuePriorityError is the message returned for a priority outside
// NormalizeIssuePriority. It names the accepted values so an API client or an
// AI assistant can correct the request.
const IssuePriorityError = "优先级只能是 urgent（紧急）、high（高）、medium（中）或 low（低）"
