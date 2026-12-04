import { chatT, chatLocale } from "./locale.js";
import { useEffect, useMemo, useState } from "react";
import { api, parseReply } from "./api.js";

export const loopRunStatus = {
  succeeded: "已完成", running: "运行中", waiting: "待确认",
  waiting_approval: "待确认", pending: "待执行", queued: "排队中",
  failed: "失败", canceled: "已取消", cancelled: "已取消",
  skipped: "已跳过", paused: "已暂停",
};

export function loopRunStatusLabel(item, { step = false } = {}) {
  if (item?.pauseRequested) return loopRunStatus.paused;
  if (step && item?.status === "waiting_approval" && item.activity?.includes("用户暂停"))
    return loopRunStatus.paused;
  if (step && item?.status === "succeeded")
    return /^人工(?:通过|跳过)/.test(item.activity || "") ? "人工跳过" : "执行完成";
  return loopRunStatus[item?.status] || item?.status;
}

export function openLoopRun(runId) {
  if (window.parent !== window) {
    window.parent.postMessage(
      { type: "agentflow-chat-open-view", view: "runs", runId },
      location.origin,
    );
  } else location.href = `/#/runs/${encodeURIComponent(runId)}`;
}

export function runFailureGuidance(node) {
  if (!["failed", "waiting_approval"].includes(node?.status)) return null;
  const error = node.error || "";
  const kind = node.recoveryState || node.failureKind || (/origin differs from the frozen clone url/i.test(error)
    ? "repository_snapshot_mismatch"
    : !node.gateResult && /(未收到 |未调用 |clear |^)submit_gate_result|without a terminal result/i.test(error)
      ? "missing_node_result"
      : "");
  if (kind === "repository_snapshot_mismatch") return {
    kind,
    reason: "工作区连接的仓库地址与本次运行发起时保存的地址不同。",
    next: "项目已更换绑定时，请按当前配置发起新运行。原运行重试或更新 LOOP 定义仍使用发起时保存的仓库。若绑定没变，请修复工作区后重试。"
  };
  if (kind === "missing_node_result") return {
    kind,
    reason: "执行器退出前没有提交可验证的节点结果，流程停在这里。",
    next: "先查看这次执行的产物和 Worker 日志，再重试当前节点。若反复发生，请核对角色与门禁配置。"
  };
  return null;
}

// runProblems lists what a person has to act on: failed nodes with their
// error and human gates with what they wait for. Mirrors assistantRunProblems
// in internal/httpapi/assistant_run_view.go.
export function runProblems(run) {
  if (
    !run?.nodes ||
    ["succeeded", "canceled", "cancelled"].includes(run.status)
  )
    return [];
  const defs = run.workflowSnapshot?.nodes || [];
  const ids = [
    ...defs.map((n) => n.id),
    ...Object.keys(run.nodes)
      .filter((id) => !defs.some((n) => n.id === id))
      .sort(),
  ];
  const out = [];
  for (const id of ids) {
    const node = run.nodes[id];
    if (!node || !["failed", "waiting_approval"].includes(node.status))
      continue;
    const def = defs.find((n) => n.id === id) || {};
    const gate = node.gateResult || {};
    const recovery = run.pauseRequested ? null : runFailureGuidance(node);
    let reason = "";
    if (recovery) reason = recovery.reason;
    else if (node.status === "failed")
      reason =
        (node.error || "").trim() ||
        (gate.reason || "").trim() ||
        chatT("节点失败但没有记录错误，可以打开节点查看执行过程", "Nút thất bại nhưng không ghi lỗi; mở nút để xem quá trình thực thi");
    else
      reason =
        [gate.reason, gate.actionRequired]
          .map((s) => (s || "").trim())
          .filter(Boolean)
          .join(chatT("；需要处理：", "; cần xử lý: ")) ||
        (node.error || "")
          .replace(/^\s*agent requested human confirmation:\s*/i, "")
          .trim() ||
        (def.type === "approval"
          ? approvalWaitReason(run, id)
          : chatT("等待人工确认", "Chờ xác nhận thủ công"));
    const waiting = node.status === "waiting_approval" && !recovery && !run.pauseRequested;
    if (node.status === "waiting_approval" && !waiting && !recovery) continue;
    out.push({
      key: [run.id, id, node.attempt, node.reworkCount, node.status].join(":"),
      runId: run.id,
      nodeId: id,
      nodeName: def.name || id,
      kind: waiting ? "waiting_approval" : "failed",
      // approval: a gate set in the LOOP; agent: the agent asked a person.
      ...(waiting
        ? { gate: def.type === "approval" ? "approval" : "agent" }
        : {}),
      reason,
      ...(recovery ? { recovery, technicalDetail: node.error } : {}),
      expected: {
        status: node.status,
        attempt: node.attempt || 0,
        reworkCount: node.reworkCount || 0,
      },
    });
  }
  return out;
}
// approvalWaitReason explains why an approval (人工门禁) node stops the run.
// Mirrors domain.ApprovalWaitReason in internal/domain/approval_reason.go.
export function approvalWaitReason(run, nodeId) {
  const wf = run?.workflowSnapshot || {};
  const nodes = wf.nodes || [];
  const edges = wf.edges || [];
  const index = nodes.findIndex((n) => n.id === nodeId);
  if (index < 0) return chatT("等待人工确认", "Chờ xác nhận thủ công");
  const node = nodes[index];
  const name = (id) => `「${nodes.find((n) => n.id === id)?.name || id}」`;
  let upstream = edges
    .filter((e) => e.target === nodeId && e.source)
    .map((e) => e.source);
  let downstream = edges
    .filter((e) => e.source === nodeId && e.target)
    .map((e) => name(e.target));
  if (!edges.length) {
    upstream = index > 0 ? [nodes[index - 1].id] : [];
    downstream = index + 1 < nodes.length ? [name(nodes[index + 1].id)] : [];
  }
  const completedUpstream = upstream
    .filter((id) => run?.nodes?.[id]?.status === "succeeded")
    .map(name);
  if (chatLocale() === "vi") {
    const sop = (wf.name || "").trim() ? `LOOP «${wf.name.trim()}»` : "LOOP này";
    let text = `${sop} đặt điều kiện phê duyệt thủ công tại bước này`;
    text += completedUpstream.length ? `: ${completedUpstream.join(", ")} đã hoàn tất; thành viên có quyền cần kiểm tra kết quả và xác nhận` : "; thành viên có quyền cần xác nhận";
    text += downstream.length ? `; sau xác nhận, tiếp tục ${downstream.join(", ")}` : "; sau xác nhận, lượt chạy kết thúc";
    if (node.rejectTo) text += `; nếu không đạt, có thể trả về ${name(node.rejectTo)} để làm lại`;
    const instructions = (node.taskPrompt || "").trim();
    return text + "." + (instructions ? ` Yêu cầu xác nhận: ${instructions}` : "");
  }
  const sop = (wf.name || "").trim() ? `LOOP「${wf.name.trim()}」` : "该 LOOP";
  let text = `${sop}在这一步设置了人工门禁`;
  text += completedUpstream.length
    ? `：${completedUpstream.join("、")}已完成，需要有权限的成员检查结果后确认`
    : "，需要有权限的成员确认";
  text += downstream.length
    ? `，确认后继续${downstream.join("、")}`
    : "，确认后运行结束";
  if (node.rejectTo) text += `；不通过可打回到${name(node.rejectTo)}重做`;
  text += "。";
  const instructions = (node.taskPrompt || "").trim();
  if (instructions) text += `确认要求：${instructions}`;
  return text;
}
export function conversationRunIDs(session) {
  const ids = new Set();
  const add = (id) => {
    if (typeof id === "string" && /^run-[\w-]+$/.test(id)) ids.add(id);
  };
  add(session?.runId);
  for (const message of session?.messages || []) {
    (message.runIds || []).forEach(add);
    for (const asset of message.assets || [])
      if (asset.kind === "run") add(asset.id);
    for (const ref of message.references || [])
      if (ref.type === "run") add(ref.id);
    if (message.role !== "assistant") continue;
    const reply = parseReply(message);
    for (const draft of reply.drafts || []) {
      if (
        !draft.saved ||
        !["runs_start", "issues_dispatch", "runs_retry"].includes(draft.tool)
      )
        continue;
      const result = draft.savedResult?.data || draft.savedResult;
      add(result?.runId);
      add(result?.id);
    }
    // Historical replies predate runIds metadata. Resolve only explicit run IDs,
    // then verify each against the server and the conversation's project.
    for (const match of (reply.message || "").matchAll(/\brun-[a-zA-Z0-9_-]+/g))
      add(match[0]);
  }
  return [...ids];
}

// A retired 自由协作 run or a chat workspace is where the assistant edits
// files, not a LOOP: it has no nodes and never finishes, so the panel's
// 「LOOP 运行」 list showed it as "待确认 · 0/0 节点" — even for a conversation
// that is itself such a run. None of them are listed.
export function isConversationWorkspaceRun(run) {
  return Boolean(
    run &&
      (run.workflowId === "free-collaboration" ||
        run.workflowId === "conversation-workspace" ||
        run.kind === "workspace"),
  );
}

export function useConversationRuns(session, refreshKey = 0) {
  const [state, setState] = useState({ sessionId: null, runs: [] });
  const ids = useMemo(() => conversationRunIDs(session), [session]);
  const key = ids.join(",");
  useEffect(() => {
    let current = true,
      timer;
    setState((old) => ({
      sessionId: session?.id,
      runs:
        old.sessionId === session?.id
          ? old.runs.filter((r) => ids.includes(r.id))
          : [],
    }));
    const load = async () => {
      const rows = await Promise.allSettled(
        ids.map((id) => api(`/api/runs/${encodeURIComponent(id)}`)),
      );
      if (!current) return;
      const runs = rows
        .filter((r) => r.status === "fulfilled")
        .map((r) => r.value)
        .filter(
          (run) =>
            (!session?.projectId ||
              run.executionContext?.projectId === session.projectId) &&
            !isConversationWorkspaceRun(run),
        );
      setState({ sessionId: session?.id, runs });
      if (
        runs.some(
          (run) =>
            !["succeeded", "failed", "canceled", "cancelled"].includes(
              run.status,
            ),
        )
      )
        timer = setTimeout(load, 2500);
    };
    if (ids.length) void load();
    return () => {
      current = false;
      clearTimeout(timer);
    };
  }, [session?.id, session?.projectId, session?.updatedAt, key, refreshKey]);
  return state.sessionId === session?.id ? state.runs : [];
}
