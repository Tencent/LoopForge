import { t } from "./i18n.js";

export const isWorkflowDocument = (name) => /\.(?:md|markdown|txt|ya?ml|json)$/i.test(name || "");

export const actionNames = {
  runs_start: "启动 LOOP",
  runs_approve: "批准节点",
  runs_reject: "退回节点",
  runs_retry: "重试节点",
  runs_cancel: "取消运行",
  runs_pause: "暂停运行",
  runs_resume: "继续运行",
  issues_dispatch: "派发 LOOP",
  issues_save: "保存需求",
  issues_import_tapd: "导入 TAPD 需求",
  issues_chat_clarify: "发起 AI 需求澄清",
  issues_clarification_save: "保存并回写需求澄清",
  issues_delete: "删除需求",
  issues_comments_add: "添加需求评论",
  issues_reopen: "重新打开需求",
  workflows_save: "保存 LOOP",
  workflows_clone: "复制 LOOP",
  workflows_publish: "发布 LOOP",
  agents_save: "保存角色",
  assistant_tasks_save: "保存定时任务",
};
const entities = {
  agents: "角色",
  workflows: "LOOP",
  projects: "项目",
  repositories: "仓库",
  rules: "规则",
  skills: "技能",
  mcp_servers: "MCP 服务",
  schedule_jobs: "平台定时任务",
  assistant_tasks: "助手定时任务",
  runs: "运行",
  issues: "需求",
  sandboxes: "沙箱",
  executors: "执行器",
};
const verbs = {
  save: "保存",
  delete: "删除",
  publish: "发布",
  clone: "复制",
  start: "启动",
  cancel: "取消",
  retry: "重试",
  pause: "暂停",
  resume: "继续",
  run: "执行",
  import: "导入",
  restore: "恢复",
};
const englishActionNames = {
  runs_start: "Start LOOP", runs_approve: "Approve node", runs_reject: "Reject node",
  runs_retry: "Retry node", runs_cancel: "Cancel run", runs_pause: "Pause run", runs_resume: "Resume run",
  issues_dispatch: "Dispatch LOOP", issues_save: "Save requirement", issues_import_tapd: "Import TAPD requirement",
  issues_chat_clarify: "Start AI requirement clarification", issues_clarification_save: "Save and sync requirement clarification",
  issues_delete: "Delete requirement", issues_comments_add: "Add requirement comment", issues_reopen: "Reopen requirement",
  workflows_save: "Save LOOP", workflows_clone: "Clone LOOP", workflows_publish: "Publish LOOP",
  agents_save: "Save role", assistant_tasks_save: "Save scheduled task",
};
const englishEntities = { agents: "role", workflows: "LOOP", projects: "project", repositories: "repository", rules: "rule", skills: "skill", mcp_servers: "MCP server", schedule_jobs: "platform scheduled task", assistant_tasks: "assistant scheduled task", runs: "run", issues: "requirement", sandboxes: "sandbox", executors: "executor" };
const englishVerbs = { save: "Save", delete: "Delete", publish: "Publish", clone: "Clone", start: "Start", cancel: "Cancel", retry: "Retry", pause: "Pause", resume: "Resume", run: "Run", import: "Import", restore: "Restore" };
export const actionName = (tool) => {
  if (actionNames[tool]) return t(actionNames[tool], englishActionNames[tool]);
  const match = tool?.match(/^(.*)_([^_]+)$/);
  return match && entities[match[1]] && verbs[match[2]]
    ? t(verbs[match[2]] + entities[match[1]], `${englishVerbs[match[2]]} ${englishEntities[match[1]]}`)
    : tool
      ? t(`执行 ${tool}`, `Execute ${tool}`)
      : t("未指定操作", "Unspecified operation");
};
// The name a draft saves. A requirement's name is its title: an issue has no
// name field, so a "name" a model adds to an issues_* body is never stored.
export const draftName = (draft) => {
  const body = draft?.body || {};
  return draft?.tool?.startsWith("issues_") ? body.title : body.name || body.title;
};
export const visibleSidebarArtifact = (a) =>
  !a.draft ||
  !!definitionTarget(a) ||
  (!a.draft.saved &&
    !a.draft.resolved &&
    !a.draft.inherited &&
    a.draft.decision !== "rejected");

export function definitionTarget(artifact, projectId = "") {
  if (!["sop", "role"].includes(artifact?.kind)) return null;
  if (artifact.draft && !artifact.draft.saved) return null;
  const saved =
    artifact.draft?.savedResult?.data || artifact.draft?.savedResult;
  const asset = artifact.asset || saved;
  if (!asset?.id) return null;
  const project =
    asset.projectId || artifact.draft?.body?.projectId || projectId;
  return {
    id: asset.id,
    href: `/${project ? `?projectId=${encodeURIComponent(project)}` : ""}#/${artifact.kind === "sop" ? "flow" : "agents"}/${encodeURIComponent(asset.id)}`,
    label: artifact.kind === "sop" ? t("打开 LOOP 编排", "Open LOOP orchestration") : t("打开角色定义", "Open role definition"),
  };
}

// After a new project is created from a chat the user wants to keep working in
// it, but the chat stays bound to its own project and the assistant cannot
// switch it. Link to the Studio with the new project selected.
export function projectEntryTarget(draft, currentProjectId = "") {
  if (draft?.tool !== "projects_save" || !draft.saved) return null;
  const saved = draft.savedResult?.data || draft.savedResult || {};
  const id = saved.id || draft.body?.id;
  if (!id || id === currentProjectId) return null;
  return {
    href: `/?projectId=${encodeURIComponent(id)}#/collaboration`,
    label: t(`进入项目「${saved.name || draft.body?.name || id}」继续对话`, `Continue the conversation in project “${saved.name || draft.body?.name || id}”`),
  };
}

// A historical approval draft may already have been approved in a later turn.
// Derive its current display state without rewriting its execution receipt.
export function reconcileOperation(artifact, runs) {
  const draft = artifact.draft;
  if (!draft || draft.saved || draft.inherited || draft.tool !== "runs_approve")
    return artifact;
  const run = runs.find((r) => r.id === draft.path?.id);
  const node = run?.nodes?.[draft.body?.nodeId];
  if (!["succeeded", "skipped"].includes(node?.status)) return artifact;
  return { ...artifact, source: "已完成", draft: { ...draft, resolved: true } };
}
