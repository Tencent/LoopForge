import React, {
  useCallback,
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import { api } from "./api";
import HarnessIcon from "./HarnessIcon";
import {
  credentialGuide,
  credentialHint,
  credentialFieldConfigured,
  openCredentialSettings,
} from "./credentials";
import { openLoopRun, runProblems } from "./runs.js";
import { displayCopy, uiText } from "./display-copy.js";
import { IconButton } from "./ui";
import "./run-alerts.css";

const DISMISSED_KEY = "agentflow.native-chat.run-alerts.dismissed";
// Fade-out (180ms) followed by the height collapse (260ms); see run-alerts.css.
const LEAVE_MS = 440;
function readDismissed() {
  try {
    const value = JSON.parse(localStorage.getItem(DISMISSED_KEY) || "[]");
    return Array.isArray(value) ? value : [];
  } catch {
    return [];
  }
}
// Two runs of the same LOOP waiting at once would show identical cards. Add
// what tells them apart: the start of the input, else the start time.
export function runLabel(run, runs) {
  const name = run.workflowSnapshot?.name || "";
  if (!name) return "";
  const twins = runs.filter((other) => other.workflowSnapshot?.name === name);
  if (twins.length < 2) return name;
  const summary = (value) => {
    const line = String(value || "").trim().split("\n")[0].trim();
    return line.length > 24 ? `${line.slice(0, 24)}…` : line;
  };
  const input = summary(run.input);
  if (input && twins.every((other) => other === run || summary(other.input) !== input))
    return `${name} · ${input}`;
  const started = (value) => {
    const at = new Date(value?.createdAt || "");
    return Number.isNaN(at.getTime())
      ? ""
      : at.toLocaleString("zh-CN", { month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit", hour12: false });
  };
  const stamp = started(run);
  if (stamp && twins.every((other) => other === run || started(other) !== stamp))
    return `${name} · ${stamp}`;
  return `${name} · ${String(run.id || "").slice(-6)}`;
}
const prefersReducedMotion = () =>
  !!window.matchMedia?.("(prefers-reduced-motion: reduce)").matches;

// RunAlerts surfaces failed and waiting LOOP nodes of this conversation in the
// message stream, so nobody has to open the node panel to learn that a run is
// stuck, why, and what fixes it.
export default function RunAlerts({
  runs,
  user,
  users = [],
  readOnly,
  onOpenNode,
  onAsk,
  onChanged,
}) {
  const [dismissed, setDismissed] = useState(readDismissed);
  const [leaving, setLeaving] = useState(() => new Set());
  // Keys whose entrance already played; polling re-renders and remounts must
  // not replay it.
  const settled = useRef(new Set());
  // Stagger slot fixed when a key is first seen, so re-renders mid-entrance
  // do not shift the delay.
  const slots = useRef(new Map());
  const timers = useRef(new Map());
  useEffect(() => {
    const pending = timers.current;
    return () => pending.forEach((timer) => clearTimeout(timer));
  }, []);
  const persist = (key) => {
    const next = [...readDismissed().filter((k) => k !== key), key].slice(-200);
    localStorage.setItem(DISMISSED_KEY, JSON.stringify(next));
    return next;
  };
  const finish = useCallback((key) => {
    clearTimeout(timers.current.get(key));
    timers.current.delete(key);
    // Only this key: others still leaving are already persisted and must
    // finish their own exit before being filtered out.
    setDismissed((old) => (old.includes(key) ? old : [...old, key]));
    setLeaving((old) => {
      if (!old.has(key)) return old;
      const rest = new Set(old);
      rest.delete(key);
      return rest;
    });
  }, []);
  const dismiss = (key) => {
    if (timers.current.has(key)) return;
    // Stored right away so an unmount mid-animation cannot lose it.
    persist(key);
    if (prefersReducedMotion()) return finish(key);
    setLeaving((old) => new Set(old).add(key));
    timers.current.set(
      key,
      setTimeout(() => finish(key), LEAVE_MS + 60),
    );
  };
  const items = runs
    .flatMap((run) => runProblems(run).map((problem) => ({ ...problem, run })))
    .filter((item) => item.kind !== "failed" || !dismissed.includes(item.key));
  if (!items.length) return null;
  let entering = 0;
  for (const item of items)
    if (item.kind === "failed" && !settled.current.has(item.key) && !slots.current.has(item.key))
      slots.current.set(item.key, entering++);
  return (
    <div className="run-alerts" aria-label="运行提醒">
      {items.map((item) => {
        if (item.kind !== "failed") {
          const actionable = !readOnly && !item.run.pauseRequested && item.run.reviewAccess?.canOperate !== false;
          const runName = runs.length > 1 ? runLabel(item.run, runs) : "";
          const paused = !!item.run.pauseRequested;
          const nodeTitle = runName ? `${runName} · ${item.nodeName}` : item.nodeName;
          const description = paused
            ? "运行已暂停，点击打开节点继续处理或查看当前进度"
            : actionable
              ? "等待你确认节点产物并决定通过或打回"
              : "点击打开节点查看当前产物与执行详情";
          return (
            <button
              type="button"
              className={`run-review-link${paused ? " is-paused" : ""}`}
              key={item.key}
              aria-label={actionable ? "去审核" : "查看节点"}
              onClick={() => onOpenNode(item.run, item.nodeId)}
            >
              <span className="run-review-link-icon" aria-hidden="true">
                <HarnessIcon name={paused ? "pause" : "user-hold"} size={16} />
              </span>
              <span className="run-review-link-body">
                <span className="run-review-link-head">
                  <strong className="run-review-link-node">{nodeTitle}</strong>
                  <span className="run-review-link-tag">{paused ? "已暂停" : "待审核"}</span>
                </span>
                <span className="run-review-link-desc">{description}</span>
              </span>
              <span className="run-review-link-cta" aria-hidden="true">
                <span>{actionable ? "去审核" : "查看节点"}</span>
                <HarnessIcon name="chevron-right" size={14} />
              </span>
            </button>
          );
        }
        const isSettled = settled.current.has(item.key);
        const order = isSettled ? 0 : (slots.current.get(item.key) ?? 0);
        const isLeaving = leaving.has(item.key);
        return (
          <div
            key={item.key}
            className={`run-alert-shell${isLeaving ? " is-leaving" : ""}`}
            onTransitionEnd={(e) => {
              if (
                isLeaving &&
                e.target === e.currentTarget &&
                e.propertyName === "grid-template-rows"
              )
                finish(item.key);
            }}
          >
            <div className="run-alert-clip">
              <RunAlert
                item={item}
                user={user}
                users={users}
                readOnly={readOnly}
                settled={isSettled}
                order={order}
                onEntered={() => settled.current.add(item.key)}
                onDismiss={() => dismiss(item.key)}
                onOpenNode={onOpenNode}
                onAsk={onAsk}
                onChanged={onChanged}
              />
            </div>
          </div>
        );
      })}
    </div>
  );
}

function RunAlert({
  item,
  user,
  users,
  readOnly,
  settled,
  order,
  onEntered,
  onDismiss,
  onOpenNode,
  onAsk,
  onChanged,
}) {
  const [busy, setBusy] = useState(false),
    [error, setError] = useState("");
  const { run } = item;
  const failed = item.kind === "failed";
  const newRun = item.recovery?.kind === "repository_snapshot_mismatch";
  const hint = credentialHint(item.reason);
  const ownerId = run.executionContext?.responsibleUserId;
  const mine = !ownerId || ownerId === user?.id;
  const owner = users.find((u) => u.id === ownerId);
  const guide = hint
    ? credentialGuide(
        hint.field,
        mine ? users.find((u) => u.id === user?.id) || user : owner,
      )
    : null;
  const ownerName =
    owner?.chineseName || owner?.name || owner?.loginName || uiText("运行责任人", "run owner");
  const configured = mine && hint && credentialFieldConfigured(users.find((u) => u.id === user?.id) || user, hint.field);
  // The engine says 未配置 when the token was absent at failure time; a token
  // present now was then added afterwards and a retry is all that is left.
  const fixedSince = configured && /未配置/.test(item.reason);
  const showFix = !!(hint && guide);
  // At most one filled button per card: fixing the credential comes first.
  const retryPrimary = !showFix || fixedSince;
  const tag = busy ? "重试中" : "执行失败";
  async function retry() {
    setBusy(true);
    setError("");
    try {
      await api(`/api/runs/${encodeURIComponent(run.id)}/retry`, {
        method: "POST",
        body: JSON.stringify({ nodeId: item.nodeId, expected: item.expected }),
      });
      onChanged?.();
    } catch (e) {
      setError(e.message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <section
      className={[
        "run-alert",
        "run-alert-failed",
        busy ? "is-busy" : "",
        settled ? "is-settled" : "",
      ]
        .filter(Boolean)
        .join(" ")}
      style={{ "--ra-i": order }}
      role="status"
      onAnimationEnd={(e) => {
        if (e.target === e.currentTarget) onEntered();
      }}
    >
      <header className="run-alert-head">
        <span className="run-alert-lamp" aria-hidden="true" />
        <div className="run-alert-title">
          <div className="run-alert-title-row">
            <strong>「<span data-i18n-skip="">{item.nodeName}</span>」</strong>
            <span className="run-alert-tag">{tag}</span>
          </div>
          <span className="run-alert-meta">
            <span data-i18n-skip={run.workflowSnapshot?.name ? "" : undefined}>{run.workflowSnapshot?.name || "LOOP 运行"}</span> · <code>{run.id}</code>
          </span>
        </div>
        <IconButton
          label={uiText("不再提醒", "Dismiss")}
          className="run-alert-close"
          onClick={onDismiss}
        >
          <HarnessIcon name="close" size={15} />
        </IconButton>
      </header>
      <div className="run-alert-body">
        <RunAlertReason text={item.reason} />
        {item.recovery ? <p className="muted">{item.recovery.next}</p> : null}
        {item.technicalDetail ? <details><summary>技术诊断</summary><pre data-i18n-skip="">{item.technicalDetail}</pre></details> : null}
        {showFix ? (
          <div className={`run-alert-fix${fixedSince ? " is-ok" : ""}`}>
            <div className="run-alert-fix-title">
              <HarnessIcon
                name={fixedSince ? "check" : "warning"}
                size={13}
                interactive={false}
                aria-hidden="true"
              />
              <span>
                {fixedSince
                  ? uiText(`已检测到你配置了${hint.label}，点「重试节点」继续`, `Detected your ${displayCopy(hint.label)} configuration. Click “Retry step” to continue.`)
                  : configured
                    ? uiText(`你的${hint.label}已配置。如果是失败之后才配的，直接点「重试节点」；否则它可能无效、已过期或权限不足，请按下面步骤重新生成`, `Your ${displayCopy(hint.label)} is configured. If you added it after this failure, click “Retry step”; otherwise it may be invalid, expired, or missing permissions — regenerate it using the steps below.`)
                    : mine
                      ? uiText(`原因：你的${hint.label}未配置或无效`, `Cause: your ${displayCopy(hint.label)} is missing or invalid`)
                      : uiText(`原因：${ownerName}的${hint.label}未配置或无效`, `Cause: ${ownerName}’s ${displayCopy(hint.label)} is missing or invalid`)}
              </span>
            </div>
            {!fixedSince ? (
              <ol>
                {guide.steps.map((step) => (
                  <li key={step}>{step}</li>
                ))}
              </ol>
            ) : null}
            {!mine ? (
              <small>
                {uiText(
                  `这个运行使用责任人 ${ownerName} 的个人凭证，你配置自己的不会生效；请把上面的步骤发给 TA。`,
                  `This run uses ${ownerName}’s personal credentials, so configuring your own will not take effect. Please share the steps above with them.`,
                )}
              </small>
            ) : null}
            {!fixedSince && (mine || guide.url) ? (
              <div className="run-alert-actions">
                {mine ? (
                  <button
                    type="button"
                    className="run-alert-btn primary"
                    onClick={() => openCredentialSettings(hint.field)}
                  >
                    <HarnessIcon name="key" size={14} aria-hidden="true" />
                    {uiText(`去配置 ${hint.label}`, `Configure ${displayCopy(hint.label)}`)}
                  </button>
                ) : null}
                {guide.url ? (
                  <a
                    className="run-alert-btn link"
                    href={guide.url}
                    target="_blank"
                    rel="noopener noreferrer"
                  >
                    {guide.link}
                    <HarnessIcon
                      name="arrow-right"
                      size={13}
                      aria-hidden="true"
                    />
                  </a>
                ) : null}
              </div>
            ) : null}
          </div>
        ) : null}
        <div className="run-alert-actions">
          {failed && !readOnly && !newRun && run.reviewAccess?.canOperate !== false ? (
            <button
              type="button"
              className={`run-alert-btn${retryPrimary ? " primary" : ""}${busy ? " is-spinning" : ""}`}
              disabled={busy}
              onClick={retry}
            >
              <HarnessIcon name="refresh" size={14} aria-hidden="true" />
              {busy ? "正在重试…" : "重试节点"}
            </button>
          ) : null}
          {!failed || newRun ? (
            <button
              type="button"
              className={`run-alert-btn${readOnly ? "" : " primary"}`}
              onClick={() => openLoopRun(run.id)}
            >
              <HarnessIcon name="arrow-right" size={14} aria-hidden="true" />
              {newRun ? "查看恢复方式" : "去确认"}
            </button>
          ) : null}
          <button
            type="button"
            className="run-alert-btn"
            onClick={() => onOpenNode(run, item.nodeId)}
          >
            <HarnessIcon name="chat-artifacts" size={14} aria-hidden="true" />
            查看节点
          </button>
          {!readOnly ? (
            <button
              type="button"
              className="run-alert-btn"
              onClick={() => onAsk(item)}
            >
              <HarnessIcon name="chat" size={14} aria-hidden="true" />让 AI 分析
            </button>
          ) : null}
        </div>
        {error ? (
          <div className="run-alert-error" role="alert">
            <HarnessIcon
              name="warning"
              size={13}
              interactive={false}
              aria-hidden="true"
            />
            <span>{error}</span>
          </div>
        ) : null}
      </div>
    </section>
  );
}

// The reason shows three lines; the toggle appears only when the text is
// really clipped at the current width.
function RunAlertReason({ text }) {
  const [open, setOpen] = useState(false);
  const [clipped, setClipped] = useState(false);
  const clamp = useRef(null);
  const id = useId();
  useLayoutEffect(() => {
    const node = clamp.current;
    if (!node) return;
    const measure = () => {
      // Hidden while open; keep the last answer.
      if (!node.clientHeight) return;
      setClipped(node.scrollHeight > node.clientHeight + 1);
    };
    measure();
    if (typeof ResizeObserver === "undefined") return;
    const observer = new ResizeObserver(measure);
    observer.observe(node);
    return () => observer.disconnect();
  }, [text]);
  const expandable = clipped || open;
  return (
    <div className={`run-alert-reason${open ? " is-open" : ""}`}>
      <div className="run-alert-reason-text" ref={clamp}>
        {text}
      </div>
      {expandable ? (
        <>
          <div
            className="run-alert-reason-full"
            id={id}
            aria-hidden={!open}
            inert={!open ? true : undefined}
          >
            <div>
              <p>{text}</p>
            </div>
          </div>
          <button
            type="button"
            className="run-alert-toggle"
            aria-expanded={open}
            aria-controls={id}
            onClick={() => setOpen((v) => !v)}
          >
            <span>{open ? "收起" : "展开完整原因"}</span>
            <HarnessIcon
              name="chevron-down"
              size={12}
              interactive={false}
              aria-hidden="true"
            />
          </button>
        </>
      ) : null}
    </div>
  );
}
