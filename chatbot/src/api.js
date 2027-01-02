import { mergeActivity } from "./activity.js";
import { formatLineRange, parseCodeBlockMeta } from "./code-block.js";
import { actionName, draftName } from "./platform.js";
import { displayCopy, uiText } from "./display-copy.js";
export async function api(path, options = {}) {
  const lang = globalThis.document?.documentElement?.dataset?.lang;
  const headers = { accept: "application/json" };
  if (typeof path === "string" && path.startsWith("/api/") && (lang === "en" || lang === "zh"))
    headers["X-LoopForge-Language"] = lang;
  Object.assign(headers, options.headers);
  if (options.body && !(options.body instanceof FormData))
    headers["content-type"] = "application/json";
  const response = await fetch(path, {
    credentials: "same-origin",
    ...options,
    headers,
  });
  const data =
    response.status === 204 ? null : await response.json().catch(() => null);
  if (!response.ok)
    throw Object.assign(
      new Error(
        data?.error ||
          (lang === "en"
            ? `Request failed (HTTP ${response.status}).`
            : `请求失败（${response.status}）`),
      ),
      { status: response.status, code: data?.code },
    );
  return data;
}
export const write = (path, body, method = "POST") =>
  api(path, { method, body: JSON.stringify(body) });
export const sessionPath = (id) =>
  `/api/assistant/sessions/${encodeURIComponent(id)}`;
export function elapsedSeconds(startedAt, finishedAt) {
  const start = Date.parse(startedAt);
  const end = Date.parse(finishedAt);
  if (
    !Number.isFinite(start) ||
    !Number.isFinite(end) ||
    start <= 0 ||
    end < start
  )
    return null;
  return Math.floor((end - start) / 1000);
}
export function formatElapsed(seconds) {
  const english = globalThis.document?.documentElement?.dataset?.lang === "en";
  if (seconds < 1) return english ? "Less than 1s" : "不到1秒";
  const hours = Math.floor(seconds / 3600);
  const minutes = Math.floor((seconds % 3600) / 60);
  const rest = seconds % 60;
  if (english) return [hours && (hours + "h"), minutes && (minutes + "m"), rest && (rest + "s")].filter(Boolean).join(" ");
  return `${hours ? `${hours}小时` : ""}${minutes ? `${minutes}分钟` : ""}${rest || (!hours && !minutes) ? `${rest}秒` : ""}`;
}
export function formatFileSize(size) {
  const n = Number(size) || 0;
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${Math.max(1, Math.round(n / 1024))} KB`;
  return `${(n / (1024 * 1024)).toFixed(1)} MB`;
}
export const attachmentURL = (attachment, sessionId) =>
  attachment.id?.startsWith("local-attachment-") &&
  /^data:[^,]*;base64,/.test(attachment.localDataUrl || "")
    ? attachment.localDataUrl
    : `/api/assistant/attachments/${encodeURIComponent(attachment.id)}?sessionId=${encodeURIComponent(sessionId)}`;
export function attachmentThumbnailURL(url, mimeType) {
  if (!url?.startsWith("/api/assistant/attachments/") ||
      !["image/png", "image/jpeg", "image/webp"].includes(mimeType)) return url;
  const preview = new URL(url, window.location.origin);
  preview.searchParams.set("view", "thumbnail");
  return preview.pathname + preview.search;
}

export function newId() {
  const bytes = crypto.getRandomValues(new Uint8Array(16));
  return (
    "chat-" + Array.from(bytes, (b) => b.toString(16).padStart(2, "0")).join("")
  );
}
export function parseReply(message) {
  try {
    const value = JSON.parse(message.content);
    return typeof value.message === "string"
      ? value
      : { message: message.content, drafts: [] };
  } catch {
    return { message: message.content, drafts: [] };
  }
}
export function visibleText(message) {
  let text = parseReply(message).message || "";
  if (message.attachments?.some((a) => a.mimeType.startsWith("image/"))) {
    text = text
      .replace(/!\[[^\]]*\]\([^)]*\)/g, "")
      .replace(/!\[[^\]]*\]\)/g, "");
    text = text
      .split("\n")
      .filter(
        (line) =>
          !(
            /(?:本地路径|文件路径|文件位置)/.test(line) &&
            /(?:generated-images|\/data\/|\/root\/)/.test(line)
          ),
      )
      .join("\n");
  }
  return text;
}
// Stored index of session.messages[0]. A view=recent tail starts later in the
// transcript; anything named after a message position (draft-<index>-<n>,
// block-<index>-<n>) must use the stored index so it keeps naming the same
// message once the full transcript replaces the tail.
export function messageOffset(session) {
  return session?.messagesPartial ? Math.max(0, Number(session.messagesOffset) || 0) : 0;
}
export function collectArtifacts(session, { language: locale = globalThis.document?.documentElement?.dataset?.lang } = {}) {
  if (!session) return [];
  const english = locale === "en";
  const generatedSource = english ? "AI-generated" : "AI 生成";
  const uploadedSource = english ? "Uploaded file" : "上传的文件";
  const referenceSource = english ? "Code reference" : "代码引用";
  const blockNames = english
    ? { svg: "image", mermaid: "diagram", echarts: "chart", html: "page", slides: "presentation", ppt: "presentation" }
    : { svg: "图像", mermaid: "流程图", echarts: "图表", html: "网页", slides: "演示文稿", ppt: "演示文稿" };
  const artifacts = [];
  const seen = new Set();
  const offset = messageOffset(session);
  (session.messages || []).forEach((message, position) => {
    const messageIndex = offset + position;
    for (const attachment of message.attachments || []) {
      if (seen.has(attachment.id)) continue;
      seen.add(attachment.id);
      artifacts.push({
        ...attachment,
        kind: "attachment",
        source: message.role === "assistant" ? generatedSource : uploadedSource,
        url: attachmentURL(attachment, session.id),
        messageIndex,
        knowledgeReads:
          message.role === "assistant" ? message.knowledgeReads || null : null,
      });
    }
    if (message.role !== "assistant") return;
    for (const asset of message.assets || []) {
      if (asset.kind === "run") continue;
      artifacts.push({
        id: `asset-${asset.kind}-${asset.id}`,
        name: asset.name || asset.id,
        kind: asset.kind,
        asset,
        resourceKey: `${asset.kind}:${asset.id}`,
        source: asset.status === "published" ? "已发布" : "已保存",
        mimeType: "application/json",
      });
    }
    const reply = parseReply(message);
    for (const [index, draft] of (reply.drafts || []).entries()) {
      const kind = draft.tool?.startsWith("workflows_")
        ? "sop"
        : draft.tool?.startsWith("agents_")
          ? "role"
          : "operation";
      const resource = draft.savedResult?.data || draft.savedResult;
      artifacts.push({
        id: `draft-${messageIndex}-${index}`,
        name: draftName(draft) || actionName(draft.tool),
        kind,
        resourceKey:
          draft.saved && resource?.id && ["sop", "role"].includes(kind)
            ? `${kind}:${resource.id}`
            : null,
        asset:
          draft.saved && resource?.id && ["sop", "role"].includes(kind)
            ? {
                kind,
                id: resource.id,
                name: resource.name,
                status: resource.status,
              }
            : null,
        mimeType: "application/json",
        content: JSON.stringify(draft.body || draft, null, 2),
        draft,
        messageIndex,
        draftIndex: index,
        source: draft.saved
          ? "已执行"
          : draft.decision === "rejected"
            ? "AI 已拒绝"
            : "待确认",
      });
    }
    // PR/MR links the agent opened with its own git only appear in the reply
    // text, so the artifact panel derives pull / merge requests from those
    // links.
    const reviewLinks = [
      [/https:\/\/github\.com\/([A-Za-z0-9._-]+\/[A-Za-z0-9._-]+)\/pull\/(\d+)/g, "#", "PR"],
      [/https?:\/\/[A-Za-z0-9.-]+(?::\d+)?\/([A-Za-z0-9._\-\/]+?)(?:\/-)?\/merge_requests\/(\d+)/g, "!", "MR"],
    ];
    for (const [pattern, marker, label] of reviewLinks)
      for (const match of (reply.message || "").matchAll(pattern)) {
        const [, repoPath, iid] = match;
        const key = `mr-${repoPath}/${iid}`.toLowerCase();
        if (seen.has(key)) continue;
        seen.add(key);
        const repo = repoPath.split("/").filter(Boolean).pop() || repoPath;
        artifacts.push({
          id: key,
          name: `${repo} ${marker}${iid}`,
          kind: "merge-request",
          url: match[0],
          external: true,
          source: `${label} · ${repoPath}`,
          mimeType: "text/html",
          messageIndex,
        });
      }
    const blocks = (reply.message || "").matchAll(
      /```([^\n]*)\n([\s\S]*?)```/g,
    );
    for (const [index, match] of [...blocks].entries()) {
      const label = match[1].trim();
      const firstSpace = label.search(/\s/);
      const rawLang = firstSpace === -1 ? label : label.slice(0, firstSpace);
      const rawMeta = firstSpace === -1 ? "" : label.slice(firstSpace + 1).trim();
      const meta = parseCodeBlockMeta(rawLang, rawMeta);
      const language = meta.language;
      const type = meta.visual ? language : "code";
      const fileExt = meta.filePath.includes(".")
        ? meta.filePath.split(".").pop().toLowerCase()
        : "";
      const extension =
        {
          mermaid: "mmd",
          echarts: "json",
          svg: "svg",
          html: "html",
          javascript: "js",
          typescript: "ts",
          python: "py",
          slides: "pptx",
          ppt: "pptx",
          json: "json",
        }[language] ||
        fileExt ||
        language ||
        "txt";
      const named = label.match(/(?:filename=|title=)["']?([^\s"']+)/)?.[1];
      const fileName = meta.filePath
        ? meta.filePath.split(/[\\/]/).filter(Boolean).pop()
        : "";
      const lineRange = formatLineRange(meta.startLine, meta.endLine);
      artifacts.push({
        id: `block-${messageIndex}-${index}`,
        name:
          named ||
          fileName ||
          `${blockNames[language] || (english ? "code" : "代码")}-${messageIndex + 1}-${index + 1}.${extension}`,
        kind: type,
        content: match[2],
        language,
        mimeType: type === "svg" ? "image/svg+xml" : "text/plain",
        messageIndex,
        source: meta.filePath
          ? `${referenceSource} · ${meta.filePath}${lineRange ? `:${lineRange}` : ""}`
          : generatedSource,
      });
    }
  });
  const merged = [],
    byResource = new Map();
  for (const artifact of artifacts) {
    if (artifact.resourceKey && byResource.has(artifact.resourceKey)) {
      const old = byResource.get(artifact.resourceKey);
      if (artifact.draft || !old.draft) Object.assign(old, artifact);
      else if (artifact.asset) {
        old.asset = artifact.asset;
        old.name = artifact.name;
      }
    } else {
      merged.push(artifact);
      if (artifact.resourceKey) byResource.set(artifact.resourceKey, artifact);
    }
  }
  return merged;
}
export function projectChange(current, nextProjectId) {
  if (!current) return "draft";
  if ((current.projectId || "") === nextProjectId) return "same";
  return !current.projectId &&
    nextProjectId &&
    !current.shared &&
    !current.runId &&
    !current.workspaceRunId &&
    !current.ownWorkspaceRunIds?.length
    ? "bind"
    : "new";
}
// Mirrors workbenchProjectAllowsUser on the server: owners, members and
// platform admins may chat in a project; a project with neither an owner nor
// members is open to everyone.
export function canChatInProject(project, user) {
  if (!project) return true;
  if (!user) return false;
  if (user.isPlatformAdmin) return true;
  if (String(user.platformRole || "").toLowerCase() === "admin") return true;
  const members = project.members || [];
  if (!project.ownerId && !members.length) return true;
  return (
    project.ownerId === user.id || members.some((m) => m.userId === user.id)
  );
}
// Mirrors canManageProjectRepositories on the server: only the project owner
// or a platform admin may bind repositories. Without a signed-in user the
// server decides (open deployments allow it), so this only says no when it
// knows the answer.
export function canManageProjectRepos(project, user) {
  if (!project || !user || user.isGuest) return true;
  if (user.isPlatformAdmin) return true;
  if (String(user.platformRole || "").toLowerCase() === "admin") return true;
  return Boolean(project.ownerId) && Number(project.ownerId) === Number(user.id);
}
export const UNJOINED_PROJECTS_SECTION = "未加入的项目";
// Pin the selected project if it is still available to the user.
export function projectPickerOptions(projects, user, session, currentProjectId = session?.projectId) {
  const available = [];
  const unjoined = [];
  let currentProject;
  const effect = {
    bind: "绑定当前会话到此项目",
    new: "在此项目新开对话",
  };
  for (const p of projects || []) {
    if (canChatInProject(p, user)) {
      const option = {
        id: p.id,
        label: p.name,
        icon: "folder",
        description: session ? effect[projectChange(session, p.id)] : undefined,
      };
      if (p.id === currentProjectId) currentProject = option;
      else available.push(option);
    } else {
      unjoined.push({
        id: p.id,
        label: p.name,
        icon: "folder",
        section: UNJOINED_PROJECTS_SECTION,
        unavailable: true,
      });
    }
  }
  return [
    ...(currentProject ? [currentProject] : []),
    { id: "", label: "个人对话", description: "不绑定项目", icon: "user", system: true },
    ...available,
    ...unjoined,
  ];
}
export function mergeEvents(previous, events) {
  let answer = previous.plainAnswer ?? previous.answer ?? "";
  let draftBuffer = previous.draftBuffer || "";
  let draftMessage = previous.draftMessage || "";
  let thinking = previous.thinking || "";
  const tools = (previous.tools || []).map((tool) => ({ ...tool }));
  const ids = new Set(tools.map((tool) => tool.id || tool.tool));
  for (const { data: event } of events || []) {
    if (event.kind === "answerReset") {
      answer = "";
      draftBuffer = "";
      draftMessage = "";
    }
    if (event.kind === "draftStart") {
      draftBuffer = "";
      draftMessage = "";
    }
    if (event.kind === "draftDelta") {
      draftBuffer += event.detail || "";
      draftMessage = partialReplyMessage(draftBuffer);
    }
    if (
      event.kind === "answer" &&
      event.text &&
      !(event.full && answer.includes(event.text.trim()))
    )
      answer += event.text;
    if (
      event.kind === "thinking" &&
      event.text &&
      !(event.full && thinking.includes(event.text.trim()))
    )
      thinking += event.text;
    if (event.kind === "tool" && !ids.has(event.id || event.tool)) {
      tools.push(event);
      ids.add(event.id || event.tool);
    }
    if (event.kind === "toolDone") {
      const tool = tools.find((item) => item.id === event.id);
      if (tool) {
        tool.done = true;
        tool.failed = !!event.failed;
      }
    }
  }
  return {
    answer: draftMessage || answer,
    plainAnswer: answer,
    draftBuffer,
    draftMessage,
    thinking,
    tools,
    activity: mergeActivity(previous.activity, events),
  };
}
export function partialReplyMessage(raw) {
  const match = /"message"\s*:\s*"/.exec(raw);
  if (!match) return "";
  const rest = raw.slice(match.index + match[0].length - 1);
  let safe = 1;
  for (let i = 1; i < rest.length; ) {
    if (rest[i] === '"') {
      try {
        return JSON.parse(rest.slice(0, i + 1));
      } catch {
        return "";
      }
    }
    if (rest[i] === "\\") {
      const count = rest[i + 1] === "u" ? 6 : 2;
      if (i + count > rest.length) break;
      i += count;
    } else i++;
    safe = i;
  }
  try {
    return JSON.parse(rest.slice(0, safe) + '"');
  } catch {
    return "";
  }
}
export function restoreStream(snapshot) {
  return {
    ...mergeEvents(
      {},
      (snapshot.activity || []).map((data, sequence) => ({ data, sequence })),
    ),
    answer: snapshot.draftMessage || snapshot.answer || "",
    plainAnswer: snapshot.answer || "",
    draftMessage: snapshot.draftMessage || "",
    draftBuffer: snapshot.draftJSON || "",
  };
}

// Keep the confirmation acknowledgement visible without presenting an internal
// model-resume instruction as something the user typed. Validate the preceding
// saved receipt; ordinary user text must never be hidden by a prefix match.
// Mirrors assistantProposalDeclinedText and assistantProposalExpiredText.
// Conversations saved before the LOOP rename still hold the SOP wording.
const PROPOSAL_DECLINED = [
  "不走 LOOP，这件事由你直接完成。",
  "不走 SOP，这件事由你直接完成。",
];
const PROPOSAL_EXPIRED = [
  "LOOP 建议超时未确认，这件事由你直接完成。",
  "SOP 建议超时未确认，这件事由你直接完成。",
];
// The card already says it timed out, so the turn that hands the work back
// is not shown.
export function isProposalTimeout(message, previous) {
  return (
    message?.role === "user" &&
    message.trigger === "proposal_timeout" &&
    PROPOSAL_EXPIRED.includes(message.content) &&
    previous?.role === "assistant" &&
    (parseReply(previous).drafts || []).some(
      (d) => d.proposal && d.decision === "expired",
    )
  );
}

export function confirmationCaption(message, previous) {
  if (message?.role !== "user" || previous?.role !== "assistant") return "";
  if (PROPOSAL_DECLINED.includes(message.content))
    return (parseReply(previous).drafts || []).some(
      (d) => d.proposal && ["declined", "muted"].includes(d.decision),
    )
      ? "不走 LOOP，让 AI 助手自己做"
      : "";
  const match =
    /^已确认并执行 ([a-z_]+)。请核对这条草稿的保存回执，继续完成原始请求；不要重复刚才的写入，下一项需要确认时提交草稿，全部完成时总结实际结果。$/.exec(
      message.content || "",
    );
  if (
    !match ||
    !parseReply(previous).drafts?.some((d) => d.saved && d.tool === match[1])
  )
    return "";
  const action = actionName(match[1]);
  return uiText(
    `已确认${action}，继续处理`,
    `Confirmed “${displayCopy(action)}”. Continuing.`,
  );
}
