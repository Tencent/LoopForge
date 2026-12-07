import React, { useEffect, useState } from "react";
import HarnessIcon from "./HarnessIcon";
import SlidingTabs from "./SlidingTabs";
import ActivityTrace, { DeferredActivity } from "./ActivityTrace";
import { RichContent } from "./RichContent";
import { mergeActivity, processBlocks, resumeMissed, subagentDispatchStatus } from "./activity";
import { uiText } from "./display-copy.js";

export function subagentStatus(agent, live) {
  return subagentDispatchStatus(agent.dispatches.at(-1), live);
}

export function subagentName(agent) {
  return agent.role || agent.subagent || uiText("子 Agent", "Subagent");
}

// The subagent's last paragraph is its report, which also comes back as the
// Agent result; it is shown once, as the reply.
function processSteps(step, output) {
  const report = (output || "").replace(/\s+/g, "");
  return (step.children || []).filter(
    (child) =>
      !(
        report &&
        child.kind === "text" &&
        report.includes((child.text || "").replace(/\s+/g, ""))
      ),
  );
}

function SubagentDispatch({ step, model, live, hasMore = false }) {
  const status = subagentDispatchStatus(step, live);
  const running = status.tone === "running";
  const last = step.children?.at(-1);
  const report = step.output || (!hasMore && status.tone === "done" && last?.kind === "text" ? last.text : "");
  const steps = processSteps(step, report);
  return (
    <>
      {step.input || step.detail ? (
        <article className="node-message node-message-user" aria-label="收到的任务">
          <span className="node-message-sender">AI 助手</span>
          <RichContent message={step.input || step.detail} />
        </article>
      ) : null}
      {model ? (
        <p className="muted subagent-model" data-i18n-skip="" aria-label={uiText("运行模型", "Model")}>
          {uiText("模型", "Model")} · {model}
        </p>
      ) : null}
      {resumeMissed(step) ? (
        <p className="muted subagent-resume-missed" data-i18n-skip="" role="note">
          {uiText(`复用未生效：没有接着 ${step.resumed} 做，已新开子 Agent。`, `Could not resume ${step.resumed}. A new subagent started.`)}
        </p>
      ) : null}
      {steps.length || running ? (
        <ActivityTrace
          steps={steps}
          startedAt={step.startedAt}
          finishedAt={step.finishedAt !== "done" ? step.finishedAt : null}
          live={running}
          interrupted={status.tone === "interrupted" && !step.finishedAt}
          narration={processBlocks(steps, { live: running })}
        />
      ) : null}
      {report ? (
        <article className="node-message node-message-assistant node-result" aria-label="子 Agent 汇报">
          <RichContent message={report} />
        </article>
      ) : status.tone === "failed" ? <p className="error">这次派发失败了。</p> : null}
    </>
  );
}

// SubagentSession shows one subagent like a LOOP node: what Main Bot asked,
// the model it ran on, how it worked and what it reported, once per dispatch
// when it was resumed, plus its collected deliverables and what it published.
export function SubagentSession({ agent, live = false, artifacts = [], onOpenArtifact, sessionId, loadActivity }) {
  const [tab, setTab] = useState("conversation");
  useEffect(() => setTab("conversation"), [agent.key]);
  // A deliverable opens the attachment of the reply that holds its dispatch,
  // not an older file of the same name. Until that reply is saved there is
  // no attachment yet.
  const published = agent.published.map((item) => {
    const pending = item.source === "交付物" && !item.missing && item.messageIndex == null;
    const artifact =
      item.missing || pending
        ? null
        : [...artifacts]
            .reverse()
            .find(
              (artifact) =>
                artifact.name === item.title &&
                (item.source !== "交付物" || artifact.messageIndex === item.messageIndex),
            );
    return { ...item, pending, artifact };
  });
  return (
    <section
      className="sop-run-embedded sop-run-panel node-conversation-view subagent-session"
      aria-label="子 Agent 会话"
    >
      <div className="sop-panel-scroll">
        <SlidingTabs className="node-tabs" aria-label="子 Agent 详情">
          <button
            role="tab"
            aria-selected={tab === "conversation"}
            onClick={() => setTab("conversation")}
          >
            <HarnessIcon name="chat" size={14} />
            会话过程
          </button>
          <button
            role="tab"
            aria-selected={tab === "artifacts"}
            onClick={() => setTab("artifacts")}
          >
            <HarnessIcon name="doc" size={14} />
            产物 {published.length || ""}
          </button>
        </SlidingTabs>
        {tab === "conversation" ? (
          <div className="node-conversation">
            {agent.dispatches.map((step) => step.activityRef && loadActivity ? (
              <DeferredActivity key={step.id} sessionId={sessionId} index={step.messageIndex}
                activityRef={step.activityRef} dispatch={step.id} loadActivity={loadActivity}>
                {(events, hasMore) => {
                  const [detailed] = mergeActivity([step], events.map((data, sequence) => ({ data, sequence })));
                  return <SubagentDispatch step={detailed} model={agent.models?.[step.id]} live={live} hasMore={hasMore} />;
                }}
              </DeferredActivity>
            ) : (
              <SubagentDispatch key={step.id} step={step} model={agent.models?.[step.id]} live={live} />
            ))}
          </div>
        ) : (
          <div className="node-artifacts">
            {published.map(({ title, source, missing, pending, artifact }, index) =>
              artifact ? (
                <button
                  type="button"
                  className="artifact-row"
                  key={`${title}-${index}`}
                  onClick={() => onOpenArtifact?.(artifact)}
                >
                  <HarnessIcon name="doc" size={17} />
                  <span>
                    <strong data-i18n-skip="">{title}</strong>
                    <small>{source}</small>
                  </span>
                  <HarnessIcon name="chevron-right" size={14} />
                </button>
              ) : (
                <div className="artifact-row" key={`${title}-${index}`} data-missing={missing || undefined}>
                  <HarnessIcon name={missing ? "alert" : "doc"} size={17} />
                  <span>
                    <strong data-i18n-skip="">{title}</strong>
                    <small>{missing ? "缺少必需交付物" : pending ? "交付物 · 回复完成后可打开" : source}</small>
                  </span>
                </div>
              ),
            )}
            {!published.length ? (
              <p className="muted">这个子 Agent 没有交付物或发布的产物。</p>
            ) : null}
          </div>
        )}
      </div>
    </section>
  );
}
