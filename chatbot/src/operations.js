import { chatT, chatLocale } from "./locale.js";
import { actionName, draftName } from "./platform.js";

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
    throw Object.assign(Error(chatT("操作内容已更新，请重新核对后再确认。", "Nội dung thao tác đã thay đổi, hãy kiểm tra lại trước khi xác nhận.")), {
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

export function operationValidation(draft) {
  if (!draft?.tool) return chatT("缺少操作名称，无法执行。", "Thiếu tên thao tác, không thể thực thi.");
  if (draft.tool === "issues_import_tapd") {
    if (
      typeof draft.body?.projectId !== "string" ||
      !draft.body.projectId.trim()
    )
      return chatT("请先指定导入的目标项目。", "Hãy chỉ định dự án đích để nhập.");
    if (typeof draft.body?.url !== "string" || !draft.body.url.trim())
      return chatT("缺少 TAPD 需求链接。", "Thiếu liên kết yêu cầu TAPD.");
    if (!repositoryIds(draft.body).length)
      return chatT("请至少选择一个代码仓库后再确认导入。", "Chọn ít nhất một kho mã trước khi xác nhận nhập.");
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
// repo.GenericBackendDeliveryWorkflowID, bound to new projects by default.
const DEFAULT_PROJECT_WORKFLOW = "generic-backend-delivery";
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
  // A requirement that opts out of LOOP drops its workflowId on save.
  const withoutSOP =
    draft.tool === "issues_save" &&
    String(body.sopMode ?? "")
      .trim()
      .toLowerCase() === "none";
  const sop = withoutSOP
    ? chatT("不使用 LOOP", "Không dùng LOOP")
    : body.workflowId
      ? named("sop", body.workflowId)
      : draft.tool === "projects_save" && !existingProject
        ? `${references.find((r) => r.type === "sop" && r.id === DEFAULT_PROJECT_WORKFLOW)?.name || chatT("通用后端交付 LOOP", "LOOP bàn giao backend dùng chung")}${chatT("（默认）", " (mặc định)")}`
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
      chatT("项目", "Dự án"),
      project ? projects.find((p) => p.id === project)?.name || project : "",
    ],
    [chatT("名称", "Tên", "Name"), name],
    // A resolved target that repeats the name says nothing new.
    [
      chatT("目标", "Đích", "Target"),
      targetName === (name) && targetName !== target
        ? ""
        : targetName,
    ],
    [chatT("TAPD 链接", "Liên kết TAPD", "TAPD link"), body.url],
    [
      chatT("代码仓库", "Kho mã"),
      repositoryIds(body)
        .map((id) => named("repository", id))
        .join("、"),
    ],
    ["LOOP", sop],
    [chatT("节点", "Nút", "Step"), nodeName],
    [chatT("说明", "Mô tả", "Description"), body.description || body.reason],
    [chatT("澄清结论", "Kết luận làm rõ"), draft.tool === "issues_dispatch" ? body.clarification : ""],
  ].filter(
    ([, value]) => value !== undefined && value !== null && value !== "",
  );
  const effect =
    {
      issues_import_tapd:
        chatT("从 TAPD 导入需求并关联所选仓库，导入后继续当前对话。", "Nhập yêu cầu từ TAPD và liên kết kho mã đã chọn, sau đó tiếp tục hội thoại hiện tại."),
      issues_dispatch: chatT("为这条需求派发 LOOP，创建新的运行。", "Điều phối LOOP cho yêu cầu này và tạo lượt chạy mới."),
      runs_start: chatT("启动一次新的 LOOP 运行。", "Khởi tạo lượt chạy LOOP mới."),
      runs_approve: chatT("批准此节点，流程将继续执行后续节点。", "Phê duyệt nút này để quy trình tiếp tục thực thi các nút sau."),
      runs_reject: chatT("退回此节点，流程将按 LOOP 的退回路径继续。", "Trả lại nút này; quy trình tiếp tục theo đường quay lại của LOOP."),
      issues_clarification_save: chatT("保存澄清结果，并回写需求的外部来源。", "Lưu kết quả làm rõ và ghi lại vào nguồn yêu cầu bên ngoài."),
      projects_save: existingProject
        ? chatT("修改这个项目的设置。", "Thay đổi cài đặt dự án này.")
        : chatT("新建一个独立项目，不归属当前对话所在的项目。", "Tạo dự án độc lập, không thuộc dự án của hội thoại hiện tại."),
    }[draft.tool] || `${actionName(draft.tool)}${chatT("，使用下方列出的目标与参数。", ": sử dụng đích và tham số được liệt kê bên dưới.")}`;
  return { title: actionName(draft.tool), fields, effect };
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
    value instanceof Error ? value.message : String(value || chatT("操作失败", "Thao tác thất bại"));
  try {
    const data = JSON.parse(text);
    if (typeof data.error === "string") return data.error;
    if (typeof data.error?.message === "string") return data.error.message;
  } catch {
    /* Plain text errors need no conversion. */
  }
  return text;
}
