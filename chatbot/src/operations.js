import { actionName, draftName } from "./platform.js";
import { displayCopy, uiText } from "./display-copy.js";

const canonical = (value) =>
  Array.isArray(value)
    ? value.map(canonical)
    : value && typeof value === "object"
      ? Object.fromEntries(
          Object.keys(value)
            .sort()
            .filter((key) => value[key] !== undefined)
            .map((key) => [key, canonical(value[key])]),
        )
      : value;
export function reviewedOperation(draft, review = {}) {
  const actual = {
    tool: draft.tool,
    path: draft.path,
    query: draft.query,
    body: draft.body,
  };
  if (
    review.expected &&
    JSON.stringify(canonical(actual)) !==
      JSON.stringify(canonical(review.expected))
  )
    throw Object.assign(Error("操作内容已更新，请重新核对后再确认。"), {
      draftChanged: true,
    });
  const result =
    review.bodyPatch && draft.tool === "issues_import_tapd"
      ? {
          ...draft,
          body: {
            ...draft.body,
            repositoryIds: review.bodyPatch.repositoryIds,
            repositoryId: "",
          },
        }
      : draft;
  const invalid = operationValidation(result);
  if (invalid) throw Error(invalid);
  return result;
}

// Patch only the reviewed card. Other tabs may have added turns or recorded
// receipts on other cards while the platform operation was running.
export function sessionWithDraftReceipt(original, latest, messageIndex, draftIndex, completed) {
  const source = original.messages?.[messageIndex];
  const message = latest.messages?.[messageIndex];
  const changed = () => Error("这条草稿已更改，请核对已执行的结果。");
  if (
    source?.role !== "assistant" || message?.role !== "assistant" ||
    latest.id !== original.id || (latest.historyRevision ?? 0) !== (original.historyRevision ?? 0) ||
    message.createdAt !== source.createdAt || message.generationId !== source.generationId
  ) {
    throw changed();
  }
  const before = JSON.parse(source.content);
  let reply;
  try {
    reply = JSON.parse(message.content);
  } catch {
    throw changed();
  }
  const expected = before.drafts?.[draftIndex];
  const current = reply?.drafts?.[draftIndex];
  if (!expected || !current || reply.message !== before.message) throw changed();
  const same = (a, b) => JSON.stringify(canonical(a)) === JSON.stringify(canonical(b));
  if (current.saved && same(current, completed)) return null;
  if (!same(current, expected)) throw changed();
  reply.drafts[draftIndex] = completed;
  const messages = [...latest.messages];
  messages[messageIndex] = { ...message, content: JSON.stringify(reply) };
  return { ...latest, messages, title: undefined, titleEdited: undefined, titleGenerated: undefined };
}

export function operationValidation(draft) {
  if (!draft?.tool) return "缺少操作名称，无法执行。";
  if (draft.tool === "issues_import_tapd") {
    if (
      typeof draft.body?.projectId !== "string" ||
      !draft.body.projectId.trim()
    )
      return "请先指定导入的目标项目。";
    if (typeof draft.body?.url !== "string" || !draft.body.url.trim())
      return "缺少 TAPD 需求链接。";
    if (!repositoryIds(draft.body).length)
      return "请至少选择一个代码仓库后再确认导入。";
  }
  return "";
}
export function repositoryIds(body) {
  return [
    ...new Set(
      [
        ...(Array.isArray(body?.repositoryIds) ? body.repositoryIds : []),
        body?.repositoryId,
      ]
        .filter((id) => typeof id === "string" && id.trim())
        .map((id) => id.trim()),
    ),
  ];
}
// Platform-level resources belong to no project; the session's project must not
// be shown as theirs (a new project would read "项目：<current project>").
const GLOBAL_SAVE_TOOLS = new Set([
  "projects_save",
  "business_domains_save",
  "sync_config_save",
]);
// A requirement priority as the requirement list shows it. A value the platform
// does not know (the server rejects it) is shown as written so the card does
// not hide what would be saved.
const ISSUE_PRIORITY_LABELS = {
  urgent: "紧急",
  high: "高",
  medium: "中",
  low: "低",
};
function issuePriorityLabel(value) {
  const raw = typeof value === "string" ? value.trim() : "";
  return ISSUE_PRIORITY_LABELS[raw.toLowerCase()] || raw;
}
// repo.GenericBackendDeliveryWorkflowID, bound to new projects by default.
const DEFAULT_PROJECT_WORKFLOW = "generic-backend-delivery";
function issueDraftWithoutLoop(body, target) {
  const mode = String(body.sopMode ?? "").trim().toLowerCase();
  if (mode || target) return mode === "none";
  const kind = String(body.kind ?? "").trim().toLowerCase();
  const source = String(body.source ?? "").trim().toLowerCase();
  if (kind === "issue" || source === "gongfeng") return false;
  if (kind !== "requirement" && !["", "local", "tapd"].includes(source))
    return false;
  const hasSteps =
    Array.isArray(body.sopBindings) &&
    body.sopBindings.some((step) => String(step?.workflowId ?? "").trim());
  return (
    !String(body.workflowId ?? "").trim() &&
    !String(body.playbookId ?? "").trim() &&
    !hasSteps
  );
}

export function operationSummary(
  draft,
  { projects = [], references = [], projectId = "", runs = [] } = {},
) {
  const body = draft.body || {};
  const project = GLOBAL_SAVE_TOOLS.has(draft.tool)
    ? ""
    : body.projectId || projectId;
  const named = (type, id) =>
    references.find((r) => r.type === type && r.id === id)?.name || id;
  const target = draft.path?.id || body.id;
  const name = draftName(draft);
  const existingProject =
    draft.tool === "projects_save" && projects.some((p) => p.id === target);
  // Mirrors saveProject: a new project without a workflowId is bound to the
  // generic backend LOOP, so the card says so instead of showing nothing.
  const withoutSOP =
    draft.tool === "issues_save" && issueDraftWithoutLoop(body, target);
  const sop = withoutSOP
    ? "不使用 LOOP"
    : body.workflowId
      ? named("sop", body.workflowId)
      : draft.tool === "projects_save" && !existingProject
        ? `${references.find((r) => r.type === "sop" && r.id === DEFAULT_PROJECT_WORKFLOW)?.name || "通用后端交付 LOOP"}（默认）`
        : "";
  const targetType = targetReferenceType(draft.tool);
  // A run of this conversation is already loaded with its LOOP snapshot.
  const run =
    targetType === "run" ? runs.find((r) => r?.id === target) : undefined;
  const runLoop = run?.workflowSnapshot?.name;
  const targetName = !target
    ? ""
    : draft.tool?.startsWith("projects_")
      ? projects.find((p) => p.id === target)?.name || target
      : runLoop
        ? `${runLoop} · ${target}`
        : targetType
          ? named(targetType, target)
          : target;
  const nodeName =
    body.nodeId &&
    (run?.workflowSnapshot?.nodes?.find((n) => n.id === body.nodeId)?.name ||
      body.nodeId);
  const fields = [
    [
      "项目",
      project ? projects.find((p) => p.id === project)?.name || project : "",
    ],
    ["名称", name],
    // A resolved target that repeats the name says nothing new.
    [
      uiText("目标", "Target"),
      targetName === name && targetName !== target
        ? ""
        : targetName,
    ],
    ["TAPD 链接", body.url],
    [
      "代码仓库",
      repositoryIds(body)
        .map((id) => named("repository", id))
        .join("、"),
    ],
    ["LOOP", sop],
    [
      "优先级",
      draft.tool === "issues_save" ? issuePriorityLabel(body.priority) : "",
    ],
    ["节点", nodeName],
    ["说明", body.description || body.reason],
    ["澄清结论", draft.tool === "issues_dispatch" ? body.clarification : ""],
  ].filter(
    ([, value]) => value !== undefined && value !== null && value !== "",
  );
  const title = actionName(draft.tool);
  const effect =
    {
      issues_import_tapd:
        "从 TAPD 导入需求并关联所选仓库，导入后继续当前对话。",
      issues_dispatch: "为这条需求派发 LOOP，创建新的运行。",
      runs_start: "启动一次新的 LOOP 运行。",
      runs_approve: "批准此节点，流程将继续执行后续节点。",
      runs_reject: "退回此节点，流程将按 LOOP 的退回路径继续。",
      issues_clarification_save: "保存澄清结果，并回写需求的外部来源。",
      projects_save: existingProject
        ? "修改这个项目的设置。"
        : "新建一个独立项目，不归属当前对话所在的项目。",
    }[draft.tool] || uiText(
      `${title}，使用下方列出的目标与参数。`,
      `${displayCopy(title)} using the target and parameters below.`,
    );
  return { title, fields, effect };
}
// The object an operation acts on, as the reference type the workbench
// reference API returns. Projects come from the project list instead.
const TARGET_REFERENCE_TYPES = [
  ["issues_", "issue"],
  ["runs_", "run"],
  ["workflows_", "sop"],
  ["agents_", "agent"],
  ["skills_", "skill"],
];
function targetReferenceType(tool) {
  return (
    TARGET_REFERENCE_TYPES.find(([prefix]) => tool?.startsWith(prefix))?.[1] ||
    ""
  );
}
// For an existing project edit, resolve its private references in that project.
// A new project has no reference catalog yet, so use the chat's project.
export function operationReferenceProject(draft, projectId = "", projects = []) {
  if (draft?.tool === "projects_save") {
    const target = draft.path?.id || draft.body?.id;
    if (target && projects.some((item) => item.id === target)) return target;
  }
  return GLOBAL_SAVE_TOOLS.has(draft?.tool)
    ? projectId
    : draft?.body?.projectId || projectId;
}
// IDs on the confirmation card that need a display name: the bound LOOP, the
// repositories and the object the operation acts on. TAPD import loads its
// repository choices separately.
export function operationReferenceLookups(draft) {
  if (!draft?.tool) return [];
  const body = draft.body || {};
  const out = [];
  const add = (type, id) => {
    const value = typeof id === "string" ? id.trim() : "";
    if (value && !out.some((r) => r.type === type && r.id === value))
      out.push({ type, id: value });
  };
  add("sop", body.workflowId);
  if (draft.tool !== "issues_import_tapd")
    for (const id of repositoryIds(body)) add("repository", id);
  const target = operationTargetReference(draft);
  if (target) add(target.type, target.id);
  return out;
}
// The object an operation writes or acts on, as a reference lookup; null when
// the draft names none (a new object whose ID the platform will assign).
export function operationTargetReference(draft) {
  const type = targetReferenceType(draft?.tool);
  const raw = draft?.path?.id || draft?.body?.id;
  const id = typeof raw === "string" ? raw.trim() : "";
  return type && id ? { type, id } : null;
}
export function operationError(value) {
  const text =
    value instanceof Error ? value.message : String(value || "操作失败");
  try {
    const data = JSON.parse(text);
    if (typeof data.error === "string") return data.error;
    if (typeof data.error?.message === "string") return data.error.message;
  } catch {
    /* Plain text errors need no conversion. */
  }
  return text;
}
