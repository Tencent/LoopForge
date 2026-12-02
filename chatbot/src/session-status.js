import { language, t } from "./i18n.js";

const states = {
  running: { state: "running", label: "正在回复", icon: "arc-spinner", busy: true },
  // An external write is paused until the speaker answers: a still clock, not
  // a spinner, because nothing is running while the turn waits for a person.
  waiting_approval: { state: "waiting_approval", label: "待审批", icon: "pending-approval" },
  // 回复结束不再画勾：侧栏只提示进行中、异常和待接话的状态，
  // 避免每行都挂一个表示“已回复”的对勾。
  completed: { state: "completed", label: "回复完成" },
  failed: { state: "failed", label: "回复失败", icon: "alert" },
  // 手动停止和回复完成一样是结束状态：侧栏不再挂停止方块，
  // 否则被停过的会话会一直留着一个像“还能再点一次”的停止图标。
  cancelled: { state: "cancelled", label: "已停止回复" },
  interrupted: { state: "interrupted", label: "回复已中断", icon: "warning" },
  idle: { state: "idle", label: "当前没有生成中的回复", icon: "chat" },
};

// A generation describes a model reply, never the completion of a project/task.
// Only the selected session supplies live generation/submission information.
// Pending external writes only count while a turn is still running: once it
// ends there is nothing left to approve.
const stateLabelsEn = {
  running: "Replying", waiting_approval: "Awaiting approval", completed: "Reply complete",
  failed: "Reply failed", cancelled: "Reply stopped", interrupted: "Reply interrupted",
  idle: "No reply in progress", unread: "Unread reply",
};

function localizedReplyState(state) {
  return language() === "en" ? { ...state, label: stateLabelsEn[state.state] } : state;
}

export function sessionReplyStatus(session, { generation, busy = false, approvalCount = 0 } = {}) {
  const matching = generation && (!generation.sessionId || generation.sessionId === session.id);
  const value = busy
    ? approvalCount > 0
      ? "waiting_approval"
      : "running"
    : (matching && generation.status) || session.generationStatus;
  return localizedReplyState(states[value === "canceled" ? "cancelled" : value] || states.idle);
}

// A completed reply the reader has not opened yet carries a blue dot, as in
// Codex; once read, a completed row is quiet again.
const unreadState = { state: "unread", label: "有新回复未读", dot: true };

export function sidebarReplyStatus(status, unread = false) {
  return unread && status.state === "completed" ? localizedReplyState(unreadState) : status;
}

// Run sessions only earn a chip while something needs the reader: a running
// LOOP, a run waiting for a person, or a failure. Finished runs stay quiet; the
// title already says which LOOP they belong to.
const runStates = {
  running: { state: "running", label: "运行中" },
  waiting: { state: "waiting", label: "待处理" },
  failed: { state: "failed", label: "失败" },
};

const runLabelsEn = {
  "运行中": "Running", "待处理": "Awaiting action", "已完成": "Completed",
  "运行失败": "Run failed", "已取消": "Cancelled", "排队中": "Queued", "失败": "Failed",
};

function runLabel(label) {
  return language() === "en" ? runLabelsEn[label] || label : label;
}

export function runSessionState(session) {
  if (!session?.shared || !session?.runId) return null;
  const state = runStates[session.runStatus];
  if (!state) return null;
  return { ...state, label: runLabel(session.runStatusLabel || state.label) };
}

// The hover text of a history row. A run conversation's title says what the
// run does, so its LOOP and run state are named here instead of in the row.
export function sessionTooltip(session, { projectName = "", replyLabel = "" } = {}) {
  const run = Boolean(session?.shared && session?.runId);
  const title = session?.displayTitle || session?.title || t("新对话", "New conversation");
  const sop = run && session.sopName && !title.includes(session.sopName) ? session.sopName : "";
  return [title, projectName, sop, run ? runLabel(session.runStatusLabel || replyLabel) : replyLabel]
    .filter(Boolean)
    .join(" · ");
}
