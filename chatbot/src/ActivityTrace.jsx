import React, { useContext, useEffect, useLayoutEffect, useRef, useState } from "react";
import { ArtifactLinks, matchArtifactForStep } from "./artifact-links.js";
import HarnessIcon from "./HarnessIcon";
import {
  activityFace,
  activityGroupKind,
  activityGroupSummary,
  traceBlocks,
  activityTarget,
  processBlocks,
  savedActivity,
  isDispatch,
  subagentDispatchStatus,
} from "./activity";
import { elapsedSeconds, formatElapsed } from "./api";
import { RichContent } from "./RichContent";
import { CredentialAction } from "./ui";
import { localizedSummary } from "./NativeApprovalPanel";
import { isEnglishUI, uiText } from "./display-copy.js";

const Brain = (props) => <HarnessIcon name="brain" {...props} />;
const Terminal = (props) => <HarnessIcon name="terminal" {...props} />;
const BookOpen = (props) => <HarnessIcon name="doc" {...props} />;
const Wrench = (props) => <HarnessIcon name="integration" {...props} />;
const Globe = (props) => <HarnessIcon name="globe" {...props} />;
const Search = (props) => <HarnessIcon name="search" {...props} />;
const Pencil = (props) => <HarnessIcon name="edit" {...props} />;
const Image = (props) => <HarnessIcon name="image" {...props} />;
const GitBranch = (props) => <HarnessIcon name="workflow" {...props} />;
const LoaderCircle = (props) => (
  <HarnessIcon name="spinner" motion="busy" {...props} />
);
const ChevronRight = (props) => <HarnessIcon name="chevron-right" {...props} />;
const AlertCircle = (props) => <HarnessIcon name="alert" {...props} />;
const Info = (props) => <HarnessIcon name="info" {...props} />;
const UserRound = (props) => <HarnessIcon name="user" {...props} />;
const CircleCheck = (props) => <HarnessIcon name="check" {...props} />;
const ListTodo = (props) => <HarnessIcon name="stage-log" {...props} />;
const icons = {
  thinking: Brain,
  command: Terminal,
  read: BookOpen,
  search: Search,
  edit: Pencil,
  image: Image,
  web: Globe,
  workflow: GitBranch,
  tool: Wrench,
  status: Info,
  role: UserRound,
  verify: CircleCheck,
  plan: ListTodo,
};
// A tool name reaches the trace from the CLI and the approval from the server;
// prefixes and case can differ, so both sides are reduced to the bare name.
export function approvalToolKey(name) {
  return String(name || "")
    .toLowerCase()
    .trim()
    .replace(/^mcp__/, "")
    .replace(/^agentflow_session__/, "")
    .replace(/^agentflow__/, "")
    .replace(/^.*__/, "");
}
// Attach each pending external write to the newest unfinished row that ran the
// same tool. Anything the CLI named differently still gets a row of its own,
// so a waiting write is never only visible in the card.
export function matchApprovalSteps(steps = [], approvals = []) {
  const badges = new Map();
  const unmatched = [];
  const candidates = steps.filter((step) => !step.finishedAt && step.tool);
  for (const item of approvals) {
    const key = approvalToolKey(item.tool);
    let hit = null;
    for (const step of candidates) {
      if (approvalToolKey(step.tool) === key) hit = step;
    }
    if (!hit) {
      unmatched.push(item);
      continue;
    }
    badges.set(hit.id, [...(badges.get(hit.id) || []), item]);
  }
  return { badges, unmatched };
}
function toolTransfer(step) {
  if (!Number.isSafeInteger(step.argumentBytes) || step.argumentBytes < 1 || step.finishedAt) return "";
  const size = (step.argumentBytes / 1024).toFixed(1);
  return uiText(`已接收 ${size} KiB`, `${size} KiB received`);
}

function generatingFileLabel() {
  return uiText("正在生成文件内容", "Generating file content");
}

function Step({ step, live, interrupted, waitingItems = [] }) {
  const [expanded, setExpanded] = useState(false);
  const artifactLinks = useContext(ArtifactLinks);
  const face = activityFace(step);
  const target = activityTarget(step);
  const linkedArtifact =
    artifactLinks && !step.failed && (step.finishedAt || !live)
      ? matchArtifactForStep(step, artifactLinks.artifacts)
      : null;
  const Icon = icons[face.kind];
  const pending = live && !step.finishedAt;
  const duration = elapsedSeconds(step.startedAt, step.finishedAt);
  const dispatch = isDispatch(step) ? subagentDispatchStatus(step, live && !interrupted) : null;
  const stopped = dispatch ? dispatch.tone === "interrupted" : !step.finishedAt && interrupted;
  const failed = dispatch ? dispatch.tone === "failed" : step.failed;
  const waiting = pending && !stopped && !failed && waitingItems.length > 0;
  const approvalLabel = uiText("待审批", "Awaiting approval");
  const badge = waitingItems.length > 1
    ? uiText(`待审批 ${waitingItems.length} 项`, `${waitingItems.length} awaiting approval`)
    : approvalLabel;
  // Like Codex, a command that took a while says so in its row.
  let label = face.done;
  if (waiting) label = approvalLabel;
  else if (dispatch && dispatch.tone !== "running") label = dispatch.label;
  else if (failed) label = uiText("执行失败", "Action failed");
  else if (stopped) label = uiText("已中断", "Interrupted");
  else if (pending) label = toolTransfer(step) ? generatingFileLabel() : face.busy;
  else if (face.kind === "command" && duration >= 1)
    label = uiText(`已在${formatElapsed(duration)}内运行`, `Ran in ${formatElapsed(duration)}`);
  return (
    <div
      className={`execution-step ${pending && !stopped ? "is-running" : ""} ${failed ? "is-failed" : ""}`}
      data-kind={face.kind}
      data-status={
        failed
          ? "failed"
          : stopped
            ? "interrupted"
            : waiting
              ? "waiting_approval"
              : pending
                ? "running"
                : "done"
      }
    >
      <Icon
        size={15}
        strokeWidth={1.7}
        aria-hidden="true"
        motion={pending && !stopped && !failed && !waiting ? "busy" : "idle"}
      />
      <div className="execution-step-content">
        <details
          className={`execution-item ${face.kind === "command" ? "execution-command" : ""}`}
          onToggle={(e) => setExpanded(e.currentTarget.open)}
        >
          <summary className="execution-step-title">
            <span>{label}</span>
            {pending && !waiting && !stopped && !failed && toolTransfer(step) ? (
              <span className="trace-transfer" title={uiText("已接收的工具参数量，文件仍在生成", "Tool input received so far, not final file size")}>
                {toolTransfer(step)}
              </span>
            ) : null}
            {target ? (
              <span
                className={`execution-step-target ${["read", "edit"].includes(face.kind) ? "is-file" : ""}`}
                data-i18n-skip=""
                title={step.detail || target}
                aria-live={pending && step.tool === "workspace_docker_build" ? "polite" : undefined}
              >
                {target}
              </span>
            ) : null}
            {linkedArtifact ? (
              <button
                type="button"
                className="execution-step-artifact"
                title={`预览产物 ${linkedArtifact.name}`}
                onClick={(e) => {
                  e.preventDefault();
                  e.stopPropagation();
                  artifactLinks.open?.(linkedArtifact);
                }}
              >
                查看产物
              </button>
            ) : null}
            {waiting ? (
              <span
                className="execution-step-badge"
                data-approval="waiting"
                data-i18n-skip-attrs="title"
                title={waitingItems.map((item) => localizedSummary(item.summary)).filter(Boolean).join(uiText("、", ", "))}
              >
                {badge}
              </span>
            ) : null}
            {failed ? <AlertCircle size={13} aria-label={uiText("失败", "Failed")} /> : null}
            <ChevronRight className="execution-item-chevron" size={13} />
          </summary>
          {expanded ? (
            <div className="execution-item-expanded">
              {duration !== null ? (
                <small className="execution-duration">
                  {uiText(`耗时 ${formatElapsed(duration)}`, `Duration: ${formatElapsed(duration)}`)}
                </small>
              ) : null}
              {step.kind === "thinking" && step.text ? (
                <div className="execution-thought">
                  <RichContent message={step.text} />
                </div>
              ) : step.children?.length ? (
                <SubagentProcess step={step} live={pending} interrupted={interrupted} />
              ) : (
                <div className="execution-item-body">
                  {step.tool ? (
                    <div className="execution-tool-name" data-i18n-skip="">{step.tool}</div>
                  ) : null}
                  <pre className="execution-detail" data-i18n-skip={step.detail || step.text ? "" : undefined}>
                    {step.detail || step.text || uiText("未返回更多详情", "No additional details")}
                  </pre>
                  {step.output ? (
                    <pre className="execution-detail execution-output" data-i18n-skip="">
                      {step.output}
                    </pre>
                  ) : null}
                </div>
              )}
            </div>
          ) : null}
        </details>
        {step.failed ? (
          <CredentialAction
            text={[step.detail, step.output, step.text].join("\n")}
          />
        ) : null}
      </div>
    </div>
  );
}
// A dispatched subagent's own thoughts, tool calls and report, listed under
// its dispatch like a nested trace.
export function SubagentProcess({ step, live = false, interrupted = false }) {
  const blocks = processBlocks(step.children || [], { live });
  if (!blocks.length)
    return <p className="execution-empty">{uiText("子 Agent 还没有产生过程。", "The subagent has no activity yet.")}</p>;
  return (
    <div className="execution-subagent">
      <Narration blocks={blocks} live={live} interrupted={interrupted} expandAll={!live} />
    </div>
  );
}
function StepList({ steps, live, interrupted, badges }) {
  return (
    <div className="execution-list">
      {steps.map((step) => (
        <Step
          key={step.id}
          step={step}
          live={live}
          interrupted={interrupted}
          waitingItems={badges?.get(step.id)}
        />
      ))}
    </div>
  );
}
// Like Codex, a round's steps sit in a box of fixed height that scrolls; the
// edge with hidden steps fades. A running round follows its newest step until
// the reader scrolls up, and follows again once they scroll back down.
function ScrollList({ steps, live, interrupted, follow = false, badges }) {
  const ref = useRef(null);
  const atEnd = useRef(true);
  const [fade, setFade] = useState({ top: false, bottom: false });
  const measure = () => {
    const el = ref.current;
    if (!el) return;
    const top = el.scrollTop > 1;
    const bottom = el.scrollTop + el.clientHeight < el.scrollHeight - 1;
    atEnd.current = !bottom;
    setFade((prev) =>
      prev.top === top && prev.bottom === bottom ? prev : { top, bottom },
    );
  };
  useLayoutEffect(() => {
    const el = ref.current;
    if (el && follow && atEnd.current) el.scrollTop = el.scrollHeight;
    measure();
  });
  // Opening a step's details changes the height without a render here.
  useEffect(() => {
    const el = ref.current;
    if (!el || typeof ResizeObserver === "undefined") return;
    const observer = new ResizeObserver(() => measure());
    if (el.firstElementChild) observer.observe(el.firstElementChild);
    return () => observer.disconnect();
  }, []);
  return (
    <div
      ref={ref}
      className={`execution-scroll ${fade.top ? "fade-top" : ""} ${fade.bottom ? "fade-bottom" : ""}`}
      data-follow={follow ? "true" : undefined}
      onScroll={measure}
    >
      <StepList steps={steps} live={live} interrupted={interrupted} badges={badges} />
    </div>
  );
}
// One round of tool calls between two paragraphs. The active round lists each
// step as it runs; once the model moves on it folds into one summary line.
// Opening a finished reply's process shows every round in full. Failed steps
// stay visible under the fold.
function ActivityGroup({ block, live, interrupted, expandAll, badges }) {
  const active = live && !!block.active;
  // A round that is waiting for a person is not working: its header stops too.
  const waiting = block.steps?.some((step) => badges?.get(step.id)?.length);
  const [open, setOpen] = useState(active || expandAll);
  useEffect(() => {
    setOpen(active || expandAll);
  }, [active, expandAll]);
  const { steps } = block;
  // A lone tool call is shown as itself; a lone thought still folds so raw
  // reasoning never takes a line of its own.
  if (steps.length === 1 && steps[0].kind !== "thinking")
    return <StepList steps={steps} live={live} interrupted={interrupted} badges={badges} />;
  // The running round has no title, like Codex: its steps are listed under
  // the note and scroll to the newest one.
  if (active && steps.some((step) => step.kind !== "thinking"))
    return (
      <div className="execution-group is-running" data-status="running">
        <ScrollList steps={steps} live={live} interrupted={interrupted} follow badges={badges} />
      </div>
    );
  const Icon = icons[activityGroupKind(steps)] || Wrench;
  const failed = steps.filter((step) => step.failed);
  return (
    <div
      className={`execution-group ${active ? "is-running" : ""}`}
      data-status={active ? "running" : "done"}
    >
      <details
        className="execution-group-fold"
        open={open}
        onToggle={(e) => {
          if (e.target === e.currentTarget) setOpen(e.currentTarget.open);
        }}
      >
        <summary className="execution-group-title">
          <Icon
            size={15}
            strokeWidth={1.7}
            aria-hidden="true"
            motion={active && !waiting ? "busy" : "idle"}
          />
          <span className="execution-group-label">
            {activityGroupSummary(steps, { active, live })}
          </span>
          {failed.length ? (
            <span className="execution-group-failed-count">
              {uiText(`${failed.length} 步失败`, `${failed.length} ${failed.length === 1 ? "step" : "steps"} failed`)}
            </span>
          ) : null}
          <ChevronRight className="execution-group-chevron" size={13} />
        </summary>
        {open ? (
          <div className="execution-group-body">
            <ScrollList steps={steps} live={live} interrupted={interrupted} badges={badges} />
          </div>
        ) : null}
      </details>
      {!open && failed.length ? (
        <div className="execution-group-body is-failures">
          <StepList steps={failed} live={live} interrupted={interrupted} badges={badges} />
        </div>
      ) : null}
    </div>
  );
}
function Narration({
  blocks,
  live,
  interrupted,
  expandAll = false,
  badges,
  citationProps = null,
}) {
  return blocks.map((block) =>
    block.type === "text" ? (
      <div key={block.id} className="reply-trace-text">
        <RichContent message={block.text} {...citationProps} />
      </div>
    ) : (
      <ActivityGroup
        key={block.id}
        block={block}
        live={live}
        interrupted={interrupted}
        expandAll={expandAll}
        badges={badges}
      />
    ),
  );
}
// The history response already contains the visible answer. Fetch the trace
// when the reader opens it, or follows a dispatch into a subagent's process.
export function DeferredActivity(props) {
  const { sessionId, index, activityRef, dispatch } = props;
  return <ActivityPages key={JSON.stringify([sessionId, index, activityRef, dispatch])} {...props} />;
}

function ActivityPages({ sessionId, index, activityRef, dispatch, loadActivity, children }) {
  const [page, setPage] = useState({ events: [], next: null, loaded: false, loading: true, error: "" });
  const [cursor, setCursor] = useState(0);
  const [attempt, setAttempt] = useState(0);
  const nextPage = useRef(null);
  useEffect(() => {
    let current = true;
    setPage(previous => ({ ...previous, loading: true, error: "" }));
    loadActivity(sessionId, index, activityRef, cursor, dispatch).then(({ events, next }) => {
      if (current) setPage(previous => ({
        events: [...previous.events, ...events], next, loaded: true, loading: false, error: "",
      }));
    }).catch((e) => {
      if (current) setPage(previous => ({ ...previous, loading: false, error: e.message || uiText("执行过程加载失败", "Could not load the activity trace.") }));
    });
    return () => { current = false; };
  }, [sessionId, index, activityRef, dispatch, loadActivity, cursor, attempt]);
  useEffect(() => {
    if (page.loading || page.error || page.next == null || !nextPage.current) return;
    if (typeof IntersectionObserver !== "function") {
      setCursor(page.next);
      return;
    }
    const observer = new IntersectionObserver((entries) => {
      if (entries.some((entry) => entry.isIntersecting)) {
        observer.disconnect();
        setCursor(page.next);
      }
    }, { rootMargin: "0px 0px 240px" });
    observer.observe(nextPage.current);
    return () => observer.disconnect();
  }, [page.loading, page.error, page.next]);
  return (
    <>
      {page.loaded ? children(page.events, page.next != null) : null}
      {page.error ? (
        <p role="alert" className="execution-empty">
          {page.error} <button type="button" onClick={() => setAttempt(n => n + 1)}>{uiText("重试", "Retry")}</button>
        </p>
      ) : page.loading ? (
        <p role="status" className="execution-empty">{uiText("正在读取执行过程…", "Loading activity…")}</p>
      ) : page.next != null ? (
        <div ref={nextPage} aria-hidden="true" />
      ) : null}
    </>
  );
}

export function ReplyTimeline({
  deferredActivity = null,
  steps = [],
  startedAt,
  finishedAt,
  live = false,
  interrupted = false,
  outcome = "",
  knowledgeReads = null,
  knowledgeSummary = null,
  citationsEnabled = false,
  streaming = false,
  onCitationClick = null,
  approvals = [],
}) {
  return (
    <div className="reply-heading">
      <ActivityTrace
        steps={steps}
        startedAt={startedAt}
        finishedAt={finishedAt}
        live={live}
        interrupted={interrupted}
        outcome={outcome}
        approvals={approvals}
        deferredActivity={deferredActivity}
        citationProps={{
          knowledgeReads,
          knowledgeSummary,
          citationsEnabled,
          streaming,
          onCitationClick,
        }}
      />
    </div>
  );
}
// Tick only the clock, not the Markdown, nested tool lists and approval cards.
function ActivityClock({ startedAt, waiting }) {
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    if (!startedAt) return;
    const timer = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, [startedAt]);
  const seconds = elapsedSeconds(startedAt, new Date(now).toISOString());
  const elapsed = seconds === null ? "" : ` ${formatElapsed(seconds)}`;
  return <span className="live-elapsed">{waiting
    ? uiText(`待审批${waiting > 1 ? ` · ${waiting} 项` : ""}${elapsed ? ` · 已用${elapsed}` : ""}`,
        `Awaiting approval${waiting > 1 ? ` · ${waiting} actions` : ""}${elapsed ? ` · Elapsed${elapsed}` : ""}`)
    : uiText(`正在处理${elapsed}`, `Processing${elapsed}`)}</span>;
}

function ToolSummary({ steps }) {
  let count = 0;
  let failed = 0;
  for (const step of steps) {
    if (step.kind !== "tool") continue;
    count++;
    if (step.failed) failed++;
  }
  if (!count) return null;
  return <span className="trace-tools">
    {uiText(`${count} 次工具调用`, `${count} tool ${count === 1 ? "call" : "calls"}`)}
    {failed > 0 && <span>{uiText(`其中 ${failed} 次失败`, `${failed} failed`)}</span>}
  </span>;
}

export default function ActivityTrace({
  deferredActivity = null,
  steps = [],
  startedAt,
  finishedAt,
  live = false,
  interrupted = false,
  outcome = "",
  approvals = [],
  narration = null,
  citationProps = null,
}) {
  const english = isEnglishUI();
  const [expanded, setExpanded] = useState(false);
  const [compact, setCompact] = useState(false);
  useEffect(() => {
    if (!live) setExpanded(false);
    if (approvals.length || !live) setCompact(false);
  }, [approvals.length, live]);
  const seconds = elapsedSeconds(startedAt, finishedAt);
  const elapsed = seconds !== null ? ` ${formatElapsed(seconds)}` : "";
  const blocks = React.useMemo(
    () => narration || traceBlocks(steps, { live }), [steps, live, narration]
  );
  const processLabel = uiText("执行过程", "Activity");
  const divider = (
    <span className="reply-divider" role="separator" aria-label={uiText("回复正文分隔线", "Reply divider")} />
  );
  if (live) {
    const status = steps.findLast((step) => step.kind === "status");
    // A pending external write pauses the turn: the header says who is being
    // waited on instead of claiming the model is still working.
    const waiting = approvals.length;
    const { badges, unmatched } = matchApprovalSteps(steps, approvals);
    const folded = compact && !waiting;
    const latest = steps.at(-1);
    const stage = latest?.kind === "status" && !latest.finishedAt ? activityFace(latest, english).busy : "";
    const current = folded && latest?.kind === "tool" && !latest.finishedAt ? latest : null;
    const transfer = current && toolTransfer(current);
    const headline = stage || (current && [
      transfer ? generatingFileLabel() : activityFace(current, english).busy,
      transfer || (current.tool === "workspace_docker_build" && activityTarget(current)),
    ].filter(Boolean).join(" · "));
    const approvalSummary = (item) => localizedSummary(item.summary) || uiText("外部写入", "External write");
    const waitingLine = waiting
      ? uiText(
          `待审批：${approvalSummary(approvals[0])}${waiting > 1 ? ` 等 ${waiting} 项` : ""}`,
          `Awaiting approval: ${approvalSummary(approvals[0])}${waiting > 1 ? ` and ${waiting - 1} more` : ""}`,
        )
      : "";
    return (
      <div className="reply-timing execution-trace is-live">
        <div className="execution-summary-row">
          <ActivityClock startedAt={startedAt} waiting={waiting} />
          <ToolSummary steps={steps} />
          {blocks.length > 0 && !waiting && (
            <button type="button" className="trace-toggle" aria-expanded={!folded} onClick={() => setCompact(!compact)}>
              {folded ? uiText("展开过程", "Show activity") : uiText("收起过程", "Hide activity")}
              <ChevronRight size={13} />
            </button>
          )}
        </div>
        {divider}
        {blocks.length > 0 && headline && !waiting ? (
          <div className="trace-stage" role="status">
            <LoaderCircle aria-hidden="true" size={14} strokeWidth={1.8} />
            <span>{headline}</span>
          </div>
        ) : null}
        {!folded && <div className="execution-body" aria-label={processLabel}>
          {blocks.length ? (
            <>
              <Narration
                blocks={blocks}
                live
                interrupted={interrupted}
                badges={badges}
                citationProps={citationProps}
              />
              {/* A CLI that names the tool differently still shows what waits. */}
              {unmatched.map((item) => (
                <div className="execution-waiting" data-approval="waiting" key={item.id}>
                  <HarnessIcon
                    name="pending-approval"
                    size={15}
                    strokeWidth={1.7}
                    motion="idle"
                    aria-hidden="true"
                  />
                  <span data-i18n-skip="">{uiText("待审批：", "Awaiting approval: ")}{approvalSummary(item)}</span>
                </div>
              ))}
            </>
          ) : waiting ? (
            <span className="execution-current" data-kind="status" data-approval="waiting">
              <HarnessIcon
                name="pending-approval"
                size={15}
                strokeWidth={1.7}
                motion="idle"
                aria-hidden="true"
              />
              <span className="execution-current-text" data-i18n-skip="">{waitingLine}</span>
            </span>
          ) : (
            <span className="execution-current" data-kind="status">
              <LoaderCircle size={15} strokeWidth={1.7} aria-hidden="true" />
              <span className="execution-current-text">
                {status ? activityFace(status, english).busy : uiText("正在处理…", "Processing…")}
              </span>
            </span>
          )}
        </div>}
      </div>
    );
  }
  const outcomeLabel = {
    completed: uiText("回复已完成", "Reply completed"),
    failed: uiText("回复失败", "Reply failed"),
    cancelled: uiText("回复已停止", "Reply stopped"),
    interrupted: uiText("回复未完成", "Reply unfinished"),
    unfinished: uiText("回复未完成", "Reply unfinished"),
  }[outcome];
  const total = (
    <span className="execution-total">
      {outcomeLabel ? <strong data-outcome={outcome}>{outcomeLabel}</strong> : null}
      {outcomeLabel && elapsed ? " · " : ""}
      {elapsed ? (english ? `Processed in${elapsed}` : `已处理${elapsed}`) : ""}
    </span>
  );
  if (!deferredActivity && !blocks.length) {
    // A text-only reply has no activity to expand. Do not imply data loss.
    if (!outcomeLabel && !elapsed) return null;
    return (
      <div className="reply-timing execution-trace">
        <span className="execution-summary-row">{total}</span>
        {divider}
      </div>
    );
  }
  return (
    <details
      className="reply-timing execution-trace"
      open={expanded}
      onToggle={(e) => {
        if (e.target === e.currentTarget) setExpanded(e.currentTarget.open);
      }}
    >
      <summary>
        <span className="execution-summary-row">
          {total}
          {!deferredActivity && <ToolSummary steps={steps} />}
          <span className="trace-action">{expanded ? uiText("收起过程", "Hide activity") : uiText("查看过程", "Show activity")}</span>
          <ChevronRight className="execution-chevron" size={14} />
        </span>
        {divider}
      </summary>
      {expanded ? (
        <div className="execution-body" aria-label={processLabel}>
          {deferredActivity ? (
            <DeferredActivity {...deferredActivity}>
              {(events, hasMore) => {
                const outcomes = new Map(steps.filter(isDispatch).map(step => [step.id, step]));
                const details = savedActivity({ activity: events }).map(step => {
                  const saved = outcomes.get(step.id);
                  if (!saved?.finishedAt || step.finishedAt || !isDispatch(step)) return step;
                  return { ...step, finishedAt: saved.finishedAt, outcome: saved.outcome, failed: saved.failed };
                });
                return <Narration blocks={hasMore ? processBlocks(details) : traceBlocks(details)}
                  live={false} interrupted={interrupted && !hasMore} expandAll citationProps={citationProps} />;
              }}
            </DeferredActivity>
          ) : (
            <Narration
              blocks={blocks}
              live={false}
              interrupted={interrupted}
              expandAll
              citationProps={citationProps}
            />
          )}
        </div>
      ) : null}
    </details>
  );
}
