import React, { useEffect, useState } from "react";
import HarnessIcon from "./HarnessIcon";
import { uiText } from "./display-copy.js";
import "./native-approval.css";

// The text the speaker is asked to approve, kept byte-for-byte as the server
// sent it: the server already redacted it, so reformatting could only leak or
// mislead.
export function approvalCommandText(input) {
  const command = input?.command ?? input?.cmd ?? input?.commands;
  if (typeof command === "string") return command;
  if (Array.isArray(command)) return command.map(String).join(" ");
  return JSON.stringify(input, null, 2);
}

export function hasHiddenFields(text) {
  return /\[redacted\]/.test(String(text || ""));
}

const repoWrites = {
  "GitHub CLI 写操作": "GitHub CLI write",
  "GitHub API 写请求": "GitHub API write",
  "GitLab CLI 写操作": "GitLab CLI write",
  "GitLab API 写请求": "GitLab API write",
  "Gitea CLI 写操作": "Gitea CLI write",
};
const releases = { "发布软件包": "Publish package", "推送镜像": "Push container image" };
// The server words every label of an external write in Chinese and appends a
// hidden-fields note to MCP write summaries. English mode rewords both; the
// names the user configured (MCP server and tool) stay as they were named.
const summaryLabels = {
  ...repoWrites,
  "HTTP 写请求": "HTTP write request",
  ...releases,
  "集群或基础设施变更": "Cluster or infrastructure change",
  "知识库写入操作：": "Knowledge base write: ",
};
const hiddenFieldsNote = /（(\d+) 个字段已隐藏：(.*)）$/;

export function localizedSummary(summary) {
  const text = String(summary || "").trim();
  const note = text.match(hiddenFieldsNote);
  const body = note ? text.slice(0, note.index) : text;
  const prefix = body.includes(" · ") ? undefined : Object.keys(summaryLabels).find((key) => body.startsWith(key));
  const count = note ? Number(note[1]) : 0;
  const translated = (prefix ? summaryLabels[prefix] + body.slice(prefix.length) : body)
    + (note ? ` (${count} hidden field${count === 1 ? "" : "s"}: ${note[2].split("、").join(", ")})` : "");
  return uiText(text, translated);
}

// The summary the server sends names the kind of external write; this only
// words it for the card. It never decides whether the write is allowed.
export function approvalKind(summary) {
  const text = String(summary || "").trim();
  const display = localizedSummary(text);
  if (text.includes(" · "))
    return { kind: uiText("外部 MCP 写入", "External MCP write"), risk: uiText("会通过平台网关写入第三方系统，影响该 MCP 服务中的数据。", "Writes to a third-party system through the platform gateway.") };
  if (text.startsWith("git push"))
    return { kind: "git push", risk: uiText("会把本地提交推送到远端仓库，推送后无法在平台侧撤销。", "Pushes the local commits to the remote repository. Loopool cannot undo the push.") };
  if (Object.keys(repoWrites).some((prefix) => text.startsWith(prefix)))
    return {
      kind: display,
      summary: display,
      risk: uiText("会创建或修改远端仓库记录（PR、Issue、评论、Release 等），对他人可见。", "Creates or modifies records in the remote repository, where other people with access can see them."),
    };
  if (text.startsWith("HTTP 写请求"))
    return { kind: display, summary: display, risk: uiText("会向外部服务发起写请求，可能修改远端数据。", "Sends a write request to an external service and may change its data.") };
  if (Object.keys(releases).some((prefix) => text.startsWith(prefix)))
    return { kind: display, summary: display, risk: uiText("会把产物发布到外部仓库或镜像库，通常不可回收。", "Publishes the artifact to an external package or container registry.") };
  if (text.startsWith("集群或基础设施变更"))
    return { kind: display, summary: display, risk: uiText("会改动外部集群或基础设施资源。", "Changes resources in an external cluster or infrastructure service.") };
  return { kind: uiText("外部写入", "External write"), risk: uiText("会写入本会话沙箱之外的系统。", "Writes to a system outside this conversation's sandbox.") };
}

function waitedSeconds(item, now) {
  const created = Date.parse(item?.createdAt);
  if (!Number.isFinite(created) || created <= 0) return null;
  const seconds = Math.floor((now - created) / 1000);
  return seconds >= 0 ? seconds : null;
}

// D6: every member of a shared conversation sees the card with the speaker's
// name, and the call still runs in the speaker's CLI phase with the speaker's
// credentials. Members other than viewers may answer; viewers only see it.
// The server names the speaker on every round (ActorName), so "你" is decided
// by id like before the upstream card redesign (fork D6).
export function approvalNote(item, userId) {
  const own = userId != null ? item.actorId === userId : !item.actorName;
  const who = item.actorName || "对方";
  let text = own
    ? "这一轮由你发起，这项操作会用你的凭据写入外部系统。"
    : `这一轮由 ${who} 发起，这项操作会用 ${who} 的凭据写入外部系统。`;
  if (item.canDecide === false) text += "你是只读成员，只能查看，不能批准或拒绝。";
  return text;
}

// A paused external write, shown where the reply is. The data belongs to
// useNativeApprovals so the status line and the tool rows agree with it.
export default function NativeApprovalPanel({ approvals, userId, onChange }) {
  const items = approvals?.items || [];
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    if (!items.length) return undefined;
    setNow(Date.now());
    const timer = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, [items.length]);
  const pendingIds = items.map((item) => item.id).join(",");
  useEffect(() => {
    onChange?.();
  }, [pendingIds]);
  const error = approvals?.error || "";
  const expired = approvals?.expired || "";
  const saving = approvals?.saving || "";
  const decide = approvals?.decide;
  if (!items.length && !error && !expired) return null;
  return (
    <section
      className="native-approvals"
      aria-label={uiText("待审批的外部写入", "External writes awaiting approval")}
      aria-live="polite"
      data-count={items.length}
    >
      {items.map((item) => {
        const text = approvalCommandText(item.input);
        const { kind, risk, summary } = approvalKind(item.summary);
        const waited = waitedSeconds(item, now);
        const readOnly = item.canDecide === false;
        return (
          <div className="native-approval" key={item.id} data-approval-id={item.id} data-tool={item.tool}>
            <div className="native-approval-head">
              <span className="native-approval-badge">{uiText("待审批", "Awaiting approval")}</span>
              <strong className="native-approval-summary" data-i18n-skip="">{summary || localizedSummary(item.summary) || uiText("外部写入", "External write")}</strong>
              <span className="native-approval-kind" data-i18n-skip="">{kind}</span>
            </div>
            <div className="native-approval-meta">
              <span className="native-approval-tool" data-i18n-skip="" title={item.tool}>
                {item.tool}
              </span>
              {waited !== null ? (
                <span className="native-approval-wait">{uiText(`已等待 ${waited} 秒`, `Waiting ${waited} ${waited === 1 ? "second" : "seconds"}`)}</span>
              ) : null}
            </div>
            <pre className="native-approval-input" data-i18n-skip="">{text}</pre>
            {hasHiddenFields(text) ? (
              <p className="native-approval-hidden">{uiText("包含已隐藏的敏感字段", "Contains redacted sensitive fields")}</p>
            ) : null}
            <p className="native-approval-risk">
              <HarnessIcon name="warning" size={13} aria-hidden="true" />
              {risk}
            </p>
            <p className="native-approval-note">{approvalNote(item, userId)}</p>
            {readOnly ? null : (
              <div className="native-approval-actions">
                <button
                  type="button"
                  className="is-deny"
                  disabled={saving === item.id}
                  onClick={() => decide?.(item, "deny")}
                >
                  {uiText("拒绝", "Reject")}
                </button>
                <button
                  type="button"
                  className="primary"
                  disabled={saving === item.id}
                  onClick={() => decide?.(item, "allow")}
                >
                  {uiText("批准本次操作", "Approve this action")}
                </button>
              </div>
            )}
            <p className="native-approval-expiry">
              {uiText("停止回复、调用取消或等待超时后，本次审批会失效。", "This approval expires when the reply stops, the call is cancelled, or the wait times out.")}
            </p>
          </div>
        );
      })}
      {error ? (
        <p role="alert" className="native-approval-error">
          {error}
        </p>
      ) : null}
      {expired ? (
        <p role="status" className="native-approval-expired">
          {expired}
        </p>
      ) : null}
    </section>
  );
}
