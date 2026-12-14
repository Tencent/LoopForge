import { displayCopy, isEnglishUI, uiText } from "./display-copy.js";

// Both the live stream and saved message metadata use this reducer. Tool updates
// retain their original position; completion events never create duplicate rows.
export function mergeActivity(previous = [], events = []) {
  const steps = previous.map((step) => ({ ...step }));
  // History pages contain a start and finish record for each tool. Build the
  // index only on batch replay, retaining first-match semantics and short streams.
  const byId = events.length > 16 ? new Map() : null;
  let indexed = 0;
  function findStep(id) {
    if (!byId) return steps.find((step) => step.id === id);
    while (indexed < steps.length) {
      const entry = steps[indexed++];
      if (!byId.has(entry.id)) byId.set(entry.id, entry);
    }
    return byId.get(id);
  }
  const closeThinking = (at) => {
    const last = steps.at(-1);
    if (last && last.kind !== "tool" && !last.finishedAt)
      last.finishedAt = at || "done";
  };
  for (const { data: event, sequence } of events) {
    const at = event.at || null;
    // A subagent's own steps and report nest under the Agent call that
    // dispatched it, so Main Bot's process stays its own.
    if (event.parent) {
      let host = findStep(event.parent);
      if (!host) {
        host = { id: event.parent, kind: "tool", tool: "Agent", detail: "", text: "", startedAt: at };
        steps.push(host);
      }
      // The model the subagent reports it runs on, whatever the dispatch
      // asked for (an alias such as "lite", or nothing).
      if (event.kind === "agentModel") {
        if (event.model) host.ranModel = event.model;
        continue;
      }
      const child = { ...event, parent: undefined };
      if (child.kind === "agentText") child.kind = "text";
      host.children = mergeActivity(host.children || [], [{ data: child, sequence }]);
      continue;
    }
    if (event.kind === "answerReset") {
      byId?.clear();
      indexed = 0;
      for (let i = steps.length - 1; i >= 0; i--) {
        if (steps[i].kind === "text") steps.splice(i, 1);
      }
    }
    if ((event.kind === "answer" || event.kind === "text") && event.text) {
      const incoming = event.text;
      const trimmed = incoming.trim();
      // Some CLIs open a tool block just before the final punctuation delta.
      if (steps.at(-1)?.kind === "tool" && /^[。！？；，、：]+$/u.test(trimmed)) {
        const previousText = steps.findLast((item) => item.kind === "text");
        if (previousText) {
          previousText.text += trimmed;
          continue;
        }
      }
      // A finished assistant block repeats a paragraph that already streamed
      // before the tool. Keep the original position.
      if (
        event.full &&
        trimmed &&
        steps.some((step) => step.kind === "text" && step.text.includes(trimmed))
      ) {
        continue;
      }
      let last = steps.at(-1);
      const same =
        last &&
        last.kind === "text" &&
        !last.finishedAt &&
        (!event.id || event.id === last.id);
      if (!same) {
        closeThinking(at);
        last = {
          id: event.id || `text-${sequence ?? steps.length}`,
          kind: "text",
          text: "",
          startedAt: at,
        };
        steps.push(last);
      }
      if (event.full && trimmed && last.text.includes(trimmed)) {
        // The complete block repeated text already streamed.
      } else if (
        event.full &&
        last.text.trim() &&
        trimmed.startsWith(last.text.trim())
      ) {
        last.text = incoming;
      } else last.text += incoming;
    }
    if (event.kind === "thinkingStart") {
      closeThinking(at);
      steps.push({
        id: `thinking-${sequence ?? steps.length}`,
        kind: "thinking",
        text: "",
        startedAt: at,
      });
    }
    if (event.kind === "thinking") {
      let last = steps.at(-1);
      if (
        !last ||
        last.kind !== "thinking" ||
        last.finishedAt ||
        (event.id && event.id !== last.id)
      ) {
        closeThinking(at);
        last = {
          id: event.id || `thinking-${sequence ?? steps.length}`,
          kind: "thinking",
          text: "",
          startedAt: at,
        };
        steps.push(last);
      }
      if (event.text && !(event.full && last.text.includes(event.text.trim())))
        last.text += event.text;
    }
    if (event.kind === "tool") {
      closeThinking(at);
      const id = event.id || `tool-${sequence ?? steps.length}`;
      const existing = findStep(id);
      if (existing) {
        if (event.argumentBytes > 0 && !existing.finishedAt)
          existing.argumentBytes = Math.max(existing.argumentBytes || 0, event.argumentBytes);
        if (event.detail) existing.detail = event.detail;
        if (event.tool) existing.tool = event.tool;
        if (event.subagent) existing.subagent = event.subagent;
        if (event.role) existing.role = event.role;
        if (event.input) existing.input = event.input;
        if (event.model) existing.model = event.model;
        // A resumed dispatch names its agent before it finishes. Keep the
        // target apart: the CLI may still finish it under a new agent.
        if (event.agentId) existing.agentId = existing.resumed = event.agentId;
      } else
        steps.push({
          id,
          kind: "tool",
          tool: event.tool,
          detail: event.detail || "",
          text: event.text || "",
          ...(event.argumentBytes > 0 ? { argumentBytes: event.argumentBytes } : {}),
          startedAt: at,
          ...(event.subagent ? { subagent: event.subagent } : {}),
          ...(event.role ? { role: event.role } : {}),
          ...(event.input ? { input: event.input } : {}),
          ...(event.model ? { model: event.model } : {}),
          ...(event.agentId ? { agentId: event.agentId, resumed: event.agentId } : {}),
        });
    }
    if (event.kind === "toolDone") {
      const step = findStep(event.id);
      if (step) {
        step.finishedAt ||= at || "done";
        step.failed = !!event.failed;
        if (event.outcome) step.outcome = event.outcome;
        if (event.agentId) step.agentId = event.agentId;
        if (event.output) step.output = event.output;
      } else if (event.failed)
        steps.push({
          id: event.id,
          kind: "tool",
          tool: uiText("工具调用", "Tool call"),
          text: uiText("工具调用失败", "Tool call failed"),
          failed: true,
          finishedAt: at || "done",
        });
    }
    if (event.kind === "status" && event.text) {
      const latest = steps.at(-1);
      if (latest?.kind === "status" && latest.text === event.text && !latest.finishedAt) continue;
      closeThinking(at);
      steps.push({
        id: `status-${sequence ?? steps.length}`,
        kind: "status",
        text: event.text,
        startedAt: at,
      });
    }
  }
  return steps;
}
// Paragraphs stay where the model wrote them, with the tools that followed.
export function replyBlocks(steps = []) {
  const blocks = [];
  for (const step of steps) {
    if (step.kind === "text") {
      if (!step.text?.trim()) continue;
      blocks.push({ type: "text", id: step.id, text: step.text });
      continue;
    }
    const last = blocks.at(-1);
    if (last?.type === "activity") last.steps.push(step);
    else
      blocks.push({
        type: "activity",
        id: step.id || `activity-${blocks.length}`,
        steps: [step],
      });
  }
  return blocks;
}
export function hasTextSegments(steps = []) {
  return steps.some((step) => step.kind === "text" && step.text?.trim());
}
function replyFold(text) {
  return String(text || "").replace(/\s+/g, "");
}
function trimReplyText(text) {
  // Leading spaces on a nonblank line can start an indented code block.
  return text.replace(/^(?:[ \t]*\r?\n)+/, "").trimEnd();
}
function replyParagraphs(text) {
  return text.split(/\n{2,}/).filter((part) => part.trim());
}
// A finished reply sometimes stores the last paragraph twice: once from the
// stream and again from the CLI result. Distinct paragraphs stay.
function dropRepeatedReply(text) {
  const original = trimReplyText(String(text || ""));
  let parts = replyParagraphs(original);
  const originalCount = parts.length;
  while (parts.length >= 2 && replyFold(parts.at(-1)) === replyFold(parts.at(-2))) {
    parts.pop();
  }
  if (parts.length >= 2 && parts.length % 2 === 0) {
    const mid = parts.length / 2;
    const left = replyFold(parts.slice(0, mid).join("\n\n"));
    const right = replyFold(parts.slice(mid).join("\n\n"));
    if (left && left === right) parts = parts.slice(0, mid);
  }
  return parts.length === originalCount ? original : parts.join("\n\n");
}
function replyTail(text, head) {
  if (!text || !head || !text.startsWith(head)) return "";
  return trimReplyText(text.slice(head.length));
}
// Same letters with different spaces: keep the copy Markdown can still parse.
function richerFold(primary, alternate) {
  if (replyFold(primary) !== replyFold(alternate)) return primary;
  return alternate.length > primary.length ? alternate : primary;
}
// The answer under the trace is only the latest paragraph. Earlier paragraphs
// stay inside the expandable process, in the order they were written.
export function finalReply(full, steps = []) {
  const parts = steps.filter((step) => step.kind === "text" && step.text?.trim());
  const text = dropRepeatedReply(full || "");
  if (!parts.length) return text;
  const last = trimReplyText(parts.at(-1).text);
  if (!text) return last;
  const covered = parts.map((step) => trimReplyText(step.text)).join("\n\n");
  const same =
    replyFold(text) === replyFold(covered) || replyFold(text) === replyFold(last);
  if (text === covered || text.startsWith(`${covered}\n`) || same) {
    const suffix = replyTail(text, covered);
    if (
      !suffix ||
      replyFold(suffix) === replyFold(last) ||
      replyFold(suffix) === replyFold(covered)
    ) {
      if (replyFold(text) === replyFold(last)) return richerFold(last, text);
      const tail = replyParagraphs(text).at(-1) || "";
      if (replyFold(tail) === replyFold(last)) return richerFold(last, tail);
      return last;
    }
    return dropRepeatedReply(`${last}\n\n${suffix}`);
  }
  if (text === last || text.startsWith(`${last}\n`)) {
    const suffix = replyTail(text, last);
    if (!suffix || replyFold(suffix) === replyFold(last)) return last;
    return dropRepeatedReply(text);
  }
  return last;
}
// Paragraphs and the tool rounds between them, without connection status and
// empty finished thoughts.
function visibleBlocks(steps, live) {
  return replyBlocks(steps)
    .map((block) => {
      if (block.type !== "activity") return block;
      const kept = block.steps.filter(
        (step) =>
          step.kind !== "status" &&
          (step.kind !== "thinking" ||
            step.text ||
            (live && !step.finishedAt)),
      );
      return kept.length ? { ...block, steps: kept } : null;
    })
    .filter(Boolean);
}
// processBlocks lists a subagent's whole process, its report included: unlike
// Main Bot's trace, no paragraph is lifted out as the answer.
export function processBlocks(steps = [], { live = false } = {}) {
  const blocks = visibleBlocks(steps, live);
  if (live && blocks.at(-1)?.type === "activity") blocks.at(-1).active = true;
  return blocks;
}
export const isDispatch = (step) =>
  step?.kind === "tool" && /^(task|agent)$/i.test(step.tool || "");
export function subagentDispatchStatus(step, live) {
  if (step?.outcome === "cancelled") return { label: uiText("已取消", "Cancelled"), tone: "interrupted" };
  if (step?.outcome === "stopped") return { label: uiText("已停止", "Stopped"), tone: "interrupted" };
  if (step?.outcome === "interrupted") return { label: uiText("已中断", "Interrupted"), tone: "interrupted" };
  if (step?.failed) return { label: uiText("失败", "Failed"), tone: "failed" };
  if (step?.finishedAt) return { label: uiText("已完成", "Completed"), tone: "done" };
  return live && step?.messageIndex == null
    ? { label: uiText("运行中", "Running"), tone: "running" }
    : { label: uiText("已中断", "Interrupted"), tone: "interrupted" };
}
// A resume that did not take: the CLI finished the dispatch under another
// agent than the one Main Bot asked to continue.
export const resumeMissed = (step) =>
  !!(step.resumed && step.finishedAt && step.agentId && step.agentId !== step.resumed);
// collectSubagents lists every subagent of a conversation, newest last. A
// dispatch that resumed an earlier agent joins it, so one entry holds every
// task that agent was given.
// A subagent shows the model it reported running on (step.ranModel). Before
// it reports, and for replies saved before that was recorded, it falls back
// to the model its dispatch named, else the model of the reply that
// dispatched it; a live dispatch has no saved reply yet and uses liveModel,
// the model the running reply was sent with. agent.model is the latest
// dispatch's, agent.models[step.id] each dispatch's.
export function collectSubagents(messages = [], liveSteps = [], liveModel = "", offset = 0) {
  const agents = [];
  // messageIndex is the saved reply that holds the dispatch (its stored index,
  // see messageOffset); a live one has none yet, and its collected files are
  // not attachments until it is saved.
  const add = (step, messageIndex = null, replyModel = "", activityRef) => {
    const key = step.agentId || step.id;
    let agent = agents.find((item) => item.key === key || (step.agentId && item.agentId === step.agentId));
    if (!agent) {
      agent = { key, agentId: step.agentId || "", role: "", subagent: "", model: "", models: {}, dispatches: [], published: [] };
      agents.push(agent);
    }
    if (step.agentId) agent.agentId = step.agentId;
    agent.role = step.role || agent.role;
    agent.subagent = step.subagent || agent.subagent;
    const model = String(step.ranModel || step.model || replyModel || "").trim();
    if (model) agent.models[step.id] = model;
    agent.model = model || agent.model;
    agent.dispatches.push(messageIndex == null ? step : { ...step, messageIndex, activityRef });
    // What it published, and the role deliverables the platform collected
    // when it finished (a required one it did not write is marked missing).
    // A later dispatch that delivers the same file replaces the earlier row.
    for (const child of step.children || []) {
      if (child.kind !== "tool" || !child.detail) continue;
      let item = null;
      if (child.tool === "发布产物" && !child.failed) item = { title: child.detail, source: "已发布" };
      if (child.tool === "交付物")
        item = { title: child.detail, source: "交付物", missing: !!child.failed, messageIndex };
      if (!item) continue;
      agent.published = agent.published.filter((old) => old.source !== item.source || old.title !== item.title);
      agent.published.push(item);
    }
  };
  messages.forEach((message, index) => {
    if (message.role !== "assistant") return;
    savedActivity(message)
      .filter(isDispatch)
      .forEach((step) => add(step, offset + index, message.model, message.activityRef));
  });
  liveSteps.filter(isDispatch).forEach((step) => add(step, null, liveModel));
  return agents;
}
// While streaming, the latest paragraph is the answer only once nothing has
// followed it; a paragraph followed by tool calls is a progress note.
export function streamingAnswerOpen(steps = []) {
  return visibleBlocks(steps, true).at(-1)?.type === "text";
}
// Drop the paragraph shown as the answer. What remains is the process:
// earlier paragraphs stay visible, each round's tool calls fold into a group.
// While a reply streams, the group nothing has followed yet is the active one
// and lists every step; it folds once the model writes or finishes.
export function traceBlocks(steps = [], { live = false } = {}) {
  const blocks = visibleBlocks(steps, live);
  blocks.forEach((block, index) => {
    if (block.type === "activity")
      block.active = live && index === blocks.length - 1;
  });
  if (!live || blocks.at(-1)?.type === "text") {
    const bodyFold = replyFold(finalReply("", steps));
    for (let i = blocks.length - 1; i >= 0; i--) {
      if (blocks[i].type === "text") {
        blocks.splice(i, 1);
        break;
      }
    }
    // The answer paragraph can also be stored earlier as a duplicate.
    for (let i = blocks.length - 1; i >= 0; i--) {
      if (blocks[i].type === "text" && replyFold(blocks[i].text) === bodyFold) {
        blocks.splice(i, 1);
      }
    }
  }
  return blocks;
}
// One folded line for a round of tool calls, like Codex: the kinds of work
// in order, without counts, e.g. "已运行命令、读取文件". Thinking is named only
// when the round did nothing else.
const groupNouns = {
  运行: "运行命令",
  读取: "读取文件",
  编辑: "编辑文件",
  搜索: "搜索代码",
  浏览: "浏览网页",
  查看: "查看文件",
};
const englishGroupActions = {
  Running: "Running commands",
  Ran: "Ran commands",
  Reading: "Reading files",
  Read: "Read files",
  Editing: "Editing files",
  Edited: "Edited files",
  Browsing: "Browsing the web",
  Browsed: "Browsed the web",
  Inspecting: "Inspecting files",
  Inspected: "Inspected files",
};
export function activityGroupSummary(steps = [], { active = false, live = active } = {}) {
  const english = isEnglishUI();
  const parts = [];
  const dispatches = new Map();
  for (const step of steps) {
    if (step.kind === "thinking" || step.kind === "status") continue;
    if (isDispatch(step)) {
      const name = step.role || step.subagent;
      const { label } = subagentDispatchStatus(step, live);
      const summary = english
        ? `${name ? `"${name}"` : "Subagent"} ${label.toLowerCase()}`
        : name ? `「${name}」${label}` : `子 Agent ${label}`;
      dispatches.set(summary, (dispatches.get(summary) || 0) + 1);
      continue;
    }
    const { busy, done } = activityFace(step, english);
    const label = english ? (active ? busy : done) : done.replace(/^已/, "");
    const part = (english ? englishGroupActions[label] : groupNouns[label]) || label;
    if (!parts.includes(part)) parts.push(part);
  }
  const labels = [...dispatches].map(([label, count]) => count > 1 ? `${label} ×${count}` : label);
  const separator = english ? ", " : "、";
  const more = english ? " and more" : "等";
  if (parts.length) {
    const text = parts.slice(0, 3).join(separator) + (parts.length > 3 ? more : "");
    labels.unshift(english ? text : `${active ? "正在" : "已"}${text}`);
  }
  if (!labels.length) {
    const { busy, done } = activityFace({ kind: "thinking" }, english);
    return active ? busy : done;
  }
  return labels.slice(0, 3).join(separator) + (labels.length > 3 ? more : "");
}
// The icon of the most frequent kind in a group.
export function activityGroupKind(steps = []) {
  const counts = {};
  for (const step of steps) {
    if (step.kind === "thinking" || step.kind === "status") continue;
    const kind = activityFace(step).kind;
    counts[kind] = (counts[kind] || 0) + 1;
  }
  const [kind] = Object.entries(counts).sort((a, b) => b[1] - a[1])[0] || [
    "thinking",
  ];
  return kind;
}
// Text that the saved reply has but the segments do not, usually a final
// summary that arrived only with the completed result.
export function trailingReply(full, steps = []) {
  const text = (full || "").trim();
  const parts = steps
    .filter((step) => step.kind === "text" && step.text?.trim())
    .map((step) => step.text.trim());
  if (!text) return "";
  if (!parts.length) return text;
  const covered = parts.join("\n\n");
  if (covered.includes(text) || text === covered) return "";
  if (text.startsWith(covered)) return text.slice(covered.length).trim();
  return "";
}
export function generationStored(messages, generation) {
  const start = Date.parse(generation?.startedAt || "");
  if (!Number.isFinite(start)) return false;
  return (messages || []).some((message) => {
    if (message.role !== "assistant") return false;
    if (message.generationId && generation?.id)
      return message.generationId === generation.id;
    const at = Date.parse(message.startedAt || "");
    return Number.isFinite(at) && Math.abs(at - start) < 5000;
  });
}
export const savedActivity = (message) =>
  mergeActivity(
    [],
    (message.activity || []).map((data, sequence) => ({ data, sequence })),
  );
export function activityForReply(message, generation, liveSteps = []) {
  if (message.activityRef || message.activity?.length) return savedActivity(message);
  if (message.generationId && message.generationId !== generation?.id) return [];
  // The old implementation retained only the most recent generation. Recover
  // that visible stream only when its text AND start time match this exact reply.
  const start = Date.parse(message.startedAt),
    generationStart = Date.parse(generation?.startedAt);
  let reply = generation?.reply;
  if (typeof reply === "string") {
    try {
      reply = JSON.parse(reply);
    } catch {
      return [];
    }
  }
  if (
    generation?.status === "completed" &&
    Number.isFinite(start) &&
    Number.isFinite(generationStart) &&
    Math.abs(start - generationStart) < 5000 &&
    replyText(message) === reply?.message
  )
    return liveSteps;
  return [];
}

// Status events retain their original text when saved. Translate them here so
// the same text in a user-authored title stays outside the status translations.
const englishActivityStatuses = new Map([
  ["正在准备工作区…", "Preparing the workspace…"],
  ["镜像已就绪，正在启动工作区…", "Image ready. Starting the workspace…"],
  ["执行器已就绪，正在等待模型响应…", "Executor ready. Waiting for the model…"],
  ["已连接模型，开始思考…", "Connected to the model. Thinking…"],
  ["正在提交回答…", "Submitting the reply…"],
  ["继续执行尚未完成的步骤…", "Continuing the remaining steps…"],
  ["工作区启动失败，已回到平台模式，继续本轮对话。", "The workspace failed to start. This reply is continuing in platform mode."],
  ["对话上下文接近上限，已自动压缩早期历史并重建会话继续回答。", "The conversation is nearing its context limit. Earlier messages were condensed and the session restarted so the reply can continue."],
  ["部分执行记录超过保存上限，已省略。", "Some activity details were omitted because they exceeded the storage limit."],
]);

export function activityFace(step, english = isEnglishUI()) {
  const face = (kind, busy, done, englishBusy, englishDone) => ({
    kind,
    busy: english ? englishBusy : busy,
    done: english ? englishDone : done,
  });
  if (step.kind === "thinking")
    return face("thinking", "正在思考", "已思考", "Thinking", "Thought");
  if (step.kind === "status") {
    let label = step.text;
    if (english) {
      const pageCount = label?.match(/^正在调整为要求的 (\d+) 页…$/)?.[1];
      label = pageCount
        ? `Adjusting to the requested ${pageCount} ${pageCount === "1" ? "page" : "pages"}…`
        : englishActivityStatuses.get(label) ?? displayCopy(label);
    }
    return { kind: "status", busy: label, done: label };
  }
  const tool = (step.tool || "")
    .replace(/^mcp__agentflow_session__/, "")
    .replace(/^agentflow__/, "");
  const name = tool.toLowerCase();
  if (name === "verification")
    return face("verify", "正在验证", "已验证", "Verifying", "Verified");
  if (/submit_gate_result/.test(name))
    return face("verify", "正在提交节点结果", "已提交节点结果", "Submitting node result", "Submitted node result");
  if (/workbench_workspace_open/.test(name))
    return face("workflow", "正在打开工作区", "已打开工作区", "Opening workspace", "Opened workspace");
  if (name === "workspace_docker_build")
    return face("workflow", "正在构建 Docker 镜像", "已构建 Docker 镜像", "Building Docker image", "Built Docker image");
  if (/workbench_delivery_register/.test(name))
    return face("workflow", "正在登记交付", "已登记交付", "Registering delivery", "Registered delivery");
  if (/workbench_publish_artifact/.test(name))
    return face("tool", "正在发布产物", "已发布产物", "Publishing artifact", "Published artifact");
  if (/todo/.test(name))
    return face("plan", "正在更新计划", "已更新计划", "Updating plan", "Updated plan");
  if (/^(task|agent)$/.test(name)) {
    const who = step.role || step.subagent;
    return who
      ? face("role", `「${who}」正在处理`, `「${who}」已完成`, `${who} is working`, `${who} finished`)
      : face("role", "正在委派子任务", "已委派子任务", "Delegating subtask", "Delegated subtask");
  }
  if (/toolsearch|search_tools|tools_search/.test(name))
    return face("search", "正在查找工具", "已查找工具", "Finding tools", "Found tools");
  if (/tool_schema|lookup_tool_param_schema/.test(name))
    return face("search", "正在查看工具说明", "已查看工具说明", "Reading tool documentation", "Read tool documentation");
  const platform = name.match(
    /^(workflows|agents|issues|runs|repositories|rules|skills)_(list|get|save|clone|publish)$/,
  );
  if (platform) {
    const [, type, action] = platform;
    const [noun, one, many] = {
      workflows: ["LOOP", "LOOP", "LOOPs"],
      agents: ["角色", "role", "roles"],
      issues: ["需求", "issue", "issues"],
      runs: ["运行", "run", "runs"],
      repositories: ["仓库", "repository", "repositories"],
      rules: ["规则", "rule", "rules"],
      skills: ["技能", "skill", "skills"],
    }[type];
    const verb = {
      list: ["查看", `${noun}${type === "workflows" ? " " : ""}列表`, `Listing ${many}`, `Listed ${many}`],
      get: ["读取", noun, `Reading ${one}`, `Read ${one}`],
      save: ["保存", noun, `Saving ${one}`, `Saved ${one}`],
      clone: ["复制", noun, `Copying ${one}`, `Copied ${one}`],
      publish: ["发布", noun, `Publishing ${one}`, `Published ${one}`],
    }[action];
    return {
      kind:
        type === "workflows"
          ? "workflow"
          : type === "agents"
            ? "role"
            : action === "get"
              ? "read"
              : action === "list"
                ? "search"
                : "tool",
      busy: english ? verb[2] : `正在${verb[0]}${type === "workflows" ? " " : ""}${verb[1]}`,
      done: english ? verb[3] : `已${verb[0]}${type === "workflows" ? " " : ""}${verb[1]}`,
    };
  }
  if (/bash|shell|command|terminal|^exec/.test(name))
    return face("command", "正在运行", "已运行", "Running", "Ran");
  if (/imagegen|generate.?image|生图|画图/.test(name))
    return face("image", "正在生成图片", "已生成图片", "Generating an image", "Generated an image");
  if (/kb_fetch|read_document/.test(name))
    return face("read", "正在读取", "已读取", "Reading", "Read");
  if (/search_knowledge|kb_search/.test(name))
    return face("search", "正在搜索", "已搜索", "Searching", "Searched");
  if (/knowledge/.test(name))
    return face("read", "正在读取", "已读取", "Reading", "Read");
  if (/browser|fetch|web.?search|navigate/.test(name))
    return face("web", "正在浏览", "已浏览", "Browsing", "Browsed");
  if (/write|edit|patch/.test(name))
    return face("edit", "正在编辑", "已编辑", "Editing", "Edited");
  if (/read|attachment/.test(name))
    return face("read", "正在读取", "已读取", "Reading", "Read");
  if (/search|grep|glob|find/.test(name))
    return face("search", "正在搜索", "已搜索", "Searching", "Searched");
  if (/workflow|sop/.test(name))
    return face("workflow", "正在处理 LOOP", "已处理 LOOP", "Processing LOOP", "Processed LOOP");
  if (/list|tree/.test(name))
    return face("search", "正在查看", "已查看", "Inspecting", "Inspected");
  return face("tool", "正在调用工具", "已调用工具", "Calling tool", "Called tool");
}

// Keep the full payload in the expanded record; the row shows only its subject.
export function activityTarget(step) {
  if (step.kind === "thinking") return thoughtLine(step.text, !step.finishedAt);
  if (step.kind !== "tool" || !step.detail) return "";
  const tool = (step.tool || "").toLowerCase();
  if (
    /toolsearch|search_tools|tools_search|tool_schema|lookup_tool_param_schema/.test(
      tool,
    )
  )
    return "";
  let detail = step.detail.trim();
  if (/^[{[]/.test(detail)) {
    try {
      const value = JSON.parse(detail);
      const args = value.arguments || value;
      detail =
        args.file_path ||
        args.filePath ||
        args.knowledge_id ||
        args.document_id ||
        args.command ||
        args.cmd ||
        args.query ||
        args.pattern ||
        args.path?.file ||
        (typeof args.path === "string" ? args.path : "") ||
        args.body?.name ||
        args.body?.title ||
        args.title ||
        args.sandboxProfileId ||
        "";
    } catch {
      if (activityFace(step).kind !== "command") return "";
    }
  }
  if (typeof detail !== "string") return "";
  detail = detail.split("\n")[0].trim();
  // Docker build progress already carries a display label from the runtime.
  if (step.tool !== "workspace_docker_build" && /mcp__|agentflow__/.test(detail))
    return "";
  const kind = activityFace(step).kind;
  if (["read", "edit"].includes(kind) && !/\s/.test(detail))
    return detail.split(/[\\/]/).filter(Boolean).at(-1) || detail;
  return detail;
}

function replyText(message) {
  try {
    return JSON.parse(message.content).message || message.content;
  } catch {
    return message.content;
  }
}

// One-line headline of a thought: its latest bold heading, otherwise the
// newest line while streaming and the opening line once finished.
export function thoughtLine(text = "", streaming = false) {
  const headings = [...text.matchAll(/\*\*([^*\n]{2,80})\*\*/g)];
  if (headings.length) return headings.at(-1)[1].trim();
  const lines = text
    .split("\n")
    .map((line) => line.replace(/[*#`>]+/g, "").trim())
    .filter(Boolean);
  return (streaming ? lines.at(-1) : lines[0]) || "";
}
