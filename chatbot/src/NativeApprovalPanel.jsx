import { chatT } from "./locale";
import React, { useEffect, useState } from "react";
import HarnessIcon from "./HarnessIcon";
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

const repoWrites = [
  ["GitHub CLI 写操作", "Thao tác ghi qua GitHub CLI", "GitHub CLI write operation"],
  ["GitHub API 写请求", "Yêu cầu ghi qua GitHub API", "GitHub API write request"],
  ["GitLab CLI 写操作", "Thao tác ghi qua GitLab CLI", "GitLab CLI write operation"],
  ["GitLab API 写请求", "Yêu cầu ghi qua GitLab API", "GitLab API write request"],
  ["Gitea CLI 写操作", "Thao tác ghi qua Gitea CLI", "Gitea CLI write operation"],
];
const releases = [
  ["发布软件包", "Phát hành gói phần mềm", "Release package"],
  ["推送镜像", "Đẩy image", "Push image"],
];
const localizedPrefix = (text, [zh, vi, en]) =>
  chatT(zh, vi, en) + text.slice(zh.length);

// Keep the server's original summary and command unchanged. Only the
// platform-generated category and risk warning are translated for the card.
export function approvalKind(summary) {
  const text = String(summary || "").trim();
  if (text.startsWith("git push"))
    return {
      kind: "git push",
      risk: chatT(
        "会把本地提交推送到远端仓库，推送后无法在平台侧撤销。",
        "Sẽ đẩy commit cục bộ lên repository từ xa; không thể hoàn tác trên nền tảng sau khi push.",
        "Pushes local commits to the remote repository; the platform cannot undo the push.",
      ),
    };
  const repoWrite = repoWrites.find(([prefix]) => text.startsWith(prefix));
  if (repoWrite)
    return {
      kind: localizedPrefix(text, repoWrite),
      risk: chatT(
        "会创建或修改远端仓库记录（PR、Issue、评论、Release 等），对他人可见。",
        "Sẽ tạo hoặc sửa bản ghi ở kho từ xa (PR, Issue, bình luận, Release...), người khác có thể nhìn thấy.",
        "Creates or modifies remote repository records (PRs, issues, comments, releases), visible to others.",
      ),
    };
  if (text.startsWith("HTTP 写请求"))
    return {
      kind: localizedPrefix(text, ["HTTP 写请求", "Yêu cầu ghi qua HTTP", "HTTP write request"]),
      risk: chatT(
        "会向外部服务发起写请求，可能修改远端数据。",
        "Gửi yêu cầu ghi tới dịch vụ bên ngoài và có thể thay đổi dữ liệu từ xa.",
        "Sends a write request to an external service and may change remote data.",
      ),
    };
  const release = releases.find(([prefix]) => text.startsWith(prefix));
  if (release)
    return {
      kind: localizedPrefix(text, release),
      risk: chatT(
        "会把产物发布到外部仓库或镜像库，通常不可回收。",
        "Phát hành sản phẩm vào repository hoặc registry image bên ngoài; thường không thể thu hồi.",
        "Publishes artifacts to an external repository or image registry; they usually cannot be recalled.",
      ),
    };
  if (text.startsWith("集群或基础设施变更"))
    return {
      kind: localizedPrefix(text, ["集群或基础设施变更", "Thay đổi cluster hoặc hạ tầng", "Cluster or infrastructure change"]),
      risk: chatT(
        "会改动外部集群或基础设施资源。",
        "Thay đổi tài nguyên cluster hoặc hạ tầng bên ngoài.",
        "Changes external cluster or infrastructure resources.",
      ),
    };
  if (text.includes(" · "))
    return {
      kind: chatT("外部 MCP 写入", "Thao tác ghi qua MCP bên ngoài", "External MCP write"),
      risk: chatT(
        "会通过平台网关写入第三方系统，影响该 MCP 服务中的数据。",
        "Ghi vào hệ thống của bên thứ ba qua gateway nền tảng và ảnh hưởng dữ liệu trong dịch vụ MCP đó.",
        "Writes through the platform gateway to a third-party system, affecting data in that MCP service.",
      ),
    };
  return {
    kind: chatT("外部写入", "Thao tác ghi bên ngoài", "External write"),
    risk: chatT(
      "会写入本会话沙箱之外的系统。",
      "Ghi ra hệ thống bên ngoài sandbox của cuộc trò chuyện này.",
      "Writes to systems outside this conversation's sandbox.",
    ),
  };
}

function waitedSeconds(item, now) {
  const created = Date.parse(item?.createdAt);
  if (!Number.isFinite(created) || created <= 0) return null;
  const seconds = Math.floor((now - created) / 1000);
  return seconds >= 0 ? seconds : null;
}

// A paused external write, shown where the reply is. The data belongs to
// useNativeApprovals so the status line and the tool rows agree with it.
export default function NativeApprovalPanel({ approvals, onChange }) {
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
      aria-label={chatT("待审批的外部写入", "Thao tác ghi bên ngoài chờ phê duyệt")}
      aria-live="polite"
      data-count={items.length}
    >
      {items.map((item) => {
        const text = approvalCommandText(item.input);
        const { kind, risk } = approvalKind(item.summary);
        const waited = waitedSeconds(item, now);
        return (
          <div className="native-approval" key={item.id} data-approval-id={item.id} data-tool={item.tool}>
            <div className="native-approval-head">
              <span className="native-approval-badge">{chatT("待审批", "Chờ phê duyệt")}</span>
              <strong className="native-approval-summary">{item.summary || chatT("外部写入", "Thao tác ghi bên ngoài")}</strong>
              <span className="native-approval-kind">{kind}</span>
            </div>
            <div className="native-approval-meta">
              <span className="native-approval-tool" title={item.tool}>
                {item.tool}
              </span>
              {waited !== null ? (
                <span className="native-approval-wait">{chatT(`已等待 ${waited} 秒`, `Đã chờ ${waited} giây`)}</span>
              ) : null}
            </div>
            <pre className="native-approval-input" data-i18n-skip="">{text}</pre>
            {hasHiddenFields(text) ? (
              <p className="native-approval-hidden">{chatT("包含已隐藏的敏感字段", "Có trường dữ liệu nhạy cảm đã ẩn")}</p>
            ) : null}
            <p className="native-approval-risk">
              <HarnessIcon name="warning" size={13} aria-hidden="true" />
              {risk}
            </p>
            <div className="native-approval-actions">
              <button
                type="button"
                className="is-deny"
                disabled={saving === item.id}
                onClick={() => decide?.(item, "deny")}
              >
                {chatT("拒绝", "Từ chối")}
              </button>
              <button
                type="button"
                className="primary"
                disabled={saving === item.id}
                onClick={() => decide?.(item, "allow")}
              >
                {chatT("批准本次操作", "Phê duyệt thao tác này")}
              </button>
            </div>
            <p className="native-approval-expiry">
              {chatT("停止回复、调用取消或等待超时后，本次审批会失效。", "Phê duyệt hết hiệu lực khi dừng phản hồi, hủy lệnh gọi hoặc hết thời gian chờ.")}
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
