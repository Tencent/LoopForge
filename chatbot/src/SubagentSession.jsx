import React, { useEffect, useState } from "react";
import HarnessIcon from "./HarnessIcon";
import { t } from "./i18n.js";
import SlidingTabs from "./SlidingTabs";
import ActivityTrace from "./ActivityTrace";
import { RichContent } from "./RichContent";
import { resumeMissed } from "./activity";

export function subagentStatus(agent, live) {
  const last = agent.dispatches.at(-1);
  if (last?.failed) return { label: t("失败", "Failed"), tone: "failed" };
  if (!last?.finishedAt)
    return live
      ? { label: t("运行中", "Running"), tone: "running" }
      : { label: t("已中断", "Interrupted"), tone: "interrupted" };
  return { label: t("已完成", "Completed"), tone: "done" };
}

export function subagentName(agent) {
  return agent.role || agent.subagent || t("子 Agent", "Subagent");
}

// The subagent's last paragraph is its report, which also comes back as the
// Agent result; it is shown once, as the reply.
function processSteps(step) {
  const report = (step.output || "").replace(/\s+/g, "");
  return (step.children || []).filter(
    (child) =>
      !(
        report &&
        child.kind === "text" &&
        report.includes((child.text || "").replace(/\s+/g, ""))
      ),
  );
}

// SubagentSession shows one subagent like a LOOP node: what Main Bot asked,
// the model it ran on, how it worked and what it reported, once per dispatch
// when it was resumed, plus its collected deliverables and what it published.
export function SubagentSession({ agent, live = false, artifacts = [], onOpenArtifact }) {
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
      aria-label={t("子 Agent 会话", "Subagent session")}
    >
      <div className="sop-panel-scroll">
        <SlidingTabs className="node-tabs" aria-label={t("子 Agent 详情", "Subagent details")}>
          <button
            role="tab"
            aria-selected={tab === "conversation"}
            onClick={() => setTab("conversation")}
          >
            <HarnessIcon name="chat" size={14} />
            {t("会话过程", "Conversation")}
          </button>
          <button
            role="tab"
            aria-selected={tab === "artifacts"}
            onClick={() => setTab("artifacts")}
          >
            <HarnessIcon name="doc" size={14} />
            {t("产物", "Artifacts")} {published.length || ""}
          </button>
        </SlidingTabs>
        {tab === "conversation" ? (
          <div className="node-conversation">
            {agent.dispatches.map((step) => {
              const running = live && !step.finishedAt;
              const steps = processSteps(step);
              return (
                <React.Fragment key={step.id}>
                  {step.input || step.detail ? (
                    <article
                      className="node-message node-message-user"
                      aria-label={t("收到的任务", "Received task")}
                    >
                      <span className="node-message-sender">{t("AI 助手", "AI assistant")}</span>
                      <RichContent message={step.input || step.detail} />
                    </article>
                  ) : null}
                  {agent.models?.[step.id] ? (
                    <p className="muted subagent-model" aria-label={t("运行模型", "Execution model")}>
                      {t("模型", "Model")} · {agent.models[step.id]}
                    </p>
                  ) : null}
                  {resumeMissed(step) ? (
                    <p className="muted subagent-resume-missed" role="note">
                      {t(`复用未生效：没有接着 ${step.resumed} 做，已新开子 Agent。`, `Resume did not take effect: a new subagent was started instead of continuing ${step.resumed}.`)}
                    </p>
                  ) : null}
                  {steps.length || running ? (
                    <ActivityTrace
                      steps={steps}
                      startedAt={step.startedAt}
                      finishedAt={step.finishedAt !== "done" ? step.finishedAt : null}
                      live={running}
                      interrupted={!live && !step.finishedAt}
                    />
                  ) : null}
                  {step.output ? (
                    <article
                      className="node-message node-message-assistant node-result"
                      aria-label={t("子 Agent 汇报", "Subagent report")}
                    >
                      <RichContent message={step.output} />
                    </article>
                  ) : step.failed ? (
                    <p className="error">{t("这次派发失败了。", "This dispatch failed.")}</p>
                  ) : null}
                </React.Fragment>
              );
            })}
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
                    <strong>{title}</strong>
                    <small>{source === "交付物" ? t(source, "Deliverable") : source === "已发布" ? t(source, "Published") : source}</small>
                  </span>
                  <HarnessIcon name="chevron-right" size={14} />
                </button>
              ) : (
                <div className="artifact-row" key={`${title}-${index}`} data-missing={missing || undefined}>
                  <HarnessIcon name={missing ? "alert" : "doc"} size={17} />
                  <span>
                    <strong>{title}</strong>
                    <small>{missing ? t("缺少必需交付物", "Required deliverable missing") : pending ? t("交付物 · 回复完成后可打开", "Deliverable · available when the reply completes") : source === "交付物" ? t(source, "Deliverable") : source === "已发布" ? t(source, "Published") : source}</small>
                  </span>
                </div>
              ),
            )}
            {!published.length ? (
              <p className="muted">{t("这个子 Agent 没有交付物或发布的产物。", "This subagent has no deliverables or published artifacts.")}</p>
            ) : null}
          </div>
        )}
      </div>
    </section>
  );
}
