import React, { useState } from "react";
import HarnessIcon from "./HarnessIcon";
import HarnessSelect from "./HarnessSelect";
import { IconButton } from "./ui";
import ArtifactFileRow from "./ArtifactFileRow";
import { displayCopy } from "./display-copy.js";
import { loopRunStatus as runStatus, loopRunStatusLabel } from "./runs.js";
import { openRunPage, runArtifact, runAttentionNode } from "./sop-review.js";
import SopNodeDetail from "./SopNodeDetail";
export { SopNodeDetail, runStatus };
import "./sop-review.css";

const GitBranch = (props) => <HarnessIcon name="workflow" {...props} />;
const X = (props) => <HarnessIcon name="close" {...props} />;
const Check = (props) => <HarnessIcon name="check" {...props} />;
const Circle = (props) => <HarnessIcon name="circle" {...props} />;
const LoaderCircle = (props) => (
  <HarnessIcon name="spinner" motion="busy" {...props} />
);
const AlertCircle = (props) => <HarnessIcon name="alert" {...props} />;
const Clock3 = (props) => <HarnessIcon name="clock" {...props} />;
const ChevronLeft = (props) => <HarnessIcon name="chevron-left" {...props} />;
const ChevronRight = (props) => <HarnessIcon name="chevron-right" {...props} />;

export function SopNodeList({
  run,
  selectedNodeId,
  onSelectNode,
  showArtifacts = false,
}) {
  const counts = new Map();
  for (const { nodeId } of run.artifacts || [])
    counts.set(nodeId, (counts.get(nodeId) || 0) + 1);
  return (
    <ol className="sop-node-list">
      {(run.workflowSnapshot?.nodes || []).map((definition) => {
        const node = run.nodes?.[definition.id] || { status: "pending" };
        const Icon = statusIcon(node.status);
        const selected = selectedNodeId === definition.id;
        const name = definition.name || definition.id;
        const status = loopRunStatusLabel(node, { step: true });
        const count = showArtifacts ? counts.get(definition.id) : 0;
        const brief = [
          status,
          node.status === "running" ? node.activity : "",
          count ? `${count} 项产物` : "",
        ]
          .filter(Boolean)
          .join(" · ");
        return (
          <li key={definition.id} className={`status-${node.status}`}>
            <button
              type="button"
              className={selected ? "is-selected" : undefined}
              aria-current={selected ? "true" : undefined}
              data-i18n-skip-attrs={showArtifacts ? "aria-label" : undefined}
              aria-label={
                showArtifacts
                  ? [name, displayCopy(status), count ? displayCopy(`${count} 项产物`) : ""]
                      .filter(Boolean)
                      .join("，")
                  : undefined
              }
              onClick={() => onSelectNode(definition.id)}
            >
              <span className="sop-node-marker">
                <Icon size={15} />
              </span>
              <span>
                <strong data-i18n-skip="">{name}</strong>
                {brief ? <small>{brief}</small> : null}
              </span>
              {node.status === "waiting_approval" && !run.pauseRequested ? (
                <span className="sop-node-review-label">审核</span>
              ) : node.status === "failed" ? (
                <span className="sop-node-failed-label">失败</span>
              ) : !showArtifacts ? (
                <ChevronRight size={14} />
              ) : null}
            </button>
          </li>
        );
      })}
    </ol>
  );
}

export default function SopRunPanel({
  runs,
  onClose,
  embedded = false,
  selectedNodeId,
  onSelectNode,
  selectedFileId,
  onSelectFileId,
  onChanged,
}) {
  const [runId, setRunId] = useState(runs[0]?.id);
  const [localNodeId, setLocalNodeId] = useState(null);
  const run = runs.find((item) => item.id === runId) || runs[0];
  if (!run) return null;
  const nodes = run.workflowSnapshot?.nodes || [];
  const nodeId = onSelectNode ? selectedNodeId : localNodeId;
  const setNodeId = onSelectNode || setLocalNodeId;
  const hasNode = nodes.some(({ id }) => id === nodeId);
  const completed = nodes.filter(({ id }) =>
    ["succeeded", "skipped"].includes(run.nodes?.[id]?.status),
  ).length;
  const attention = !hasNode ? runAttentionNode(run) : null;
  const runArtifacts = run.artifacts || [];
  const Container = embedded ? "section" : "aside";
  return (
    <Container
      className={`${embedded ? "sop-run-embedded" : "side-panel"} sop-run-panel ${hasNode ? "node-conversation-view" : ""}`}
      aria-label="LOOP 运行过程"
    >
      {!embedded ? (
        <header className="sop-panel-header">
          <span>
            <GitBranch size={16} />
            LOOP 运行
          </span>
          <IconButton label="关闭运行侧边栏" onClick={onClose}>
            <X size={16} />
          </IconButton>
        </header>
      ) : null}
      <div className="sop-panel-scroll">
        {runs.length > 1 && !hasNode ? (
          <HarnessSelect
            ariaLabel="选择会话关联运行"
            value={run.id}
            onChange={(event) => {
              setRunId(event.target.value);
              setNodeId(null);
            }}
            options={runs.map((item) => ({
              value: item.id,
              label: item.workflowSnapshot?.name || item.id,
              asTyped: true,
            }))}
          />
        ) : null}
        {hasNode ? (
          <>
            {!embedded ? (
              <button
                type="button"
                className="back-link"
                onClick={() => setNodeId(null)}
              >
                <ChevronLeft size={14} />
                全部流程节点
              </button>
            ) : null}
            <SopNodeDetail
              key={`${run.id}:${nodeId}`}
              run={run}
              nodeId={nodeId}
              selectedFileId={selectedFileId}
              onSelectFileId={onSelectFileId}
              onChanged={onChanged}
            />
          </>
        ) : (
          <>
            <div className="sop-run-heading">
              <h2 data-i18n-skip={run.workflowSnapshot?.name ? "" : undefined}>{run.workflowSnapshot?.name || "LOOP 运行"}</h2>
              <div className="sop-run-heading-actions">
                <span className={`sop-status status-${run.status}`}>
                  {loopRunStatusLabel(run)}
                </span>
                <button
                  type="button"
                  className="sop-action-button"
                  onClick={() => openRunPage(run.id)}
                >
                  <HarnessIcon name="arrow-right" size={14} />
                  查看运行记录
                </button>
              </div>
              <small>
                {completed} / {nodes.length} 个节点已完成
              </small>
              <div className="sop-progress">
                <i
                  style={{
                    width: `${nodes.length ? (completed / nodes.length) * 100 : 0}%`,
                  }}
                />
              </div>
            </div>
            {attention ? (
              <div
                className={`sop-run-attention status-${attention.status}`}
                role="status"
              >
                <div>
                  <strong>
                    <span data-i18n-skip="">「{attention.definition.name || attention.definition.id}」</span>
                    {attention.status === "waiting_approval"
                      ? "等待审核"
                      : "执行失败"}
                  </strong>
                  <span>
                    {attention.status === "waiting_approval"
                      ? "点击右侧进入审核并查看产物"
                      : "点击右侧进入节点排查或重试"}
                  </span>
                </div>
                <button
                  type="button"
                  className="sop-action-button primary"
                  onClick={() => setNodeId(attention.definition.id)}
                >
                  {attention.status === "waiting_approval" ? "去审核" : "去处理"}
                </button>
              </div>
            ) : null}
            <SopNodeList run={run} onSelectNode={setNodeId} showArtifacts />
            {runArtifacts.length ? (
              <section
                className="artifact-section sop-run-artifacts"
                aria-label="本次运行产物"
              >
                <h3>本次运行产物 · {runArtifacts.length}</h3>
                {runArtifacts.map((file) => {
                  const producer =
                    nodes.find(({ id }) => id === file.nodeId)?.name ||
                    file.nodeId;
                  const artifact = runArtifact(run, file);
                  artifact.source = `${producer} · 第 ${file.attempt || 1} 次执行`;
                  return (
                    <ArtifactFileRow
                      key={file.id}
                      artifact={artifact}
                      onSelect={() => {
                        if (onSelectFileId) {
                          onSelectFileId(file.id, file.nodeId);
                        } else {
                          setNodeId(file.nodeId);
                        }
                      }}
                    />
                  );
                })}
              </section>
            ) : null}
            <footer className="sop-run-footnote">{run.id}</footer>
          </>
        )}
      </div>
    </Container>
  );
}


const statusIcon = (status) =>
  status === "succeeded"
    ? Check
    : status === "running"
      ? LoaderCircle
      : status === "failed"
        ? AlertCircle
        : ["waiting", "waiting_approval"].includes(status)
          ? Clock3
          : Circle;
