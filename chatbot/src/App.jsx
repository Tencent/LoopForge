import React, {
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { useChat } from "./useChat";
import { t } from "./i18n.js";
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
import { CLIInstallAction, isCLIInstallNotice } from "./cli-install.jsx";
import { credentialFieldForEngine, openCredentialSettings } from "./credentials";
import { groupSessionHistory, scheduledSession, sessionProjectName } from "./session-history.js";
import { runSessionState, sessionReplyStatus, sessionTooltip, sidebarReplyStatus } from "./session-status.js";
import { unreadReply, useReadReplies } from "./session-unread.js";
import ReferenceInput from "./ReferenceInput";
import Participants, { Avatar, authorFor } from "./Participants";
import IssueContext from "./IssueContext";
import { insertMention } from "./mentions.js";
import { elementTitle } from "./element-context.js";
import HarnessIcon from "./HarnessIcon";
import QueuedMessages from "./QueuedMessages";
import "./message-queue.css";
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
  { value: "light", label: "浅色", labelEn: "Light" },
  { value: "dark", label: "深色", labelEn: "Dark" },
  { value: "system", label: "跟随系统", labelEn: "System" },
];
const environmentVisibilityKey = "agentflow.native-chat.environmentVisibility.v1";
const sessionApprovalScope = ({ id, projectId }) => `approval.session:${JSON.stringify([id, projectId || ""])}`;
const draftApprovalScope = (slot, projectId) =>
  slot.startsWith("issue:") ? `approval.${JSON.stringify([slot, projectId])}` : `approval.${slot}`;
const maxMessageAttachments = 8;
const incompleteDownload = /\.(?:crdownload|part|partial|download)$/i;
const workflowDraftRequest = "请把已确认的流程存为当前项目的 LOOP 草稿，交给我确认。";
const workflowDraftRequestEn = "Save the confirmed workflow as a LOOP draft for the current project for my review.";
const draftSnapshot = ({ text, attachments, references }) => JSON.stringify({ text, attachments, references });
const sidebarWidthKey = "agentflow.sidebarWidth";
const sidebarLayoutKey = "agentflow.sidebarLayoutVersion";
const sidebarLayoutVersion = "grasp-reference-v3";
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
    titleEn: "Quick project setup",
    description: "打算首次派发时，按需准备项目、仓库和模型，并选择默认流程。",
    descriptionEn: "Prepare a project, repository and model as needed, and select a default workflow before your first dispatch.",
    action: "新建或接入项目",
    actionEn: "Create or connect a project",
  },
  {
    id: "environment",
    icon: "terminal",
    tone: "violet",
    title: "检查运行环境",
    titleEn: "Check the runtime environment",
    description: "需要运行代码时，先检查 Agent 的执行机器、镜像和沙箱。",
    descriptionEn: "Before running code, check the agent's execution machine, image and sandbox.",
    action: "填入环境检查问题",
    actionEn: "Fill in an environment check request",
    prompt:
      "帮我检查当前项目的执行机器、镜像、环境脚本和沙箱，列出缺少的配置，并告诉我在哪里补齐。\n我要运行的仓库和命令：",
    promptEn: "Check this project's execution machine, image, environment scripts and sandbox. List any missing configuration and where to complete it.\nRepository and command to run:",
  },
  {
    id: "sop",
    icon: "workflow",
    tone: "green",
    title: "选用交付流程（LOOP）",
    titleEn: "Choose a delivery workflow (LOOP)",
    description: "为产品、宣发或研发任务安排角色分工、人工确认和交付产物。",
    descriptionEn: "Organize roles, human approvals and deliverables for product, promotion or development tasks.",
    action: "填入流程选择问题",
    actionEn: "Fill in a workflow selection request",
    prompt:
      "结合当前项目，帮我从内置的产品、前端和后端交付流程中选一套。请列出各步怎么分工，以及怎样派发和验收。\n我的需求和验收标准：",
    promptEn: "Help me choose a built-in product, frontend or backend delivery workflow for this project. Explain the roles for each step and how to dispatch and review the work.\nMy requirements and acceptance criteria:",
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
        <p className="reply-stopped">{t("本轮未完成", "Response incomplete")} · {message.unfinished}</p>
      ) : reply.stopped ? (
        <p className="reply-stopped">{t("已停止，以上是停止前的内容。", "Stopped. The content above was generated before stopping.")}</p>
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
            : t("已停止，以上是停止前的内容。", "Stopped. The content above was generated before stopping.")}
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
      else setError(t("保存会话名称失败", "Failed to save conversation name"));
    } catch (error) {
      setError(error.message);
    } finally {
      setSaving(false);
    }
  }

  return (
    <Dialog
      title={t("重命名会话", "Rename conversation")}
      onClose={onClose}
      footer={
        <>
          <button className="quiet-button" onClick={onClose}>{t("取消", "Cancel")}</button>
          <button className="primary-button" type="submit" form="rename-session" disabled={!title || saving}>
            {saving ? t("保存中…", "Saving…") : t("保存", "Save")}
          </button>
        </>
      }
    >
      <form id="rename-session" onSubmit={save} aria-busy={saving}>
        <label className="field">
          {t("会话名称", "Conversation name")}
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
  const sessionTitle = chat.session?.displayTitle || chat.session?.title || t("新对话", "New conversation");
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
    previousArtifacts = useRef({ id: null, ids: new Set(), baselined: false });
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
  visibleDraft.current = { key: draftKey, text, attachments, references };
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
      chat.setError(t("浏览器存储空间不足，草稿仍保留在当前页面。请移除较大的附件后重试。", "Browser storage is full. Your draft remains on this page; remove larger attachments and try again."));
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
    (chat.projectId && (chat.session?.projectName || chat.projectId)) ||
    t("个人对话", "Personal conversation");
  const protectsKnowledge = chat.session?.knowledgeRestricted ||
    chat.session?.knowledgeRefs?.length || chat.knowledgeRefs?.length;
  const linkViewable = chat.projectId && !chat.session?.runId && !protectsKnowledge;
  const conversationVisibility = chat.projectId
    ? t(`有项目访问权的用户可查看会话与已发送的附件。${linkViewable ? "其他登录用户持链接可只读查看。" : ""}`, `Users with project access can view the conversation and sent attachments.${linkViewable ? " Other signed-in users with the link can view them read-only." : ""}`)
    : t("个人对话和已发送的附件仅自己可见。", "Only you can see personal conversations and sent attachments.");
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
    (hasComposerExecutor && (selectedModel?.name || typedModel)?.replace(/^Claude-/, "").replace(/^GPT-/, "")) || t("模型", "Model");
  const hasConcreteModel = chat.models.some(({ id, disabled, unavailable }) =>
    !disabled && !unavailable && id && id !== "default" && id !== `${chat.executor}:default`);
  let modelCredentialAction;
  if (chat.executor && chat.user && !chat.user.isGuest) {
    if (chat.executor === "codebuddy") {
      modelCredentialAction = {
        label: chat.user.codeBuddyApiKeyConfigured ? t("管理个人 CodeBuddy Key", "Manage personal CodeBuddy key") : t("配置个人 CodeBuddy Key", "Configure personal CodeBuddy key"),
        hint: chat.sponsored ? t("当前可使用平台启用的共享模型。添加个人 Key 可使用个人账号的模型。", "Shared models enabled by the platform are available. Add a personal key to use models from your own account.") : "",
        run: () => openCredentialSettings("codeBuddyApiKey"),
      };
    } else if (!hasConcreteModel) {
      const runnerLogin = chat.modelCredentialSource === "执行机器本机登录";
      modelCredentialAction = {
        label: runnerLogin ? t("管理执行机器模型", "Manage execution machine models") : t("去添加模型", "Add a model"),
        hint: runnerLogin ? t("本机账号尚未提供具体模型。请检查 CLI 登录与账号模型目录。", "The local account has not provided any models. Check the CLI login and account model catalog.")
          : chat.canEnterCustomModel ? t("凭据尚未提供具体模型。可以输入模型 ID，或在个人配置中添加模型。", "The credentials have not provided any models. Enter a model ID or add a model in personal settings.")
            : t("该执行器尚未提供具体模型。请在个人配置检查凭据和模型目录。", "This executor has not provided any models. Check the credentials and model catalog in personal settings."),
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
  ).map((option) => ({
    ...option,
    label: option.id === "" ? t("个人对话", "Personal conversation") : option.label,
    description: option.id === "" ? t("不绑定项目", "Not linked to a project")
      : option.description === "绑定当前会话到此项目" ? t(option.description, "Link this conversation to this project")
      : option.description === "在此项目新开对话" ? t(option.description, "Start a new conversation in this project")
      : option.description,
    section: option.section === "未加入的项目" ? t(option.section, "Projects you haven't joined") : option.section,
  }));
  const projectActions = [
    {
      id: "new-project",
      label: t("新建或接入项目", "Create or connect a project"),
      icon: "plus",
      onSelect: () => setQuickAccessOpen(true),
    },
  ];
  function chooseProject(id) {
    const project = chat.projects.find((p) => p.id === id);
    if (project && !canChatInProject(project, chat.user)) {
      chat.setError(
        t(`你还不是「${project.name}」的成员，不能在这个项目里对话。请项目 Owner 把你加入项目，或先用「个人对话」。`, `You are not a member of “${project.name}” and cannot chat in this project. Ask the project owner to add you, or use a personal conversation.`),
      );
      return;
    }
    void chat.selectProject(id);
  }
  const currentStarter = starterDraft?.key === draftKey && text.startsWith(starterDraft.prompt)
    ? starterDraft : null;
  const isWorkflowDraftRequest = [workflowDraftRequest, workflowDraftRequestEn].some((prefix) => text.trimStart().startsWith(prefix));
  const canPrepareWorkflowDraft = Boolean(chat.projectId && chat.user && !chat.user.isGuest &&
    !chat.local && !chat.readOnly && !chat.session?.runId && !chat.session?.shared && !sessionLoading);
  function useStarter(starter) {
    const current = (currentStarter ? text.slice(currentStarter.prompt.length) : text).trim();
    setText(current ? `${starter.prompt}\n${current}` : starter.prompt);
    setStarterDraft({ ...starter, key: draftKey });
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
    let source = t("请使用我指定的会话文件或已确认的流程。如果来源不明确，先请我选择产物或上传文件。", "Use the conversation file I specified or the confirmed workflow. If the source is unclear, ask me to choose an artifact or upload a file first.");
    if (attachment)
      source = t(`以本会话已发布的文件 ${JSON.stringify(attachment.name)}（附件 ID ${attachment.id}）为准。`, `Use the file ${JSON.stringify(attachment.name)} published in this conversation (attachment ID ${attachment.id}).`);
    else if (workspacePath)
      source = t(`请读取本会话当前工作区中我选定的文件，工作区相对路径为 ${JSON.stringify(workspacePath)}。`, `Read the selected file in this conversation's workspace at relative path ${JSON.stringify(workspacePath)}.`);
    useStarter({
      prompt: [
        t(workflowDraftRequest, workflowDraftRequestEn),
        source,
        t("保留步骤、人工门禁及交付产物。核对现有项目角色与依赖，缺少信息时先请我确认，不要发布或启动流程。", "Preserve the steps, manual approval gates, and deliverables. Check existing project roles and dependencies; ask me to confirm any missing information first. Do not publish or start the workflow."),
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
    setAttachments(value.attachments || []);
    setReferences(value.references || []);
    draftOrigin.current = value.copiedFrom || null;
    draftReady.current = draftKey;
  }, [draftKey, chat.user?.id]);
  useEffect(() => {
    if (!chat.user || draftReady.current !== draftKey) return;
    persistDraft(draftKey, {
      text, attachments, references,
      ...(draftOrigin.current && { copiedFrom: draftOrigin.current }),
    });
  }, [text, attachments, references, draftKey, chat.user?.id]);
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
          ? `${value.text}${t("帮我澄清这个需求", "Help me clarify this requirement")}`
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
    const snapshot = draftSnapshot({ text, attachments, references });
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
      text,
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
          const { text, attachments, references } = stored;
          persistDraft(draftKey, { text, attachments, references });
        }
      }
    } else if (visible.key === savedDraftKey && draftReady.current === savedDraftKey &&
        !visible.text && !visible.attachments.length && !visible.references.length) {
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
      chat.setError(t("有文件尚未下载完成。请等待下载结束后再上传。", "Some files are still downloading. Wait for them to finish before uploading."));
    if (!completed.length) return;
    if (completed.length + attachments.length > maxMessageAttachments) {
      chat.setError(t("每轮最多上传 8 个文件。", "You can upload at most 8 files per message."));
      return;
    }
    const origin = visibleDraft.current.key;
    setUploading(true);
    const results = [];
    try {
      for (const file of completed) {
        if (file.size > 10 * 1024 * 1024) throw Error(t("单个附件不能超过 10 MB", "Each attachment must be 10 MB or smaller"));
        // Show the picture as soon as it is pasted or dropped. A filename
        // chip alone leaves people unable to tell which screenshot is queued.
        const previewURL =
          file.type?.startsWith("image/") && !chat.local
            ? URL.createObjectURL(file)
            : "";
        const slot = previewURL
          ? {
              id: localId("pending"),
              name: file.name || t("粘贴的图片", "Pasted image"),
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
                reject(Error("文件读取失败，请重新选择。"));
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
      chat.setError(t("每轮最多引用 12 个对象。", "You can reference at most 12 items per message."));
      return;
    }
    setReferences((old) => [...old, ref]);
    requestAnimationFrame(() => input.current?.focus());
  }
  const [sidebarTab, setSidebarTab] = useState("personal");
  const [scheduledGroupMode, setScheduledGroupMode] = useState("task");
  const [collapsedTasks, setCollapsedTasks] = useState({});
  const [expandedTasks, setExpandedTasks] = useState({});
  const [scheduleJobs, setScheduleJobs] = useState([]);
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
      chat.setError(err?.message || t("立即执行定时任务失败", "Failed to run scheduled task now"));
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
        title={sessionTooltip(s, { projectName: options.projectName, replyLabel: status.label })}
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
        <span>{options.label || s.displayTitle || s.title || t("新对话", "New conversation")}</span>
        {!options.hideScheduledTag && scheduledSession(s) ? (
          <span className="session-project-tag session-source-tag" title={t("定时任务产生的会话", "Conversation created by a scheduled task")}>
            {t("定时", "Scheduled")}
          </span>
        ) : null}
        {options.projectName ? (
          <span className="session-project-tag">{options.projectName}</span>
        ) : null}
        {runState ? (
          <span
            className="session-run"
            data-run-state={runState.state}
            title={t(`运行状态：${runState.label}`, `Run status: ${runState.label}`)}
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
            {pinned.includes(s.id) ? t("取消置顶", "Unpin") : t("置顶", "Pin")}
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
              {t("重命名", "Rename")}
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
                {archived ? t("恢复会话", "Restore conversation") : t("归档", "Archive")}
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
                {t("删除", "Delete")}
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
          aria-label={t("LoopForge 首页", "LoopForge home")}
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
          label={sidebar ? t("隐藏会话侧边栏", "Hide conversation sidebar") : t("显示会话侧边栏", "Show conversation sidebar")}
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
                <span className="conversation-status-chip" title={t("等待你批准外部写入", "Waiting for you to approve an external write")}>
                  {t("待审批", "Awaiting approval")}
                </span>
              ) : null}
              <button
                disabled={!canRenameSession}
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
                  label={t("重命名会话", "Rename conversation")}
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
                  title={t(`本对话使用 ${pinnedExecutor.label}，对话开始后不能切换 CLI；换 CLI 请新建对话`, `This conversation uses ${pinnedExecutor.label}. To switch CLI, start a new conversation.`)}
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
                {chat.projectId ? t("项目可见", "Visible to project") : t("仅自己可见", "Only visible to you")}
                <span className="sr-only">{conversationVisibility}</span>
              </span> : null}
              {chat.local ? <span className="preview-badge">{t("示例", "Example")}</span> : null}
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
                    title={t(`当前项目：${projectName}，点击切换项目`, `Current project: ${projectName}. Click to switch projects`)}
                    aria-label={t(`当前项目：${projectName}，切换项目`, `Current project: ${projectName}. Switch projects`)}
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
                    <span>{projectName}</span>
                    <HarnessIcon name="chevron-down" size={11} interactive={false} />
                  </button>
                  <SelectMenu
                    open={menu?.type === "header-project"}
                    label={t("切换项目", "Switch project")}
                    value={chat.projectId}
                    options={projectOptions}
                    onSelect={chooseProject}
                    onClose={closeMenu}
                    anchorRef={headerProjectPicker}
                    searchable
                    emptyText={t("没有匹配的项目", "No matching projects")}
                    actions={projectActions}
                  />
                </div>
              ) : null}
              {!chat.local && !chat.readOnly && chat.projectId && !chat.sandboxLocked ? <button className="context-pill knowledge-picker" type="button" title={t("关联我的知识库：会话回答时只读检索所选个人知识库连接器", "Link my knowledge bases: selected personal connectors are searched read-only when responding")} aria-label={t("关联我的知识库", "Link my knowledge bases")} onClick={()=>window.editKnowledgeRefs(chat.projectId,chat.knowledgeRefs,chat.saveKnowledgeRefs)}><HarnessIcon name="layers" size={13} interactive={false} /><span>{t("知识库", "Knowledge bases")}{chat.knowledgeRefs?.length ? " · "+chat.knowledgeRefs.length : ""}</span><HarnessIcon name="chevron-down" size={12} interactive={false} /></button> : null}
              {showEnvironmentPicker ? <SandboxPicker chat={chat} onCreate={() => navigate("sandboxes", { action: "create", projectId: chat.projectId })} /> : null}
              <Participants session={chat.session} users={chat.users} />
            </>
          ) : null}
          {conversationStarted && workspaceRunId ? (
            <button
              type="button"
              className={`panel-toggle changes-toggle ${panel && panelView === "changes" ? "active" : ""}`}
              title={t("查看本次会话的代码改动", "View code changes in this conversation")}
              aria-label={t(`查看改动，共 ${workspaceChanges.files.length} 个文件`, `View changes in ${workspaceChanges.files.length} files`)}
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
              <span className="changes-toggle-label">{t("改动", "Changes")}</span>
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
            aria-label={t("查看会话产物", "View conversation artifacts")}
            aria-expanded={panel}
            aria-controls="conversation-artifacts"
            aria-describedby={!panel && artifactUnread ? "artifact-unread-description" : undefined}
            title={t("查看会话产物", "View conversation artifacts")}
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
              <span className="sr-only" id="artifact-unread-description">{t(`${artifactUnread} 个新产物`, `${artifactUnread} new artifacts`)}</span>
            ) : null}
          </button> : null}
        </div>
      </header>
      {sidebarPresence.mounted ? (
        <aside
          id="conversation-navigation"
          className="conversation-sidebar"
          aria-label={t("会话导航", "Conversation navigation")}
          inert={!sidebar}
          aria-hidden={!sidebar || undefined}
        >
          <div className="sidebar-create-row">
            <button className="new-chat-button" onClick={startNewChat} title={t("新对话 · Ctrl/⌘ ⇧ O", "New conversation · Ctrl/⌘ ⇧ O")}>
              <HarnessIcon name="edit" size={17} />
              <span>{t("新对话", "New conversation")}</span>
            </button>
            <IconButton
              label={t("搜索会话", "Search conversations")}
              onClick={() => setDialog({ type: "search" })}
            >
              <HarnessIcon name="search" size={16} />
            </IconButton>
            <div className="menu-anchor">
              <IconButton
                label={t("筛选会话", "Filter conversations")}
                aria-haspopup="menu"
                aria-expanded={menu?.type === "filter"}
                onClick={() =>
                  setMenu(menu?.type === "filter" ? null : { type: "filter" })
                }
              >
                <HarnessIcon name="filter" size={14} />
              </IconButton>
              {menu?.type === "filter" ? (
                <Menu label={t("筛选会话", "Filter conversations")} className="sidebar-filter-menu" onClose={closeMenu}>
                  <button
                    role="menuitemradio"
                    aria-checked={!archived && !mineOnly}
                    onClick={() => {
                      setArchived(false);
                      setMineOnly(false);
                      closeMenu();
                    }}
                  >
                    {t("最近的会话", "Recent conversations")}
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
                    {t("已归档", "Archived")}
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
                    {t("仅我参与的对话", "Conversations I participate in")}
                    {mineOnly ? <HarnessIcon name="check" size={14} /> : null}
                  </button>
                </Menu>
              ) : null}
            </div>
          </div>
          <SlidingTabs
            className="sidebar-bucket-tabs"
            aria-label={t("会话来源分栏", "Conversation source")}
          >
            <button
              type="button"
              role="tab"
              aria-selected={sidebarTab === "personal"}
              className={`sidebar-bucket-tab ${sidebarTab === "personal" ? "active" : ""}`}
              onClick={() => setSidebarTab("personal")}
            >
              <span>{t("个人", "Personal")}</span>
              {sidebarTab !== "personal" && sidebarTabBadges.personal.unread > 0 ? (
                <span
                  className="sidebar-tab-dot"
                  data-tone="unread"
                  title={t(`${sidebarTabBadges.personal.unread} 条未读`, `${sidebarTabBadges.personal.unread} unread`)}
                  aria-label={t(`${sidebarTabBadges.personal.unread} 条未读`, `${sidebarTabBadges.personal.unread} unread`)}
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
              <span>{t("定时任务", "Scheduled tasks")}</span>
              {sidebarTabBadges.scheduled.running > 0 ? (
                <span
                  className="sidebar-tab-dot"
                  data-tone="running"
                  title={t(`${sidebarTabBadges.scheduled.running} 个运行中`, `${sidebarTabBadges.scheduled.running} running`)}
                  aria-label={t(`${sidebarTabBadges.scheduled.running} 个运行中`, `${sidebarTabBadges.scheduled.running} running`)}
                />
              ) : sidebarTabBadges.scheduled.failed > 0 ? (
                <span
                  className="sidebar-tab-dot"
                  data-tone="failed"
                  title={t(`${sidebarTabBadges.scheduled.failed} 个失败`, `${sidebarTabBadges.scheduled.failed} failed`)}
                  aria-label={t(`${sidebarTabBadges.scheduled.failed} 个失败`, `${sidebarTabBadges.scheduled.failed} failed`)}
                />
              ) : sidebarTab !== "scheduled" && sidebarTabBadges.scheduled.unread > 0 ? (
                <span
                  className="sidebar-tab-dot"
                  data-tone="unread"
                  title={t(`${sidebarTabBadges.scheduled.unread} 条未读`, `${sidebarTabBadges.scheduled.unread} unread`)}
                  aria-label={t(`${sidebarTabBadges.scheduled.unread} 条未读`, `${sidebarTabBadges.scheduled.unread} unread`)}
                />
              ) : null}
            </button>
          </SlidingTabs>
          <div className="session-list">
            {sidebarTab === "scheduled" ? (
              <>
                <div className="sidebar-subbar">
                  <div className="sidebar-mode-pills" role="group" aria-label={t("定时会话视图", "Scheduled conversation view")}>
                    <button
                      type="button"
                      className={scheduledGroupMode === "task" ? "active" : ""}
                      onClick={() => setScheduledGroupMode("task")}
                    >
                      {t("按任务", "By task")}
                    </button>
                    <button
                      type="button"
                      className={scheduledGroupMode === "timeline" ? "active" : ""}
                      onClick={() => setScheduledGroupMode("timeline")}
                    >
                      {t("按项目", "By project")}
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
                    {t("+ 新建", "+ New")}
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
                          aria-label={t(`定时任务 ${group.title} 的会话`, `Conversations for scheduled task ${group.title}`)}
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
                              <span title={`${group.title} · ${group.projectName}`}>
                                {group.title}
                              </span>
                              {group.fixedSession ? (
                                <span className="session-project-tag">{t("同会话", "Same conversation")}</span>
                              ) : null}
                            </button>
                            <div className="sidebar-task-actions">
                              {group.taskId ? (
                                <>
                                  <button
                                    type="button"
                                    className="sidebar-task-quick is-run"
                                    title={t("立即执行一次", "Run once now")}
                                    aria-label={t(`立即执行 ${group.title}`, `Run ${group.title} now`)}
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
                                    title={t("任务设置", "Task settings")}
                                    aria-label={t(`打开 ${group.title} 设置`, `Open settings for ${group.title}`)}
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
                                <span className="sidebar-tab-dot" data-tone="running" title={t("运行中", "Running")} />
                              ) : group.failed ? (
                                <span className="sidebar-tab-dot" data-tone="failed" title={t("执行失败", "Run failed")} />
                              ) : group.unread > 0 ? (
                                <span className="sidebar-tab-dot" data-tone="unread" title={t(`${group.unread} 条未读`, `${group.unread} unread`)} />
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
                                  {t(`展开其余 ${hidden} 条`, `Show ${hidden} more`)}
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
                                  {t("收起", "Show less")}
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
                        {chat.ready ? t("还没有定时任务会话", "No scheduled conversations yet") : t("正在连接…", "Connecting…")}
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
                          {chat.ready ? t("还没有定时任务会话", "No scheduled conversations yet") : t("正在连接…", "Connecting…")}
                        </p>
                      </div>
                    )}
                  </>
                )}
              </>
            ) : (
              <>
                {archived ? <div className="section-label">{t("已归档", "Archived")}</div> : null}
                {!archived && sidebarSections.pinnedSessions.length ? (
                  <SidebarSection
                    className="sidebar-pinned"
                    title={t("置顶", "Pinned")}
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
                              {t(`展开其余 ${hidden} 条`, `Show ${hidden} more`)}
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
                              {t("收起", "Show less")}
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
                          ? t("还没有归档会话", "No archived conversations yet")
                          : mineOnly
                            ? t("还没有你参与的会话", "No conversations you participate in yet")
                            : t("还没有会话", "No conversations yet")
                        : t("正在连接…", "Connecting…")}
                    </p>
                  </div>
                ) : null}
              </>
            )}
          </div>
          {sidebarTab === "scheduled" ? (
            <div className="sidebar-bucket-footer">
              <span>{t(`${scheduleJobs.filter((j) => j.skipDispatch && j.enabled).length} 个任务启用中`, `${scheduleJobs.filter((j) => j.skipDispatch && j.enabled).length} tasks enabled`)}</span>
              <button
                type="button"
                onClick={() => navigate("aiSchedules", { projectId: chat.projectId })}
              >
                {t("管理定时任务 ↗", "Manage scheduled tasks ↗")}
              </button>
            </div>
          ) : null}
        </aside>
      ) : null}
      <main
        className={`conversation-main ${!chat.activeId ? "empty-conversation" : ""}`}
      >
        {isViewingScheduled && activeSessionSummary?.taskId ? (
          <div className="scheduled-context-banner" role="region" aria-label={t("定时任务信息", "Scheduled task information")}>
            <div className="scheduled-context-meta">
              <HarnessIcon name="clock" size={14} />
              <b>{activeScheduleJob?.name || activeSessionSummary.title || t("AI 定时任务", "AI scheduled task")}</b>
              {activeScheduleJob?.cron || activeScheduleJob?.intervalSec ? (
                <span>
                  · {activeScheduleJob.cron || t(`每 ${Math.max(1, Math.round((activeScheduleJob.intervalSec || 3600) / 60))} 分钟`, `Every ${Math.max(1, Math.round((activeScheduleJob.intervalSec || 3600) / 60))} minutes`)}
                </span>
              ) : null}
              {activeScheduleJob?.sessionMode === "fixed" ? <span>· {t("固定同一会话", "Fixed conversation")}</span> : null}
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
                  ? t("执行中…", "Running…")
                  : t("立即再跑一次", "Run again now")}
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
                {t("任务设置", "Task settings")}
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
                {t("执行记录 ↗", "Run history ↗")}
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
                            <span>
                              {
                                authorFor(message, chat.session, chat.users)
                                  .name
                              }
                            </span>
                            <MessageTime messages={messages} index={index} />
                          </div>
                          <div className="user-bubble">{message.content}</div>
                          {message.references?.length ? (
                            <div className="message-references">
                              {message.references.map((ref) => (
                                <span
                                  key={ref.type + ref.id}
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
                                  label={t("编辑消息", "Edit message")}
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
                                  label={t("从此处创建分支", "Create branch from here")}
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
                              label={t("复制消息", "Copy message")}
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
                          return <div key={a.id} className="workflow-document">
                            {file}
                            <button type="button" disabled={uploading || chat.busy}
                              aria-label={t(`存为流程草稿 ${a.name}`, `Save as workflow draft ${a.name}`)} onClick={() => prepareWorkflowDraft({ attachment: a })}>
                              <HarnessIcon name="workflow" size={13} />
                              {t("存为流程草稿", "Save as workflow draft")}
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
                            label={t("复制回复", "Copy reply")}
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
                    name: run.workflowSnapshot?.name || t("LOOP 运行", "LOOP run"),
                    nodeId,
                  })
                }
                onAsk={(item) => {
                  setText(
                    t(`运行 ${item.runId} 的「${item.nodeName}」节点${item.kind === "failed" ? "失败了" : "在等待人工确认"}，帮我分析具体卡在哪里、原因是什么、需要谁做什么。`, `Node “${item.nodeName}” in run ${item.runId} ${item.kind === "failed" ? "failed" : "is awaiting manual approval"}. Help me analyze where it is blocked, why, and who needs to do what.`),
                  );
                  input.current?.focus();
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
                <span role={cliInstalled ? "status" : "alert"}>{chat.error}</span>
                <CredentialAction text={chat.error} />
                <CLIInstallAction text={chat.error} onResult={chat.adoptCLIInstall} />
                <IconButton label={t("关闭提示", "Dismiss notice")} onClick={() => chat.setError("")}> 
                  <HarnessIcon name="close" size={15} />
                </IconButton>
              </div>
            ) : null}
            {chat.missingServerCLI && !chat.busy && (!chat.error || cliInstalled) && !chat.readOnly ? (
              <div className="runtime-cli-notice">
                <HarnessIcon name="terminal" size={16} aria-hidden="true" />
                <span role="status">{t(`${chat.missingServerCLI.name} 未安装在平台服务器上。${chat.missingServerCLI.serverInstallable ? "" : "请联系管理员安装。"}`, `${chat.missingServerCLI.name} is not installed on the platform server.${chat.missingServerCLI.serverInstallable ? "" : " Contact an administrator to install it."}`)}</span>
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
                <span>{t("添加一个执行器即可开始对话", "Add an executor to start a conversation")}</span>
                <button
                  type="button"
                  onClick={() => openCredentialSettings("executors")}
                >
                  {t("新增执行器", "Add executor")}
                </button>
              </div>
            ) : null}
            {chat.readOnly ? (
              <div className="readonly-notice" role="status">
                <HarnessIcon name="eye" size={16} aria-hidden="true" />
                <span>
                  {t(`你不是「${projectName}」的成员，只能查看这个会话。加入项目后可以继续聊。`, `You are not a member of “${projectName}” and can only view this conversation. Join the project to continue chatting.`)}
                </span>
              </div>
            ) : (
              <div
                className="composer-stack"
                onDragOver={(e) => e.preventDefault()}
                onDrop={(e) => {
                  e.preventDefault();
                  void upload([...e.dataTransfer.files]);
                }}
              >
                {isWorkflowDraftRequest ? (
                  <p className="home-starter-guidance" role="status">{t("本条消息将生成待确认的 LOOP 草稿。核对后可保存到流程设计器。", "This message will generate a LOOP draft for review. You can save it to the workflow designer after checking it.")}</p>
                ) : null}
                {!conversationStarted ? (
                <div className="composer-context">
                  <ExecutionMachinePicker chat={chat} onManage={() => navigate("runners")} />
                  <ChevronRightSmall />
                  <div className="menu-anchor">
                    <button
                      ref={projectPicker}
                      className={`context-pill project-picker${chat.projectId ? "" : " is-unset"}`}
                      title={t(`需求、仓库、角色和 LOOP 随项目切换。 ${conversationVisibility}`, `Requirements, repositories, roles and LOOPs change with the project. ${conversationVisibility}`)}
                      aria-label={t("选择项目", "Select project")}
                      aria-haspopup="listbox"
                      aria-expanded={menu?.type === "project"}
                      onClick={() =>
                        setMenu(
                          menu?.type === "project" ? null : { type: "project" },
                        )
                      }
                    >
                      <HarnessIcon name="folder" size={14} />
                      <span>
                        {chat.projectId
                          ? projectName
                          : chat.activeId
                            ? t("绑定项目", "Bind project")
                            : t("选择项目", "Select project")}
                      </span>
                      <HarnessIcon name="chevron-down" size={12} />
                    </button>
                    <SelectMenu
                      open={menu?.type === "project"}
                      label={t("项目", "Project")}
                      value={chat.projectId}
                      options={projectOptions}
                      onSelect={chooseProject}
                      onClose={closeMenu}
                      anchorRef={projectPicker}
                      searchable
                      emptyText={t("没有匹配的项目", "No matching projects")}
                      actions={projectActions}
                    />
                  </div>
                  {showEnvironmentPicker && chat.projectId ? <ChevronRightSmall /> : null}
                  {!chat.local && !chat.readOnly && chat.projectId && !chat.sandboxLocked ? <button className="context-pill knowledge-picker" type="button" title={t("关联我的知识库：会话回答时只读检索所选个人知识库连接器", "Link my knowledge bases: selected personal connectors are searched read-only when responding")} aria-label={t("关联我的知识库", "Link my knowledge bases")} onClick={()=>window.editKnowledgeRefs(chat.projectId,chat.knowledgeRefs,chat.saveKnowledgeRefs)}><HarnessIcon name="layers" size={13} interactive={false} /><span>{t("知识库", "Knowledge bases")}{chat.knowledgeRefs?.length ? " · "+chat.knowledgeRefs.length : ""}</span><HarnessIcon name="chevron-down" size={12} interactive={false} /></button> : null}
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
                  {attachments.length || pendingAttachments.length ? (
                    <div className="composer-attachments">
                      {pendingAttachments.map((a) => (
                        <span
                          key={a.id}
                          className="composer-attachment-thumb is-uploading"
                          title={t(`正在上传 ${a.name}`, `Uploading ${a.name}`)}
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
                              title={t(`${a.name} · 点击查看大图`, `${a.name} · Click to enlarge`)}
                              aria-label={t(`查看图片 ${a.name}`, `View image ${a.name}`)}
                              onClick={() =>
                                setImagePreview({ src: url, name: a.name })
                              }
                            >
                              <img src={attachmentThumbnailURL(url, a.mimeType)} alt={a.name} />
                            </button>
                            <button
                              type="button"
                              className="composer-attachment-remove"
                              aria-label={t(`移除 ${a.name}`, `Remove ${a.name}`)}
                              title={t(`移除 ${a.name}`, `Remove ${a.name}`)}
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
                              aria-label={t(`移除 ${a.name}`, `Remove ${a.name}`)}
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
                    canManageIssue={!!chat.projectId && !chat.busy && (!chat.activeId || !!chat.session) && !chat.session?.shared && !chat.readOnly}
                    onManageIssue={() => {
                      setMention(null);
                      setIssueContextOpen(true);
                    }}
                    textareaProps={{
                      "aria-label": t("消息", "Message"),
                      rows: 2,
                      placeholder: chat.activeId ? t("告诉我接下来想做点什么", "Tell me what you'd like to do next") : t("聊聊你的想法，或交给我一件事", "Share an idea or give me a task"),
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
                        label={t("添加", "Add")}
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
                          label={t("添加到消息", "Add to message")}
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
                            {t("上传图片或文件", "Upload images or files")}
                          </button>
                          <button role="menuitem" onClick={() => {
                            referenceInput.current?.openReferences();
                            closeMenu();
                          }}>
                            <HarnessIcon name="connector" size={15} />
                            {t("引用项目资产", "Reference project assets")}
                          </button>
                          {canPrepareWorkflowDraft ? <button role="menuitem" onClick={() => prepareWorkflowDraft()}>
                            <HarnessIcon name="workflow" size={15} />
                            {t("从 SOP 文件生成 LOOP 草稿", "Generate a LOOP draft from an SOP file")}
                          </button> : null}
                          <button role="menuitem" onClick={() => {
                            closeMenu();
                            setDialog({ type: "advanced" });
                          }}>
                            <HarnessIcon name="settings" size={15} />
                            {t("高级设置", "Advanced settings")}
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
                      label={t("思考强度", "Reasoning effort")}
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
                      <span className="upload-status">{t("上传中…", "Uploading…")}</span>
                    ) : null}
                    {chat.busy ? (
                      <button
                        className="send-button stop"
                        aria-label={t("停止生成", "Stop generation")}
                        title={t("停止并保留已经生成的内容；排队的消息会暂停发送", "Stop and keep generated content; queued messages will be paused")}
                        disabled={
                          chat.submitting || chat.stopping || chat.generation?.status !== "running"
                        }
                        onClick={chat.stop}
                      >
                        <HarnessIcon name="chat-stop" size={14} />
                      </button>
                    ) : null}
                    {!chat.busy || text.trim() || attachments.length ? (
                      <button
                        className="send-button"
                        aria-label={chat.busy ? t("排队发送", "Queue message") : t("发送消息", "Send message")}
                        title={chat.busy ? t("当前回复结束后自动发送", "Send automatically after the current reply") : undefined}
                        disabled={
                          !chat.ready ||
                          !!chat.session?.messagesPartial ||
                          !hasComposerExecutor ||
                          !!chat.missingServerCLI ||
                          chat.submitting ||
                          chat.machineSaving ||
                          composerLoading ||
                          (!text.trim() && !attachments.length) ||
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
            )}
          </div>
        </div>
        {!chat.activeId && !chat.readOnly ? (
          <section className="home-starters" aria-label={t("可以这样开始", "Ways to get started")}>
            <div className="home-section-heading">
              <button className="quiet-button" type="button" onClick={() => setDialog({ type: "delivery-example" })}>
                {t("查看交付示例", "View delivery example")}
              </button>
            </div>
            <div className="home-starter-grid">
              {homeStarters.map((starter, index) => (
                <button
                  type="button"
                  className={`home-starter home-starter-${starter.tone}`}
                  data-starter={starter.id}
                  key={starter.id || starter.title}
                  style={{ "--card-index": index }}
                  onClick={() => handleStarter({ ...starter, prompt: starter.promptEn ? t(starter.prompt, starter.promptEn) : starter.prompt })}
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
                  <strong>{t(starter.title, starter.titleEn)}</strong>
                  <span className="home-starter-description">
                    {t(starter.description, starter.descriptionEn)}
                  </span>
                  <span className="home-starter-action">
                    {starter.id === "quick-access" && completedSetupProject && completedSetupProject === chat.projectId
                      ? t("本项目已完成接入 · 查看配置", "Project setup complete · View configuration")
                      : starter.id === "quick-access" && currentProject?.workflowId && currentProject?.defaultRepositoryId
                        ? t("已绑定仓库和流程 · 查看配置", "Repository and workflow connected · View configuration")
                      : currentStarter?.id === starter.id
                        ? t("已填入 · 补充后发送", "Added · Complete and send")
                        : !chat.projectId && starter.id !== "quick-access"
                          ? t("先选择项目", "Select a project first")
                          : t(starter.action, starter.actionEn)}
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
              search: t("搜索会话", "Search conversations"),
              delete: t("删除会话", "Delete conversation"),
              edit: dialog.fork ? t("创建分支", "Create branch") : t("编辑消息", "Edit message"),
              settings: t("设置", "Settings"),
              advanced: t("高级设置", "Advanced settings"),
              "delivery-example": t("查看交付示例", "View delivery example"),
            }[dialog.type]
          }
          onClose={closeDialog}
          footer={
            ["edit", "delete"].includes(dialog.type) ? (
              <>
                <button className="quiet-button" onClick={closeDialog}>
                  {t("取消", "Cancel")}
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
                    ? t("删除", "Delete")
                    : dialog.fork
                      ? t("创建并继续", "Create and continue")
                      : t("保存并重新生成", "Save and regenerate")}
                </button>
              </>
            ) : dialog.type === "advanced" ? (
              <button className="primary-button" onClick={closeDialog}>{t("完成", "Done")}</button>
            ) : null
          }
        >
          {dialog.type === "search" ? (
            <>
              <label className="dialog-search">
                <HarnessIcon name="search" size={17} />
                <input
                  autoFocus
                  aria-label={t("搜索会话标题、项目或消息", "Search conversation titles, projects or messages")}
                  placeholder={t("搜索标题、项目或消息", "Search titles, projects or messages")}
                  maxLength={120}
                  value={searchQuery}
                  onChange={(e) => setSearchQuery(e.target.value)}
                />
              </label>
              <p className="session-search-scope">{t("搜索所有可见会话，包含个人对话、项目对话和已归档会话。", "Search all visible conversations, including personal, project and archived conversations.")}</p>
              {canSearchMessages && !transcriptResult ? <p className="session-search-scope" role="status">{t("正在搜索消息…", "Searching messages…")}</p> : null}
              {transcriptResult?.failed ? <p className="session-search-scope" role="alert">{t("消息搜索失败，当前显示标题和项目匹配。编辑搜索词可重试。", "Message search failed; showing title and project matches. Edit the search to retry.")}</p> : null}
              <div className="search-results">
                {searchGroups.map((group) => (
                  <section
                    key={group.projectId}
                    aria-label={t(`${group.name}的搜索结果`, `Search results for ${group.name}`)}
                  >
                    <div className="date-label">{group.name}</div>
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
                          {s.displayTitle || s.title}
                          <small>
                            {sessionProjectName(s.projectId, chat.projects)}
                            {s.archived ? t(" · 已归档", " · Archived") : ""}
                            {messageMatches.has(s.id) ? t(" · 消息正文匹配", " · Message match") : ""}
                          </small>
                        </span>
                      </button>
                    ))}
                  </section>
                ))}
                {!searchGroups.length && (!canSearchMessages || transcriptResult) ? (
                  <p className="end-label">{t("没有匹配的会话", "No matching conversations")}</p>
                ) : null}
              </div>
            </>
          ) : dialog.type === "delivery-example" ? (
            <>
              <p>{t("以产品发布为例，把“准备下周发布”拆成可核对的步骤。", "For a product launch, break ‘prepare next week's release’ into reviewable steps.")}</p>
              <ol>
                <li>{t("说明发布内容、受众及上线日期。", "Describe the release, audience and launch date.")}</li>
                <li>{t("让流程角色起草公告和发布计划，由负责人确认。", "Have workflow roles draft an announcement and release plan for the owner to approve.")}</li>
                <li>{t("确认后输出发布清单，列明渠道、时间、责任人和回退步骤。", "After approval, produce a release checklist with channels, timing, owners and rollback steps.")}</li>
              </ol>
              <p className="muted">{t("示例仅供查看，无需配置执行器、仓库或执行机器。", "This example is for reference only; no executor, repository or execution machine is required.")}</p>
            </>
          ) : dialog.type === "delete" ? (
            <p>
              {t(`删除“${dialog.session.title}”的聊天记录？本对话里还没提交 MR 的需求单会一并删除，已提交 MR 的需求和已保存的 LOOP 会保留。`, `Delete the chat history for “${dialog.session.title}”? Requirements without a submitted MR in this conversation will also be deleted. Requirements with submitted MRs and saved LOOPs will be retained.`)}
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
                  ? t("创建独立分支，保留原会话。", "Create a separate branch and keep the original conversation.")
                  : t("这条消息之后的对话会重新生成，已执行的平台操作不会因此撤回。", "The conversation after this message will be regenerated; platform actions already performed will not be undone.")}
              </p>
            </>
          ) : dialog.type === "advanced" ? (
            <>
              <p className="muted">{t("默认自动使用项目配置的环境，无需选择。以下设置只影响你的界面。", "By default, the project’s configured environment is used automatically. These settings affect only your interface.")}</p>
              <label className="settings-row">
                <span>{t("显示运行环境选择", "Show runtime environment selection")}</span>
                <HarnessSelect
                  ariaLabel={t("高级环境选项", "Advanced environment options")}
                  value={showEnvironmentPicker ? "show" : "hide"}
                  onChange={(e) => changeEnvironmentVisibility(e.target.value === "show")}
                  options={[{ value: "hide", label: t("隐藏（默认）", "Hidden (default)") }, { value: "show", label: t("显示", "Show") }]}
                />
              </label>
              <p className="muted">{t("开启后，可在项目旁调整对话的运行环境。隐藏入口不会改变已选环境或已有工作区。", "When enabled, adjust the conversation's runtime environment next to the project. Hiding this control does not change the selected environment or existing workspaces.")}</p>
            </>
          ) : dialog.type === "settings" ? (
            <>
              <label className="settings-row">
                <span>{t("外观", "Appearance")}</span>
                <HarnessSelect
                  value={theme}
                  ariaLabel={t("外观", "Appearance")}
                  onChange={(e) => setTheme(e.target.value)}
                  options={THEME_OPTIONS.map(({ labelEn, ...option }) => ({ ...option, label: t(option.label, labelEn) }))}
                />
              </label>
              <button
                className="settings-row"
                onClick={() => navigate("settings")}
              >
                <span>{t("个人配置与模型凭据", "Personal settings and model credentials")}</span>
                <ChevronRightSmall />
              </button>
              <button
                className="settings-row"
                onClick={() => navigate("runners")}
              >
                <span>{t("执行机器", "Execution machines")}</span>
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
