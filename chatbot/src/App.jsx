import React, {
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { useChat } from "./useChat";
import NativeApprovalPanel from "./NativeApprovalPanel";
import { useNativeApprovals } from "./useNativeApprovals";
import { AgentBrowserLinks } from "./agent-browser-links.js";
import ActivityTrace, { ReplyTimeline } from "./ActivityTrace";
import MessageInfo from "./MessageInfo";
import MessageHistory from "./MessageHistory";
import GenerationDiagnostics from "./GenerationDiagnostics";
import { fullTime, messageSentAt, messageTimeLabel } from "./message-info.js";
import {
  activityForReply,
  finalReply,
  generationStored,
  hasTextSegments,
  streamingAnswerOpen,
} from "./activity";
import {
  api,
  write,
  attachmentURL,
  attachmentThumbnailURL,
  parseReply,
  collectArtifacts,
  messageOffset,
  visibleText,
  elapsedSeconds,
  formatElapsed,
  formatFileSize,
  confirmationCaption,
  isProposalTimeout,
  canChatInProject,
  projectPickerOptions,
} from "./api";
import {
  RichContent,
  CopyButton,
  Attachment,
  ArtifactPreview,
  ImageLightbox,
} from "./RichContent";
import KnowledgeSources from "./KnowledgeSources";
import {
  buildKnowledgeSummary,
  formatTextForCopy,
} from "./knowledge-citations.js";
import { DraftCard } from "./SidePanel";
import ArtifactPanel from "./ArtifactPanel";
import { useWorkspaceChanges } from "./useWorkspaceChanges";
import { localId } from "./local-id.js";
import RunAlerts from "./RunAlerts";
import { runProblems, useConversationRuns } from "./runs.js";
import { isWorkflowDocument, reconcileOperation, visibleSidebarArtifact } from "./platform.js";
import { isGeneratedArtifact, shouldRevealArtifactPanel } from "./artifact-autoreveal.js";
import { IconButton, Dialog, Menu, SelectMenu, CredentialAction } from "./ui";
import { CLIInstallAction, displayCLIInstallNotice, isCLIInstallNotice } from "./cli-install.jsx";
import { credentialFieldForEngine, openCredentialSettings } from "./credentials";
import { groupSessionHistory, scheduledSession, sessionProjectName } from "./session-history.js";
import { runSessionState, sessionName, sessionReplyStatus, sessionTooltip, sidebarReplyStatus } from "./session-status.js";
import { displayCopy, displayProjectName, uiText } from "./display-copy.js";
import { unreadReply, useReadReplies } from "./session-unread.js";
import ReferenceInput from "./ReferenceInput";
import Participants, { Avatar, authorFor } from "./Participants";
import IssueContext from "./IssueContext";
import { insertMention } from "./mentions.js";
import { elementTitle } from "./element-context.js";
import HarnessIcon from "./HarnessIcon";
import QueuedMessages from "./QueuedMessages";
import "./message-queue.css";
import "./selection-quote.css";
import {
  MAX_QUOTES,
  formatMessageWithQuotes,
  normalizeSelectionQuote,
  quotePreviewLabel,
  splitLeadingQuotes,
} from "./selection-quote.js";
import ConversationStatusIcon from "./ConversationStatusIcon";
import { SidebarSection } from "./SidebarPreview";
import SlidingTabs from "./SlidingTabs";
import {
  splitSidebarSections,
  groupScheduledSessionsByTask,
  summarizeSidebarTabBadges,
  PROJECT_PREVIEW_LIMIT,
  SCHEDULED_TASK_PREVIEW_LIMIT,
  previewSessions,
} from "./session-sections.js";
import { useLocalConversations } from "./useLocalConversations.js";
import SessionContextMenu from "./SessionContextMenu";
import { usePanelPresence } from "./usePanelPresence";
import HomeWelcome from "./HomeWelcome";
import ModelPicker from "./ModelPicker";
import ModelProviderIcon, { hasProviderLogo } from "./ModelProviderIcon";
import PermissionPicker, { normalizeApprovalMode } from "./PermissionPicker";
import { useComposerOptions } from "./composer-preferences.js";
import { EXECUTORS, conversationEngine, engineBrand } from "./engines.js";
import { effortOptions } from "./effort.js";
import QuickAccessWizard from "./QuickAccessWizard";
import HarnessSelect from "./HarnessSelect";
import "../../web/app/knowledge-refs.js";
import "../../web/app/knowledge-refs.css";
import SandboxPicker from "./SandboxPicker";
import ExecutionMachinePicker from "./ExecutionMachinePicker";
import { shouldRevealTitle, titleRevealTiming } from "./title-reveal.js";
import {
  THEME_KEY,
  readThemePreference,
  resolveTheme,
  writeThemePreference,
} from "./theme.js";

const THEME_OPTIONS = [
  { value: "light", label: "浅色" },
  { value: "dark", label: "深色" },
  { value: "system", label: "跟随系统" },
];
const environmentVisibilityKey = "agentflow.native-chat.environmentVisibility.v1";
const sessionApprovalScope = ({ id, projectId }) => `approval.session:${JSON.stringify([id, projectId || ""])}`;
const draftApprovalScope = (slot, projectId) =>
  slot.startsWith("issue:") ? `approval.${JSON.stringify([slot, projectId])}` : `approval.${slot}`;
const maxMessageAttachments = 8;
const incompleteDownload = /\.(?:crdownload|part|partial|download)$/i;
const workflowDraftRequest = "请把已确认的流程存为当前项目的 LOOP 草稿，交给我确认。";
const draftSnapshot = ({ text, attachments, references, quotes }) =>
  JSON.stringify(
    quotes?.length
      ? { text, attachments, references, quotes }
      : { text, attachments, references },
  );
const sidebarWidthKey = "agentflow.sidebarWidth";
const sidebarLayoutKey = "agentflow.sidebarLayoutVersion";
const sidebarLayoutVersion = "grasp-reference-v3";
function unreadLabel(count) {
  return uiText(`${count} 条未读`, `${count} unread`);
}
function showMoreConversations(count) {
  return uiText(`展开其余 ${count} 条`, `Show ${count} more`);
}
function sidebarViewport() {
  try {
    // The workbench and settings share the host's desktop breakpoint.
    window.parent.matchMedia("(min-width:1001px)");
    return window.parent;
  } catch {
    return window;
  }
}
function readSidebarWidth() {
  // Also migrate standalone workbench loads, before the first React render.
  if (localStorage.getItem(sidebarLayoutKey) !== sidebarLayoutVersion) {
    localStorage.removeItem(sidebarWidthKey);
    localStorage.setItem(sidebarLayoutKey, sidebarLayoutVersion);
  }
  const saved = Number(localStorage.getItem(sidebarWidthKey));
  return sidebarViewport().matchMedia("(min-width:1001px)").matches && saved
    ? Math.round(Math.min(420, Math.max(220, saved)))
    : 304;
}
function useTitleReveal(sessionId, title, revealId) {
  const lastRevealedId = useRef(null);
  const [reveal, setReveal] = useState(null);
  // A layout effect swaps in the per-character spans before the first paint,
  // so the new title never flashes as plain text first.
  useLayoutEffect(() => {
    const reducedMotion = matchMedia("(prefers-reduced-motion: reduce)").matches;
    const play = shouldRevealTitle({
      sessionId,
      revealId,
      lastRevealedId: lastRevealedId.current,
      reducedMotion,
    });
    // Leaving for the home page means the next arrival is a fresh opening.
    lastRevealedId.current = sessionId || null;
    if (!play) return;
    const timing = titleRevealTiming(title);
    setReveal({ id: sessionId, title, timing });
    const timer = setTimeout(() => setReveal(null), timing.total + 30);
    return () => {
      clearTimeout(timer);
      setReveal(null);
    };
  }, [sessionId, title, revealId]);
  return reveal && reveal.id === sessionId && reveal.title === title
    ? reveal.timing
    : null;
}

const homeStarters = [
  {
    id: "quick-access",
    icon: "sparkles",
    tone: "blue",
    title: "项目快速接入",
    description: "打算首次派发时，按需准备项目、仓库和模型，并选择默认流程。",
    action: "新建或接入项目",
  },
  {
    id: "environment",
    icon: "terminal",
    tone: "violet",
    title: "检查运行环境",
    description: "需要运行代码时，先检查 Agent 的执行机器、镜像和沙箱。",
    action: "填入环境检查问题",
    prompt:
      "帮我检查当前项目的执行机器、镜像、环境脚本和沙箱，列出缺少的配置，并告诉我在哪里补齐。\n我要运行的仓库和命令：",
  },
  {
    id: "sop",
    icon: "workflow",
    tone: "green",
    title: "选用交付流程（LOOP）",
    description: "为产品、宣发或研发任务安排角色分工、人工确认和交付产物。",
    action: "填入流程选择问题",
    prompt:
      "结合当前项目，帮我从内置的产品、前端和后端交付流程中选一套。请列出各步怎么分工，以及怎样派发和验收。\n我的需求和验收标准：",
  },
];

const readJSON = (key, fallback) => {
  try {
    return JSON.parse(localStorage.getItem(key)) ?? fallback;
  } catch {
    return fallback;
  }
};
function MessageTime({ messages, index }) {
  const date = messageSentAt(messages, index);
  if (!date) return null;
  return (
    <time
      className="message-time"
      dateTime={date.toISOString()}
      title={fullTime(date)}
    >
      {messageTimeLabel(date)}
    </time>
  );
}
function copiedReply(message, generation, live) {
  const steps = activityForReply(message, generation, live);
  const text = parseReply(message).message;
  const reply = hasTextSegments(steps) ? finalReply(text, steps) : text;
  if (message?.knowledgeReads?.length > 0) {
    const narrationTexts = steps
      .filter((s) => s.kind === "text" && s.text)
      .map((s) => s.text);
    return formatTextForCopy(reply, message.knowledgeReads, [
      ...narrationTexts,
      reply,
    ]);
  }
  return reply;
}
function ReplyHeading({ message, steps, deferredActivity, outcome }) {
  return (
    <div className="reply-heading">
      <ActivityTrace
        steps={steps}
        startedAt={message.startedAt}
        finishedAt={message.createdAt}
        interrupted={!!message.unfinished}
        deferredActivity={deferredActivity}
        outcome={outcome}
      />
    </div>
  );
}
function AssistantTurn({ message, steps, deferredActivity, assets, projectId, sessionId, local, readOnly, onCLIInstall }) {
  const reply = parseReply(message);
  const outcome = message.failure || message.unfinished === "AI 助手生成失败，请稍后重试" ? "failed"
    : message.unfinished === "生成已停止" ? "cancelled"
    : message.unfinished ? "interrupted"
    : reply.stopped ? "cancelled"
    : message.generationId && !local ? "completed" : "";
  const answer = hasTextSegments(steps)
    ? finalReply(reply.message, steps)
    : message;
  const answerText = typeof answer === "string" ? answer : visibleText(answer);
  const hasReads =
    Array.isArray(message.knowledgeReads) && message.knowledgeReads.length > 0;
  const knowledgeSummary = useMemo(() => {
    if (!hasReads) return null;
    const narrationTexts = steps
      .filter((s) => s.kind === "text" && s.text)
      .map((s) => s.text);
    return buildKnowledgeSummary(message.knowledgeReads, [
      ...narrationTexts,
      answerText,
    ]);
  }, [hasReads, message.knowledgeReads, steps, answerText]);
  const [highlightedCite, setHighlightedCite] = useState(null);
  const sourcesRef = useRef(null);
  const highlightTimer = useRef(null);
  useEffect(() => () => window.clearTimeout(highlightTimer.current), []);
  const handleCitationClick = useCallback((citeIndex) => {
    setHighlightedCite(citeIndex);
    window.clearTimeout(highlightTimer.current);
    highlightTimer.current = window.setTimeout(() => setHighlightedCite(null), 2000);
  }, []);
  return (
    <>
      {hasTextSegments(steps) ? (
        <ReplyTimeline
          steps={steps}
          startedAt={message.startedAt}
          finishedAt={message.createdAt}
          deferredActivity={deferredActivity}
          interrupted={!!message.unfinished}
          outcome={outcome}
          knowledgeReads={message.knowledgeReads}
          knowledgeSummary={knowledgeSummary}
          onCitationClick={handleCitationClick}
        />
      ) : (
        <ReplyHeading message={message} steps={steps} deferredActivity={deferredActivity} outcome={outcome} />
      )}
      <div className="message-body">
        <RichContent
          message={answer}
          assets={assets}
          projectId={projectId}
          knowledgeReads={message.knowledgeReads}
          knowledgeSummary={knowledgeSummary}
          onCitationClick={handleCitationClick}
        />
      </div>
      <KnowledgeSources
        knowledgeReads={message.knowledgeReads}
        text={answerText}
        summary={knowledgeSummary}
        highlightedIndex={highlightedCite}
        containerRef={sourcesRef}
      />
      {message.failure && message.generationId && !local ? (
        <GenerationDiagnostics sessionId={sessionId} generationId={message.generationId} failure={message.failure} onCLIInstall={onCLIInstall} readOnly={readOnly} />
      ) : message.unfinished ? (
        <p className="reply-stopped">{uiText("本轮未完成 · ", "Reply unfinished · ")}{displayCLIInstallNotice(message.unfinished)}</p>
      ) : reply.stopped ? (
        <p className="reply-stopped">已停止，以上是停止前的内容。</p>
      ) : null}
    </>
  );
}
function LiveMessage({ live, generation, finished = false, local = false, readOnly = false, hasKnowledgeRefs = false, approvals = [] }) {
  const steps = live.activity || [];
  const textual = hasTextSegments(steps);
  const outcome = finished ? generation?.status : "";
  // A streamed paragraph followed by tool calls stays in the process above;
  // only the paragraph still being written shows as the answer.
  const answer =
    live.draftMessage ||
    (textual
      ? finished || streamingAnswerOpen(steps)
        ? finalReply(live.answer, steps)
        : ""
      : live.answer);
  return (
    <div
      className={`message assistant ${finished ? "interrupted" : "live"}`}
      aria-live="polite"
    >
      {textual ? (
        <ReplyTimeline
          steps={steps}
          startedAt={generation?.startedAt}
          finishedAt={generation?.updatedAt}
          live={!finished}
          interrupted={finished}
          outcome={outcome}
          citationsEnabled={hasKnowledgeRefs}
          streaming={!finished}
          approvals={approvals}
        />
      ) : (
        <div className="reply-heading">
          <ActivityTrace
            steps={steps}
            startedAt={generation?.startedAt}
            finishedAt={generation?.updatedAt}
            live={!finished}
            interrupted={finished}
            outcome={outcome}
            citationProps={{
              citationsEnabled: hasKnowledgeRefs,
              streaming: !finished,
            }}
            approvals={approvals}
          />
        </div>
      )}
      {answer ? (
        <RichContent
          message={answer}
          citationsEnabled={hasKnowledgeRefs}
          streaming={!finished}
        />
      ) : null}
      {!finished && !local && !readOnly && generation?.id ? <GenerationDiagnostics sessionId={generation.sessionId} generationId={generation.id} compact /> : null}
      {finished ? (
        <p className="reply-stopped">
          {generation?.status === "failed" && generation?.error
            ? generation.error
            : "已停止，以上是停止前的内容。"}
        </p>
      ) : null}
    </div>
  );
}

function readIssueMention() {
  const params = new URLSearchParams(location.search);
  const issueId = params.get("mentionIssue") || "";
  const intent = params.get("mentionIntent") || "";
  return issueId ? { issueId, projectId: params.get("projectId") || "", ...(intent ? { intent } : {}) } : null;
}

function RenameSessionDialog({ session, rename, onClose }) {
  const [value, setValue] = useState(session.title || "");
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const title = value.trim();

  async function save(event) {
    event.preventDefault();
    if (!title || saving) return;
    setSaving(true);
    setError("");
    try {
      if (await rename(session.id, title)) onClose();
      else setError("保存会话名称失败");
    } catch (error) {
      setError(error.message);
    } finally {
      setSaving(false);
    }
  }

  return (
    <Dialog
      title="重命名会话"
      onClose={onClose}
      footer={
        <>
          <button className="quiet-button" onClick={onClose}>取消</button>
          <button className="primary-button" type="submit" form="rename-session" disabled={!title || saving}>
            {saving ? "保存中…" : "保存"}
          </button>
        </>
      }
    >
      <form id="rename-session" onSubmit={save} aria-busy={saving}>
        <label className="field">
          会话名称
          <input
            value={value}
            readOnly={saving}
            aria-invalid={!!error}
            aria-describedby={error ? "rename-session-error" : undefined}
            onChange={(event) => {
              setValue(event.target.value);
              setError("");
            }}
          />
        </label>
        {error ? <div id="rename-session-error" className="chat-error" role="alert">{error}</div> : null}
      </form>
    </Dialog>
  );
}

export default function App() {
  const realChat = useChat();
  const chat = useLocalConversations(realChat);
  // One poll feeds the cards, the reply status and the tool rows alike.
  const approvals = useNativeApprovals(chat);
  const waitingApproval = Boolean(chat.busy) && approvals.count > 0;
  const sessionTitle = sessionName(chat.session) || "新对话";
  const canRenameSession = !chat.readOnly && !chat.session?.shared;
  const titleReveal = useTitleReveal(
    chat.session?.id,
    sessionTitle,
    chat.revealId,
  );
  const [sidebar, setSidebar] = useState(
      () => sidebarViewport().matchMedia("(min-width:1001px)").matches,
    );
  const [panel, setPanel] = useState(false),
    [panelView, setPanelView] = useState("artifacts"),
    [artifactUnread, setArtifactUnread] = useState(0),
    [sidebarWidth, setSidebarWidth] = useState(readSidebarWidth),
    [selectedArtifact, setSelectedArtifact] = useState(null),
    [menu, setMenu] = useState(null),
    [sessionContext, setSessionContext] = useState(null),
    [dialog, setDialog] = useState(null),
    [issueContextOpen, setIssueContextOpen] = useState(false),
    [searchQuery, setSearchQuery] = useState(""),
    [transcriptSearch, setTranscriptSearch] = useState(null),
    [archived, setArchived] = useState(false),
    [mineOnly, setMineOnly] = useState(false),
    [collapsedProjects, setCollapsedProjects] = useState({}),
    [expandedProjects, setExpandedProjects] = useState({}),
    [pinnedOpen, setPinnedOpen] = useState(true),
    [pins, setPins] = useState({}),
    [text, setText] = useState(""),
    [quotes, setQuotes] = useState([]),
    [attachments, setAttachments] = useState([]),
    [pendingAttachments, setPendingAttachments] = useState([]),
    [imagePreview, setImagePreview] = useState(null),
    [references, setReferences] = useState([]),
    [issueMention, setIssueMention] = useState(readIssueMention),
    [issueDraft, setIssueDraft] = useState(readIssueMention),
    [mention, setMention] = useState(null),
    [repositorySelections, setRepositorySelections] = useState({}),
    [uploading, setUploading] = useState(false),
    [runsRefresh, setRunsRefresh] = useState(0),
    [starterDraft, setStarterDraft] = useState(null),
    [completedSetupProject, setCompletedSetupProject] = useState(null),
    [quickAccessOpen, setQuickAccessOpen] = useState(
      () => new URLSearchParams(location.search).get("quickAccess") === "1",
    ),
    [theme, setTheme] = useState(() => readThemePreference(localStorage)),
    [environmentVisibility, setEnvironmentVisibility] = useState(() => readJSON(environmentVisibilityKey, {}));
  const environmentPreferenceOwner = String(chat.user?.id || "guest");
  const showEnvironmentPicker = environmentVisibility[environmentPreferenceOwner] === true;
  function changeEnvironmentVisibility(visible) {
    const next = { ...readJSON(environmentVisibilityKey, {}), [environmentPreferenceOwner]: visible };
    setEnvironmentVisibility(next);
    try { localStorage.setItem(environmentVisibilityKey, JSON.stringify(next)); } catch {}
  }
  function startNewChat() {
    setSidebarTab("personal");
    setIssueDraft(null);
    setIssueMention(null);
    chat.newChat();
  }
  const input = useRef(),
    referenceInput = useRef(),
    sessionPress = useRef(null),
    sessionClickSuppressed = useRef(null),
    projectPicker = useRef(null),
    headerProjectPicker = useRef(null),
    fileInput = useRef(),
    scroll = useRef(),
    follow = useRef(true),
    draftReady = useRef(null),
    draftOrigin = useRef(null),
    savingDraftApproval = useRef(null),
    previousArtifacts = useRef({ id: null, ids: new Set(), baselined: false }),
    dialogInput = useRef();
  const previews = useMemo(() => ({ uploaded: new Map(), pending: new Set() }), [chat.user?.id]);
  useEffect(() => () => {
    for (const url of previews.uploaded.values()) URL.revokeObjectURL(url);
    for (const url of previews.pending) URL.revokeObjectURL(url);
    previews.uploaded.clear();
    previews.pending.clear();
  }, [previews]);
  // A requirement handed over by the workbench drafts in its own slot so the
  // project's unsent new-conversation draft and attachments stay untouched.
  const newDraftSlot = issueDraft && issueDraft.projectId === chat.projectId ? "issue:" + issueDraft.issueId : "new:" + chat.projectId;
  const draftKeyPrefix = `agentflow.native-chat.draft.${chat.user?.id || "guest"}.`;
  const draftKey = draftKeyPrefix + (chat.activeId || newDraftSlot);
  const visibleDraft = useRef(null);
  visibleDraft.current = { key: draftKey, text, attachments, references, quotes };
  const approvalOwner = realChat.user?.isGuest ? "guest" : realChat.user?.id;
  const { readOptions: readApproval, saveOptions: saveApproval } = useComposerOptions(approvalOwner);
  const approvalScope = chat.activeId
    ? chat.session?.id === chat.activeId && sessionApprovalScope(chat.session)
    : draftApprovalScope(newDraftSlot, chat.projectId);
  const approval = normalizeApprovalMode((approvalScope && readApproval(approvalScope).mode) || (!chat.activeId && chat.defaultApproval));
  function setApproval(value) {
    if (!approvalScope) return;
    const mode = normalizeApprovalMode(value);
    const saving = savingDraftApproval.current;
    if (saving?.scope === approvalScope && saving.owner === approvalOwner &&
        draftSnapshot(visibleDraft.current) === saving.snapshot) saving.mode = mode;
    saveApproval(approvalScope, { mode });
  }
  function clearDraftApproval(scope, mode) {
    if (readApproval(scope).mode === mode) saveApproval(scope, null);
  }
  function persistDraft(key, draft) {
    try {
      localStorage.setItem(key, JSON.stringify(draft));
    } catch {
      chat.setError(uiText("浏览器存储空间不足，草稿仍保留在当前页面。请移除较大的附件后重试。", "Browser storage is full. Your draft is still on this page; remove large attachments and try again."));
    }
  }
  function clearDraftIfUnchanged(key, snapshot) {
    const visible = visibleDraft.current;
    const inComposer = visible.key === key && draftReady.current === key;
    const stored = readJSON(key, null);
    if ((inComposer && draftSnapshot(visible) !== snapshot) ||
        (stored && draftSnapshot(stored) !== snapshot)) return false;
    try { localStorage.removeItem(key); } catch {}
    if (inComposer) {
      draftOrigin.current = null;
      setMention(null);
      setText("");
      setQuotes([]);
      setAttachments([]);
      setReferences([]);
      if (input.current) input.current.style.height = "";
    }
    return true;
  }
  useEffect(() => {
    if (!chat.activeId) return;
    setIssueDraft(null);
    setIssueMention(null);
  }, [chat.activeId]);
  useEffect(() => setMention(null), [draftKey]);
  // The open conversation's reply is reported read; the history list dots
  // the replies the server still counts as unread.
  const readReplies = useReadReplies({
    enabled: realChat.ready,
    sessions: realChat.sessions,
    activeId: realChat.activeId,
    generation: realChat.generation,
  });
  const conversationRuns = useConversationRuns(chat.session, runsRefresh);
  // The workspace of this conversation (opened by workbench_workspace_open).
  // Its git state drives the "改动" view of the side panel.
  // Task conversations keep their workspace on the task run; ordinary
  // conversations bind the temporary workspace opened by Main Bot.
  const workspaceRunId =
    chat.session?.workspaceRunId || chat.session?.runId || "";
  const workspaceChanges = useWorkspaceChanges(workspaceRunId, {
    active: panel && panelView === "changes",
  });
  // A finished turn has changed the workspace; refresh the badge and the diff
  // so the panel never shows the state from before the last edits.
  const generationStatus = chat.generation?.status || "";
  const refreshWorkspaceChanges = workspaceChanges.refresh;
  useEffect(() => {
    if (workspaceRunId && generationStatus && generationStatus !== "running")
      refreshWorkspaceChanges();
  }, [workspaceRunId, generationStatus, refreshWorkspaceChanges]);
  const runAlertKeys = conversationRuns
    .flatMap((run) => runProblems(run).map((p) => p.key))
    .join(",");
  const artifactList = useMemo(
    () =>
      collectArtifacts(chat.session).map((a) =>
        reconcileOperation(a, conversationRuns),
      ),
    [chat.session, conversationRuns],
  );
  const sidebarArtifacts = artifactList.filter(visibleSidebarArtifact);
  useEffect(() => setRepositorySelections({}), [chat.activeId]);
  useEffect(() => setPanelView("artifacts"), [chat.activeId]);
  // Workspace and localhost addresses in replies open in the side panel's
  // Agent browser: the user's own browser cannot reach the execution machine.
  const [browserRequest, setBrowserRequest] = useState(null);
  useEffect(() => setBrowserRequest(null), [chat.activeId]);
  const openAgentBrowser = useCallback((url) => {
    setBrowserRequest({ id: `${Date.now()}-${Math.random()}`, url });
    setPanelView("browser");
    setPanel(true);
  }, []);
  const browserRequestHandled = useCallback(
    (id) => setBrowserRequest((current) => (current?.id === id ? null : current)),
    [],
  );
  useEffect(() => setIssueContextOpen(false), [chat.activeId, chat.projectId]);
  const [unlinkingIssue, setUnlinkingIssue] = useState(false);
  const activeIdRef = useRef(chat.activeId);
  activeIdRef.current = chat.activeId;
  useEffect(() => setUnlinkingIssue(false), [chat.activeId, chat.issueId]);
  const issueUnavailable = chat.session?.id === chat.activeId && chat.session?.issueUnavailable;
  const canManageIssue = !!chat.projectId && !chat.busy && (!chat.activeId || chat.session?.id === chat.activeId) && !chat.session?.shared && !chat.readOnly;
  function manageIssue() {
    setMention(null);
    setIssueContextOpen(true);
  }
  async function unlinkIssue() {
    if (!canManageIssue || unlinkingIssue) return;
    const activeAtStart = activeIdRef.current;
    setUnlinkingIssue(true);
    try {
      const ok = await chat.linkIssue("");
      if (ok && activeIdRef.current === activeAtStart) {
        requestAnimationFrame(() => input.current?.focus({ preventScroll: true }));
      }
    } finally {
      if (activeIdRef.current === activeAtStart) setUnlinkingIssue(false);
    }
  }
  const historyReferences = useMemo(
    () => chat.session?.messages?.flatMap((message) => message.references || []) || [],
    [chat.session?.messages],
  );
  const operationContext = {
    projects: chat.projects,
    projectId: chat.projectId,
    issueId: chat.issueId,
    runId: chat.session?.runId,
    onLinkIssue: chat.linkIssue,
    references: historyReferences,
    // Runs already loaded for this conversation name a run card's LOOP and node.
    runs: conversationRuns,
    repositorySelections,
    onRepositorySelection: (id, ids, projectId) =>
      setRepositorySelections((old) => ({ ...old, [id]: { ids, projectId } })),
  };
  const pinned =
    pins[chat.user?.id] ||
    readJSON(`agentflow.native-chat.pins.${chat.user?.id}`, []);
  const currentProject = chat.projects.find((p) => p.id === chat.projectId);
  const projectName =
    currentProject?.name ||
    (chat.projectId && (displayProjectName(chat.projectId, chat.session?.projectName) || chat.projectId)) ||
    displayCopy("个人对话");
  const protectsKnowledge = chat.session?.knowledgeRestricted ||
    chat.session?.knowledgeRefs?.length || chat.knowledgeRefs?.length;
  const linkViewable = chat.projectId && !chat.session?.runId && !protectsKnowledge;
  const conversationVisibility = chat.projectId
    ? `有项目访问权的用户可查看会话与已发送的附件。${linkViewable ? "其他登录用户持链接可只读查看。" : ""}`
    : "个人对话和已发送的附件仅自己可见。";
  const sessionLoading = !!chat.activeId && chat.session?.id !== chat.activeId;
  const composerLoading = sessionLoading || chat.replyStatePending;
  const hasComposerExecutor = !!chat.executor || chat.local;
  const cliInstalled = isCLIInstallNotice(chat.error);
  const needsExecutor = chat.ready && chat.user && !chat.user.isGuest && !chat.readOnly &&
    !hasComposerExecutor && !composerLoading && (chat.machinesReady || chat.machineError);
  const selectedModel = chat.models.find((m) => m.id === chat.model) || (!chat.local ? chat.modelDetails : null);
  // A model ID typed by hand has no catalog entry; show it without the
  // "<cli>:" prefix it is stored with, like the listed models.
  const typedModel = chat.executor && chat.model?.startsWith(`${chat.executor}:`) ? chat.model.slice(chat.executor.length + 1) : chat.model;
  const modelLabel =
    (hasComposerExecutor && (selectedModel?.name || typedModel)?.replace(/^Claude-/, "").replace(/^GPT-/, "")) || "模型";
  const hasConcreteModel = chat.models.some(({ id, disabled, unavailable }) =>
    !disabled && !unavailable && id && id !== "default" && id !== `${chat.executor}:default`);
  let modelCredentialAction;
  if (chat.executor && chat.user && !chat.user.isGuest) {
    if (chat.executor === "codebuddy") {
      modelCredentialAction = {
        label: chat.user.codeBuddyApiKeyConfigured ? "管理个人 CodeBuddy Key" : "配置个人 CodeBuddy Key",
        hint: chat.sponsored ? "当前可使用平台启用的共享模型。添加个人 Key 可使用个人账号的模型。" : "",
        run: () => openCredentialSettings("codeBuddyApiKey"),
      };
    } else if (!hasConcreteModel) {
      const runnerLogin = chat.modelCredentialSource === "执行机器本机登录";
      modelCredentialAction = {
        label: runnerLogin ? "管理执行机器模型" : "去添加模型",
        hint: runnerLogin ? "本机账号尚未提供具体模型。请检查 CLI 登录与账号模型目录。"
          : chat.canEnterCustomModel ? "凭据尚未提供具体模型。可以输入模型 ID，或在个人配置中添加模型。"
            : "该执行器尚未提供具体模型。请在个人配置检查凭据和模型目录。",
        run: () => runnerLogin ? navigate("runners") : openCredentialSettings(credentialFieldForEngine(chat.executor)),
      };
    }
  }
  // The CLI switch is only for a conversation that has not started. A reply
  // in flight, or one already saved, keeps that CLI; another CLI needs a new chat.
  const lockedExecutorId = chat.session
    ? conversationEngine(chat.session.messages, chat.models, chat.session.executor) ||
      (chat.busy ? chat.executor : "")
    : "";
  const pinnedExecutor = lockedExecutorId
    ? EXECUTORS.find((item) => item.id === lockedExecutorId)
    : undefined;
  const projectOptions = projectPickerOptions(
    chat.projects,
    chat.user,
    chat.session,
    chat.projectId,
  );
  const projectActions = [
    {
      id: "new-project",
      label: "新建或接入项目",
      icon: "plus",
      onSelect: () => setQuickAccessOpen(true),
    },
  ];
  function chooseProject(id) {
    const project = chat.projects.find((p) => p.id === id);
    if (project && !canChatInProject(project, chat.user)) {
      chat.setError(
        uiText(
          `你还不是「${project.name}」的成员，不能在这个项目里对话。请项目 Owner 把你加入项目，或先用「个人对话」。`,
          `You are not a member of “${project.name}” yet. Ask the project owner to add you, or use Personal chat first.`,
        ),
      );
      return;
    }
    void chat.selectProject(id);
  }
  const currentStarter = starterDraft?.key === draftKey && text.startsWith(starterDraft.prompt)
    ? starterDraft : null;
  const isWorkflowDraftRequest = [workflowDraftRequest, displayCopy(workflowDraftRequest)]
    .some((prompt) => text.trimStart().startsWith(prompt));
  const canPrepareWorkflowDraft = Boolean(chat.projectId && chat.user && !chat.user.isGuest &&
    !chat.local && !chat.readOnly && !chat.session?.runId && !chat.session?.shared && !sessionLoading);
  function useStarter(starter) {
    const prompt = displayCopy(starter.prompt);
    const current = (currentStarter ? text.slice(currentStarter.prompt.length) : text).trim();
    setText(current ? `${prompt}\n${current}` : prompt);
    setStarterDraft({ ...starter, prompt, key: draftKey });
    setMention(null);
    requestAnimationFrame(() => {
      const editor = input.current;
      if (!editor) return;
      editor.focus();
      editor.setSelectionRange(editor.value.length, editor.value.length);
      editor.style.height = "auto";
      editor.style.height = `${Math.min(editor.scrollHeight, 220)}px`;
    });
  }
  function handleStarter(starter) {
    if (starter.id === "quick-access") {
      setQuickAccessOpen(true);
      return;
    }
    if (!chat.projectId) {
      setMenu({ type: "project" });
      projectPicker.current?.focus();
      return;
    }
    useStarter(starter);
  }
  function prepareWorkflowDraft({ attachment, workspacePath } = {}) {
    if (!canPrepareWorkflowDraft) return;
    let source = "请使用我指定的会话文件或已确认的流程。如果来源不明确，先请我选择产物或上传文件。";
    if (attachment)
      source = `以本会话已发布的文件 ${JSON.stringify(attachment.name)}（附件 ID ${attachment.id}）为准。`;
    else if (workspacePath)
      source = `请读取本会话当前工作区中我选定的文件，工作区相对路径为 ${JSON.stringify(workspacePath)}。`;
    useStarter({
      prompt: [
        workflowDraftRequest,
        source,
        "保留步骤、人工门禁及交付产物。核对现有项目角色与依赖，缺少信息时先请我确认，不要发布或启动流程。",
      ].join("\n"),
    });
    closeMenu();
  }
  function closeQuickAccess() {
    setQuickAccessOpen(false);
    if (window.parent !== window) return;
    const url = new URL(location.href);
    if (!url.searchParams.has("quickAccess")) return;
    url.searchParams.delete("quickAccess");
    history.replaceState(history.state, "", url);
  }
  // The workbench lifts its toasts over the composer only when the composer
  // sits at the bottom (an open conversation). On the home page the composer
  // is centred and grows downward, so a lifted toast would land on 发送.
  const layout = chat.activeId ? "conversation" : "home";
  useEffect(() => {
    if (window.parent !== window)
      window.parent.postMessage({ type: "agentflow-chat-layout", layout }, location.origin);
  }, [layout]);
  useEffect(() => {
    const wide = sidebarViewport().matchMedia("(min-width:1001px)");
    const apply = () => setSidebarWidth(readSidebarWidth());
    const onStorage = (event) => {
      if (
        !event.key ||
        event.key === sidebarWidthKey ||
        event.key === sidebarLayoutKey
      ) apply();
    };
    apply();
    wide.addEventListener("change", apply);
    window.addEventListener("storage", onStorage);
    return () => {
      wide.removeEventListener("change", apply);
      window.removeEventListener("storage", onStorage);
    };
  }, []);
  useEffect(() => {
    const media = matchMedia("(prefers-color-scheme: dark)");
    const apply = () => {
      document.documentElement.dataset.theme = resolveTheme(
        theme,
        media.matches,
      );
    };
    apply();
    writeThemePreference(localStorage, theme);
    media.addEventListener("change", apply);
    return () => media.removeEventListener("change", apply);
  }, [theme]);
  useEffect(() => {
    // The host shell writes the same key; storage events only reach the other documents.
    const onStorage = (event) => {
      if (!event.key || event.key === THEME_KEY)
        setTheme(readThemePreference(localStorage));
    };
    window.addEventListener("storage", onStorage);
    return () => window.removeEventListener("storage", onStorage);
  }, []);
  useEffect(() => {
    if (!chat.user) return;
    const value = readJSON(draftKey, {});
    setText(value.text || "");
    setQuotes(Array.isArray(value.quotes) ? value.quotes : []);
    setAttachments(value.attachments || []);
    setReferences(value.references || []);
    draftOrigin.current = value.copiedFrom || null;
    draftReady.current = draftKey;
  }, [draftKey, chat.user?.id]);
  useEffect(() => {
    if (!chat.user || draftReady.current !== draftKey) return;
    persistDraft(draftKey, {
      text, attachments, references,
      ...(quotes.length ? { quotes } : {}),
      ...(draftOrigin.current && { copiedFrom: draftOrigin.current }),
    });
  }, [text, quotes, attachments, references, draftKey, chat.user?.id]);
  // A requirement handed over by the workbench ("创建并去对话澄清") opens a
  // new conversation with the requirement already @-mentioned. It waits for
  // the new conversation's draft to load so the draft does not overwrite it.
  useEffect(() => {
    const listener = (event) => {
      if (
        event.source !== window.parent ||
        event.origin !== location.origin
      ) return;
      if (event.data?.type === "agentflow-chat-resume-quick-access") {
        setQuickAccessOpen(true);
        return;
      }
      if (event.data?.type === "agentflow-chat-open-search") {
        setMenu(null);
        setDialog({ type: "search" });
        return;
      }
      if (event.data?.type !== "agentflow-chat-mention-issue") return;
      const issueId = String(event.data.issueId || "");
      const projectId = String(event.data.projectId || "");
      const intent = String(event.data.intent || "");
      if (!issueId || !projectId) return;
      chat.startProjectDraft(projectId);
      setIssueDraft({ issueId, projectId });
      setIssueMention({ issueId, projectId, ...(intent ? { intent } : {}) });
    };
    window.addEventListener("message", listener);
    return () => window.removeEventListener("message", listener);
  }, [chat.startProjectDraft]);
  useEffect(() => {
    if (
      !issueMention ||
      !chat.user ||
      chat.activeId ||
      chat.projectId !== issueMention.projectId ||
      newDraftSlot !== "issue:" + issueMention.issueId ||
      draftReady.current !== draftKey
    ) return;
    let current = true;
    const focusBeforeHandoff = document.activeElement;
    api(`/api/issues/${encodeURIComponent(issueMention.issueId)}`)
      .then((data) => {
        if (!current) return;
        const issue = data.issue || data;
        if ((readJSON(draftKey, {}).references || []).some((r) => r.type === "issue" && r.id === issue.id)) return;
        const ref = {
          type: "issue",
          id: issue.id,
          name: issue.title || issue.id,
          projectId: issue.projectId,
        };
        const value = insertMention("", { start: 0, end: 0 }, ref);
        const initialText = issueMention.intent === "clarify"
          ? `${value.text}${displayCopy("帮我澄清这个需求")}`
          : value.text;
        const initialCaret = initialText.length;
        setText(initialText);
        setReferences([ref]);
        setMention(null);
        const editor = input.current;
        requestAnimationFrame(() => {
          // Preserve the user’s focus if they interacted during the handoff.
          if (draftReady.current !== draftKey || !editor?.isConnected || editor.value !== initialText) return;
          if (document.activeElement !== focusBeforeHandoff) return;
          editor.focus();
          editor.setSelectionRange(initialCaret, initialCaret);
        });
      })
      .catch((e) => current && chat.setError(e.message))
      .finally(() => {
        if (!current) return;
        setIssueMention(null);
        const url = new URL(location.href);
        url.searchParams.delete("mentionIssue");
        url.searchParams.delete("mentionIntent");
        history.replaceState({}, "", url);
      });
    return () => {
      current = false;
    };
  }, [issueMention, chat.user, chat.activeId, chat.projectId, newDraftSlot, draftKey]);
  useEffect(() => {
    let previous = previousArtifacts.current;
    if (previous.id !== chat.activeId) {
      setSelectedArtifact(null);
      setPanel(false);
      setArtifactUnread(0);
      previous = { id: chat.activeId, ids: new Set(), baselined: false };
      previousArtifacts.current = previous;
    }
    if (!chat.activeId || chat.session?.id !== chat.activeId) return;
    // A view=recent tail is still part of restoring the conversation. The
    // full transcript adds the artifacts of earlier turns, which are not new,
    // so the first complete snapshot is the baseline, as for any other open.
    if (chat.session.messagesPartial) return;
    const entries = [...sidebarArtifacts, ...conversationRuns];
    const addedEntries = previous.baselined
      ? entries.filter((entry) => !previous.ids.has(entry.id)) : [];
    const addedArtifacts = previous.baselined
      ? sidebarArtifacts.filter(
          (artifact) => isGeneratedArtifact(artifact) && !previous.ids.has(artifact.id),
        ).length
      : 0;
    previousArtifacts.current = {
      id: chat.activeId,
      ids: new Set(entries.map((entry) => entry.id)),
      baselined: true,
    };
    if (panel) {
      setArtifactUnread(0);
      return;
    }
    if (addedEntries.length)
      setArtifactUnread((count) => count + addedEntries.length);
    // A newly generated artifact reveals the drawer by itself so the user does
    // not have to notice the badge. Restored artifacts (the first snapshot of
    // an existing conversation), conversations without artifacts and layouts
    // where the drawer would cover the answer keep the drawer as it was.
    const revealArtifacts = shouldRevealArtifactPanel({
      addedArtifacts,
      panelOpen: panel,
      viewportWidth: window.innerWidth || document.documentElement.clientWidth,
      sidebarOpen: sidebar,
      sidebarWidth,
    });
    if (revealArtifacts) {
      setArtifactUnread(0);
      setPanelView("artifacts");
      setPanel(true);
    }
  }, [
    chat.activeId,
    chat.session?.id,
    chat.session?.messagesPartial,
    artifactList,
    conversationRuns,
    panel,
    sidebar,
    sidebarWidth,
  ]);
  useEffect(() => {
    if (follow.current && scroll.current)
      scroll.current.scrollTop = scroll.current.scrollHeight;
  }, [
    chat.activeId,
    chat.session?.messages?.length,
    chat.live.answer,
    chat.live.thinking,
    chat.busy,
    runAlertKeys,
  ]);
  useEffect(() => {
    const keyboard = (e) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        setDialog({ type: "search" });
      }
      if (
        (e.ctrlKey || e.metaKey) &&
        e.shiftKey &&
        e.key.toLowerCase() === "o"
      ) {
        e.preventDefault();
        startNewChat();
      }
      if ((e.ctrlKey || e.metaKey) && e.key === "b") {
        e.preventDefault();
        setSidebar((v) => !v);
      }
      if ((e.ctrlKey || e.metaKey) && e.key === ",") {
        e.preventDefault();
        setDialog({ type: "settings" });
      }
      if (e.key === "Escape") {
        setMenu(null);
      }
    };
    window.addEventListener("keydown", keyboard);
    return () => window.removeEventListener("keydown", keyboard);
  }, [chat.newChat]);
  const closeMenu = () => setMenu(null),
    closeDialog = () => {
      setDialog(null);
    };
  function togglePin(id) {
    const updated = pinned.includes(id)
      ? pinned.filter((x) => x !== id)
      : [...pinned, id];
    localStorage.setItem(
      `agentflow.native-chat.pins.${chat.user.id}`,
      JSON.stringify(updated),
    );
    setPins({ ...pins, [chat.user.id]: updated });
    closeMenu();
  }
  function openArtifact(a) {
    setArtifactUnread(0);
    setPanelView("artifacts");
    setPanel(true);
    setSelectedArtifact(a);
  }
  function navigate(view, options = {}) {
    if (window.parent !== window)
      window.parent.postMessage(
        { type: "agentflow-chat-open-view", view, ...options },
        location.origin,
      );
    else location.href = `/${options.projectId ? "?projectId=" + encodeURIComponent(options.projectId) : ""}#/${view}${options.action === "create" ? "/__new__" : ""}`;
    closeDialog();
    closeMenu();
  }
  async function submit() {
    if (!chat.ready || !hasComposerExecutor || uploading || composerLoading || draftReady.current !== draftKey ||
        (!chat.activeId && savingDraftApproval.current)) return;
    follow.current = true;
    const snapshot = draftSnapshot({ text, attachments, references, quotes });
    const outboundText = formatMessageWithQuotes(quotes, text);
    const draftApproval = chat.activeId ? null : { owner: approvalOwner, scope: approvalScope, mode: approval, snapshot };
    const copiedFrom = draftOrigin.current;
    if (draftApproval) savingDraftApproval.current = draftApproval;
    let savedDraftKey, savedApprovalMode;
    const onSessionCreated = draftApproval ? (saved) => {
      savedDraftKey = draftKeyPrefix + saved.id;
      savedApprovalMode = draftApproval.mode;
      saveApproval(sessionApprovalScope(saved), { mode: savedApprovalMode });
    } : undefined;
    const ok = await chat.send({
      text: outboundText,
      attachments,
      references,
      approvalMode: isWorkflowDraftRequest ? "confirm" : approval,
      onSessionCreated,
      isDraftActive: draftApproval ? () => visibleDraft.current.key === draftKey &&
        draftSnapshot(visibleDraft.current) === snapshot : undefined,
    }).finally(() => {
      if (savingDraftApproval.current === draftApproval) savingDraftApproval.current = null;
    });
    const visible = visibleDraft.current;
    if (ok) {
      const clearedDraft = clearDraftIfUnchanged(draftKey, snapshot);
      if (clearedDraft && savedDraftKey) clearDraftApproval(draftApproval.scope, savedApprovalMode);
      if (copiedFrom?.snapshot === snapshot && /^(new|issue):/.test(copiedFrom.slot)) {
        const originKey = draftKeyPrefix + copiedFrom.slot;
        if (clearDraftIfUnchanged(originKey, snapshot)) {
          if (copiedFrom.approvalScope) clearDraftApproval(copiedFrom.approvalScope, copiedFrom.mode);
        }
      }
      if (!clearedDraft && copiedFrom) {
        // A newer draft can share this slot. Retire the consumed copy's
        // linkage while keeping the newer draft itself.
        const origin = JSON.stringify(copiedFrom);
        if (visible.key === draftKey && JSON.stringify(draftOrigin.current) === origin)
          draftOrigin.current = null;
        const stored = readJSON(draftKey, null);
        if (stored && JSON.stringify(stored.copiedFrom) === origin) {
          const { text, attachments, references, quotes: storedQuotes } = stored;
          persistDraft(draftKey, {
            text,
            attachments,
            references,
            ...(storedQuotes?.length ? { quotes: storedQuotes } : {}),
          });
        }
      }
    } else if (visible.key === savedDraftKey && draftReady.current === savedDraftKey &&
        !visible.text && !visible.quotes?.length && !visible.attachments.length && !visible.references.length) {
      // The session was saved but the first message was rejected. Keep its
      // content in the visible conversation so the user can retry.
      draftOrigin.current = {
        slot: newDraftSlot,
        approvalScope: draftApproval.scope,
        mode: savedApprovalMode,
        snapshot,
      };
      setText(text);
      setAttachments(attachments);
      setReferences(references);
    }
  }
  function editQueued(item) {
    chat.removeQueued(item.id);
    setText((current) =>
      current.trim() ? `${item.text}\n${current}` : item.text,
    );
    setAttachments((old) => [...(item.attachments || []), ...old]);
    setReferences((old) => [
      ...(item.references || []).filter(
        (ref) => !old.some((o) => o.type === ref.type && o.id === ref.id),
      ),
      ...old,
    ]);
    input.current?.focus();
  }
  function composerPreviewURL(a) {
    return (
      previews.uploaded.get(a.id) ||
      attachmentURL(a, chat.session?.id || chat.activeId || "")
    );
  }
  function releaseUploadedPreview(id) {
    const url = previews.uploaded.get(id);
    if (!url) return;
    URL.revokeObjectURL(url);
    previews.uploaded.delete(id);
  }
  function removeAttachment(a) {
    releaseUploadedPreview(a.id);
    setAttachments((old) => old.filter((x) => x.id !== a.id));
  }
  async function upload(files) {
    if (!files.length) return;
    const completed = files.filter(file => !incompleteDownload.test(file.name.trim()));
    if (completed.length !== files.length)
      chat.setError(uiText("有文件尚未下载完成。请等待下载结束后再上传。", "Some files are still downloading. Wait for downloads to finish before uploading."));
    if (!completed.length) return;
    if (completed.length + attachments.length > maxMessageAttachments) {
      chat.setError(uiText("每轮最多上传 8 个文件。", "You can upload up to 8 files per turn."));
      return;
    }
    const origin = visibleDraft.current.key;
    setUploading(true);
    const results = [];
    try {
      for (const file of completed) {
        if (file.size > 10 * 1024 * 1024) throw Error(uiText("单个附件不能超过 10 MB", "Attachments must be 10 MB or smaller"));
        // Show the picture as soon as it is pasted or dropped. A filename
        // chip alone leaves people unable to tell which screenshot is queued.
        const previewURL =
          file.type?.startsWith("image/") && !chat.local
            ? URL.createObjectURL(file)
            : "";
        const slot = previewURL
          ? {
              id: localId("pending"),
              name: file.name || uiText("粘贴的图片", "Pasted image"),
              mimeType: file.type,
              size: file.size,
              previewURL,
            }
          : null;
        if (slot) {
          previews.pending.add(previewURL);
          setPendingAttachments((old) => [...old, slot]);
        }
        try {
          if (chat.local) {
            const localDataUrl = await new Promise((resolve, reject) => {
              const reader = new FileReader();
              reader.onload = () => resolve(reader.result);
              reader.onerror = () =>
                reject(Error(uiText("文件读取失败，请重新选择。", "Failed to read file. Please choose it again.")));
              reader.readAsDataURL(file);
            });
            results.push({
              id: localId("local-attachment"),
              name: file.name,
              mimeType: file.type || "application/octet-stream",
              size: file.size,
              localDataUrl,
            });
            continue;
          }
          const body = new FormData();
          body.append("file", file);
          body.append("projectId", chat.projectId);
          const uploaded = await api("/api/assistant/attachments", {
            method: "POST",
            body,
          });
          if (previewURL) {
            // A disposed view already revoked its pending URLs.
            if (!previews.pending.delete(previewURL)) return;
            // Keep a full turn of recent screenshots through optimistic sends
            // and transcript refreshes, without persisting browser-local URLs.
            if (previews.uploaded.size >= maxMessageAttachments)
              releaseUploadedPreview(previews.uploaded.keys().next().value);
            previews.uploaded.set(uploaded.id, previewURL);
          }
          results.push(uploaded);
        } catch (err) {
          if (previews.pending.delete(previewURL)) URL.revokeObjectURL(previewURL);
          throw err;
        } finally {
          if (slot)
            setPendingAttachments((old) =>
              old.filter((x) => x.id !== slot.id),
            );
        }
      }
    } catch (e) {
      chat.setError(e.message);
    } finally {
      if (results.length && visibleDraft.current.key === origin)
        setAttachments((old) => [...old, ...results]);
      setUploading(false);
    }
  }
  // addElementReference takes an element picked in the native preview: it
  // rides along as a reference chip, without a token in the text.
  function addElementReference(ref) {
    if (references.length >= 12) {
      chat.setError(uiText("每轮最多引用 12 个对象。", "You can reference up to 12 items per turn."));
      return;
    }
    setReferences((old) => [...old, ref]);
    requestAnimationFrame(() => input.current?.focus());
  }
  function addSelectionQuote(rawQuote) {
    const normalized = normalizeSelectionQuote(rawQuote);
    if (!normalized) return;
    if (quotes.includes(normalized)) {
      requestAnimationFrame(() => input.current?.focus());
      return;
    }
    if (quotes.length >= MAX_QUOTES) {
      chat.setError(
        uiText(
          `每轮最多添加 ${MAX_QUOTES} 段引用文本。`,
          `You can quote up to ${MAX_QUOTES} snippets per turn.`,
        ),
      );
      return;
    }
    setQuotes((old) => (old.includes(normalized) || old.length >= MAX_QUOTES ? old : [...old, normalized]));
    requestAnimationFrame(() => input.current?.focus());
  }
  const [sidebarTab, setSidebarTab] = useState("personal");
  const [scheduledGroupMode, setScheduledGroupMode] = useState("task");
  const [collapsedTasks, setCollapsedTasks] = useState({});
  const [expandedTasks, setExpandedTasks] = useState({});
  const [scheduleJobs, setScheduleJobs] = useState([]);
  const enabledPromptJobs = scheduleJobs.filter((job) => job.skipDispatch && job.enabled).length;
  const [runningScheduleId, setRunningScheduleId] = useState("");

  const activeSessionSummary = useMemo(
    () =>
      chat.session ||
      (chat.sessions || []).find((item) => item.id === chat.activeId) ||
      null,
    [chat.session, chat.sessions, chat.activeId],
  );
  const isViewingScheduled = Boolean(
    chat.activeId && scheduledSession(activeSessionSummary),
  );
  const activeScheduleJob = useMemo(() => {
    const taskId = String(activeSessionSummary?.taskId || "").trim();
    if (!taskId) return null;
    return scheduleJobs.find((job) => job.id === taskId) || null;
  }, [activeSessionSummary?.taskId, scheduleJobs]);
  const scheduleMinutes = Math.max(1, Math.round((activeScheduleJob?.intervalSec || 3600) / 60));

  useEffect(() => {
    if (!chat.activeId) return;
    if (scheduledSession(activeSessionSummary)) {
      setSidebarTab("scheduled");
    } else if (activeSessionSummary) {
      setSidebarTab((current) => (current === "scheduled" ? "personal" : current));
    }
  }, [chat.activeId, activeSessionSummary?.source, activeSessionSummary?.title]);

  const loadScheduleJobs = useCallback(() => {
    if (!chat.ready || chat.local) return;
    let alive = true;
    api("/api/schedule-jobs")
      .then((list) => {
        if (alive && Array.isArray(list)) setScheduleJobs(list);
      })
      .catch(() => {});
    return () => {
      alive = false;
    };
  }, [chat.ready, chat.local]);

  useEffect(() => {
    if (!chat.ready || chat.local) return;
    if (sidebarTab !== "scheduled" && !isViewingScheduled) return;
    return loadScheduleJobs();
  }, [chat.ready, chat.local, sidebarTab, isViewingScheduled, loadScheduleJobs]);

  async function runScheduledJobNow(jobId) {
    if (!jobId || runningScheduleId) return;
    setRunningScheduleId(jobId);
    try {
      const saved = await write(`/api/schedule-jobs/${encodeURIComponent(jobId)}/run`, {});
      if (saved?.id) {
        setScheduleJobs((list) =>
          list.some((item) => item.id === saved.id)
            ? list.map((item) => (item.id === saved.id ? saved : item))
            : [saved, ...list],
        );
      }
      await chat.refresh?.();
      if (saved?.lastSessionId) {
        setSidebarTab("scheduled");
        chat.open(saved.lastSessionId);
      }
    } catch (err) {
      chat.setError(err?.message || uiText("立即执行定时任务失败", "Failed to run scheduled task now"));
    } finally {
      setRunningScheduleId("");
    }
  }

  const sidebarTabBadges = useMemo(
    () =>
      summarizeSidebarTabBadges(chat.sessions, {
        activeId: chat.activeId,
        archived,
        mineOnly,
        currentUserId: chat.user?.id,
        readReplies,
        activeGeneration: chat.generation,
        activeBusy: chat.busy,
      }),
    [
      chat.sessions,
      chat.activeId,
      archived,
      mineOnly,
      chat.user?.id,
      readReplies,
      chat.generation,
      chat.busy,
    ],
  );
  const sidebarSections = splitSidebarSections(chat.sessions, chat.projects, {
    archived,
    mineOnly,
    currentUserId: chat.user?.id,
    pinned,
    activeId: chat.activeId,
    hideIdleRuns: true,
    bucket: sidebarTab === "scheduled" ? "scheduled" : "personal",
  });
  const scheduledTaskGroups = useMemo(
    () =>
      sidebarTab === "scheduled" && scheduledGroupMode === "task"
        ? groupScheduledSessionsByTask(chat.sessions, chat.projects, {
            jobs: scheduleJobs,
            archived,
            mineOnly,
            currentUserId: chat.user?.id,
            pinned,
            activeId: chat.activeId,
            readReplies,
            activeGeneration: chat.generation,
            activeBusy: chat.busy,
          })
        : [],
    [
      sidebarTab,
      scheduledGroupMode,
      chat.sessions,
      chat.projects,
      scheduleJobs,
      archived,
      mineOnly,
      chat.user?.id,
      pinned,
      chat.activeId,
      readReplies,
      chat.generation,
      chat.busy,
    ],
  );
  const searchOpen = dialog?.type === "search";
  const searchTerm = searchQuery.trim();
  const searchUser = chat.user?.isGuest ? null : chat.user?.id;
  const canSearchMessages = Boolean(searchUser) && [...searchTerm].length >= 2;
  useEffect(() => {
    setSearchQuery("");
    setTranscriptSearch(null);
  }, [searchUser]);
  useEffect(() => {
    if (!searchOpen || !canSearchMessages) return;
    const request = new AbortController();
    const timer = setTimeout(async () => {
      try {
        const items = await api(`/api/assistant/sessions?${new URLSearchParams({ messageQuery: searchTerm })}`, { signal: request.signal });
        if (!Array.isArray(items)) throw new Error("Invalid conversation search response");
        if (!request.signal.aborted) setTranscriptSearch({ searchTerm, searchUser, items, failed: false });
      } catch {
        if (!request.signal.aborted) setTranscriptSearch({ searchTerm, searchUser, items: [], failed: true });
      }
    }, 250);
    return () => {
      clearTimeout(timer);
      request.abort();
    };
  }, [searchOpen, canSearchMessages, searchUser, searchTerm]);
  const transcriptResult = transcriptSearch?.searchTerm === searchTerm && transcriptSearch.searchUser === searchUser
    ? transcriptSearch : null;
  const searchSessions = new Map(searchOpen ? chat.sessions.map((session) => [session.id, session]) : []);
  const messageMatches = new Set();
  if (searchOpen && searchTerm) {
    for (const session of transcriptResult?.items || []) {
      messageMatches.add(session.id);
      if (!searchSessions.has(session.id)) searchSessions.set(session.id, session);
    }
    const needle = searchTerm.toLocaleLowerCase();
    for (const session of searchSessions.values()) {
      if (session.messages?.some((message) => ["user", "assistant"].includes(message.role) && (parseReply(message).message || "").toLocaleLowerCase().includes(needle))) {
        messageMatches.add(session.id);
      }
    }
  }
  const searchGroups = searchOpen ? groupSessionHistory([...searchSessions.values()], chat.projects, {
    query: searchTerm,
    pinned,
    messageMatches,
  }) : [];
  useEffect(() => {
    // A search result or project switch should reveal the selected conversation.
    setCollapsedProjects((previous) => ({
      ...previous,
      [chat.projectId]: false,
    }));
  }, [chat.activeId, chat.projectId]);
  const messages = chat.session?.messages || [];
  // Stored index of messages[0]; artifacts name messages by that index.
  const messageBase = messageOffset(chat.session);
  const conversationStarted = Boolean(
    chat.activeId && chat.session?.id === chat.activeId &&
    (messages.length || chat.busy || sidebarArtifacts.length || conversationRuns.length),
  );
  const artifactPanelVisible = panel && conversationStarted;
  useEffect(() => {
    if (conversationStarted)
      setMenu((current) => (current?.type === "host" || current?.type === "project" ? null : current));
  }, [conversationStarted]);
  const sidebarPresence = usePanelPresence(sidebar);
  const artifactPresence = usePanelPresence(artifactPanelVisible);
  const previousSidebar = useRef(sidebar);
  useEffect(() => {
    if (previousSidebar.current && !sidebar) {
      const navigation = document.getElementById("conversation-navigation");
      if (navigation?.contains(document.activeElement) || document.activeElement === document.body)
        document.querySelector(".sidebar-toggle")?.focus({ preventScroll: true });
      setMenu(null);
      setSessionContext(null);
    }
    previousSidebar.current = sidebar;
  }, [sidebar]);
  function cancelSessionPress() {
    if (sessionPress.current) window.clearTimeout(sessionPress.current.timer);
    sessionPress.current = null;
  }
  useEffect(() => cancelSessionPress, []);
  function openSessionContext(event, session, keyboard = false) {
    event.preventDefault();
    event.stopPropagation();
    cancelSessionPress();
    if (["touch", "pen"].includes(event.nativeEvent?.pointerType))
      sessionClickSuppressed.current = { id: session.id, until: Date.now() + 1200 };
    const anchor = event.currentTarget.matches("button")
      ? event.currentTarget
      : event.currentTarget.querySelector(".session-link");
    const bounds = anchor.getBoundingClientRect();
    setMenu(null);
    setSessionContext({
      id: session.id,
      key: `${session.id}:${performance.now()}`,
      anchor,
      x: keyboard ? bounds.left + 16 : event.clientX,
      y: keyboard ? bounds.bottom + 4 : event.clientY,
    });
  }
  function startSessionPress(event, session) {
    if (!["touch", "pen"].includes(event.pointerType)) return;
    cancelSessionPress();
    const anchor = event.currentTarget;
    const x = event.clientX;
    const y = event.clientY;
    sessionPress.current = {
      x, y,
      timer: window.setTimeout(() => {
        sessionClickSuppressed.current = { id: session.id, until: Date.now() + 1200 };
        setMenu(null);
        setSessionContext({ id: session.id, key: `${session.id}:${performance.now()}`, anchor, x, y });
        sessionPress.current = null;
      }, 550),
    };
  }
  const renderSession = (s, options = {}) => {
    const status = sidebarReplyStatus(
      sessionReplyStatus(s, s.id === chat.activeId ? {
        generation: chat.generation,
        busy: chat.busy,
        approvalCount: approvals.count,
      } : undefined),
      unreadReply(s, { activeId: chat.activeId, read: readReplies }),
    );
    const runState = runSessionState(s);
    return (
    <div
      key={s.id}
      className={`session-row ${s.id === chat.activeId ? "active" : ""}`}
      onContextMenu={(event) => openSessionContext(event, s)}
    >
      <button
        type="button"
        className="session-link"
        data-i18n-skip-attrs="title"
        title={sessionTooltip(
          {
            ...s,
            displayTitle: sessionName(s) || displayCopy("新对话"),
            runStatusLabel: displayCopy(s.runStatusLabel),
          },
          {
            projectName: s.projectId ? options.projectName : displayCopy(options.projectName),
            replyLabel: displayCopy(status.label),
          },
        )}
        aria-haspopup="menu"
        aria-expanded={sessionContext?.id === s.id}
        aria-controls={sessionContext?.id === s.id ? "session-context-menu" : undefined}
        onKeyDown={(event) => {
          if (event.key === "ContextMenu" || (event.shiftKey && event.key === "F10"))
            openSessionContext(event, s, true);
        }}
        onPointerDown={(event) => startSessionPress(event, s)}
        onPointerMove={(event) => {
          const press = sessionPress.current;
          if (press && Math.hypot(event.clientX - press.x, event.clientY - press.y) > 10)
            cancelSessionPress();
        }}
        onPointerUp={cancelSessionPress}
        onPointerCancel={cancelSessionPress}
        onPointerLeave={cancelSessionPress}
        onClick={(event) => {
          const suppressed = sessionClickSuppressed.current;
          if (suppressed?.id === s.id && Date.now() < suppressed.until) {
            event.preventDefault();
            return;
          }
          setSessionContext(null);
          chat.open(s.id);
          if (innerWidth < 850) setSidebar(false);
        }}
      >
        <span
          key={options.label || sessionName(s) ? "named" : "default"}
          data-i18n-skip={options.label || sessionName(s) ? "" : undefined}
        >
          {options.label || sessionName(s) || "新对话"}
        </span>
        {!options.hideScheduledTag && scheduledSession(s) ? (
          <span className="session-project-tag session-source-tag" title="定时任务产生的会话">
            定时
          </span>
        ) : null}
        {options.projectName ? (
          <span className="session-project-tag" data-i18n-skip={s.projectId ? "" : undefined}>
            {options.projectName}
          </span>
        ) : null}
        {runState ? (
          <span
            className="session-run"
            data-run-state={runState.state}
            title={uiText(`运行状态：${runState.label}`, `Run status: ${displayCopy(runState.label)}`)}
          >
            {runState.label}
          </span>
        ) : null}
        <Participants session={s} users={chat.users} compact />
        {pinned.includes(s.id) ? (
          <HarnessIcon name="pin" size={12} className="pin-mark" />
        ) : null}
        {status.icon || status.dot ? (
          <span className="session-status" data-session-status={status.state} role="img" aria-label={status.label} title={status.label}>
            {status.icon ? (
              <HarnessIcon name={status.icon} size={15} motion={status.busy ? "busy" : "idle"} />
            ) : (
              <span className="session-unread-dot" aria-hidden="true" />
            )}
          </span>
        ) : null}
      </button>
      {sessionContext?.id === s.id ? (
        <SessionContextMenu
          key={sessionContext.key}
          x={sessionContext.x}
          y={sessionContext.y}
          anchor={sessionContext.anchor}
          activeSessionId={chat.activeId}
          onClose={() => setSessionContext((current) => current?.key === sessionContext.key ? null : current)}
        >
          <button role="menuitem" onClick={() => togglePin(s.id)}>
            <HarnessIcon name="pin" size={15} />
            {pinned.includes(s.id) ? "取消置顶" : "置顶"}
          </button>
          {!s.shared && !s.readOnly ? (
            <button
              role="menuitem"
              onClick={() => {
                setDialog({ type: "rename", session: s });
                closeMenu();
              }}
            >
              <HarnessIcon name="edit" size={15} />
              重命名
            </button>
          ) : null}
          {!s.shared ? (
            <>
              <button
                role="menuitem"
                onClick={() => {
                  void chat.archive(s.id, !archived);
                  closeMenu();
                }}
              >
                <HarnessIcon name="history" size={15} />
                {archived ? "恢复会话" : "归档"}
              </button>
              <button
                role="menuitem"
                className="danger"
                onClick={() => {
                  setDialog({ type: "delete", session: s });
                  closeMenu();
                }}
              >
                <HarnessIcon name="trash" size={15} />
                删除
              </button>
            </>
          ) : null}
        </SessionContextMenu>
      ) : null}
    </div>
    );
  };
  return (
    <AgentBrowserLinks.Provider
      value={conversationStarted && workspaceRunId ? openAgentBrowser : null}
    >
    <div
      className={[
        "chat-shell",
        !chat.activeId && "home-shell",
        !sidebar && "sidebar-hidden",
        sidebarPresence.mounted && "sidebar-mounted",
        sidebarPresence.animating && "sidebar-transitioning",
        sidebarPresence.phase === "entering" && "sidebar-entering",
        sidebarPresence.phase === "closing" && "sidebar-closing",
        artifactPresence.mounted && "with-panel",
        artifactPresence.animating && "artifact-transitioning",
        artifactPresence.phase === "entering" && "artifact-entering",
        artifactPresence.phase === "closing" && "artifact-closing",
      ].filter(Boolean).join(" ")}
      style={{ "--sidebar-width": `${sidebarWidth}px` }}
    >
      <header className="brand">
        <button
          className="brand-home"
          onClick={startNewChat}
          aria-label="LoopForge 首页"
          inert={!sidebar}
          aria-hidden={!sidebar || undefined}
        >
          <span className="brand-icon">
            <HarnessIcon name="workflow" size={20} />
          </span>
          <strong>LoopForge</strong>
        </button>
        <IconButton
          className="sidebar-toggle"
          data-hover-ink-control=""
          label={sidebar ? "隐藏会话侧边栏" : "显示会话侧边栏"}
          aria-expanded={sidebar}
          aria-controls="conversation-navigation"
          onClick={() => setSidebar(!sidebar)}
        >
          <HarnessIcon name="panel-left" size={16} />
        </IconButton>
      </header>
      <header className="conversation-header">
        <div className="conversation-title">
          {chat.session ? (
            <>
              <ConversationStatusIcon
                status={sessionReplyStatus(chat.session, {
                  generation: chat.generation,
                  busy: chat.busy,
                  approvalCount: approvals.count,
                })}
              />
              {waitingApproval ? (
                <span className="conversation-status-chip" title="等待你批准外部写入">
                  待审批
                </span>
              ) : null}
              <button
                key={sessionName(chat.session) ? "named" : "default"}
                disabled={!canRenameSession}
                data-i18n-skip={sessionName(chat.session) ? "" : undefined}
                title={sessionTitle}
                aria-label={sessionTitle}
                className={titleReveal ? "title-typing" : undefined}
                style={
                  titleReveal
                    ? {
                        "--title-step": `${titleReveal.step}ms`,
                        "--title-fade": `${titleReveal.fade}ms`,
                      }
                    : undefined
                }
                onClick={() =>
                  setDialog({
                    type: "rename",
                    session: chat.session,
                  })
                }
              >
                {titleReveal
                  ? titleReveal.chars.map((char, i) => (
                      <span
                        key={`${chat.session.id}-${i}`}
                        className="title-ch"
                        aria-hidden="true"
                        style={{ "--i": i }}
                      >
                        {char}
                      </span>
                    ))
                  : sessionTitle}
              </button>
              {canRenameSession ? (
                <IconButton
                  label="重命名会话"
                  onClick={() =>
                    setDialog({
                      type: "rename",
                      session: chat.session,
                    })
                  }
                >
                  <HarnessIcon name="edit" size={13} />
                </IconButton>
              ) : null}
              {pinnedExecutor ? (
                <span
                  className="conversation-engine"
                  title={uiText(
                    `本对话使用 ${pinnedExecutor.label}，对话开始后不能切换 CLI；换 CLI 请新建对话`,
                    `This conversation uses ${pinnedExecutor.label}. Start a new conversation to switch CLIs.`,
                  )}
                >
                  <ModelProviderIcon
                    brand={engineBrand(pinnedExecutor.id)}
                    size={12}
                  />
                  {pinnedExecutor.label}
                </span>
              ) : null}
              {!chat.local ? <span className="conversation-visibility" role="note" title={conversationVisibility}>
                <HarnessIcon name={chat.projectId ? "users" : "lock"} size={12} aria-hidden="true" />
                {chat.projectId ? "项目可见" : "仅自己可见"}
                <span className="sr-only">{conversationVisibility}</span>
              </span> : null}
              {chat.local ? <span className="preview-badge">示例</span> : null}
            </>
          ) : null}
        </div>
        <div className="header-actions">
          {chat.session ? (
            <>
              {conversationStarted ? <ExecutionMachinePicker chat={chat} onManage={() => navigate("runners")} /> : null}
              {projectName ? (
                <div className="menu-anchor conversation-project-anchor">
                  {/* The conversation's project; picking another one opens a
                      new chat there (a personal chat is bound in place). */}
                  <button
                    ref={headerProjectPicker}
                    type="button"
                    className="conversation-project"
                    title={uiText(`当前项目：${projectName}，点击切换项目`, `Project: ${projectName} — click to switch`)}
                    aria-label={uiText(`当前项目：${projectName}，切换项目`, `Project: ${projectName}, switch project`)}
                    aria-haspopup="listbox"
                    aria-expanded={menu?.type === "header-project"}
                    onClick={() =>
                      setMenu(
                        menu?.type === "header-project"
                          ? null
                          : { type: "header-project" },
                      )
                    }
                  >
                    <HarnessIcon name="folder" size={12} interactive={false} />
                    <span data-i18n-skip={chat.projectId ? "" : undefined}>{projectName}</span>
                    <HarnessIcon name="chevron-down" size={11} interactive={false} />
                  </button>
                  <SelectMenu
                    open={menu?.type === "header-project"}
                    label="切换项目"
                    value={chat.projectId}
                    options={projectOptions}
                    onSelect={chooseProject}
                    onClose={closeMenu}
                    anchorRef={headerProjectPicker}
                    searchable
                    emptyText="没有匹配的项目"
                    actions={projectActions}
                  />
                </div>
              ) : null}
              {!chat.local && !chat.readOnly && chat.projectId && !chat.sandboxLocked ? <button className="context-pill knowledge-picker" type="button" title="关联我的知识库：会话回答时只读检索所选个人知识库连接器" aria-label="关联我的知识库" onClick={()=>window.editKnowledgeRefs(chat.projectId,chat.knowledgeRefs,chat.saveKnowledgeRefs)}><HarnessIcon name="layers" size={13} interactive={false} /><span>知识库{chat.knowledgeRefs?.length ? " · "+chat.knowledgeRefs.length : ""}</span><HarnessIcon name="chevron-down" size={12} interactive={false} /></button> : null}
              {showEnvironmentPicker ? <SandboxPicker chat={chat} onCreate={() => navigate("sandboxes", { action: "create", projectId: chat.projectId })} /> : null}
              <Participants session={chat.session} users={chat.users} />
            </>
          ) : null}
          {conversationStarted && workspaceRunId ? (
            <button
              type="button"
              className={`panel-toggle changes-toggle ${panel && panelView === "changes" ? "active" : ""}`}
              title={uiText("查看本次会话的代码改动", "View code changes in this conversation")}
              aria-label={`查看改动，共 ${workspaceChanges.files.length} 个文件`}
              aria-expanded={panel && panelView === "changes"}
              aria-controls="conversation-artifacts"
              onClick={() => {
                if (panel && panelView === "changes") {
                  setPanel(false);
                  return;
                }
                setPanelView("changes");
                setPanel(true);
              }}
            >
              <HarnessIcon name="edit" size={15} />
              <span className="changes-toggle-label">改动</span>
              {workspaceChanges.files.length ? (
                <span className="changes-toggle-count">
                  {workspaceChanges.files.length > 99
                    ? "99+"
                    : workspaceChanges.files.length}
                </span>
              ) : null}
            </button>
          ) : null}
          {conversationStarted ? <button
            type="button"
            className={`panel-toggle ${panel ? "active" : ""}`}
            data-hover-ink-control=""
            aria-label="查看会话产物"
            aria-expanded={panel}
            aria-controls="conversation-artifacts"
            aria-describedby={!panel && artifactUnread ? "artifact-unread-description" : undefined}
            title="查看会话产物"
            onClick={() => {
              setArtifactUnread(0);
              if (panel && panelView === "artifacts") {
                setPanel(false);
                return;
              }
              setPanelView("artifacts");
              setPanel(true);
            }}
          >
            <span className="artifact-toggle-glyph">
              <HarnessIcon name="chat-artifacts" size={16} />
              {!panel && artifactUnread ? (
                <span className="artifact-unread-badge" aria-hidden="true">
                  {artifactUnread > 99 ? "99+" : artifactUnread}
                </span>
              ) : null}
            </span>
            {!panel && artifactUnread ? (
              <span className="sr-only" id="artifact-unread-description">
                {uiText(`${artifactUnread} 个新产物`, `${artifactUnread} new ${artifactUnread === 1 ? "artifact" : "artifacts"}`)}
              </span>
            ) : null}
          </button> : null}
        </div>
      </header>
      {sidebarPresence.mounted ? (
        <aside
          id="conversation-navigation"
          className="conversation-sidebar"
          aria-label="会话导航"
          inert={!sidebar}
          aria-hidden={!sidebar || undefined}
        >
          <div className="sidebar-create-row">
            <button className="new-chat-button" onClick={startNewChat} title="新对话 · Ctrl/⌘ ⇧ O">
              <HarnessIcon name="edit" size={17} />
              <span>新对话</span>
            </button>
            <IconButton
              label="搜索会话"
              onClick={() => setDialog({ type: "search" })}
            >
              <HarnessIcon name="search" size={16} />
            </IconButton>
            <div className="menu-anchor">
              <IconButton
                label="筛选会话"
                aria-haspopup="menu"
                aria-expanded={menu?.type === "filter"}
                onClick={() =>
                  setMenu(menu?.type === "filter" ? null : { type: "filter" })
                }
              >
                <HarnessIcon name="filter" size={14} />
              </IconButton>
              {menu?.type === "filter" ? (
                <Menu label="筛选会话" className="sidebar-filter-menu" onClose={closeMenu}>
                  <button
                    role="menuitemradio"
                    aria-checked={!archived && !mineOnly}
                    onClick={() => {
                      setArchived(false);
                      setMineOnly(false);
                      closeMenu();
                    }}
                  >
                    最近的会话
                    {!archived && !mineOnly ? <HarnessIcon name="check" size={14} /> : null}
                  </button>
                  <button
                    role="menuitemradio"
                    aria-checked={archived}
                    onClick={() => {
                      setArchived(true);
                      setMineOnly(false);
                      closeMenu();
                    }}
                  >
                    已归档
                    {archived ? <HarnessIcon name="check" size={14} /> : null}
                  </button>
                  <button
                    role="menuitemradio"
                    aria-checked={mineOnly}
                    onClick={() => {
                      setArchived(false);
                      setMineOnly(true);
                      closeMenu();
                    }}
                  >
                    仅我参与的对话
                    {mineOnly ? <HarnessIcon name="check" size={14} /> : null}
                  </button>
                </Menu>
              ) : null}
            </div>
          </div>
          <SlidingTabs
            className="sidebar-bucket-tabs"
            aria-label={uiText("会话来源分栏", "Conversation source tabs")}
          >
            <button
              type="button"
              role="tab"
              aria-selected={sidebarTab === "personal"}
              className={`sidebar-bucket-tab ${sidebarTab === "personal" ? "active" : ""}`}
              onClick={() => setSidebarTab("personal")}
            >
              <span>个人</span>
              {sidebarTab !== "personal" && sidebarTabBadges.personal.unread > 0 ? (
                <span
                  className="sidebar-tab-dot"
                  data-tone="unread"
                  title={unreadLabel(sidebarTabBadges.personal.unread)}
                  aria-label={unreadLabel(sidebarTabBadges.personal.unread)}
                />
              ) : null}
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={sidebarTab === "scheduled"}
              className={`sidebar-bucket-tab ${sidebarTab === "scheduled" ? "active" : ""}`}
              onClick={() => setSidebarTab("scheduled")}
            >
              <span>定时任务</span>
              {sidebarTabBadges.scheduled.running > 0 ? (
                <span
                  className="sidebar-tab-dot"
                  data-tone="running"
                  title={uiText(`${sidebarTabBadges.scheduled.running} 个运行中`, `${sidebarTabBadges.scheduled.running} running`)}
                  aria-label={uiText(`${sidebarTabBadges.scheduled.running} 个运行中`, `${sidebarTabBadges.scheduled.running} running`)}
                />
              ) : sidebarTabBadges.scheduled.failed > 0 ? (
                <span
                  className="sidebar-tab-dot"
                  data-tone="failed"
                  title={uiText(`${sidebarTabBadges.scheduled.failed} 个失败`, `${sidebarTabBadges.scheduled.failed} failed`)}
                  aria-label={uiText(`${sidebarTabBadges.scheduled.failed} 个失败`, `${sidebarTabBadges.scheduled.failed} failed`)}
                />
              ) : sidebarTab !== "scheduled" && sidebarTabBadges.scheduled.unread > 0 ? (
                <span
                  className="sidebar-tab-dot"
                  data-tone="unread"
                  title={unreadLabel(sidebarTabBadges.scheduled.unread)}
                  aria-label={unreadLabel(sidebarTabBadges.scheduled.unread)}
                />
              ) : null}
            </button>
          </SlidingTabs>
          <div className="session-list">
            {sidebarTab === "scheduled" ? (
              <>
                <div className="sidebar-subbar">
                  <div className="sidebar-mode-pills" role="group" aria-label="定时会话视图">
                    <button
                      type="button"
                      className={scheduledGroupMode === "task" ? "active" : ""}
                      onClick={() => setScheduledGroupMode("task")}
                    >
                      按任务
                    </button>
                    <button
                      type="button"
                      className={scheduledGroupMode === "timeline" ? "active" : ""}
                      onClick={() => setScheduledGroupMode("timeline")}
                    >
                      按项目
                    </button>
                  </div>
                  <button
                    type="button"
                    className="sidebar-subbar-action"
                    onClick={() =>
                      navigate("aiSchedules", {
                        projectId: chat.projectId,
                        action: "create",
                      })
                    }
                  >
                    + 新建
                  </button>
                </div>
                {scheduledGroupMode === "task" ? (
                  scheduledTaskGroups.length ? (
                    scheduledTaskGroups.map((group) => {
                      const stored = collapsedTasks[group.key];
                      const expanded =
                        stored === undefined
                          ? group.sessions.some((item) => item.id === chat.activeId) ||
                            group.running ||
                            scheduledTaskGroups.indexOf(group) < 3
                          : !stored;
                      const showAll = !!expandedTasks[group.key];
                      const rows = showAll
                        ? group.sessions
                        : previewSessions(
                            group.sessions,
                            SCHEDULED_TASK_PREVIEW_LIMIT,
                            chat.activeId,
                          );
                      const hidden = group.sessions.length - rows.length;
                      return (
                        <section
                          key={group.key}
                          className="sidebar-project-section"
                          aria-label={uiText(`定时任务 ${group.title} 的会话`, `Conversations for scheduled task ${group.title}`)}
                        >
                          <div className="sidebar-task-head">
                            <button
                              type="button"
                              className="sidebar-task-toggle"
                              aria-expanded={expanded}
                              onClick={() =>
                                setCollapsedTasks((prev) => ({
                                  ...prev,
                                  [group.key]: expanded,
                                }))
                              }
                            >
                              <HarnessIcon
                                name={expanded ? "chevron-down" : "chevron-right"}
                                size={12}
                              />
                              <span data-i18n-skip="" title={`${group.title} · ${group.projectName}`}>
                                {group.title}
                              </span>
                              {group.fixedSession ? (
                                <span className="session-project-tag">同会话</span>
                              ) : null}
                            </button>
                            <div className="sidebar-task-actions">
                              {group.taskId ? (
                                <>
                                  <button
                                    type="button"
                                    className="sidebar-task-quick is-run"
                                    title="立即执行一次"
                                    aria-label={`立即执行 ${group.title}`}
                                    disabled={runningScheduleId === group.taskId}
                                    onClick={() => runScheduledJobNow(group.taskId)}
                                  >
                                    <HarnessIcon
                                      name={runningScheduleId === group.taskId ? "arc-spinner" : "play"}
                                      size={12}
                                      motion={runningScheduleId === group.taskId ? "busy" : "idle"}
                                    />
                                  </button>
                                  <button
                                    type="button"
                                    className="sidebar-task-quick"
                                    title="任务设置"
                                    aria-label={`打开 ${group.title} 设置`}
                                    onClick={() =>
                                      navigate("aiSchedules", {
                                        projectId: group.projectId || chat.projectId,
                                        action: "edit",
                                        jobId: group.taskId,
                                      })
                                    }
                                  >
                                    <HarnessIcon name="edit" size={12} />
                                  </button>
                                </>
                              ) : null}
                              {group.running ? (
                                <span className="sidebar-tab-dot" data-tone="running" title="运行中" />
                              ) : group.failed ? (
                                <span className="sidebar-tab-dot" data-tone="failed" title="执行失败" />
                              ) : group.unread > 0 ? (
                                <span className="sidebar-tab-dot" data-tone="unread" title={unreadLabel(group.unread)} />
                              ) : null}
                              <span className="sidebar-task-count">{group.sessions.length}</span>
                            </div>
                          </div>
                          <div
                            className={`sidebar-section-collapse ${expanded ? "is-open" : ""}`}
                            aria-hidden={!expanded || undefined}
                            inert={!expanded}
                          >
                            <div className="sidebar-section-items">
                              {rows.map((session) =>
                                renderSession(session, { hideScheduledTag: true }),
                              )}
                              {hidden > 0 ? (
                                <button
                                  type="button"
                                  className="sidebar-more"
                                  onClick={() =>
                                    setExpandedTasks((prev) => ({
                                      ...prev,
                                      [group.key]: true,
                                    }))
                                  }
                                >
                                  {showMoreConversations(hidden)}
                                </button>
                              ) : null}
                              {showAll && group.sessions.length > SCHEDULED_TASK_PREVIEW_LIMIT ? (
                                <button
                                  type="button"
                                  className="sidebar-more"
                                  onClick={() =>
                                    setExpandedTasks((prev) => ({
                                      ...prev,
                                      [group.key]: false,
                                    }))
                                  }
                                >
                                  收起
                                </button>
                              ) : null}
                            </div>
                          </div>
                        </section>
                      );
                    })
                  ) : (
                    <div className="empty-session-list">
                      <p className="end-label">
                        {chat.ready ? "还没有定时任务会话" : "正在连接…"}
                      </p>
                    </div>
                  )
                ) : (
                  <>
                    {sidebarSections.groups.length ? (
                      sidebarSections.groups.map((group) => {
                        const stored = collapsedProjects[`sched:${group.projectId}`];
                        const expanded = stored !== true;
                        return (
                          <SidebarSection
                            key={`sched-${group.projectId}`}
                            title={group.name}
                            named={!!group.projectId}
                            icon={group.projectId ? "folder" : "clock"}
                            count={group.sessions.length}
                            expanded={expanded}
                            onToggle={() =>
                              setCollapsedProjects((previous) => ({
                                ...previous,
                                [`sched:${group.projectId}`]: expanded,
                              }))
                            }
                          >
                            {group.sessions.map((session) =>
                              renderSession(session, { hideScheduledTag: true }),
                            )}
                          </SidebarSection>
                        );
                      })
                    ) : (
                      <div className="empty-session-list">
                        <p className="end-label">
                          {chat.ready ? "还没有定时任务会话" : "正在连接…"}
                        </p>
                      </div>
                    )}
                  </>
                )}
              </>
            ) : (
              <>
                {archived ? <div className="section-label">已归档</div> : null}
                {!archived && sidebarSections.pinnedSessions.length ? (
                  <SidebarSection
                    className="sidebar-pinned"
                    title="置顶"
                    icon="pin"
                    count={sidebarSections.pinnedSessions.length}
                    expanded={pinnedOpen}
                    onToggle={() => setPinnedOpen((open) => !open)}
                  >
                    {sidebarSections.pinnedSessions.map((session) =>
                      renderSession(session, {
                        projectName: sessionProjectName(
                          session.projectId,
                          chat.projects,
                        ),
                      }),
                    )}
                  </SidebarSection>
                ) : null}
                {sidebarSections.groups.length ? (
                  <>
                    {sidebarSections.groups.map((group) => {
                      const stored = collapsedProjects[group.projectId];
                      const expanded =
                        stored === undefined
                          ? group.projectId === chat.projectId || !group.projectId
                          : !stored;
                      const showAll = !!expandedProjects[group.projectId];
                      const sessions = showAll
                        ? group.sessions
                        : previewSessions(
                            group.sessions,
                            PROJECT_PREVIEW_LIMIT,
                            chat.activeId,
                          );
                      const hidden = group.sessions.length - sessions.length;
                      return (
                        <SidebarSection
                          key={group.projectId}
                          title={group.name}
                          named={!!group.projectId}
                          icon={group.projectId ? "folder" : "user"}
                          count={group.sessions.length}
                          expanded={expanded}
                          onToggle={() =>
                            setCollapsedProjects((previous) => ({
                              ...previous,
                              [group.projectId]: expanded,
                            }))
                          }
                        >
                          {sessions.map((session) => renderSession(session))}
                          {hidden > 0 ? (
                            <button
                              type="button"
                              className="sidebar-more"
                              onClick={() =>
                                setExpandedProjects((previous) => ({
                                  ...previous,
                                  [group.projectId]: true,
                                }))
                              }
                            >
                              {showMoreConversations(hidden)}
                            </button>
                          ) : null}
                          {showAll && group.sessions.length > PROJECT_PREVIEW_LIMIT ? (
                            <button
                              type="button"
                              className="sidebar-more"
                              onClick={() =>
                                setExpandedProjects((previous) => ({
                                  ...previous,
                                  [group.projectId]: false,
                                }))
                              }
                            >
                              收起
                            </button>
                          ) : null}
                        </SidebarSection>
                      );
                    })}
                  </>
                ) : null}
                {!sidebarSections.pinnedSessions.length &&
                !sidebarSections.groups.length ? (
                  <div className="empty-session-list">
                    <p className="end-label">
                      {chat.ready
                        ? archived
                          ? "还没有归档会话"
                          : mineOnly
                            ? "还没有你参与的会话"
                            : "还没有会话"
                        : "正在连接…"}
                    </p>
                  </div>
                ) : null}
              </>
            )}
          </div>
          {sidebarTab === "scheduled" ? (
            <div className="sidebar-bucket-footer">
              <span>{uiText(
                `${enabledPromptJobs} 个任务启用中`,
                `${enabledPromptJobs} ${enabledPromptJobs === 1 ? "task" : "tasks"} enabled`,
              )}</span>
              <button
                type="button"
                onClick={() => navigate("aiSchedules", { projectId: chat.projectId })}
              >
                管理定时任务 ↗
              </button>
            </div>
          ) : null}
        </aside>
      ) : null}
      <main
        className={`conversation-main ${!chat.activeId ? "empty-conversation" : ""}`}
      >
        {isViewingScheduled && activeSessionSummary?.taskId ? (
          <div className="scheduled-context-banner" role="region" aria-label={displayCopy("定时任务信息")}>
            <div className="scheduled-context-meta">
              <HarnessIcon name="clock" size={14} />
              <b data-i18n-skip={activeScheduleJob?.name || activeSessionSummary.title ? "" : undefined}>
                {activeScheduleJob?.name || activeSessionSummary.title || "AI 定时任务"}
              </b>
              {activeScheduleJob?.cron || activeScheduleJob?.intervalSec ? (
                <span>
                  · {activeScheduleJob.cron || uiText(
                    `每 ${scheduleMinutes} 分钟`,
                    `Every ${scheduleMinutes} ${scheduleMinutes === 1 ? "minute" : "minutes"}`,
                  )}
                </span>
              ) : null}
              {activeScheduleJob?.sessionMode === "fixed" ? <span>· 固定同一会话</span> : null}
            </div>
            <div className="scheduled-context-actions">
              <button
                type="button"
                className="scheduled-action-btn"
                disabled={runningScheduleId === activeSessionSummary.taskId || activeScheduleJob?.lastStatus === "running"}
                onClick={() => runScheduledJobNow(activeSessionSummary.taskId)}
              >
                <HarnessIcon
                  name={runningScheduleId === activeSessionSummary.taskId ? "arc-spinner" : "play"}
                  size={12}
                  motion={runningScheduleId === activeSessionSummary.taskId ? "busy" : "idle"}
                />
                {runningScheduleId === activeSessionSummary.taskId || activeScheduleJob?.lastStatus === "running"
                  ? "执行中…"
                  : "立即再跑一次"}
              </button>
              <button
                type="button"
                className="scheduled-action-btn"
                onClick={() =>
                  navigate("aiSchedules", {
                    projectId: activeSessionSummary.projectId || chat.projectId,
                    action: "edit",
                    jobId: activeSessionSummary.taskId,
                  })
                }
              >
                任务设置
              </button>
              <button
                type="button"
                className="scheduled-action-btn"
                onClick={() =>
                  navigate("aiSchedules", {
                    projectId: activeSessionSummary.projectId || chat.projectId,
                    action: "executions",
                    jobId: activeSessionSummary.taskId,
                  })
                }
              >
                执行记录 ↗
              </button>
            </div>
          </div>
        ) : null}
        {chat.activeId ? (
          <MessageHistory
            key={chat.activeId}
            messages={messages}
            scroll={scroll}
            follow={follow}
            loading={!chat.session && !chat.error}
            earlier={!!chat.session?.messagesPartial}
            live={chat.live}
            busy={chat.busy}
            generation={chat.generation}
            onQuoteSelection={!chat.readOnly && !isViewingScheduled ? addSelectionQuote : null}
            renderMessage={(message, index) =>
                isProposalTimeout(message, messages[index - 1]) ? null : confirmationCaption(message, messages[index - 1]) ? (
                  <div
                    key={index}
                    className="confirmation-note"
                    data-message-index={index}
                  >
                    <HarnessIcon name="check" size={14} aria-hidden="true" />
                    {confirmationCaption(message, messages[index - 1])}
                  </div>
                ) : (
                  <article
                    key={index}
                    className={`message ${message.role}`}
                    data-message-index={index}
                  >
                    {message.role === "assistant" ? (
                      <AssistantTurn
                        message={message}
                        deferredActivity={message.activityRef ? {
                          sessionId: chat.session.id, index: messageBase + index,
                          activityRef: message.activityRef, loadActivity: chat.loadActivity,
                        } : null}
                        steps={activityForReply(
                          message,
                          chat.generation,
                          chat.live.activity,
                        )}
                        assets={artifactList}
                        projectId={chat.session?.projectId}
                        sessionId={chat.session?.id}
                        local={chat.local}
                        readOnly={chat.readOnly}
                        onCLIInstall={chat.adoptCLIInstall}
                      />
                    ) : null}
                    {message.role === "user" ? (
                    <div className="message-body">
                        <>
                          <div className="message-author">
                            <Avatar
                              person={authorFor(
                                message,
                                chat.session,
                                chat.users,
                              )}
                            />
                            <span data-i18n-skip="">
                              {
                                authorFor(message, chat.session, chat.users)
                                  .name
                              }
                            </span>
                            <MessageTime messages={messages} index={index} />
                          </div>
                          <div className="user-bubble" data-i18n-skip="">
                            {(() => {
                              const parsed = splitLeadingQuotes(message.content);
                              if (!parsed.quotes.length) return message.content;
                              return (
                                <>
                                  <div className="user-bubble-quotes">
                                    {parsed.quotes.map((quoted, qi) => (
                                      <blockquote key={qi} className="user-bubble-quote">
                                        {quoted}
                                      </blockquote>
                                    ))}
                                  </div>
                                  {parsed.body ? <div>{parsed.body}</div> : null}
                                </>
                              );
                            })()}
                          </div>
                          {message.references?.length ? (
                            <div className="message-references">
                              {message.references.map((ref) => (
                                <span
                                  key={ref.type + ref.id}
                                  data-i18n-skip=""
                                  title={ref.type === "element" ? elementTitle(ref) : undefined}
                                >
                                  {ref.type === "element" ? (
                                    <HarnessIcon name="crosshair" size={12} />
                                  ) : (
                                    "@"
                                  )}
                                  {ref.name || ref.id}
                                </span>
                              ))}
                            </div>
                          ) : null}
                          <div className="user-actions">
                            {!chat.readOnly ? (
                              <>
                                <IconButton
                                  label="编辑消息"
                                  disabled={chat.busy || !!chat.session?.messagesPartial}
                                  onClick={() =>
                                    setDialog({
                                      type: "edit",
                                      index,
                                      value: message.content,
                                      fork: false,
                                    })
                                  }
                                >
                                  <HarnessIcon name="edit" size={14} />
                                </IconButton>
                                <IconButton
                                  label="从此处创建分支"
                                  disabled={chat.busy || !!chat.session?.messagesPartial}
                                  onClick={() =>
                                    setDialog({
                                      type: "edit",
                                      index,
                                      value: message.content,
                                      fork: true,
                                    })
                                  }
                                >
                                  <HarnessIcon name="branch" size={14} />
                                </IconButton>
                              </>
                            ) : null}
                            <CopyButton
                              value={message.content}
                              label="复制消息"
                            />
                          </div>
                        </>
                    </div>
                    ) : null}
                    {message.attachments?.length ? (
                      <div className="message-attachments">
                        {message.attachments.map((a) => {
                          const file = <Attachment key={a.id} attachment={a}
                            localPreviewURL={previews.uploaded.get(a.id)} sessionId={chat.session.id} onOpen={openArtifact} />;
                          if (!canPrepareWorkflowDraft || !isWorkflowDocument(a.name)) return file;
                          const saveDraft = displayCopy("存为流程草稿");
                          return <div key={a.id} className="workflow-document">
                            {file}
                            <button type="button" disabled={uploading || chat.busy}
                              data-i18n-skip-attrs="aria-label"
                              aria-label={`${saveDraft} ${a.name}`} onClick={() => prepareWorkflowDraft({ attachment: a })}>
                              <HarnessIcon name="workflow" size={13} />
                              {saveDraft}
                            </button>
                          </div>;
                        })}
                      </div>
                    ) : null}
                    {message.role === "assistant" ? (
                      <>
                        <div className="message-drafts">
                          {artifactList
                            .filter((a) => a.draft && a.messageIndex === messageBase + index)
                            .map((a) => (
                              <DraftCard
                                key={a.id}
                                artifact={a}
                                context={operationContext}
                                onApply={chat.readOnly ? null : chat.applyDraft}
                                onDecide={
                                  chat.readOnly
                                    ? null
                                    : (messageIndex, draftIndex, decision) =>
                                        chat.decideProposal(messageIndex, draftIndex, decision, approval)
                                }
                                onPreview={openArtifact}
                              />
                            ))}
                        </div>
                        <div className="message-actions">
                          <MessageTime messages={messages} index={index} />
                          <CopyButton
                            value={copiedReply(
                              message,
                              chat.generation,
                              chat.live.activity,
                            )}
                            label="复制回复"
                          />
                          <MessageInfo message={message} sessionExecutor={chat.session?.executor} />
                          {!chat.local && !chat.readOnly && message.generationId && !message.failure ? <GenerationDiagnostics sessionId={chat.session.id} generationId={message.generationId} compact /> : null}
                        </div>
                      </>
                    ) : null}
                  </article>
                )
            }
          >
              {/* The live reply belongs right under its question. Alerts stay
                  last, so a finished reply does not jump above them. */}
              {chat.busy ? (
                <LiveMessage live={chat.live} generation={chat.generation} local={chat.local} readOnly={chat.readOnly} hasKnowledgeRefs={Boolean(chat.knowledgeRefs?.length || chat.session?.knowledgeRestricted)} approvals={approvals.items} />
              ) : chat.generation &&
                !generationStored(messages, chat.generation) &&
                !["completed", "running"].includes(chat.generation.status) &&
                !messages.at(-1)?.unfinished &&
                (chat.live.activity?.length || chat.live.answer) ? (
                <LiveMessage
                  live={chat.live}
                  generation={chat.generation}
                  finished
                  local={chat.local}
                  readOnly={chat.readOnly}
                  hasKnowledgeRefs={Boolean(chat.knowledgeRefs?.length || chat.session?.knowledgeRestricted)}
                />
              ) : null}
              <NativeApprovalPanel approvals={approvals} onChange={() => {
                if (follow.current && scroll.current)
                  scroll.current.scrollTop = scroll.current.scrollHeight;
              }} />
              {!chat.local && !chat.busy && chat.generation?.failure && !messages.some((m) => m.generationId === chat.generation.id && m.failure) ? <GenerationDiagnostics sessionId={chat.session?.id} generationId={chat.generation.id} failure={chat.generation.failure} onCLIInstall={chat.adoptCLIInstall} readOnly={chat.readOnly} /> : null}
              {!chat.local && !chat.readOnly && !chat.busy && chat.generation?.id && chat.generation.status === "cancelled" && !chat.generation.failure && !messages.some((m) => m.generationId === chat.generation.id) ? <GenerationDiagnostics sessionId={chat.session?.id} generationId={chat.generation.id} compact /> : null}
              <RunAlerts
                runs={conversationRuns}
                user={chat.user}
                users={chat.users}
                readOnly={chat.readOnly}
                onChanged={() => setRunsRefresh((n) => n + 1)}
                onOpenNode={(run, nodeId) =>
                  openArtifact({
                    kind: "run",
                    id: run.id,
                    runId: run.id,
                    name: run.workflowSnapshot?.name || "LOOP 运行",
                    nodeId,
                  })
                }
                onAsk={(item) => {
                  setText(displayCopy(
                    `运行 ${item.runId} 的「${item.nodeName}」节点${item.kind === "failed" ? "失败了" : "在等待人工确认"}，帮我分析具体卡在哪里、原因是什么、需要谁做什么。`,
                  ));
                  document
                    .querySelector('textarea[aria-label="消息"]')
                    ?.focus();
                }}
              />
          </MessageHistory>
        ) : (
          <HomeWelcome />
        )}
        <div className="composer-region">
          <div className="composer-column">
            {chat.error && !(chat.generation?.failure && chat.error === chat.generation.error) ? (
              <div className={cliInstalled ? "chat-error cli-install-success" : "chat-error"}>
                <span role={cliInstalled ? "status" : "alert"}>{displayCLIInstallNotice(chat.error)}</span>
                <CredentialAction text={chat.error} />
                <CLIInstallAction text={chat.error} onResult={chat.adoptCLIInstall} />
                <IconButton label="关闭提示" onClick={() => chat.setError("")}>
                  <HarnessIcon name="close" size={15} />
                </IconButton>
              </div>
            ) : null}
            {chat.missingServerCLI && !chat.busy && (!chat.error || cliInstalled) && !chat.readOnly ? (
              <div className="runtime-cli-notice">
                <HarnessIcon name="terminal" size={16} aria-hidden="true" />
                <span role="status" data-i18n-skip="">
                  {uiText(
                    `${chat.missingServerCLI.name} 未安装在平台服务器上。${chat.missingServerCLI.serverInstallable ? "" : "请联系管理员安装。"}`,
                    `${chat.missingServerCLI.name} is not installed on the platform server.${chat.missingServerCLI.serverInstallable ? "" : " Ask an administrator to install it."}`,
                  )}
                </span>
                {chat.missingServerCLI.serverInstallable ? (
                  <CLIInstallAction
                    key={chat.missingServerCLI.id}
                    executor={{ engine: chat.missingServerCLI.id, label: chat.missingServerCLI.name }}
                    onResult={chat.adoptCLIInstall}
                  />
                ) : null}
              </div>
            ) : null}
            {needsExecutor ? (
              <div className="credential-notice" role="status">
                <HarnessIcon name="terminal" size={16} aria-hidden="true" />
                <span>添加一个执行器即可开始对话</span>
                <button
                  type="button"
                  onClick={() => openCredentialSettings("executors")}
                >
                  新增执行器
                </button>
              </div>
            ) : null}
            {chat.readOnly ? (
              <div className="readonly-notice" role="status">
                <HarnessIcon name="eye" size={16} aria-hidden="true" />
                <span>
                  {uiText("你不是「", "This conversation is read-only. Join ")}
                  <span data-i18n-skip="">{projectName}</span>
                  {uiText("」的成员，只能查看这个会话。加入项目后可以继续聊。", " to reply.")}
                </span>
              </div>
            ) : (
              <>
                {issueUnavailable ? (
                  <div className="linked-issue-notice">
                    <div className="linked-issue-notice-main">
                      <span className="linked-issue-notice-icon" aria-hidden="true">
                        <HarnessIcon name="warning" size={14} interactive={false} />
                      </span>
                      <span className="linked-issue-notice-text" role="status">
                        原关联需求不可用，可以直接继续对话。
                      </span>
                    </div>
                    <div className="linked-issue-notice-actions">
                      <button
                        type="button"
                        className="linked-issue-unlink"
                        disabled={!canManageIssue || unlinkingIssue}
                        title={!canManageIssue && chat.busy ? "回复生成中，完成后可调整" : undefined}
                        onClick={() => void unlinkIssue()}
                      >
                        {unlinkingIssue ? "解除中…" : "解除关联"}
                      </button>
                      <button
                        type="button"
                        className="linked-issue-relink"
                        disabled={!canManageIssue || unlinkingIssue}
                        title={!canManageIssue && chat.busy ? "回复生成中，完成后可调整" : undefined}
                        onClick={manageIssue}
                        aria-haspopup="dialog"
                      >
                        重新关联
                      </button>
                    </div>
                  </div>
                ) : null}
                <div
                  className="composer-stack"
                  onDragOver={(e) => e.preventDefault()}
                  onDrop={(e) => {
                    e.preventDefault();
                    void upload([...e.dataTransfer.files]);
                  }}
                >
                  {isWorkflowDraftRequest ? (
                    <p className="home-starter-guidance" role="status">本条消息将生成待确认的 LOOP 草稿。核对后可保存到流程设计器。</p>
                  ) : null}
                  {!conversationStarted ? (
                  <div className="composer-context">
                    <ExecutionMachinePicker chat={chat} onManage={() => navigate("runners")} />
                    <ChevronRightSmall />
                    <div className="menu-anchor">
                      <button
                        ref={projectPicker}
                        className={`context-pill project-picker${chat.projectId ? "" : " is-unset"}`}
                        title={uiText(
                          `需求、仓库、角色和 LOOP 随项目切换。 ${conversationVisibility}`,
                          `Requirements, repositories, roles, and LOOPs switch with the project. ${displayCopy(conversationVisibility)}`,
                        )}
                        aria-label="选择项目"
                        aria-haspopup="listbox"
                        aria-expanded={menu?.type === "project"}
                        onClick={() =>
                          setMenu(
                            menu?.type === "project" ? null : { type: "project" },
                          )
                        }
                      >
                        <HarnessIcon name="folder" size={14} />
                        <span data-i18n-skip={chat.projectId ? "" : undefined}>
                          {chat.projectId
                            ? projectName
                            : chat.activeId
                              ? "绑定项目"
                              : "选择项目"}
                        </span>
                        <HarnessIcon name="chevron-down" size={12} />
                      </button>
                      <SelectMenu
                        open={menu?.type === "project"}
                        label="项目"
                        value={chat.projectId}
                        options={projectOptions}
                        onSelect={chooseProject}
                        onClose={closeMenu}
                        anchorRef={projectPicker}
                        searchable
                        emptyText="没有匹配的项目"
                        actions={projectActions}
                      />
                    </div>
                    {showEnvironmentPicker && chat.projectId ? <ChevronRightSmall /> : null}
                    {!chat.local && !chat.readOnly && chat.projectId && !chat.sandboxLocked ? <button className="context-pill knowledge-picker" type="button" title="关联我的知识库：会话回答时只读检索所选个人知识库连接器" aria-label="关联我的知识库" onClick={()=>window.editKnowledgeRefs(chat.projectId,chat.knowledgeRefs,chat.saveKnowledgeRefs)}><HarnessIcon name="layers" size={13} interactive={false} /><span>知识库{chat.knowledgeRefs?.length ? " · "+chat.knowledgeRefs.length : ""}</span><HarnessIcon name="chevron-down" size={12} interactive={false} /></button> : null}
                {showEnvironmentPicker ? <SandboxPicker chat={chat} onCreate={() => navigate("sandboxes", { action: "create", projectId: chat.projectId })} /> : null}
                  </div>
                  ) : null}
                  <QueuedMessages
                  items={chat.queue}
                  steering={chat.steering}
                  held={chat.queueHeld}
                  busy={chat.busy}
                  readOnly={chat.readOnly}
                  onEdit={editQueued}
                  onRemove={chat.removeQueued}
                  onResume={chat.resumeQueue}
                  onSendNow={chat.sendNow}
                />
                <div className="composer">
                  {quotes.length || attachments.length || pendingAttachments.length ? (
                    <div className="composer-attachments">
                      {quotes.map((quote, idx) => {
                        const preview = quotePreviewLabel(quote);
                        return (
                          <span
                            key={`quote-${idx}-${preview}`}
                            className="composer-attachment-file composer-quote-chip"
                            title={quote}
                          >
                            <span className="composer-quote-bar" aria-hidden="true" />
                            <span className="composer-attachment-name" data-i18n-skip="">
                              {preview}
                            </span>
                            <button
                              type="button"
                              aria-label={uiText(`移除引用 ${preview}`, `Remove quote ${preview}`)}
                              onClick={() =>
                                setQuotes((old) => old.filter((_, i) => i !== idx))
                              }
                            >
                              <HarnessIcon name="close" size={13} />
                            </button>
                          </span>
                        );
                      })}
                      {pendingAttachments.map((a) => (
                        <span
                          key={a.id}
                          className="composer-attachment-thumb is-uploading"
                          title={uiText(`正在上传 ${a.name}`, `Uploading ${a.name}`)}
                        >
                          <span className="composer-attachment-preview">
                            <img src={a.previewURL} alt={a.name} />
                          </span>
                          <span className="composer-attachment-progress" />
                        </span>
                      ))}
                      {attachments.map((a) => {
                        const image = a.mimeType?.startsWith("image/");
                        const url = composerPreviewURL(a);
                        return image ? (
                          <span key={a.id} className="composer-attachment-thumb">
                            <button
                              type="button"
                              className="composer-attachment-preview"
                              title={uiText(`${a.name} · 点击查看大图`, `${a.name} · Click to view full image`)}
                              aria-label={uiText(`查看图片 ${a.name}`, `View image ${a.name}`)}
                              onClick={() =>
                                setImagePreview({ src: url, name: a.name })
                              }
                            >
                              <img src={attachmentThumbnailURL(url, a.mimeType)} alt={a.name} />
                            </button>
                            <button
                              type="button"
                              className="composer-attachment-remove"
                              aria-label={uiText(`移除 ${a.name}`, `Remove ${a.name}`)}
                              title={uiText(`移除 ${a.name}`, `Remove ${a.name}`)}
                              onClick={() => removeAttachment(a)}
                            >
                              <HarnessIcon name="close" size={11} />
                            </button>
                          </span>
                        ) : (
                          <span
                            key={a.id}
                            className="composer-attachment-file"
                          >
                            <HarnessIcon name="paperclip" size={13} />
                            <span className="composer-attachment-name">
                              {a.name}
                            </span>
                            {a.size ? (
                              <small>{formatFileSize(a.size)}</small>
                            ) : null}
                            <button
                              aria-label={`移除 ${a.name}`}
                              onClick={() => removeAttachment(a)}
                            >
                              <HarnessIcon name="close" size={13} />
                            </button>
                          </span>
                        );
                      })}
                    </div>
                  ) : null}
                  <ReferenceInput
                    ref={referenceInput}
                    editorRef={input}
                    projectId={chat.projectId}
                    text={text}
                    references={references}
                    mention={mention}
                    onMentionChange={setMention}
                    onChange={({ text: nextText, references: nextReferences }) => {
                      setText(nextText);
                      setReferences(nextReferences);
                    }}
                    onError={(message) => chat.setError(message)}
                    issueId={chat.issueId}
                    issueUnavailable={issueUnavailable}
                    canManageIssue={canManageIssue}
                    onManageIssue={manageIssue}
                    textareaProps={{
                      "aria-label": "消息",
                      rows: 2,
                      placeholder: chat.activeId ? "告诉我接下来想做点什么" : "聊聊你的想法，或交给我一件事",
                      onInput: (e) => {
                        e.target.style.height = "auto";
                        e.target.style.height = Math.min(e.target.scrollHeight, 220) + "px";
                      },
                      onPaste: (e) => {
                        const files = [...e.clipboardData.items]
                          .filter((i) => i.kind === "file")
                          .map((i) => i.getAsFile())
                          .filter(Boolean);
                        if (files.length) {
                          e.preventDefault();
                          void upload(files);
                        }
                      },
                      onKeyDown: (e) => {
                        if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
                          e.preventDefault();
                          void submit();
                        }
                      },
                    }}
                  />
                  <footer className="composer-toolbar">
                    <div className="menu-anchor">
                      <IconButton
                        label="添加"
                        disabled={uploading}
                        aria-haspopup="menu"
                        aria-expanded={menu?.type === "add"}
                        onClick={() =>
                          setMenu(menu?.type === "add" ? null : { type: "add" })
                        }
                      >
                        <HarnessIcon name="plus" size={20} />
                      </IconButton>
                      {menu?.type === "add" ? (
                        <Menu
                          label="添加到消息"
                          className="above"
                          onClose={closeMenu}
                        >
                          <button
                            role="menuitem"
                            title={conversationVisibility}
                            onClick={() => {
                              fileInput.current.click();
                              closeMenu();
                            }}
                          >
                            <HarnessIcon name="paperclip" size={15} />
                            上传图片或文件
                          </button>
                          <button role="menuitem" onClick={() => {
                            referenceInput.current?.openReferences();
                            closeMenu();
                          }}>
                            <HarnessIcon name="connector" size={15} />
                            引用项目资产
                          </button>
                          {canPrepareWorkflowDraft ? <button role="menuitem" onClick={() => prepareWorkflowDraft()}>
                            <HarnessIcon name="workflow" size={15} />
                            从 SOP 文件生成 LOOP 草稿
                          </button> : null}
                          <button role="menuitem" onClick={() => {
                            closeMenu();
                            setDialog({ type: "advanced" });
                          }}>
                            <HarnessIcon name="settings" size={15} />
                            高级设置
                          </button>
                        </Menu>
                      ) : null}
                    </div>
                    <input
                      ref={fileInput}
                      type="file"
                      multiple
                      hidden
                      onChange={(e) => {
                        void upload([...e.target.files]);
                        e.target.value = "";
                      }}
                    />
                    {hasComposerExecutor && chat.executors.length > 0 && !pinnedExecutor && !chat.submitting ? (
                      <PermissionPicker
                        label="CLI"
                        disabled={composerLoading}
                        options={chat.executors.map((executor) => {
                          const brand = engineBrand(executor.id);
                          return {
                            ...executor,
                            glyph: hasProviderLogo(brand)
                              ? <ModelProviderIcon brand={brand} size={16} />
                              : null,
                          };
                        })}
                        value={chat.executor}
                        onSelect={(id) => {
                          chat.setExecutor(id);
                          input.current?.focus();
                        }}
                        open={menu?.type === "executor"}
                        onOpenChange={(open) => setMenu(open ? { type: "executor" } : null)}
                      />
                    ) : null}
                    <ModelPicker
                      models={hasComposerExecutor ? chat.models : []}
                      disabled={composerLoading || !hasComposerExecutor}
                      value={chat.model}
                      label={modelLabel}
                      credentialSource={chat.modelCredentialSource}
                      credentialAction={modelCredentialAction}
                      onCustomModel={chat.canEnterCustomModel ? (id) => chat.setModel(`${chat.executor}:${id}`) : undefined}
                      open={menu?.type === "model"}
                      onOpenChange={(open) => setMenu(open ? { type: "model" } : null)}
                      onSelect={(id) => {
                        chat.setModel(id);
                        input.current?.focus();
                      }}
                    />
                    <PermissionPicker
                      label="思考强度"
                      disabled={composerLoading || !hasComposerExecutor}
                      options={effortOptions(selectedModel)}
                      value={chat.effort}
                      onSelect={chat.setEffort}
                      open={menu?.type === "effort"}
                      onOpenChange={(open) => setMenu(open ? { type: "effort" } : null)}
                    />
                    <PermissionPicker
                      disabled={sessionLoading || isWorkflowDraftRequest}
                      value={isWorkflowDraftRequest ? "confirm" : approval}
                      onSelect={setApproval}
                      open={menu?.type === "approval"}
                      onOpenChange={(open) => setMenu(open ? { type: "approval" } : null)}
                    />
                    <span className="toolbar-spacer" />
                    {uploading ? (
                      <span className="upload-status">上传中…</span>
                    ) : null}
                    {chat.busy ? (
                      <button
                        className="send-button stop"
                        aria-label="停止生成"
                        title="停止并保留已经生成的内容；排队的消息会暂停发送"
                        disabled={
                          chat.submitting || chat.stopping || chat.generation?.status !== "running"
                        }
                        onClick={chat.stop}
                      >
                        <HarnessIcon name="chat-stop" size={14} />
                      </button>
                    ) : null}
                    {!chat.busy || text.trim() || quotes.length || attachments.length ? (
                      <button
                        className="send-button"
                        aria-label={chat.busy ? "排队发送" : "发送消息"}
                        title={chat.busy ? "当前回复结束后自动发送" : undefined}
                        disabled={
                          !chat.ready ||
                          !!chat.session?.messagesPartial ||
                          !hasComposerExecutor ||
                          !!chat.missingServerCLI ||
                          chat.submitting ||
                          chat.machineSaving ||
                          composerLoading ||
                          (!text.trim() && !quotes.length && !attachments.length) ||
                          uploading
                        }
                        onClick={submit}
                      >
                        <HarnessIcon name="chat-send" size={20} />
                      </button>
                    ) : null}
                  </footer>
                </div>
                </div>
              </>
            )}
          </div>
        </div>
        {!chat.activeId && !chat.readOnly ? (
          <section className="home-starters" aria-label="可以这样开始">
            <div className="home-starter-grid">
              {homeStarters.map((starter, index) => (
                <button
                  type="button"
                  className={`home-starter home-starter-${starter.tone}`}
                  data-starter={starter.id}
                  key={starter.id || starter.title}
                  style={{ "--card-index": index }}
                  onClick={() => handleStarter(starter)}
                >
                  <span className="home-starter-top">
                    <span className="home-starter-icon">
                      <HarnessIcon name={starter.icon} size={21} />
                    </span>
                    <HarnessIcon
                      name="chevron-right"
                      className="home-starter-arrow"
                      size={16}
                      aria-hidden="true"
                    />
                  </span>
                  <strong>{starter.title}</strong>
                  <span className="home-starter-description">
                    {starter.description}
                  </span>
                  <span className="home-starter-action">
                    {starter.id === "quick-access" && completedSetupProject && completedSetupProject === chat.projectId
                      ? "本项目已完成接入 · 查看配置"
                      : starter.id === "quick-access" && currentProject?.workflowId && currentProject?.defaultRepositoryId
                        ? "已绑定仓库和流程 · 查看配置"
                      : currentStarter?.id === starter.id
                        ? "已填入 · 补充后发送"
                        : !chat.projectId && starter.id !== "quick-access"
                          ? "先选择项目"
                          : starter.action}
                  </span>
                </button>
              ))}
            </div>
          </section>
        ) : null}
      </main>
      {artifactPresence.mounted ? (
        <ArtifactPanel
          open={artifactPanelVisible}
          operationContext={operationContext}
          artifacts={artifactList}
          runs={conversationRuns}
          selected={
            artifactList.find((a) => a.id === selectedArtifact?.id) ||
            selectedArtifact
          }
          setSelected={setSelectedArtifact}
          chat={chat}
          view={panelView}
          onViewChange={setPanelView}
          workspaceChanges={workspaceChanges}
          workspaceRunId={workspaceRunId}
          browserRequest={browserRequest}
          onBrowserRequestHandled={browserRequestHandled}
          onAddElement={chat.readOnly ? null : addElementReference}
          onPrepareWorkflowDraft={canPrepareWorkflowDraft && !chat.busy && !uploading ? prepareWorkflowDraft : null}
          onClose={() => setPanel(false)}
        />
      ) : null}
      <IssueContext
        chat={chat}
        open={issueContextOpen}
        onClose={() => {
          setIssueContextOpen(false);
          requestAnimationFrame(() => input.current?.focus());
        }}
        hideTrigger
      />
      {dialog?.type === "rename" ? (
        <RenameSessionDialog
          key={dialog.session.id}
          session={dialog.session}
          rename={chat.rename}
          onClose={() => setDialog((current) => current === dialog ? null : current)}
        />
      ) : dialog ? (
        <Dialog
          title={
            {
              search: "搜索会话",
              delete: "删除会话",
              edit: dialog.fork ? "创建分支" : "编辑消息",
              settings: "设置",
              advanced: "高级设置",
            }[dialog.type]
          }
          onClose={closeDialog}
          footer={
            ["edit", "delete"].includes(dialog.type) ? (
              <>
                <button className="quiet-button" onClick={closeDialog}>
                  取消
                </button>
                <button
                  className={
                    dialog.type === "delete"
                      ? "danger-button"
                      : "primary-button"
                  }
                  onClick={async () => {
                    if (dialog.type === "delete") {
                      await chat.remove(dialog.session.id);
                      closeDialog();
                    } else {
                      const stored = await chat.edit(
                        dialog.index,
                        dialog.value,
                        dialog.fork,
                      );
                      if (stored) {
                        closeDialog();
                        const mode = normalizeApprovalMode(readApproval(sessionApprovalScope(stored)).mode);
                        await chat.regenerate(stored, mode);
                      }
                    }
                  }}
                  disabled={dialog.type !== "delete" && !dialog.value?.trim()}
                >
                  {dialog.type === "delete"
                    ? "删除"
                    : dialog.fork
                      ? "创建并继续"
                      : "保存并重新生成"}
                </button>
              </>
            ) : dialog.type === "advanced" ? (
              <button className="primary-button" onClick={closeDialog}>完成</button>
            ) : null
          }
        >
          {dialog.type === "search" ? (
            <>
              <label className="dialog-search">
                <HarnessIcon name="search" size={17} />
                <input
                  autoFocus
                  aria-label="搜索会话标题、项目或消息"
                  placeholder="搜索标题、项目或消息"
                  maxLength={120}
                  value={searchQuery}
                  onChange={(e) => setSearchQuery(e.target.value)}
                />
              </label>
              <p className="session-search-scope">搜索所有可见会话，包含个人对话、项目对话和已归档会话。</p>
              {canSearchMessages && !transcriptResult ? <p className="session-search-scope" role="status">正在搜索消息…</p> : null}
              {transcriptResult?.failed ? <p className="session-search-scope" role="alert">消息搜索失败，当前显示标题和项目匹配。编辑搜索词可重试。</p> : null}
              <div className="search-results">
                {searchGroups.map((group) => (
                  <section
                    key={group.projectId}
                    aria-label={uiText(`${group.name}的搜索结果`, `Search results in ${group.name}`)}
                  >
                    <div className="date-label" data-i18n-skip={group.projectId ? "" : undefined}>{group.name}</div>
                    {group.sessions.map((s) => (
                      <button
                        key={s.id}
                        onClick={() => {
                          chat.open(s.id);
                          closeDialog();
                        }}
                      >
                        <HarnessIcon name="new-request" size={16} />
                        <span>
                          <span
                            key={sessionName(s) ? "named" : "default"}
                            data-i18n-skip={sessionName(s) ? "" : undefined}
                          >
                            {sessionName(s) || "新对话"}
                          </span>
                          <small>
                            <span data-i18n-skip={s.projectId ? "" : undefined}>
                              {sessionProjectName(s.projectId, chat.projects)}
                            </span>
                            {s.archived ? " · 已归档" : ""}
                            {messageMatches.has(s.id) ? " · 消息正文匹配" : ""}
                          </small>
                        </span>
                      </button>
                    ))}
                  </section>
                ))}
                {!searchGroups.length && (!canSearchMessages || transcriptResult) ? (
                  <p className="end-label">没有匹配的会话</p>
                ) : null}
              </div>
            </>
          ) : dialog.type === "delete" ? (
            <p>
              {uiText(
                <>删除“<span data-i18n-skip="">{dialog.session.title}</span>”的聊天记录？本对话里还没提交 MR 的需求单会一并删除，已提交 MR 的需求和已保存的 LOOP 会保留。</>,
                <>Delete conversation “<span data-i18n-skip="">{dialog.session.title}</span>”? Unsubmitted requirements created in this chat will also be deleted; requirements with a PR/MR and saved LOOPs are kept.</>,
              )}
            </p>
          ) : dialog.type === "edit" ? (
            <>
              <textarea
                className="edit-message"
                autoFocus
                value={dialog.value}
                onChange={(e) =>
                  setDialog({ ...dialog, value: e.target.value })
                }
              />
              <p className="muted">
                {dialog.fork
                  ? "创建独立分支，保留原会话。"
                  : "这条消息之后的对话会重新生成，已执行的平台操作不会因此撤回。"}
              </p>
            </>
          ) : dialog.type === "advanced" ? (
            <>
              <p className="muted">默认自动使用项目配置的环境，无需选择。以下设置只影响你的界面。</p>
              <label className="settings-row">
                <span>显示运行环境选择</span>
                <HarnessSelect
                  ariaLabel="高级环境选项"
                  value={showEnvironmentPicker ? "show" : "hide"}
                  onChange={(e) => changeEnvironmentVisibility(e.target.value === "show")}
                  options={[{ value: "hide", label: "隐藏（默认）" }, { value: "show", label: "显示" }]}
                />
              </label>
              <p className="muted">开启后，可在项目旁调整对话的运行环境。隐藏入口不会改变已选环境或已有工作区。</p>
            </>
          ) : dialog.type === "settings" ? (
            <>
              <label className="settings-row">
                <span>外观</span>
                <HarnessSelect
                  value={theme}
                  ariaLabel="外观"
                  onChange={(e) => setTheme(e.target.value)}
                  options={THEME_OPTIONS}
                />
              </label>
              <button
                className="settings-row"
                onClick={() => navigate("settings")}
              >
                <span>个人配置与模型凭据</span>
                <ChevronRightSmall />
              </button>
              <button
                className="settings-row"
                onClick={() => navigate("runners")}
              >
                <span>执行机器</span>
                <ChevronRightSmall />
              </button>
              <small className="muted">
                {chat.user?.chineseName || chat.user?.loginName}
              </small>
            </>
          ) : null}
        </Dialog>
      ) : null}
      {imagePreview ? (
        <ImageLightbox
          src={imagePreview.src}
          alt={imagePreview.name}
          name={imagePreview.name}
          onClose={() => setImagePreview(null)}
        />
      ) : null}
      <QuickAccessWizard
        open={quickAccessOpen}
        user={chat.user}
        projects={chat.projects}
        projectId={chat.projectId}
        defaultModel={chat.model}
        sponsoredModel={chat.sponsoredModel}
        sponsoredModels={chat.sponsoredModels}
        onClose={closeQuickAccess}
        onOpenView={(view) => navigate(view)}
        onCredentialsSaved={chat.refreshCredentials}
        onCompleted={async (nextProjectId) => {
          await chat.refresh();
          if (nextProjectId) {
            await chat.selectProject(nextProjectId);
            setCompletedSetupProject(nextProjectId);
          }
        }}
      />
    </div>
    </AgentBrowserLinks.Provider>
  );
}
function ChevronRightSmall() {
  return (
    <HarnessIcon name="chevron-right" size={14} className="small-chevron" />
  );
}
