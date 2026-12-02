import { useEffect, useRef, useState } from "react";
import { t } from "./i18n.js";
import HarnessIcon from "./HarnessIcon";
import { api, artifactSourceLabel, messageOffset } from "./api";
import { ArtifactPreview, RichContent } from "./RichContent";
import { DraftCard } from "./SidePanel";
import SopRunPanel, { runStatus } from "./SopRunPanel";
import ChangesPanel from "./ChangesPanel";
import AgentBrowser from "./AgentBrowser";
import WorkspaceIDE from "./WorkspaceIDE";
import { SubagentSession, subagentName, subagentStatus } from "./SubagentSession";
import { DeferredActivity } from "./ActivityTrace";
import { collectSubagents, resumeMissed } from "./activity";
import { IconButton } from "./ui";
import { definitionTarget, actionName, isWorkflowDocument } from "./platform.js";
import { useArtifactPanelLayout } from "./useArtifactPanelLayout";
import "./artifact-panel.css";

const FileText = (props) => <HarnessIcon name="doc" {...props} />;
const FileImage = (props) => <HarnessIcon name="image" {...props} />;
const FileCode = (props) => <HarnessIcon name="stage-ide" {...props} />;
const Presentation = (props) => <HarnessIcon name="monitor" {...props} />;
const Globe = (props) => <HarnessIcon name="globe" {...props} />;
const GitBranch = (props) => <HarnessIcon name="workflow" {...props} />;
const MergeRequest = (props) => <HarnessIcon name="branch" {...props} />;
const UserRound = (props) => <HarnessIcon name="user" {...props} />;
const ChevronLeft = (props) => <HarnessIcon name="chevron-left" {...props} />;
const ChevronRight = (props) => <HarnessIcon name="chevron-right" {...props} />;
const X = (props) => <HarnessIcon name="close" {...props} />;
const ExternalLink = (props) => (
  <HarnessIcon name="preview-expand" {...props} />
);

export function artifactIcon(a) {
  if (a.mimeType?.startsWith("image/")) return FileImage;
  return (
    {
      html: Globe,
      slides: Presentation,
      ppt: Presentation,
      sop: GitBranch,
      "merge-request": MergeRequest,
      role: UserRound,
      code: FileCode,
    }[a.kind] || FileText
  );
}
function DefinitionPreview({ artifact }) {
  const [data, setData] = useState(null),
    [error, setError] = useState("");
  useEffect(() => {
    let current = true;
    setData(null);
    setError("");
    const result =
      artifact.draft?.savedResult?.data || artifact.draft?.savedResult;
    if (
      result?.id ||
      artifact.draft?.body?.nodes ||
      artifact.draft?.body?.prompt
    ) {
      setData(result || artifact.draft.body);
      return;
    }
    const id =
      artifact.asset?.id ||
      (artifact.draft?.tool === "workflows_clone"
        ? artifact.draft.path?.id
        : null);
    if (!id) {
      setData(artifact.draft?.body || {});
      return;
    }
    api(
      `/api/${artifact.kind === "role" ? "agents" : "workflows"}/${encodeURIComponent(id)}`,
    )
      .then((d) => {
        if (current) setData(d);
      })
      .catch((e) => {
        if (current) setError(e.message);
      });
    return () => {
      current = false;
    };
  }, [artifact.id, artifact.asset?.id, artifact.draft?.saved]);
  if (error)
    return (
      <p role="alert" className="error">
        {error}
      </p>
    );
  if (!data) return <p className="muted">{t("正在读取…", "Loading…")}</p>;
  const target = definitionTarget(artifact);
  if (target)
    return (
      <section className="definition-preview">
        <h2>{data.name || artifact.name}</h2>
        <p className="muted">{data.description}</p>
        <a
          className="definition-open-link"
          href={target.href}
          target="_blank"
          rel="noopener noreferrer"
        >
          {target.label}
          <ExternalLink size={15} />
        </a>
      </section>
    );
  return (
    <section className="definition-preview">
      <div className="definition-summary">
        <span className="artifact-type-label">
          {artifact.kind === "sop" ? "LOOP" : t("角色", "Role")}
        </span>
        <h2>{data.name || artifact.name}</h2>
        <p>{data.description}</p>
        <small>
          {artifact.draft && !artifact.draft.saved
            ? t("待确认", "Awaiting confirmation")
            : data.status === "published"
              ? t("已发布", "Published")
              : t("已保存", "Saved")}
        </small>
      </div>
      {artifact.kind === "sop" ? (
        <ol className="definition-node-list">
          {(data.nodes || []).map((node, index) => (
            <li key={node.id}>
              <span className="definition-step-number">{index + 1}</span>
              <div>
                <strong>{node.name || node.id}</strong>
                <small>
                  {node.type === "approval"
                    ? t("人工确认", "Human approval")
                    : node.type === "script"
                      ? t("脚本", "Script")
                      : t("角色执行", "Role execution")}
                </small>
                {node.type === "approval" && node.taskPrompt ? (
                  <details>
                    <summary>{t("确认要求", "Approval requirements")}</summary>
                    <RichContent message={node.taskPrompt} />
                  </details>
                ) : null}
              </div>
            </li>
          ))}
        </ol>
      ) : (
        <>
          <h3>{t("工作说明", "Instructions")}</h3>
          <RichContent
            message={data.prompt || data.description || t("暂无说明", "No instructions")}
          />
          {data.model ? (
            <small className="muted">{t("模型", "Model")} · {data.model}</small>
          ) : null}
        </>
      )}
    </section>
  );
}
function OperationPreview({ artifact, runs }) {
  const draft = artifact.draft;
  const run = runs.find((r) => r.id === draft?.path?.id);
  const node = run?.workflowSnapshot?.nodes?.find(
    (n) => n.id === draft?.body?.nodeId,
  );
  return (
    <section className="operation-preview">
      {run ? (
        <p>
          {run.workflowSnapshot?.name || t("LOOP 运行", "LOOP run")}
          {node ? ` · ${node.name || node.id}` : ""}
        </p>
      ) : null}
    </section>
  );
}

export default function ArtifactPanel({
  artifacts,
  runs,
  selected,
  setSelected,
  chat,
  operationContext,
  onClose,
  open = true,
  view = "artifacts",
  onViewChange = () => {},
  workspaceChanges = null,
  workspaceRunId = "",
  browserRequest = null,
  onBrowserRequestHandled = () => {},
  onAddElement = null,
  onPrepareWorkflowDraft = null,
}) {
  const root = useRef(null);
  const searchInput = useRef(null);
  const [nodeId, setNodeId] = useState(selected?.nodeId || null);
  const [search, setSearch] = useState("");
  const browsing = view === "browser";
  const coding = view === "ide";
  const listView = view !== "changes" && !browsing && !coding;
  const live = !!chat?.busy;
  const subagents = collectSubagents(
    chat?.session?.messages || [],
    live ? chat?.live?.activity || [] : [],
    chat?.model || "",
    messageOffset(chat?.session),
  );
  // A new subagent is keyed by its dispatch until its agent ID arrives, so
  // an opened one is found by either.
  const selectedAgent =
    selected?.kind === "subagent"
      ? subagents.find(
          (agent) =>
            agent.key === selected.agentKey ||
            agent.dispatches.some((step) => step.id === selected.dispatchId),
        )
      : null;
  // A dispatch shown on the open subagent can finish under another agent when
  // its resume did not take. Follow it there instead of staying on the old
  // page, where it would just disappear. Dispatches stay remembered while the
  // finished reply is still loading and the dispatch is briefly nowhere.
  const watched = useRef({ key: null, ids: [] });
  useEffect(() => {
    if (!selectedAgent) return;
    const seen = watched.current;
    if (seen.key !== selectedAgent.key) {
      seen.key = selectedAgent.key;
      seen.ids = [];
    }
    for (const step of selectedAgent.dispatches)
      if (!seen.ids.includes(step.id)) seen.ids.push(step.id);
    for (const agent of subagents) {
      if (agent.key === selectedAgent.key) continue;
      const moved = agent.dispatches.find((step) => seen.ids.includes(step.id) && resumeMissed(step));
      if (!moved) continue;
      setSelected({
        kind: "subagent",
        id: `subagent-${agent.key}`,
        agentKey: agent.key,
        dispatchId: moved.id,
        name: subagentName(agent),
      });
      return;
    }
  });
  // The browser shows a desktop-width page, so it widens the pane like an
  // opened LOOP node and restores the width afterwards.
  const layout = useArtifactPanelLayout(
    root,
    onClose,
    nodeId ||
      (selectedAgent ? `subagent-${selectedAgent.key}` : null) ||
      (browsing && workspaceRunId ? "agent-browser" : null) ||
      (coding && workspaceRunId ? "workspace-ide" : null),
    open,
  );
  const prepareWorkflowDraft = onPrepareWorkflowDraft ? (source) => {
    onPrepareWorkflowDraft(source);
    if (layout.compact) onClose();
  } : null;
  useEffect(
    () => setNodeId(selected?.nodeId || null),
    [selected?.id, selected?.nodeId],
  );
  useEffect(() => setSearch(""), [chat.session?.id]);
  const selectedRun =
    selected?.kind === "run"
      ? runs.find((run) => run.id === selected.runId)
      : null;
  const projectId = chat.session?.projectId || chat.projectId;
  const nodeDefinition = selectedRun?.workflowSnapshot?.nodes?.find(
    (node) => node.id === nodeId,
  );
  const node = selectedRun?.nodes?.[nodeId];
  useEffect(() => {
    const content = root.current?.querySelector(".artifact-panel-content");
    if (content) content.scrollTop = 0;
  }, [selected?.id, nodeId]);
  // External deliverables are listed under 合并请求 with their own section.
  const items = artifacts.filter(
    (artifact) => !artifact.draft && !artifact.asset && !artifact.external,
  );
  const definitions = artifacts.filter((artifact) =>
    definitionTarget(artifact, projectId),
  );
  const operations = artifacts.filter(
    (artifact) =>
      artifact.draft &&
      !definitionTarget(artifact, projectId) &&
      !artifact.draft.saved &&
      !artifact.draft.resolved &&
      !artifact.draft.inherited,
  );
  const mergeRequests = artifacts.filter(
    (artifact) => artifact.kind === "merge-request" && artifact.url,
  );
  const count =
    items.length +
    definitions.length +
    operations.length +
    mergeRequests.length +
    runs.length +
    subagents.length;
  const query = search.trim().toLocaleLowerCase();
  const matches = (...values) =>
    !query ||
    values.filter(Boolean).join(" ").toLocaleLowerCase().includes(query);
  const matchesArtifact = (artifact, group) =>
    matches(
      artifact.name,
      artifact.source,
      artifact.kind,
      artifact.mimeType,
      artifact.asset?.name,
      artifact.asset?.description,
      artifact.asset?.status,
      artifact.draft?.tool && actionName(artifact.draft.tool),
      group,
    );
  const visibleItems = items.filter((artifact) =>
    matchesArtifact(artifact, t("文件", "Files")),
  );
  const visibleDefinitions = definitions.filter((artifact) =>
    matchesArtifact(artifact, t("LOOP 与角色", "LOOP and roles")),
  );
  const visibleOperations = operations.filter((artifact) =>
    matchesArtifact(artifact, t("待确认操作", "Pending operations")),
  );
  const visibleMergeRequests = mergeRequests.filter((artifact) =>
    matches(artifact.name, artifact.source, artifact.url, t("合并请求", "Merge requests")),
  );
  const visibleRuns = runs.filter((run) =>
    matches(
      run.id,
      run.workflowSnapshot?.name,
      runStatus[run.status] || run.status,
      ...(run.workflowSnapshot?.nodes || []).flatMap((item) => [
        item.id,
        item.name,
      ]),
      t("LOOP 运行", "LOOP runs"),
    ),
  );
  const visibleSubagents = subagents.filter((agent) =>
    matches(
      subagentName(agent),
      agent.subagent,
      agent.agentId,
      // Every dispatch's model: a resumed agent may have run on several.
      ...Object.values(agent.models || {}),
      agent.model,
      subagentStatus(agent, live).label,
      ...agent.dispatches.map((step) => step.detail),
      t("子 Agent", "Subagents"),
    ),
  );
  const matchCount =
    visibleItems.length +
    visibleDefinitions.length +
    visibleOperations.length +
    visibleMergeRequests.length +
    visibleRuns.length +
    visibleSubagents.length;
  const row = (artifact) => {
    const Icon = artifactIcon(artifact);
    const target = definitionTarget(artifact, projectId);
    // External deliverables (a submitted pull request) live on the code host,
    // so the row opens them in a new tab instead of opening a local preview.
    const href = target?.href || (artifact.external ? artifact.url : "");
    const Row = href ? "a" : "button";
    const title = target
      ? `${artifact.name} · ${target.label}`
      : artifact.external
        ? t(`${artifact.name} · 在代码仓库打开`, `${artifact.name} · Open in repository`)
        : artifact.name;
    return (
      <Row
        className={`artifact-row artifact-file-row ${selected?.id === artifact.id ? "is-selected" : ""}`}
        key={artifact.id}
        title={title}
        aria-current={selected?.id === artifact.id ? "true" : undefined}
        {...(href
          ? { href, target: "_blank", rel: "noopener noreferrer" }
          : { type: "button", onClick: () => setSelected(artifact) })}
      >
        <span className="artifact-file-icon">
          <Icon size={16} />
        </span>
        <span className="artifact-file-copy">
          <strong>{artifact.name}</strong>
          <small>
            {target
              ? `${artifact.kind === "sop" ? "LOOP" : t("角色", "Role")} · ${artifact.asset?.status === "published" ? t("已发布", "Published") : t("已保存", "Saved")}`
              : artifactSourceLabel(artifact.source)}
            {artifact.size
              ? ` · ${artifact.size < 1024 ? `${artifact.size} B` : `${Math.ceil(artifact.size / 1024)} KB`}`
              : ""}
          </small>
        </span>
        {href ? (
          <ExternalLink className="artifact-row-action" size={13} />
        ) : (
          <ChevronRight className="artifact-row-action" size={13} />
        )}
      </Row>
    );
  };
  return (
    <>
      {!layout.compact ? (
        <div
          role="separator"
          aria-orientation="vertical"
          aria-valuemin={0}
          aria-valuemax={layout.maxWidth}
          aria-valuenow={layout.width}
          aria-label={t("调整产物侧栏宽度", "Resize artifact sidebar")}
          tabIndex={open ? 0 : -1}
          aria-hidden={!open || undefined}
          inert={!open}
          className="artifact-panel-sash"
          onPointerDown={layout.startResize}
          onPointerMove={layout.resize}
          onPointerUp={layout.finishResize}
          onPointerCancel={layout.finishResize}
          onKeyDown={layout.resizeByKey}
          onDoubleClick={layout.resetWidth}
        />
      ) : null}
      <aside
        ref={root}
        className="side-panel artifact-panel"
        id="conversation-artifacts"
        role={layout.compact ? "dialog" : "complementary"}
        aria-modal={layout.compact && open ? "true" : undefined}
        aria-label={view === "changes" ? t("会话改动", "Conversation changes") : browsing ? t("Agent 浏览器", "Agent browser") : coding ? t("工作区 IDE", "Workspace IDE") : t("会话产物", "Conversation artifacts")}
        aria-hidden={!open || undefined}
        inert={!open}
        data-compact={layout.compact || undefined}
        data-covered={layout.covered || undefined}
        data-resizing={layout.dragging || undefined}
      >
        <header className="artifact-panel-header">
          <div className="artifact-panel-tabs" role="tablist" aria-label={t("侧栏内容", "Sidebar content")}>
            <button
              type="button"
              role="tab"
              aria-selected={listView}
              className={listView ? "is-active" : ""}
              onClick={() => onViewChange("artifacts")}
            >
              <HarnessIcon name="artifact" size={14} />
              <span>{t("产物", "Artifacts")}</span>
              <small>{count}</small>
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={view === "changes"}
              className={view === "changes" ? "is-active" : ""}
              onClick={() => onViewChange("changes")}
              disabled={!workspaceRunId}
              title={
                workspaceRunId
                  ? t("查看本次会话写入工作区的改动", "View workspace changes from this conversation")
                  : t("本次会话还没有工作区", "This conversation has no workspace yet")
              }
            >
              <HarnessIcon name="edit" size={14} />
              <span>{t("改动", "Changes")}</span>
              <small>{workspaceChanges?.files?.length || 0}</small>
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={browsing}
              className={browsing ? "is-active" : ""}
              onClick={() => onViewChange("browser")}
              disabled={!workspaceRunId}
              title={
                workspaceRunId
                  ? t("实时查看并操作 Agent 正在用的浏览器", "View and control the agent's browser in real time")
                  : t("本次会话还没有工作区", "This conversation has no workspace yet")
              }
            >
              <HarnessIcon name="stage-browser" size={14} />
              <span>{t("浏览器", "Browser")}</span>
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={coding}
              className={coding ? "is-active" : ""}
              onClick={() => onViewChange("ide")}
              disabled={!workspaceRunId}
              title={
                workspaceRunId
                  ? t("在 VS Code 里浏览、编辑本次会话的工作区", "Browse and edit this conversation's workspace in VS Code")
                  : t("本次会话还没有工作区", "This conversation has no workspace yet")
              }
            >
              <HarnessIcon name="stage-ide" size={14} />
              <span>IDE</span>
            </button>
          </div>
          <div className="artifact-panel-actions">
            {layout.compact ? (
              <button
                type="button"
                className="artifact-panel-back-to-chat"
                aria-label={t("返回聊天", "Back to chat")}
                onClick={onClose}
              >
                <HarnessIcon name="arrow-left" size={16} />
                <span>{t("返回聊天", "Back to chat")}</span>
              </button>
            ) : (
              <IconButton label={t("关闭产物侧栏", "Close artifact sidebar")} onClick={onClose}>
                <X size={16} />
              </IconButton>
            )}
          </div>
        </header>
        {!listView ? null : selected ? (
          <div className="artifact-preview-toolbar">
            <button
              type="button"
              className="artifact-preview-back"
              onClick={() => (nodeId ? setNodeId(null) : setSelected(null))}
            >
              <ChevronLeft size={14} />
              <span>{nodeId ? t("返回流程节点", "Back to workflow nodes") : t("返回产物列表", "Back to artifacts")}</span>
            </button>
            {prepareWorkflowDraft && selected?.kind === "attachment" && isWorkflowDocument(selected.name) ? (
              <button type="button" className="artifact-preview-back"
                onClick={() => prepareWorkflowDraft({ attachment: selected })}>
                <HarnessIcon name="workflow" size={13} />
                <span>{t("存为流程草稿", "Save as workflow draft")}</span>
              </button>
            ) : null}
            {nodeId ? <span className="artifact-node-title">{nodeDefinition?.name || nodeId}</span> : null}
            {selectedAgent ? (
              <>
                <span className="artifact-node-title">{subagentName(selectedAgent)}</span>
                <small className="node-header-meta" title={[selectedAgent.subagent, selectedAgent.agentId, selectedAgent.model].filter(Boolean).join(" · ")}>
                  {[subagentStatus(selectedAgent, live).label, selectedAgent.model].filter(Boolean).join(" · ")}
                </small>
              </>
            ) : null}
            {nodeId ? (
              <small
                className="node-header-meta"
                title={[node?.model, runStatus[node?.status] || node?.status]
                  .filter(Boolean)
                  .join(" · ")}
              >
                {node?.model || runStatus[node?.status]}
              </small>
            ) : null}
          </div>
        ) : count ? (
          <div className="artifact-directory-tools">
            <label className="artifact-search">
              <HarnessIcon name="search" size={14} />
              <input
                ref={searchInput}
                type="search"
                aria-label={t("搜索产物", "Search artifacts")}
                placeholder={t("搜索产物", "Search artifacts")}
                value={search}
                onChange={(event) => setSearch(event.target.value)}
                onKeyDown={(event) => {
                  if (event.key === "Escape" && search) {
                    event.preventDefault();
                    event.stopPropagation();
                    setSearch("");
                  }
                }}
              />
              {search ? (
                <IconButton
                  label={t("清空产物搜索", "Clear artifact search")}
                  onClick={() => {
                    setSearch("");
                    searchInput.current?.focus();
                  }}
                >
                  <X size={13} />
                </IconButton>
              ) : null}
            </label>
            {query ? (
              <span className="artifact-search-count" role="status">
                {t(`${matchCount} 项`, `${matchCount} items`)}
              </span>
            ) : null}
          </div>
        ) : null}
        {view === "changes" ? (
          <div className="artifact-panel-content">
            <ChangesPanel key={workspaceRunId} changes={workspaceChanges}
              onPrepareWorkflowDraft={prepareWorkflowDraft} />
          </div>
        ) : null}
        {coding ? (
          <div className="artifact-panel-content workspace-ide-content">
            {workspaceRunId && open ? (
              <WorkspaceIDE
                key={workspaceRunId}
                runId={workspaceRunId}
                onMaximize={layout.compact ? undefined : layout.toggleCovered}
              />
            ) : (
              <div className="agent-browser-empty" role="status">
                <HarnessIcon name="stage-ide" size={28} />
                <p>{t("本次会话还没有工作区。让助手打开工作区后，可以在这里用 VS Code 浏览和编辑它的代码。", "This conversation has no workspace yet. Ask the assistant to open one to browse and edit its code here in VS Code.")}</p>
              </div>
            )}
          </div>
        ) : null}
        {browsing ? (
          <div className="artifact-panel-content agent-browser-content">
            {workspaceRunId && open ? (
              <AgentBrowser
                key={workspaceRunId}
                runId={workspaceRunId}
                request={browserRequest}
                onRequestHandled={onBrowserRequestHandled}
                onAddElement={
                  onAddElement &&
                  ((ref) => {
                    onAddElement(ref);
                    // A compact panel covers the composer: go back so the
                    // new chip is in view.
                    if (layout.compact) onClose();
                  })
                }
              />
            ) : (
              <div className="agent-browser-empty" role="status">
                <HarnessIcon name="stage-browser" size={28} />
                <p>{t("本次会话还没有工作区。让助手打开工作区或网页后，可以在这里实时查看和操作它用的浏览器。", "This conversation has no workspace yet. Ask the assistant to open a workspace or web page to view and control its browser here.")}</p>
              </div>
            )}
          </div>
        ) : null}
        {!listView ? null : (
        <div className="artifact-panel-content">
          {selectedRun ? (
            <SopRunPanel
              key={selectedRun.id}
              runs={[selectedRun]}
              embedded
              selectedNodeId={nodeId}
              onSelectNode={setNodeId}
              onClose={() => setSelected(null)}
            />
          ) : selectedAgent?.deferredActivity ? (
            <DeferredActivity {...selectedAgent.deferredActivity} sessionId={chat.session.id} loadActivity={chat.loadActivity} />
          ) : selectedAgent ? (
            <SubagentSession
              agent={selectedAgent}
              live={live}
              artifacts={artifacts}
              onOpenArtifact={setSelected}
            />
          ) : selected?.kind === "subagent" ? (
            <div className="artifact-panel-empty" role="status">
              <HarnessIcon name="user" size={28} />
              <p>{t("这个子 Agent 的记录已不在当前对话里。", "This subagent's history is no longer in the current conversation.")}</p>
            </div>
          ) : selected ? (
            <div className="artifact-panel-preview">
              {["sop", "role"].includes(selected.kind) ? (
                <DefinitionPreview artifact={selected} />
              ) : selected.kind === "operation" ? (
                <OperationPreview artifact={selected} runs={runs} />
              ) : (
                <ArtifactPreview
                  artifact={selected}
                  knowledgeReads={
                    selected.knowledgeReads ||
                    (selected.nodeId
                      ? // Never borrow another run's reads for the same node.
                        (selected.runId
                          ? runs?.find((r) => r.id === selected.runId)
                          : runs?.find(
                              (r) => r.nodes?.[selected.nodeId]?.knowledgeReads?.length,
                            )
                        )?.nodes?.[selected.nodeId]?.knowledgeReads || []
                      : [])
                  }
                  attempt={selected.attempt}
                />
              )}
              {selected.draft ? (
                <DraftCard
                  artifact={selected}
                  context={
                    operationContext || {
                      projects: chat.projects,
                      projectId,
                      runs,
                      references:
                        chat.session?.messages?.flatMap(
                          (message) => message.references || [],
                        ) || [],
                    }
                  }
                  onApply={chat.readOnly ? null : chat.applyDraft}
                  onPreview={() => {}}
                />
              ) : null}
            </div>
          ) : (
            <>
              {visibleMergeRequests.length ? (
                <section className="artifact-section">
                  <h3>{t("合并请求", "Merge requests")}</h3>
                  {visibleMergeRequests.map(row)}
                </section>
              ) : null}
              {visibleItems.length ? (
                <section className="artifact-section">
                  <h3>{t("文件", "Files")}</h3>
                  {visibleItems.map(row)}
                </section>
              ) : null}
              {visibleDefinitions.length ? (
                <section className="artifact-section">
                  <h3>{t("LOOP 与角色", "LOOP and roles")}</h3>
                  {visibleDefinitions.map(row)}
                </section>
              ) : null}
              {visibleRuns.length ? (
                <section className="artifact-section">
                  <h3>{t("LOOP 运行", "LOOP runs")}</h3>
                  {visibleRuns.map((run) => (
                    <button
                      type="button"
                      className="artifact-row artifact-run-row"
                      key={run.id}
                      onClick={() =>
                        setSelected({
                          kind: "run",
                          id: run.id,
                          runId: run.id,
                          name: run.workflowSnapshot?.name || t("LOOP 运行", "LOOP run"),
                        })
                      }
                    >
                      <span className="artifact-file-icon">
                        <GitBranch size={16} />
                      </span>
                      <span className="artifact-file-copy">
                        <strong>
                          {run.workflowSnapshot?.name || t("LOOP 运行", "LOOP run")}
                        </strong>
                        <small>
                          <i
                            className={`artifact-run-dot status-${run.status}`}
                          />
                          {runStatus[run.status] || run.status} ·{" "}
                          {
                            Object.values(run.nodes || {}).filter(
                              (item) => item.status === "succeeded",
                            ).length
                          }
                          /{run.workflowSnapshot?.nodes?.length || 0} {t("节点", "nodes")}
                        </small>
                      </span>
                      <ChevronRight className="artifact-row-action" size={13} />
                    </button>
                  ))}
                </section>
              ) : null}
              {visibleSubagents.length ? (
                <section className="artifact-section">
                  <h3>{t("子 Agent", "Subagents")}</h3>
                  {visibleSubagents.map((agent) => {
                    const status = subagentStatus(agent, live);
                    const count = agent.dispatches.length;
                    return (
                      <button
                        type="button"
                        className="artifact-row artifact-run-row"
                        key={agent.key}
                        onClick={() =>
                          setSelected({
                            kind: "subagent",
                            id: `subagent-${agent.key}`,
                            agentKey: agent.key,
                            dispatchId: agent.dispatches[0]?.id,
                            name: subagentName(agent),
                          })
                        }
                      >
                        <span className="artifact-file-icon">
                          <HarnessIcon
                            name={status.tone === "running" ? "spinner" : "user"}
                            motion={status.tone === "running" ? "busy" : "idle"}
                            size={16}
                          />
                        </span>
                        <span className="artifact-file-copy">
                          <strong>{subagentName(agent)}</strong>
                          <small>
                            <i className={`artifact-run-dot status-${{ done: "succeeded", running: "running", failed: "failed" }[status.tone] || "canceled"}`} />
                            {status.label}
                            {agent.model ? t(` · 模型 ${agent.model}`, ` · Model ${agent.model}`) : ""}
                            {count > 1 ? t(` · 派发 ${count} 次`, ` · ${count} dispatches`) : ""}
                            {agent.dispatches.at(-1)?.detail
                              ? ` · ${agent.dispatches.at(-1).detail}`
                              : ""}
                          </small>
                        </span>
                        <ChevronRight className="artifact-row-action" size={13} />
                      </button>
                    );
                  })}
                </section>
              ) : null}
              {visibleOperations.length ? (
                <section className="artifact-section">
                  <h3>{t("待确认操作", "Pending operations")}</h3>
                  {visibleOperations.map(row)}
                </section>
              ) : null}
              {!matchCount ? (
                <div className="artifact-panel-empty" role="status">
                  <HarnessIcon name="artifact" size={28} />
                  <p>{query ? t("没有匹配的产物。", "No matching artifacts.") : t("此会话还没有产物。", "This conversation has no artifacts yet.")}</p>
                  {!query ? <p>{t("会话生成的文档、图片、代码文件和 LOOP 节点交付物会出现在这里。", "Documents, images, code files, and LOOP node deliverables generated in the conversation appear here.")}</p> : null}
                </div>
              ) : null}
            </>
          )}
        </div>
        )}
      </aside>
    </>
  );
}
