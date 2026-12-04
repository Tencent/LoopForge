import React, { useEffect, useState } from "react";
import HarnessIcon from "./HarnessIcon";
import { api } from "./api";
import { Dialog } from "./ui";
import { chatT } from "./locale.js";
export function issueHref(id, projectId) {
  return `/?projectId=${encodeURIComponent(projectId)}&issueId=${encodeURIComponent(id)}#/issues`;
}
export default function IssueContext({
  chat,
  open: controlledOpen,
  onClose,
  hideTrigger = false,
}) {
  const [issue, setIssue] = useState(null),
    [lookupUnavailable, setLookupUnavailable] = useState(false),
    [internalOpen, setInternalOpen] = useState(false),
    [query, setQuery] = useState(""),
    [rows, setRows] = useState([]),
    [next, setNext] = useState(0),
    [loading, setLoading] = useState(false),
    [saving, setSaving] = useState(false),
    [error, setError] = useState("");
  const open = controlledOpen ?? internalOpen;
  const issueUnavailable =
    (!!chat.session?.issueUnavailable &&
      (!chat.activeId || chat.session?.id === chat.activeId)) ||
    lookupUnavailable;
  const unavailable =
    !chat.projectId ||
    chat.busy ||
    (chat.activeId && !chat.session) ||
    chat.session?.shared ||
    chat.readOnly;
  function close() {
    setInternalOpen(false);
    setQuery("");
    onClose?.();
  }
  useEffect(() => {
    if (!open) setQuery("");
  }, [open]);
  useEffect(() => {
    let current = true;
    setIssue(null);
    setLookupUnavailable(false);
    if (chat.issueId && !chat.session?.issueUnavailable && (open || !hideTrigger))
      api(`/api/issues/${encodeURIComponent(chat.issueId)}`)
        .then((data) => {
          if (current) setIssue(data.issue || data);
        })
        .catch((err) => {
          if (current && (err?.status === 404 || err?.status === 403))
            setLookupUnavailable(true);
        });
    return () => {
      current = false;
    };
  }, [chat.issueId, chat.activeId, chat.session?.issueUnavailable, open, hideTrigger]);
  useEffect(() => {
    if (!open || unavailable) return;
    let current = true;
    setRows([]);
    setError("");
    setNext(0);
    setLoading(true);
    const timer = setTimeout(() => {
      api(
        "/api/assistant/references?" +
          new URLSearchParams({
            projectId: chat.projectId,
            type: "issue",
            q: query,
          }),
      )
        .then((data) => {
          if (current) {
            setRows(data.items || data);
            setNext(data.nextOffset || 0);
          }
        })
        .catch((e) => {
          if (current) setError(e.message);
        })
        .finally(() => {
          if (current) setLoading(false);
        });
    }, 150);
    return () => {
      current = false;
      clearTimeout(timer);
    };
  }, [open, chat.projectId, query, unavailable]);
  async function choose(id) {
    if (unavailable || saving) return;
    setSaving(true);
    try {
      if (await chat.linkIssue(id)) {
        close();
        setQuery("");
      }
    } finally {
      setSaving(false);
    }
  }
  async function more() {
    if (unavailable || loading) return;
    setLoading(true);
    try {
      const data = await api(
        "/api/assistant/references?" +
          new URLSearchParams({
            projectId: chat.projectId,
            type: "issue",
            q: query,
            offset: String(next),
          }),
      );
      setRows((old) => [...old, ...(data.items || data)]);
      setNext(data.nextOffset || 0);
    } catch (e) {
      setError(e.message);
    } finally {
      setLoading(false);
    }
  }
  return (
    <>
      {!hideTrigger ? (
        <>
          <button
            type="button"
            className={`context-pill issue-context${issueUnavailable ? " is-unavailable" : ""}`}
            title={
              chat.session?.shared
                ? chatT("需求由当前运行关联", "Nhu cầu được liên kết bởi lượt chạy hiện tại", "Issue linked by the current run")
                : issueUnavailable
                  ? chatT("原关联需求不可用，点击重新关联或解除关联", "Nhu cầu đã liên kết không còn khả dụng; nhấp để liên kết lại hoặc hủy liên kết", "Linked issue is unavailable; click to relink or unlink")
                  : chatT("关联当前会话的主需求；其他 @引用只作用于当前消息", "Liên kết nhu cầu chính của phiên; các @tham chiếu khác chỉ áp dụng cho tin nhắn hiện tại", "Link this session's main issue; other @references only affect this message")
            }
            disabled={unavailable}
            onClick={() => setInternalOpen(true)}
          >
            <HarnessIcon name={issueUnavailable ? "warning" : "doc"} size={14} />
            <span data-i18n-skip={chat.issueId && !issueUnavailable ? "" : undefined}>
              {issueUnavailable ? chatT("关联需求不可用", "Nhu cầu đã liên kết không khả dụng", "Linked issue unavailable") : chat.issueId ? issue?.title || chat.issueId : chatT("关联需求", "Liên kết nhu cầu", "Link issue")}
            </span>
          </button>
          {chat.issueId && !issueUnavailable ? (
            <a
              className="issue-open"
              href={issueHref(chat.issueId, chat.projectId)}
              target="_blank"
              rel="noreferrer"
              title={chatT("打开关联需求", "Mở nhu cầu đã liên kết", "Open linked issue")}
              aria-label={chatT("打开关联需求", "Mở nhu cầu đã liên kết", "Open linked issue")}
            >
              <HarnessIcon name="preview-expand" size={13} />
            </a>
          ) : null}
        </>
      ) : null}
      {open ? (
        <Dialog title={chatT("会话主需求", "Nhu cầu chính của phiên", "Session main issue")} onClose={close}>
          <div className="issue-selector">
            <p className="issue-selector-desc">
              {chatT("主需求可选。关联后，对话会读取该需求的最新内容。", "Nhu cầu chính là tùy chọn. Sau khi liên kết, cuộc trò chuyện sẽ đọc nội dung mới nhất của nhu cầu này.", "The main issue is optional. Once linked, chat will read its latest content.")}
            </p>
            {issueUnavailable ? (
              <div className="issue-current-card is-unavailable">
                <div className="issue-current-main">
                  <span className="issue-current-icon" aria-hidden="true">
                    <HarnessIcon name="warning" size={14} interactive={false} />
                  </span>
                  <p role="status">{chatT("原关联需求已不可用。可解除关联，也可选择其他需求。", "Nhu cầu đã liên kết không còn khả dụng. Bạn có thể hủy liên kết hoặc chọn nhu cầu khác.", "The linked issue is no longer available. You can unlink or choose another issue.")}</p>
                </div>
                <button
                  type="button"
                  className="quiet-button issue-unlink-btn"
                  disabled={unavailable || saving}
                  onClick={() => choose("")}
                >
                  {saving ? chatT("解除中…", "Đang hủy liên kết…", "Unlinking…") : chatT("解除关联", "Hủy liên kết", "Unlink")}
                </button>
              </div>
            ) : chat.issueId ? (
              <div className="issue-current-card">
                <div className="issue-current-main">
                  <span className="issue-current-icon" aria-hidden="true">
                    <HarnessIcon name="doc" size={14} interactive={false} />
                  </span>
                  <div className="issue-current-meta">
                    <span className="issue-current-label">{chatT("已关联", "Đã liên kết", "Linked")}</span>
                    <a
                      className="issue-current-link"
                      href={issueHref(chat.issueId, chat.projectId)}
                      target="_blank"
                      rel="noreferrer"
                      data-i18n-skip=""
                    >
                      <span>{issue?.title || chat.issueId}</span>
                      <HarnessIcon name="preview-expand" size={12} interactive={false} aria-hidden="true" />
                    </a>
                  </div>
                </div>
                <button
                  type="button"
                  className="quiet-button issue-unlink-btn"
                  disabled={unavailable || saving}
                  onClick={() => choose("")}
                >
                  {saving ? chatT("解除中…", "Đang hủy liên kết…", "Unlinking…") : chatT("解除关联", "Hủy liên kết", "Unlink")}
                </button>
              </div>
            ) : null}
            <div className="dialog-search issue-search-box">
              <HarnessIcon name="search" size={16} interactive={false} aria-hidden="true" />
              <input
                autoFocus
                aria-label={chatT("搜索关联需求", "Tìm nhu cầu cần liên kết", "Search issues to link")}
                placeholder={chatT("搜索当前项目的需求…", "Tìm nhu cầu trong dự án hiện tại…", "Search current project issues…")}
                value={query}
                disabled={unavailable || saving}
                onChange={(e) => setQuery(e.target.value)}
              />
              {query ? (
                <button
                  type="button"
                  className="issue-search-clear"
                  aria-label={chatT("清空搜索", "Xóa tìm kiếm", "Clear search")}
                  title={chatT("清空搜索", "Xóa tìm kiếm", "Clear search")}
                  disabled={unavailable || saving}
                  onClick={() => setQuery("")}
                >
                  <HarnessIcon name="close" size={13} interactive={false} />
                </button>
              ) : null}
            </div>
            {rows.length ? (
              <div className="issue-options">
                {rows.map((row) => {
                  const selected = chat.issueId === row.id && !issueUnavailable;
                  return (
                    <button
                      type="button"
                      key={row.id}
                      className={selected ? "is-selected" : undefined}
                      disabled={unavailable || saving}
                      onClick={() => choose(row.id)}
                      aria-pressed={selected}
                    >
                      <span className="issue-option-icon" aria-hidden="true">
                        <HarnessIcon name="doc" size={15} interactive={false} />
                      </span>
                      <span data-i18n-skip="">
                        <strong>{row.name}</strong>
                        <small>{row.id}</small>
                      </span>
                      {selected ? (
                        <span className="issue-option-badge">
                          <HarnessIcon name="check" size={12} interactive={false} />
                          {chatT("已关联", "Đã liên kết", "Linked")}
                        </span>
                      ) : null}
                    </button>
                  );
                })}
              </div>
            ) : null}
            {loading ? (
              <p className="issue-selector-status" role="status">
                <HarnessIcon name="arc-spinner" size={14} motion="busy" interactive={false} aria-hidden="true" />
                <span>{chatT("正在查找…", "Đang tìm kiếm…", "Searching…")}</span>
              </p>
            ) : null}
            {!loading && !rows.length && !error ? (
              <p className="issue-selector-empty">{chatT("没有匹配的需求；可先在聊天中创建或导入。", "Không có nhu cầu phù hợp; hãy tạo hoặc nhập nhu cầu trong chat trước.", "No matching issues; create or import one in chat first.")}</p>
            ) : null}
            {error ? <p className="chat-error issue-selector-error" role="alert">{error}</p> : null}
            {next ? (
              <button
                type="button"
                className="quiet-button issue-load-more"
                disabled={loading || unavailable || saving}
                onClick={more}
              >
                {chatT("加载更多", "Tải thêm", "Load more")}
              </button>
            ) : null}
          </div>
        </Dialog>
      ) : null}
    </>
  );
}
