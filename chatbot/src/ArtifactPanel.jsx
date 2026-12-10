import React, { useEffect, useRef, useState } from "react";
import HarnessIcon from "./HarnessIcon";
import { api, messageOffset } from "./api";
import { ArtifactPreview, RichContent } from "./RichContent";
import ArtifactFileRow from "./ArtifactFileRow";
import { DraftCard } from "./SidePanel";
import SopRunPanel, { runStatus } from "./SopRunPanel";
import { nodeReviewArtifacts, openRunPage, runAttentionNode } from "./sop-review.js";
import ChangesPanel from "./ChangesPanel";
import AgentBrowser from "./AgentBrowser";
import WorkspaceIDE from "./WorkspaceIDE";
import { SubagentSession, subagentName, subagentStatus } from "./SubagentSession";
import { collectSubagents, resumeMissed } from "./activity";
import { IconButton } from "./ui";
import { definitionTarget, actionName, isWorkflowDocument } from "./platform.js";
import { displayCopy, uiText } from "./display-copy.js";
import { useArtifactPanelLayout } from "./useArtifactPanelLayout";
import "./artifact-panel.css";

const GitBranch = (props) => <HarnessIcon name="workflow" {...props} />;
const ChevronLeft = (props) => <HarnessIcon name="chevron-left" {...props} />;
const ChevronRight = (props) => <HarnessIcon name="chevron-right" {...props} />;
const X = (props) => <HarnessIcon name="close" {...props} />;
const ExternalLink = (props) => (
  <HarnessIcon name="preview-expand" {...props} />
);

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
  if (!data) return <p className="muted">正在读取…</p>;
  const target = definitionTarget(artifact);
  if (target)
    return (
      <section className="definition-preview">
        <h2 data-i18n-skip="">{data.name || artifact.name}</h2>
        <p className="muted" data-i18n-skip="">{data.description}</p>
        <a
          className="definition-open-link"
          href={target.href}
          target="_blank"
          rel="noopener noreferrer"
        >
          {displayCopy(target.label)}
          <ExternalLink size={15} />
        </a>
      </section>
    );
  return (
    <section className="definition-preview">
      <div className="definition-summary">
        <span className="artifact-type-label">
          {artifact.kind === "sop" ? "LOOP" : "角色"}
        </span>
        <h2 data-i18n-skip="">{data.name || artifact.name}</h2>
        <p data-i18n-skip="">{data.description}</p>
        <small>
          {artifact.draft && !artifact.draft.saved
            ? "待确认"
            : data.status === "published"
              ? "已发布"
              : "已保存"}
        </small>
      </div>
      {artifact.kind === "sop" ? (
        <ol className="definition-node-list">
          {(data.nodes || []).map((node, index) => (
            <li key={node.id}>
              <span className="definition-step-number">{index + 1}</span>
              <div>
                <strong data-i18n-skip="">{node.name || node.id}</strong>
                <small>
                  {node.type === "approval"
                    ? "人工确认"
                    : node.type === "script"
                      ? "脚本"
                      : "角色执行"}
                </small>
                {node.type === "approval" && node.taskPrompt ? (
                  <details>
                    <summary>确认要求</summary>
                    <RichContent message={node.taskPrompt} />
                  </details>
                ) : null}
              </div>
            </li>
          ))}
        </ol>
      ) : (
        <>
          <h3>工作说明</h3>
          <RichContent
            message={data.prompt || data.description || "暂无说明"}
          />
          {data.model ? (
            <small className="muted">模型 · {data.model}</small>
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
          <span data-i18n-skip={run.workflowSnapshot?.name ? "" : undefined}>{run.workflowSnapshot?.name || "LOOP 运行"}</span>
          {node ? <> · <span data-i18n-skip="">{node.name || node.id}</span></> : null}
        </p>
      ) : null}
    </section>
  );
}

export default function ArtifactPanel({
  artifacts = [],
  runs = [],
  selected,
  setSelected,
  chat,
  operationContext,
  onClose,
  open = true,
  view = "artifacts",
  filesOnly = false,
  layoutOptions,
  onViewChange = () => {},
  workspaceChanges = null,
  workspaceRunId = "",
  browserRequest = null,
  onBrowserRequestHandled = () => {},
  onAddElement = null,
  onPrepareWorkflowDraft = null,
  onRunChanged,
}) {
  const root = useRef(null);
  const searchInput = useRef(null);
  const [nodeId, setNodeId] = useState(selected?.kind === "run" ? selected.nodeId || null : null);
  const [runFileId, setRunFileId] = useState(selected?.kind === "run" ? selected.fileId || null : null);
  const [fileOrigin, setFileOrigin] = useState(null);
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
    layoutOptions,
  );
  const prepareWorkflowDraft = onPrepareWorkflowDraft ? (source) => {
    onPrepareWorkflowDraft(source);
    if (layout.compact) onClose();
  } : null;
  useEffect(() => {
    setNodeId(selected?.kind === "run" ? selected.nodeId || null : null);
    setRunFileId(selected?.kind === "run" ? selected.fileId || null : null);
    setFileOrigin(null);
  }, [selected?.id, selected?.kind, selected?.nodeId, selected?.fileId]);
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
  }, [selected?.id, nodeId, runFileId]);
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
  const displayTerms = (...labels) => labels.flatMap((label) => [label, displayCopy(label)]);
  const matchesArtifact = (artifact, group) =>
    matches(
      artifact.name,
      artifact.source,
      artifact.kind,
      artifact.mimeType,
      artifact.asset?.name,
      artifact.asset?.description,
      artifact.asset?.status,
      ...displayTerms(group, artifact.draft?.tool && actionName(artifact.draft.tool)),
    );
  const visibleItems = items.filter((artifact) =>
    matchesArtifact(artifact, "文件"),
  );
  const visibleDefinitions = definitions.filter((artifact) =>
    matchesArtifact(artifact, "LOOP 与角色"),
  );
  const visibleOperations = operations.filter((artifact) =>
    matchesArtifact(artifact, "待确认操作"),
  );
  const visibleMergeRequests = mergeRequests.filter((artifact) =>
    matches(artifact.name, artifact.source, artifact.url, ...displayTerms("合并请求")),
  );
  const visibleRuns = runs.filter((run) =>
    matches(
      run.id,
      run.workflowSnapshot?.name,
      ...displayTerms(runStatus[run.status] || run.status, "LOOP 运行"),
      ...(run.workflowSnapshot?.nodes || []).flatMap((item) => [
        item.id,
        item.name,
      ]),
      ...(run.artifacts || []).flatMap((item) => [item.name, item.path]),
      "LOOP 运行",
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
      "子 Agent",
      uiText("子 Agent", "Subagents"),
      ...agent.dispatches.map((step) => step.detail),
    ),
  );
  const matchCount =
    visibleItems.length +
    visibleDefinitions.length +
    visibleOperations.length +
    visibleMergeRequests.length +
    visibleRuns.length +
    visibleSubagents.length;
  const row = (artifact) => (
    <ArtifactFileRow
      key={artifact.id}
      artifact={artifact}
      projectId={projectId}
      selected={selected?.id === artifact.id}
      onSelect={setSelected}
    />
  );
  const nodeFilesForNav = (() => {
    if (!selectedRun || !runFileId) return [];
    if (fileOrigin === "overview") return selectedRun.artifacts || [];
    if (!nodeId) return [];
    const { own, handoffs } = nodeReviewArtifacts(
      selectedRun,
      node || { nodeId, status: "pending" },
    );
    const currentFile = [...own, ...handoffs].find((f) => f.id === runFileId);
    const activeAttempt =
      currentFile?.attempt ||
      node?.attempt ||
      own.reduce((max, f) => Math.max(max, f.attempt || 0), 0);
    const ownForAttempt = own.filter((f) =>
      f.attempt ? f.attempt === activeAttempt : true,
    );
    const reviewFiles = activeAttempt === (node?.attempt || activeAttempt) ? handoffs : [];
    return [...ownForAttempt, ...reviewFiles];
  })();
  const navList = runFileId
    ? nodeFilesForNav
    : selected && selected.kind !== "run" && selected.kind !== "subagent"
      ? visibleItems
      : [];
  const navCurrentId = runFileId || selected?.id;
  const navIndex = navList.findIndex((item) => item.id === navCurrentId);
  const canStepNav = navIndex >= 0 && navList.length > 1;
  const stepNav = (delta) => {
    const next = navList[navIndex + delta];
    if (!next) return;
    if (runFileId) {
      setRunFileId(next.id);
      if (fileOrigin === "overview" && next.nodeId) setNodeId(next.nodeId);
    } else {
      setSelected(next);
    }
  };
  const showWidthToggle =
    !layout.compact &&
    (Boolean(runFileId) ||
      (selected && selected.kind !== "run" && selected.kind !== "subagent"));
  const upstreamItems = filesOnly
    ? visibleItems.filter((item) => item.source?.startsWith("上游待审"))
    : [];
  const ownItems = filesOnly
    ? visibleItems.filter((item) => !item.source?.startsWith("上游待审"))
    : visibleItems;
  return (
    <>
      {!layout.compact ? (
        <div
          role="separator"
          aria-orientation="vertical"
          aria-valuemin={0}
          aria-valuemax={layout.maxWidth}
          aria-valuenow={layout.width}
          aria-label="调整产物侧栏宽度"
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
        aria-label={view === "changes" ? "会话改动" : browsing ? "Agent 浏览器" : coding ? "工作区 IDE" : "会话产物"}
        aria-hidden={!open || undefined}
        inert={!open}
        data-compact={layout.compact || undefined}
        data-covered={layout.covered || undefined}
        data-resizing={layout.dragging || undefined}
      >
        <header className="artifact-panel-header">
          <div className="artifact-panel-tabs" role="tablist" aria-label="侧栏内容">
            <button
              type="button"
              role="tab"
              aria-selected={listView}
              className={listView ? "is-active" : ""}
              onClick={() => onViewChange("artifacts")}
            >
              <HarnessIcon name="artifact" size={14} />
              <span>产物</span>
              <small>{count}</small>
            </button>
            {!filesOnly ? (
              <>
                <button
                  type="button"
                  role="tab"
                  aria-selected={view === "changes"}
                  className={view === "changes" ? "is-active" : ""}
                  onClick={() => onViewChange("changes")}
                  disabled={!workspaceRunId}
                  title={
                    workspaceRunId
                      ? uiText("查看本次会话写入工作区的改动", "View changes written to the workspace in this conversation")
                      : uiText("本次会话还没有工作区", "This conversation does not have a workspace yet")
                  }
                >
                  <HarnessIcon name="edit" size={14} />
                  <span>改动</span>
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
                      ? uiText("实时查看并操作 Agent 正在用的浏览器", "Watch and interact with the agent’s live browser")
                      : uiText("本次会话还没有工作区", "This conversation does not have a workspace yet")
                  }
                >
                  <HarnessIcon name="stage-browser" size={14} />
                  <span>{uiText("浏览器", "Browser")}</span>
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
                      ? uiText("在 VS Code 里浏览、编辑本次会话的工作区", "Browse and edit this conversation’s workspace in VS Code")
                      : uiText("本次会话还没有工作区", "This conversation does not have a workspace yet")
                  }
                >
                  <HarnessIcon name="stage-ide" size={14} />
                  <span>IDE</span>
                </button>
              </>
            ) : null}
          </div>
          <div className="artifact-panel-actions">
            {layout.compact ? (
              <button
                type="button"
                className="artifact-panel-back-to-chat"
                aria-label="返回聊天"
                onClick={onClose}
              >
                <HarnessIcon name="arrow-left" size={16} />
                <span>返回聊天</span>
              </button>
            ) : (
              <IconButton label="关闭产物侧栏" onClick={onClose}>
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
              onClick={() => {
                if (runFileId) {
                  setRunFileId(null);
                  if (fileOrigin === "overview") setNodeId(null);
                  setFileOrigin(null);
                  if (layout.covered) layout.toggleCovered();
                } else if (nodeId) {
                  setNodeId(null);
                } else {
                  setSelected(null);
                  if (layout.covered) layout.toggleCovered();
                }
              }}
            >
              <ChevronLeft size={14} />
              <span>
                {runFileId
                  ? fileOrigin === "overview"
                    ? "返回运行概览"
                    : "返回节点产物"
                  : nodeId
                    ? "返回流程节点"
                    : "返回产物列表"}
              </span>
            </button>
            {prepareWorkflowDraft && selected?.kind === "attachment" && isWorkflowDocument(selected.name) ? (
              <button type="button" className="artifact-preview-back"
                onClick={() => prepareWorkflowDraft({ attachment: selected })}>
                <HarnessIcon name="workflow" size={13} />
                <span>存为流程草稿</span>
              </button>
            ) : null}
            {nodeId && !runFileId ? (
              <span className="artifact-node-title" data-i18n-skip="">{nodeDefinition?.name || nodeId}</span>
            ) : null}
            {selectedAgent ? (
              <>
                <span className="artifact-node-title" data-i18n-skip="">{subagentName(selectedAgent)}</span>
                <small className="node-header-meta" data-i18n-skip="" title={[selectedAgent.subagent, selectedAgent.agentId, selectedAgent.model].filter(Boolean).join(" · ")}>
                  {[subagentStatus(selectedAgent, live).label, selectedAgent.model].filter(Boolean).join(" · ")}
                </small>
              </>
            ) : null}
            {nodeId && !runFileId ? (
              <small
                className="node-header-meta"
                title={[node?.model, runStatus[node?.status] || node?.status]
                  .filter(Boolean)
                  .join(" · ")}
              >
                {node?.model || runStatus[node?.status]}
              </small>
            ) : null}
            {canStepNav || showWidthToggle ? (
              <div className="artifact-preview-toolbar-right">
                {canStepNav ? (
                  <div className="artifact-preview-nav" role="group" aria-label="切换产物">
                    <IconButton
                      label="上一个产物"
                      disabled={navIndex <= 0}
                      onClick={() => stepNav(-1)}
                    >
                      <ChevronLeft size={14} />
                    </IconButton>
                    <span className="artifact-preview-counter">
                      {navIndex + 1} / {navList.length}
                    </span>
                    <IconButton
                      label="下一个产物"
                      disabled={navIndex >= navList.length - 1}
                      onClick={() => stepNav(1)}
                    >
                      <ChevronRight size={14} />
                    </IconButton>
                  </div>
                ) : null}
                {showWidthToggle ? (
                  <IconButton
                    label={layout.covered ? "恢复默认宽度" : "加宽预览"}
                    title={layout.covered ? "恢复默认宽度" : "加宽预览"}
                    onClick={layout.toggleCovered}
                  >
                    <HarnessIcon name={layout.covered ? "collapse" : "expand"} size={14} />
                  </IconButton>
                ) : null}
              </div>
            ) : null}
          </div>
        ) : count ? (
          <div className="artifact-directory-tools">
            <label className="artifact-search">
              <HarnessIcon name="search" size={14} />
              <input
                ref={searchInput}
                type="search"
                aria-label="搜索产物"
                placeholder="搜索产物"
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
                  label="清空产物搜索"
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
                {uiText(`${matchCount} 项`, `${matchCount} ${matchCount === 1 ? "result" : "results"}`)}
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
                <p>本次会话还没有工作区。让助手打开工作区后，可以在这里用 VS Code 浏览和编辑它的代码。</p>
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
                <p>本次会话还没有工作区。让助手打开工作区或网页后，可以在这里实时查看和操作它用的浏览器。</p>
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
              onSelectNode={(nextNodeId) => {
                setRunFileId(null);
                setFileOrigin(null);
                setNodeId(nextNodeId);
              }}
              selectedFileId={runFileId}
              onSelectFileId={(fileId, overviewNodeId) => {
                if (overviewNodeId) {
                  setNodeId(overviewNodeId);
                  setFileOrigin("overview");
                }
                setRunFileId(fileId);
              }}
              onChanged={onRunChanged}
              onClose={() => setSelected(null)}
            />
          ) : selectedAgent ? (
            <SubagentSession
              agent={selectedAgent}
              live={live}
              artifacts={artifacts}
              onOpenArtifact={setSelected}
              sessionId={chat.session?.id}
              loadActivity={chat.loadActivity}
            />
          ) : selected?.kind === "subagent" ? (
            <div className="artifact-panel-empty" role="status">
              <HarnessIcon name="user" size={28} />
              <p>这个子 Agent 的记录已不在当前对话里。</p>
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
                  <h3>合并请求</h3>
                  {visibleMergeRequests.map(row)}
                </section>
              ) : null}
              {filesOnly ? (
                <>
                  {ownItems.length ? (
                    <section className="artifact-section">
                      <h3>本节点产物</h3>
                      {ownItems.map(row)}
                    </section>
                  ) : null}
                  {upstreamItems.length ? (
                    <section className="artifact-section">
                      <h3>上游待审产物</h3>
                      {upstreamItems.map(row)}
                    </section>
                  ) : null}
                </>
              ) : visibleItems.length ? (
                <section className="artifact-section">
                  <h3>文件</h3>
                  {visibleItems.map(row)}
                </section>
              ) : null}
              {visibleDefinitions.length ? (
                <section className="artifact-section">
                  <h3>LOOP 与角色</h3>
                  {visibleDefinitions.map(row)}
                </section>
              ) : null}
              {visibleRuns.length ? (
                <section className="artifact-section">
                  <h3>LOOP 运行</h3>
                  {visibleRuns.map((run) => {
                    const attention = runAttentionNode(run);
                    const doneCount = Object.values(run.nodes || {}).filter((item) =>
                      ["succeeded", "skipped"].includes(item.status),
                    ).length;
                    const artifactCount = (run.artifacts || []).length;
                    const summaryText = attention
                      ? `${attention.status === "waiting_approval" ? "待审核" : "失败"} · ${attention.definition.name || attention.definition.id}`
                      : `${runStatus[run.status] || run.status} · ${doneCount}/${run.workflowSnapshot?.nodes?.length || 0} 节点${artifactCount ? ` · ${artifactCount} 产物` : ""}`;
                    return (
                    <div className="sop-artifact-run" key={run.id}>
                    <button
                      type="button"
                      className="artifact-row artifact-run-row"
                      onClick={() =>
                        setSelected({
                          kind: "run",
                          id: run.id,
                          runId: run.id,
                          name: run.workflowSnapshot?.name || "LOOP 运行",
                        })
                      }
                    >
                      <span className="artifact-file-icon">
                        <GitBranch size={16} />
                      </span>
                      <span className="artifact-file-copy">
                        <strong data-i18n-skip={run.workflowSnapshot?.name ? "" : undefined}>
                          {run.workflowSnapshot?.name || "LOOP 运行"}
                        </strong>
                        <small>
                          <i
                            className={`artifact-run-dot status-${run.pauseRequested ? "paused" : run.status}`}
                          />
                          {summaryText}
                        </small>
                      </span>
                      <ChevronRight className="artifact-row-action" size={13} />
                    </button>
                    <IconButton className="sop-artifact-record"
                      label={`查看运行记录：${run.workflowSnapshot?.name || run.id}`}
                      onClick={() => openRunPage(run.id)}
                    >
                      <HarnessIcon name="runs" size={16} />
                    </IconButton>
                    </div>
                    );
                  })}
                </section>
              ) : null}
              {visibleSubagents.length ? (
                <section className="artifact-section">
                  <h3>{uiText("子 Agent", "Subagents")}</h3>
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
                          <strong data-i18n-skip="">{subagentName(agent)}</strong>
                          <small>
                            <i className={`artifact-run-dot status-${{ done: "succeeded", running: "running", failed: "failed" }[status.tone] || "canceled"}`} />
                            {status.label}
                            {agent.model ? <span data-i18n-skip="">{uiText(` · 模型 ${agent.model}`, ` · Model ${agent.model}`)}</span> : null}
                            {count > 1 ? uiText(` · 派发 ${count} 次`, ` · ${count} dispatches`) : ""}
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
                  <h3>待确认操作</h3>
                  {visibleOperations.map(row)}
                </section>
              ) : null}
              {!matchCount ? (
                <div className="artifact-panel-empty" role="status">
                  <HarnessIcon name="artifact" size={28} />
                  <p>{query ? uiText("没有匹配的产物。", "No matching artifacts.") : uiText("此会话还没有产物。", "No artifacts yet.")}</p>
                  {!query ? <p>{uiText("会话生成的文档、图片、代码文件和 LOOP 节点交付物会出现在这里。", "Documents, images, code files, and LOOP deliverables from this conversation will appear here.")}</p> : null}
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
