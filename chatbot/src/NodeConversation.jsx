import React, { useEffect, useMemo, useRef, useState } from "react";
import HarnessIcon from "./HarnessIcon";
import { api } from "./api";
import { RichContent } from "./RichContent";
import KnowledgeSources from "./KnowledgeSources";
import { buildKnowledgeSummary, filterKnowledgeReadsForAttempt } from "./knowledge-citations.js";
import { CredentialAction } from "./ui";
import ActivityTrace from "./ActivityTrace";
import ArtifactFileRow from "./ArtifactFileRow";
import { ArtifactLinks } from "./artifact-links.js";
import { displayCopy } from "./display-copy.js";
import { UserTurn } from "./ChatTurns";
import { groupNodeActivity, nodeConversationItems } from "./node-conversation.js";
import { approvalWaitReason, openLoopRun, runFailureGuidance } from "./runs.js";
import { runArtifact, upstreamNodeIds } from "./sop-review.js";

const FileText = (props) => <HarnessIcon name="doc" {...props} />;

function NodeDeliverables({
  run,
  files,
  title = "交付产物",
  activeFileId = null,
  onPreview,
  compact = false,
}) {
  if (!files.length) return null;
  return (
    <section
      className={`sop-deliverables${compact ? " is-compact" : ""}`}
      aria-label={title}
    >
      <div className="sop-deliverables-head">
        <FileText size={13} aria-hidden="true" />
        <span>{title}</span>
        <small>{files.length}</small>
      </div>
      <div className="sop-deliverables-list">
        {files.map((file) => (
          <ArtifactFileRow
            key={file.id}
            artifact={runArtifact(run, file)}
            selected={file.id === activeFileId}
            onSelect={onPreview}
          />
        ))}
      </div>
    </section>
  );
}

function CollapsibleMessage({ text, children }) {
  const [expanded, setExpanded] = useState(false);
  const raw = String(text || "");
  const isLong = raw.length > 260 || raw.split("\n").length > 5;
  if (!isLong) return children;
  return (
    <div className={`sop-collapsible${expanded ? " is-expanded" : ""}`}>
      <div className="sop-collapsible-body">{children}</div>
      <button
        type="button"
        className="sop-expand-toggle"
        aria-expanded={expanded}
        onClick={() => setExpanded((v) => !v)}
      >
        {expanded ? "收起内容" : "展开全文"}
      </button>
    </div>
  );
}

export default function NodeConversation({
  run,
  node,
  definition,
  attempt,
  historical,
  files = [],
  reviewFiles = [],
  activeFileId = null,
  onPreview,
}) {
  const [events, setEvents] = useState([]),
    [more, setMore] = useState(false),
    [loading, setLoading] = useState(false),
    [error, setError] = useState("");
  const loadRef = useRef(null),
    statusRef = useRef(node.status);
  statusRef.current = node.status;
  useEffect(() => {
    let cancelled = false,
      busy = false,
      cursor = 0;
    setEvents([]);
    setMore(false);
    async function load() {
      if (busy || cancelled) return;
      busy = true;
      setLoading(true);
      try {
        // Token telemetry can fill the first page before publication. Drain a
        // bounded batch automatically, preserving the real publication order.
        for (let batch = 0; batch < 10; batch++) {
          const page = await api(
            `/api/runs/${encodeURIComponent(run.id)}/telemetry?nodeId=${encodeURIComponent(node.nodeId)}&after=${cursor}&limit=500&expanded=true`,
          );
          if (cancelled) return;
          setEvents((old) => {
            const seen = new Set(old.map((e) => e.sequence));
            return [
              ...old,
              ...page.events.filter((e) => !seen.has(e.sequence)),
            ];
          });
          setMore(page.hasMore);
          setError("");
          const next = page.nextAfter || cursor;
          if (!page.hasMore || next <= cursor) {
            cursor = next;
            break;
          }
          cursor = next;
        }
      } catch (e) {
        if (!cancelled) setError(e.message);
      } finally {
        busy = false;
        if (!cancelled) setLoading(false);
      }
    }
    loadRef.current = load;
    void load();
    const timer = setInterval(() => {
      if (
        !["succeeded", "failed", "skipped", "canceled", "cancelled"].includes(
          statusRef.current,
        )
      )
        void load();
    }, 2500);
    return () => {
      cancelled = true;
      clearInterval(timer);
      loadRef.current = null;
    };
  }, [run.id, node.nodeId, node.attempt]);
  useEffect(() => {
    void loadRef.current?.();
  }, [node.status]);
  const matchesAttempt = (value) => (value ? value === attempt : !historical);
  const rawItems = groupNodeActivity(
    nodeConversationItems(
      events.filter((event) => matchesAttempt(event.context?.attempt)),
      files,
      historical ? { nodeId: node.nodeId } : node,
      {
        hasMore: more,
      },
    ),
    {
      live:
        !historical &&
        ["running", "queued", "pending_input"].includes(node.status),
    },
  );
  // Keep mid-stream artifact cards inline when followed by further work
  // (more tool activity or multiple reply turns); aggregate final-turn
  // deliverables cleanly in one card at the end of the turn.
  const hasLaterWork = (index) => {
    let seenReply = false;
    for (let i = index + 1; i < rawItems.length; i++) {
      if (rawItems[i].type === "trace") return true;
      if (rawItems[i].type === "reply") {
        if (seenReply) return true;
        seenReply = true;
      }
    }
    return false;
  };
  const inlineItems = [];
  for (let i = 0; i < rawItems.length; i++) {
    const item = rawItems[i];
    if (item.type === "artifact") {
      if (!hasLaterWork(i)) continue;
      if (inlineItems.at(-1)?.type === "artifacts") {
        inlineItems.at(-1).artifacts.push(item.artifact);
      } else {
        inlineItems.push({ type: "artifacts", key: item.key, artifacts: [item.artifact] });
      }
    } else {
      inlineItems.push(item);
    }
  }
  const summaryFiles = files;
  const reviewFilesByNode = new Map();
  for (const file of reviewFiles) {
    if (!reviewFilesByNode.has(file.nodeId)) reviewFilesByNode.set(file.nodeId, []);
    reviewFilesByNode.get(file.nodeId).push(file);
  }
  const sourceIDs = new Set(
    historical ? [] : upstreamNodeIds(run.workflowSnapshot, node.nodeId),
  );
  const handoffs = (run.workflowSnapshot?.nodes || [])
    .filter(
      (source) =>
        sourceIDs.has(source.id) &&
        (run.nodes?.[source.id]?.output || reviewFilesByNode.has(source.id)),
    )
    .map((source) => ({
      ...source,
      output: run.nodes?.[source.id]?.output || "",
      artifacts: reviewFilesByNode.get(source.id) || [],
      knowledgeReads: filterKnowledgeReadsForAttempt(
        run.nodes?.[source.id]?.knowledgeReads,
        run.nodes?.[source.id]?.attempt,
      ),
    }));
  // files and reviewFiles are derived on every render of the node view, so key
  // the memo on their contents rather than the array identities.
  const artifactFilesKey = JSON.stringify([files, reviewFiles]);
  const previewRef = useRef(onPreview);
  previewRef.current = onPreview;
  const artifactLinksValue = useMemo(
    () => ({
      artifacts: [
        ...files.map((file) => ({ ...runArtifact(run, file), own: true })),
        ...reviewFiles.map((file) => runArtifact(run, file)),
      ],
      open: (artifact) => previewRef.current?.(artifact),
    }),
    [run.id, artifactFilesKey],
  );
  const [highlightedCite, setHighlightedCite] = useState(null);
  const sourcesRef = useRef(null);
  const highlightTimer = useRef(null);
  useEffect(() => () => window.clearTimeout(highlightTimer.current), []);
  const handleCitationClick = (citeIndex) => {
    setHighlightedCite(citeIndex);
    window.clearTimeout(highlightTimer.current);
    highlightTimer.current = window.setTimeout(
      () => setHighlightedCite(null),
      2000,
    );
    const row = sourcesRef.current?.querySelector?.(
      `[data-cite-index="${citeIndex}"]`,
    );
    row?.scrollIntoView?.({ behavior: "smooth", block: "nearest" });
  };
  // A historical attempt only cites the reads recorded for that attempt.
  const readsAttempt = historical ? attempt : node.attempt;
  const nodeReads = useMemo(
    () => filterKnowledgeReadsForAttempt(node.knowledgeReads, readsAttempt),
    [node.knowledgeReads, readsAttempt],
  );
  const nodeLive = !historical && ["running", "queued"].includes(node.status);
  const nodeOutput = historical ? "" : node.output || "";
  const nodeTexts = useMemo(() => {
    const narrationTexts = rawItems.flatMap((item) =>
      Array.isArray(item.steps)
        ? item.steps.filter((s) => s.kind === "text" && s.text).map((s) => s.text)
        : [],
    );
    return [
      nodeOutput,
      ...narrationTexts,
      ...rawItems.filter((i) => i.type === "reply").map((i) => i.message || ""),
    ];
  }, [nodeOutput, rawItems]);
  const nodeSummary = useMemo(
    () =>
      nodeReads.length
        ? buildKnowledgeSummary(nodeReads, nodeTexts, { live: nodeLive })
        : null,
    [nodeReads, nodeTexts, nodeLive],
  );
  const nodeKnowledgeText = nodeTexts.join("\n");
  const recovery = !historical && !run.pauseRequested && runFailureGuidance(node);
  const opening = { content: run.input, createdAt: run.createdAt };
  const findings = historical ? [] : node.gateResult?.findings || [];
  return (
    <ArtifactLinks.Provider value={artifactLinksValue}>
      <div className="node-conversation">
      {recovery ? (
        <article className="node-message node-message-assistant node-approval-reason">
          <strong>执行恢复</strong>
          <p>{recovery.reason}</p>
          <p>{recovery.next}</p>
          <button type="button" className="quiet-button" onClick={() => openLoopRun(run.id)}>查看运行与恢复方式</button>
          {node.error ? <details><summary>技术诊断</summary><pre data-i18n-skip="">{node.error}</pre></details> : null}
        </article>
      ) : null}
        {opening.content || handoffs.length || (!historical && node.feedback) ? (
          <article className="message user" aria-label="收到的消息">
            <UserTurn
              message={opening}
              messages={[opening]}
              index={0}
              author={{ name: displayCopy("LOOP 运行") }}
              body={
                <>
                  {opening.content ? (
                    <CollapsibleMessage text={opening.content}>
                      <RichContent message={opening.content} />
                    </CollapsibleMessage>
                  ) : null}
                  {!historical && node.feedback ? (
                    <div className="node-handoff-message">
                      <span className="node-message-sender">本次补充说明</span>
                      <CollapsibleMessage text={node.feedback}>
                        <RichContent message={node.feedback} />
                      </CollapsibleMessage>
                    </div>
                  ) : null}
                  {handoffs.map((source) => (
                    <div className="node-handoff-message" key={source.id}>
                      <span className="node-message-sender" data-i18n-skip="">
                        {source.name || source.id}
                      </span>
                      {source.output ? (
                        <CollapsibleMessage text={source.output}>
                          <RichContent
                            message={source.output}
                            knowledgeReads={source.knowledgeReads}
                          />
                        </CollapsibleMessage>
                      ) : null}
                      {source.artifacts.length ? (
                        <NodeDeliverables
                          run={run}
                          files={source.artifacts}
                          title="产出产物"
                          activeFileId={activeFileId}
                          onPreview={onPreview}
                          compact
                        />
                      ) : null}
                    </div>
                  ))}
                </>
              }
            />
          </article>
        ) : null}
        {error ? (
          <p className="error" role="alert">
            {error}{" "}
            <button
              type="button"
              className="quiet-button"
              onClick={() => void loadRef.current?.()}
            >
              重试加载
            </button>
          </p>
        ) : null}
        {inlineItems.map((item) =>
          item.type === "artifacts" ? (
            <NodeDeliverables
              key={item.key}
              run={run}
              files={item.artifacts}
              title="产出产物"
              activeFileId={activeFileId}
              onPreview={onPreview}
              compact
            />
          ) : item.type === "reply" ? (
            <article
              className="message assistant"
              aria-label="节点回复"
              key={item.key}
            >
              <div className="message-body">
                <RichContent
                  message={item.message}
                  knowledgeReads={nodeReads}
                  knowledgeSummary={nodeSummary}
                  streaming={nodeLive}
                  onCitationClick={handleCitationClick}
                />
              </div>
            </article>
          ) : (
            <ActivityTrace
              key={item.key}
              steps={item.steps}
              startedAt={item.startedAt}
              finishedAt={item.finishedAt}
              live={item.live}
              citationProps={
                nodeReads.length
                  ? {
                      knowledgeReads: nodeReads,
                      knowledgeSummary: nodeSummary,
                      streaming: nodeLive,
                      onCitationClick: handleCitationClick,
                    }
                  : null
              }
            />
          ),
        )}
        {more ? (
          <button
            className="quiet-button"
            disabled={loading}
            onClick={() => void loadRef.current?.()}
          >
            {loading ? "正在读取完整会话…" : "加载更多执行记录"}
          </button>
        ) : null}
        {!historical &&
        definition?.type === "approval" &&
        node.status !== "pending" &&
        node.status !== "waiting_approval" ? (
          <article
            className="message assistant node-approval-reason"
            aria-label="人工门禁说明"
          >
            <strong>人工门禁</strong>
            <p>{approvalWaitReason(run, node.nodeId || definition.id)}</p>
          </article>
        ) : !rawItems.length &&
          !files.length &&
          !reviewFiles.length &&
          !handoffs.length &&
          !loading &&
          (historical || node.status !== "waiting_approval") ? (
          <p className="muted">
            {node.status === "pending"
              ? "节点尚未开始。"
              : "暂无可读取的执行记录。"}
          </p>
        ) : null}
        {findings.length ? (
          <details className="sop-findings">
            <summary>审核发现（{findings.length}）</summary>
            <ul>
              {findings.map((finding, index) => (
                <li key={index}>
                  <strong>{finding.title}</strong>
                  {finding.evidence ? (
                    <RichContent message={finding.evidence} />
                  ) : null}
                </li>
              ))}
            </ul>
          </details>
        ) : null}
        {nodeReads.length > 0 ? (
          <KnowledgeSources
            knowledgeReads={nodeReads}
            text={nodeKnowledgeText}
            summary={nodeSummary}
            highlightedIndex={highlightedCite}
            containerRef={sourcesRef}
          />
        ) : null}
        {!historical && node.error && !recovery ? (
          <p className="error">
            {node.error}
            <CredentialAction text={node.error} />
          </p>
        ) : null}
        {summaryFiles.length ? (
          <NodeDeliverables
            run={run}
            files={summaryFiles}
            title="本节点产物"
            activeFileId={activeFileId}
            onPreview={onPreview}
          />
        ) : null}
        {reviewFiles.length &&
        (handoffs.length !== 1 ||
          handoffs[0]?.artifacts?.length !== reviewFiles.length) ? (
          <NodeDeliverables
            run={run}
            files={reviewFiles}
            title={
              definition?.type === "approval" ? "待审交付产物" : "上游交接产物"
            }
            activeFileId={activeFileId}
            onPreview={onPreview}
          />
        ) : null}
      </div>
    </ArtifactLinks.Provider>
  );
}
