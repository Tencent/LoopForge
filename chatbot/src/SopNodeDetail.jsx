import React, { useEffect, useLayoutEffect, useRef, useState } from "react";
import HarnessIcon from "./HarnessIcon";
import SlidingTabs from "./SlidingTabs";
import HarnessSelect from "./HarnessSelect";
import { ArtifactPreview } from "./RichContent";
import { IconButton } from "./ui";
import ArtifactFileRow from "./ArtifactFileRow";
import { uiText } from "./display-copy.js";
import RunNodeActions from "./RunNodeActions";
import SopNodeChat from "./SopNodeChat";
import { loopRunStatusLabel } from "./runs.js";
import { canDiscussNode, canReplayNode, decideRunNode, nodeReviewArtifacts, openRunPage, runArtifact } from "./sop-review.js";
import { ARTIFACT_COMPACT_WIDTH } from "./useArtifactPanelLayout";
import { usePanelPresence } from "./usePanelPresence";
import NodeConversation from "./NodeConversation";

const ChevronLeft = (props) => <HarnessIcon name="chevron-left" {...props} />;
const ChevronRight = (props) => <HarnessIcon name="chevron-right" {...props} />;
const FileText = (props) => <HarnessIcon name="doc" {...props} />;
const Globe = (props) => <HarnessIcon name="globe" {...props} />;
const MessageSquare = (props) => <HarnessIcon name="chat" {...props} />;

function NodeArtifactHistory({ run, node, artifacts, onPreview }) {
  const current = new Map();
  const history = [];
  const retrospectives = [];
  for (const artifact of artifacts) {
    if (artifact.name === "loop-retro" || /^\.agentflow\/loop-retro-[^/]+\.md$/.test(String(artifact.path || "").replaceAll("\\", "/"))) {
      retrospectives.push(artifact);
      continue;
    }
    if (artifact.stale || !node.attempt || artifact.attempt !== node.attempt) {
      history.push(artifact);
      continue;
    }
    const key = JSON.stringify([artifact.repositoryDir || "", artifact.path || artifact.name]);
    const previous = current.get(key);
    if (previous && Date.parse(previous.createdAt) > Date.parse(artifact.createdAt)) {
      history.push(artifact);
      continue;
    }
    if (previous) history.push(previous);
    current.set(key, artifact);
  }
  function row(artifact, final = false) {
    const file = runArtifact(run, artifact);
    const isHtml = file.kind === "html";
    const details = [
      isHtml && uiText("HTML 原型", "HTML prototype"),
      final && uiText("最终版", "Final"),
      artifact.attempt && uiText(`第 ${artifact.attempt} 次执行`, `Attempt ${artifact.attempt}`),
      artifact.size != null && uiText(`${artifact.size} 字节`, `${artifact.size} ${artifact.size === 1 ? "byte" : "bytes"}`),
    ].filter(Boolean).join(" · ");
    return (
      <button
        type="button"
        className="artifact-row"
        key={artifact.id}
        data-i18n-skip-attrs="title"
        title={artifact.path}
        onClick={() => onPreview(file)}
      >
        {isHtml ? <Globe size={17} /> : <FileText size={17} />}
        <span>
          <strong data-i18n-skip="">{file.name}</strong>
          <small>{details}</small>
        </span>
        <span className="node-deliverable-preview">{isHtml ? uiText("交互预览", "Interactive preview") : uiText("预览", "Preview")} <ChevronRight size={14} /></span>
      </button>
    );
  }
  return (
    <div className="node-artifacts">
      {[...current.values()].map((artifact) => row(artifact, node.status === "succeeded"))}
      {[[history, "历史快照"], [retrospectives, "执行复盘"]].map(([items, label]) => items.length ? (
        <details className="node-artifact-history" key={label}>
          <summary>{label} · {items.length}</summary>
          {items.map((artifact) => row(artifact))}
        </details>
      ) : null)}
      {!artifacts.length ? <p className="muted">这个节点尚未生成产物。</p> : null}
    </div>
  );
}

function NodeFiles({ run, files, title, activeFileId, onPreview }) {
  if (!files.length) return null;
  return (
    <section className="artifact-section sop-file-group" aria-label={title}>
      <h3>{title}</h3>
      {files.map((file) => (
        <ArtifactFileRow
          key={file.id}
          artifact={runArtifact(run, file)}
          selected={file.id === activeFileId}
          onSelect={onPreview}
        />
      ))}
    </section>
  );
}

export default function SopNodeDetail({
  run,
  nodeId,
  renderArtifacts,
  selectedFileId,
  onSelectFileId,
  onChanged,
}) {
  const [tab, setTab] = useState("conversation");
  const [localFile, setLocalFile] = useState(null);
  const [selectedAttempt, setSelectedAttempt] = useState(null);
  const [questionDraft, setQuestionDraft] = useState(null);
  const [artifactOpen, setArtifactOpen] = useState(null);
  const [replayOpen, setReplayOpen] = useState(false);
  const [replayNote, setReplayNote] = useState("");
  const [replayBusy, setReplayBusy] = useState(false);
  const [replayError, setReplayError] = useState("");
  const shell = useRef(null);
  const panel = usePanelPresence(!!artifactOpen);
  const standalone = !!renderArtifacts;
  const controlledPreview = typeof onSelectFileId === "function";
  const activeFileId = controlledPreview ? selectedFileId : localFile?.id;
  const setSelectedFile = (file) => {
    if (controlledPreview) onSelectFileId(file?.id || null);
    else setLocalFile(file || null);
  };

  const definition = run.workflowSnapshot?.nodes?.find(
    ({ id }) => id === nodeId,
  );
  const node = run.nodes?.[nodeId] || { nodeId, status: "pending" };
  const questionKey = `${run.id}:${nodeId}:${node.attempt ?? 0}:${node.reworkCount ?? 0}`;
  const question = questionDraft?.key === questionKey ? questionDraft.text : "";
  function setQuestion(next) {
    setQuestionDraft((draft) => {
      if (typeof next !== "function") return { key: questionKey, text: next };
      return draft?.key === questionKey ? { ...draft, text: next(draft.text) } : draft;
    });
  }
  const { own, handoffs } = nodeReviewArtifacts(run, node);
  const latestAttempt =
    node.attempt ??
    own.reduce((attempt, file) => Math.max(attempt, file.attempt || 0), 0);
  // The run overview can select an artifact from any saved node attempt.
  const selectedOwnFile = controlledPreview && selectedFileId
    ? own.find(({ id }) => id === selectedFileId)
    : null;
  const attempt = selectedOwnFile
    ? selectedOwnFile.attempt || latestAttempt
    : (selectedAttempt ?? latestAttempt);
  const latest = attempt === latestAttempt;
  const files = own.filter((file) =>
    file.attempt ? file.attempt === attempt : latest,
  );
  const reviewFiles = latest ? handoffs : [];
  const visibleFiles = [...files, ...reviewFiles];
  const activeFileIndex = activeFileId
    ? visibleFiles.findIndex(({ id }) => id === activeFileId)
    : -1;
  const activeFile = activeFileIndex >= 0 ? visibleFiles[activeFileIndex] : null;
  const preview = activeFile ? runArtifact(run, activeFile) : null;

  useLayoutEffect(() => {
    if (shell.current && artifactOpen === null && visibleFiles.length)
      setArtifactOpen(shell.current.clientWidth >= ARTIFACT_COMPACT_WIDTH);
  }, [artifactOpen, visibleFiles.length]);

  useEffect(() => {
    setReplayOpen(false);
    setReplayError("");
  }, [run.id, nodeId, node.status, node.attempt]);

  if (!definition) return null;
  const attempts = [
    ...new Set([latestAttempt, ...own.map((file) => file.attempt)]),
  ]
    .filter((value) => value > 0)
    .sort((a, b) => b - a);
  const waitingApproval =
    latest && node.status === "waiting_approval" && !run.pauseRequested;
  const hasUrgentDecision =
    latest &&
    (waitingApproval ||
      (node.status === "failed" && run.status === "failed") ||
      run.pauseRequested);
  const showToolbarReplay =
    latest &&
    !hasUrgentDecision &&
    run.reviewAccess?.canOperate &&
    canReplayNode(run, node);
  const discussionBlock = !run.reviewAccess?.canDiscuss
    ? "需要项目编辑权限才能提问"
    : !latest
      ? "切换到当前执行后可提问"
      : !canDiscussNode(node)
        ? "节点执行结束或进入审核后可提问"
        : "";

  async function triggerReplay() {
    if (replayBusy) return;
    setReplayBusy(true);
    setReplayError("");
    const note = replayNote.trim();
    try {
      await decideRunNode(
        run,
        node,
        "retry",
        {
          reason: note || "从当前节点重跑",
          ...(note ? { context: note } : {}),
        },
        () => {},
      );
      setReplayOpen(false);
      setReplayNote("");
      onChanged?.();
    } catch (e) {
      setReplayError(e.message);
    } finally {
      setReplayBusy(false);
    }
  }

  const actionsDock = latest ? (
    <RunNodeActions
      run={run}
      node={node}
      definition={definition}
      onChanged={onChanged}
    />
  ) : null;

  const openFileFromConversation = (artifact) => {
    setSelectedFile(artifact);
    if (standalone) setArtifactOpen(true);
  };

  const replayBox =
    replayOpen && showToolbarReplay ? (
      <div className="sop-replay-box" role="region" aria-label="从本节点重跑">
        <p className="sop-inline-note">
          保留上游节点结果，从「{definition.name || nodeId}」及下游重新执行。
        </p>
        <label className="sop-feedback">
          <span>补充说明（选填）</span>
          <textarea
            rows={2}
            disabled={replayBusy}
            value={replayNote}
            onChange={(e) => setReplayNote(e.target.value)}
            placeholder="告诉 Agent 重跑时需要注意或调整的内容"
          />
        </label>
        <div className="sop-decision-buttons">
          <button
            type="button"
            className="sop-action-button primary"
            disabled={replayBusy}
            onClick={triggerReplay}
          >
            <HarnessIcon name="refresh" size={13} />
            {replayBusy ? "正在重跑…" : "确认从本节点重跑"}
          </button>
          <button
            type="button"
            className="quiet-button"
            disabled={replayBusy}
            onClick={() => setReplayOpen(false)}
          >
            取消
          </button>
        </div>
        {replayError ? (
          <p className="sop-inline-error" role="alert">
            {replayError}
          </p>
        ) : null}
      </div>
    ) : null;

  const transcript = (
    <SopNodeChat
      key={questionKey}
      standalone={standalone}
      run={run}
      node={node}
      text={question}
      onTextChange={setQuestion}
      disabledReason={discussionBlock}
      banner={standalone ? replayBox : null}
      actions={actionsDock}
    >
      <NodeConversation
        run={run}
        node={node}
        definition={definition}
        attempt={attempt}
        historical={!latest}
        files={files}
        reviewFiles={reviewFiles}
        activeFileId={preview?.id}
        onPreview={openFileFromConversation}
      />
    </SopNodeChat>
  );
  const toolbar = (
    <>
      <div className="sop-node-toolbar">
        {attempts.length > 1 ? (
          <HarnessSelect
            ariaLabel="查看执行尝试"
            value={String(attempt)}
            onChange={(event) => {
              const next = Number(event.target.value);
              setSelectedAttempt(next === latestAttempt ? null : next);
              setSelectedFile(null);
            }}
            options={attempts.map((value) => ({
              value: String(value),
              label: `第 ${value} 次执行${value === latestAttempt ? "（当前）" : ""}`,
            }))}
          />
        ) : null}
        {showToolbarReplay ? (
          <button
            type="button"
            className={`sop-action-button${replayOpen ? " is-active" : ""}`}
            onClick={() => {
              setReplayOpen((open) => !open);
              setReplayError("");
            }}
          >
            <HarnessIcon name="refresh" size={13} />
            从本节点重跑
          </button>
        ) : null}
        {node.childRunId ? (
          <button
            type="button"
            className="sop-action-button"
            onClick={() => openRunPage(node.childRunId)}
          >
            查看子 LOOP
          </button>
        ) : null}
        {!standalone ? (
          <button
            type="button"
            className="sop-action-button"
            onClick={() => openRunPage(run.id, nodeId)}
          >
            <HarnessIcon name="arrow-right" size={14} />
            运行记录
          </button>
        ) : null}
      </div>
    </>
  );

  if (standalone) {
    const className = [
      "chat-shell sidebar-hidden sop-review-node",
      panel.mounted && "with-panel",
      panel.animating && "artifact-transitioning",
      panel.phase === "entering" && "artifact-entering",
      panel.phase === "closing" && "artifact-closing",
    ]
      .filter(Boolean)
      .join(" ");
    return (
      <div className={className} ref={shell}>
        <header className="conversation-header sop-review-node-header">
          <div className="sop-review-node-name">
            <h2 data-i18n-skip="">{definition.name || nodeId}</h2>
            {latest ? (
              <span className={`sop-status status-${node.status}`}>
                {loopRunStatusLabel(node, { step: true })}
              </span>
            ) : (
              <span className="sop-status">历史执行</span>
            )}
            {latest && node.model ? (
              <span className="sop-review-node-model" title={node.model}>
                {node.model}
              </span>
            ) : null}
          </div>
          {toolbar}
          <IconButton
            className="panel-toggle sop-review-artifacts-toggle"
            label="查看会话产物"
            aria-expanded={!!artifactOpen}
            aria-controls="conversation-artifacts"
            onClick={() => setArtifactOpen(!artifactOpen)}
          >
            <HarnessIcon name="chat-artifacts" size={16} />
            {visibleFiles.length ? (
              <span className="sop-panel-toggle-count">
                {visibleFiles.length}
              </span>
            ) : null}
          </IconButton>
        </header>
        {transcript}
        {panel.mounted
          ? renderArtifacts({
              artifacts: visibleFiles.map((file) => {
                const artifact = runArtifact(run, file);
                if (file.nodeId !== nodeId) {
                  const name =
                    run.workflowSnapshot.nodes.find(
                      ({ id }) => file.nodeId === id,
                    )?.name || file.nodeId;
                  artifact.source = `上游待审 · ${name}`;
                }
                return artifact;
              }),
              selected: preview,
              setSelected: setSelectedFile,
              open: !!artifactOpen,
              onClose: () => setArtifactOpen(false),
            })
          : null}
      </div>
    );
  }

  if (preview) {
    return (
      <>
        {!controlledPreview ? (
          <div className="artifact-preview-toolbar">
            <button
              type="button"
              className="artifact-preview-back"
              onClick={() => setSelectedFile(null)}
            >
              <ChevronLeft size={14} />
              {tab === "conversation" ? "返回会话" : "返回节点产物"}
            </button>
            {visibleFiles.length > 1 ? (
              <div className="artifact-preview-nav" role="group" aria-label="切换产物">
                <IconButton
                  label="上一个产物"
                  disabled={activeFileIndex <= 0}
                  onClick={() => setSelectedFile(visibleFiles[activeFileIndex - 1])}
                >
                  <ChevronLeft size={14} />
                </IconButton>
                <span className="artifact-preview-counter">
                  {activeFileIndex + 1} / {visibleFiles.length}
                </span>
                <IconButton
                  label="下一个产物"
                  disabled={activeFileIndex >= visibleFiles.length - 1}
                  onClick={() => setSelectedFile(visibleFiles[activeFileIndex + 1])}
                >
                  <ChevronRight size={14} />
                </IconButton>
              </div>
            ) : null}
          </div>
        ) : null}
        <div className="artifact-panel-preview">
          <ArtifactPreview
            artifact={preview}
            attempt={preview.attempt}
            knowledgeReads={preview.knowledgeReads}
          />
        </div>
      </>
    );
  }

  return (
    <>
      <div className="sop-node-detail-bar">
        <SlidingTabs className="node-tabs" aria-label="节点详情">
          <button
            type="button"
            role="tab"
            aria-selected={tab === "conversation"}
            onClick={() => setTab("conversation")}
          >
            <MessageSquare size={14} />
            会话过程
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={tab === "artifacts"}
            onClick={() => setTab("artifacts")}
          >
            <FileText size={14} />
            产物 {visibleFiles.length || ""}
          </button>
        </SlidingTabs>
        {toolbar}
      </div>
      {!standalone ? replayBox : null}
      {tab === "conversation" ? (
        transcript
      ) : (
        <div className="node-artifacts">
          <NodeArtifactHistory run={run} node={node} artifacts={files} onPreview={setSelectedFile} />
          <NodeFiles
            run={run}
            files={reviewFiles}
            title="上游待审产物"
            activeFileId={preview?.id}
            onPreview={setSelectedFile}
          />
          {!visibleFiles.length ? <p className="muted">暂无产物</p> : null}
        </div>
      )}
    </>
  );
}
