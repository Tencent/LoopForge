import { useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import type { Host } from "./client";

type Kind = "preference" | "convention" | "decision";
type Memory = {
  id: string;
  projectId: string;
  creatorId: number;
  updatedBy: number;
  updatedAt: string;
  kind: Kind;
  source: "manual" | "assistant";
  sessionId?: string;
  sourceLabel?: string;
  content: string;
  confirmed: boolean;
  revision: number;
};
type Library = { items: Memory[]; canManage: boolean; contextLimit: number };
type Draft = { item?: Memory; content: string; kind: Kind };
type MemoryHost = Pick<Host, "request" | "t" | "active"> & {
  projects: { id: string; name: string }[];
  author: (id: number) => string;
  enabled: boolean;
};
const path = "/api/assistant/memories";

export function AssistantMemories({ host }: { host: MemoryHost }) {
  const { projects, active, t } = host;
  const [team, setTeam] = useState(false);
  const [project, setProject] = useState(
    projects.find((p) => p.id === active)?.id || projects[0]?.id || "",
  );
  const [editing, setEditing] = useState(false);
  return (
    <div
      className="lf-memory"
      data-editing={editing || undefined}
      data-i18n-data=""
    >
      <div className="lf-mem-bar">
        <div
          className="lf-mem-scopes"
          role="group"
          aria-label={t("可见范围", "Visibility")}
        >
          <button
            type="button"
            disabled={editing}
            aria-pressed={!team}
            onClick={() => setTeam(false)}
          >
            {t("仅自己", "Private")}
          </button>
          <button
            type="button"
            disabled={editing}
            aria-pressed={team}
            onClick={() => setTeam(true)}
          >
            {t("项目团队", "Project team")}
          </button>
        </div>
        {team && projects.length > 0 && (
          <select
            className="input"
            disabled={editing}
            aria-label={t("选择项目", "Choose project")}
            value={project}
            onChange={(e) => setProject(e.currentTarget.value)}
          >
            {projects.map((p) => (
              <option key={p.id} value={p.id}>
                {p.name}
              </option>
            ))}
          </select>
        )}
      </div>
      {team && !project ? (
        <p className="lf-mem-hint">
          {t(
            "加入项目后，就能在这里查看团队的约定和决策。",
            "Join a project to view team conventions and decisions.",
          )}
        </p>
      ) : (
        <Entries
          key={team ? "project-" + project : "private"}
          host={host}
          projectId={team ? project : ""}
          setEditing={setEditing}
        />
      )}
    </div>
  );
}

function Entries({
  host,
  projectId,
  setEditing,
}: {
  host: MemoryHost;
  projectId: string;
  setEditing: (busy: boolean) => void;
}) {
  const { t, request, enabled, projects } = host;
  const [library, setLibrary] = useState<Library>();
  const [version, setVersion] = useState(0);
  const [draft, setDraft] = useState<Draft>();
  const [deleting, setDeleting] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const query = "?projectId=" + encodeURIComponent(projectId);
  const kinds = {
    preference: t("偏好", "Preference"),
    convention: t("约定", "Convention"),
    decision: t("决策", "Decision"),
  };
  const teamName = projects.find((p) => p.id === projectId)?.name;
  const refresh = () => {
    setLibrary(undefined);
    setError("");
    setVersion((v) => v + 1);
  };
  useEffect(() => {
    const controller = new AbortController();
    request(path + query, { silent: true, signal: controller.signal })
      .then((value) => {
        if (controller.signal.aborted) return;
        const lib = value as Library;
        if (!Array.isArray(lib?.items))
          throw Error(t("暂时无法读取记忆", "Cannot load memory."));
        setLibrary(lib);
      })
      .catch((err) => {
        if (!controller.signal.aborted)
          setError(err.message || t("读取失败", "Could not load entries."));
      });
    return () => controller.abort();
  }, [query, request, version, t]);
  const locked = !!draft || !!deleting || busy;
  useEffect(() => {
    setEditing(locked);
  }, [locked, setEditing]);
  function reset() {
    setDraft(undefined);
    setDeleting(undefined);
    setError("");
    setNotice("");
  }
  async function write(
    item: Memory | undefined,
    mode: "confirm" | "pause" | "delete",
    edit?: Draft,
  ) {
    if (busy) return;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const url = path + (item ? "/" + encodeURIComponent(item.id) : "");
      if (mode === "delete" && item) {
        await request(url + query + "&revision=" + item.revision, {
          method: "DELETE",
          silent: true,
        });
      } else {
        await request(url, {
          method: item ? "PUT" : "POST",
          silent: true,
          body: JSON.stringify({
            projectId,
            kind: edit?.kind ?? item?.kind,
            content: edit?.content.trim() ?? item?.content,
            confirmed: mode === "confirm",
            revision: item?.revision ?? 0,
          }),
        });
      }
      reset();
      setNotice(
        mode === "delete"
          ? t("记忆已删除", "Entry removed.")
          : mode === "pause"
            ? t(
                "已暂停，后续对话将不再引用。",
                "Paused for future conversations.",
              )
            : projectId
              ? t("已发布到当前项目", "Published to this project.")
              : enabled
                ? t(
                    "已确认，后续个人对话可用。",
                    "Confirmed for future private chats.",
                  )
                : t(
                    "已保存。打开个人记忆并保存设置后生效。",
                    "Saved. Enable personal memory and save settings to use it.",
                  ),
      );
      refresh();
    } catch (err) {
      setError(
        err instanceof Error
          ? err.message
          : t("保存失败，请重试", "Could not save. Try again."),
      );
    } finally {
      setBusy(false);
    }
  }
  const limit = library?.contextLimit || 8;
  const items = library?.items || [];
  const active = new Set(items.filter((m) => m.confirmed).slice(0, limit));
  const canManage = library?.canManage === true;
  const list = items
    .filter((m) => !m.confirmed)
    .concat(items.filter((m) => m.confirmed));
  const dateFormatter = new Intl.DateTimeFormat(t("zh-CN", "en"), {
    month: "short",
    day: "numeric",
    year: "numeric",
  });
  return (
    <>
      <div className="lf-mem-bar">
        <p className="lf-mem-hint">
          {projectId
            ? t(
                "项目成员可查看并在项目对话中使用，负责人和维护者可管理。",
                "Members can use these in project chats. Owners and maintainers manage entries.",
              )
            : enabled
              ? t(
                  "只有你能查看，AI 建议须经你确认才会用于个人对话。",
                  "Only you can see these. Confirm suggestions to use them in private chats.",
                )
              : t(
                  "个人记忆已关闭。仍可管理条目，启用并保存设置后才会用于个人对话。",
                  "Personal memory is off. Enable it and save settings to use these entries in private chats.",
                )}
        </p>
        {canManage && !locked && (
          <button
            type="button"
            className="lf-mem-add"
            onClick={() => {
              reset();
              setDraft({
                kind: projectId ? "convention" : "preference",
                content: "",
              });
            }}
          >
            {t("＋ 添加记忆", "+ Add entry")}
          </button>
        )}
      </div>
      {draft && (
        <div
          className="lf-mem-editor"
          onKeyDown={(e) => {
            if (e.key === "Escape" && !busy) {
              e.preventDefault();
              e.stopPropagation();
              reset();
            }
          }}
        >
          <div className="lf-mem-bar">
            <label>
              {t("分类", "Type")}{" "}
              <select
                className="input"
                disabled={busy}
                value={draft.kind}
                onChange={(e) =>
                  setDraft({ ...draft, kind: e.currentTarget.value as Kind })
                }
              >
                {Object.entries(kinds).map(([key, value]) => (
                  <option key={key} value={key}>
                    {value}
                  </option>
                ))}
              </select>
            </label>
            <span className="lf-mem-shared">
              {projectId
                ? t("可见范围 · ", "Visible to ") + teamName
                : t("仅自己可见", "Only you")}
            </span>
          </div>
          <textarea
            autoFocus
            className="input"
            rows={3}
            maxLength={500}
            disabled={busy}
            aria-label={t("记忆内容", "Entry text")}
            value={draft.content}
            onChange={(e) =>
              setDraft({ ...draft, content: e.currentTarget.value })
            }
            placeholder={
              projectId
                ? t(
                    "例如，结算金额统一用分存储。",
                    "For example, store all amounts in cents.",
                  )
                : t(
                    "例如，总结时先给结论，再列出待办事项。",
                    "For example, start with the conclusion, then list action items.",
                  )
            }
          />
          <div className="lf-mem-bar">
            <span className="lf-mem-hint">
              {draft.content.length} / 500 ·{" "}
              {t(
                "请勿填写密码、令牌等敏感信息",
                "Leave out passwords and tokens.",
              )}
            </span>
            <span className="lf-mem-actions">
              <button type="button" disabled={busy} onClick={reset}>
                {t("取消", "Cancel")}
              </button>
              <button
                type="button"
                className="button primary"
                disabled={!draft.content.trim() || busy}
                onClick={() => void write(draft.item, "confirm", draft)}
              >
                {busy
                  ? t("保存中…", "Saving…")
                  : projectId
                    ? t("确认并发布到项目", "Publish to project")
                    : t("确认保存", "Confirm and save")}
              </button>
            </span>
          </div>
        </div>
      )}
      {error && (
        <div role="alert" className="lf-mem-bar lf-mem-error">
          {error}
          <button
            type="button"
            disabled={busy}
            onClick={() => {
              reset();
              refresh();
            }}
          >
            {t("重新加载", "Reload")}
          </button>
        </div>
      )}
      {notice && (
        <div className="lf-mem-hint" role="status">
          {notice}
        </div>
      )}
      {!library && !error && (
        <p className="lf-mem-hint" role="status">
          {t("正在读取记忆…", "Loading entries…")}
        </p>
      )}
      {library && !list.length && !draft && (
        <div className="lf-mem-empty">
          {projectId
            ? canManage
              ? t(
                  "添加项目约定或决策，新对话就能沿用。",
                  "Add conventions or decisions for future project chats.",
                )
              : t("团队尚未发布记忆", "This team has no published entries.")
            : t(
                "可以添加常用偏好，也可以在个人对话里说「记住，周报先写风险」。",
                "Add preferences here or ask in a private chat, “Remember to open my weekly report with risks.”",
              )}
        </div>
      )}
      {list.length > 0 && (
        <ul>
          {list.map((item) => (
            <li key={item.id}>
              <div className="lf-mem-meta">
                <strong>{kinds[item.kind]}</strong>
                {!item.confirmed ? (
                  <b>
                    {item.source === "assistant" && item.revision === 1
                      ? t("待确认", "Pending review")
                      : t("已暂停", "Paused")}
                  </b>
                ) : (
                  !active.has(item) && (
                    <span>{t("暂未引用", "Outside context")}</span>
                  )
                )}
                {item.source === "assistant" ? (
                  <span>
                    {t("AI 建议", "AI suggestion")}{" "}
                    {item.sessionId && (
                      <a
                        href={
                          "#/collaboration/" +
                          encodeURIComponent(item.sessionId)
                        }
                        target="_blank"
                        rel="noopener noreferrer"
                      >
                        {item.sourceLabel || t("查看来源", "View source")} ↗
                      </a>
                    )}
                  </span>
                ) : (
                  <span>
                    {projectId
                      ? host.author(item.creatorId)
                      : t("手动添加", "Manual")}
                  </span>
                )}
                <time dateTime={item.updatedAt}>
                  {dateFormatter.format(new Date(item.updatedAt))}
                </time>
              </div>
              <p>{item.content}</p>
              {deleting === item.id ? (
                <div className="lf-mem-actions">
                  <span>
                    {projectId
                      ? t(
                          "将从整个项目删除，确认吗？",
                          "Delete for everyone in this project?",
                        )
                      : t("删除后无法恢复，确认吗？", "Delete permanently?")}
                  </span>
                  <button type="button" disabled={busy} onClick={reset}>
                    {t("取消", "Cancel")}
                  </button>
                  <button
                    type="button"
                    className="lf-mem-danger"
                    disabled={busy}
                    onClick={() => void write(item, "delete")}
                  >
                    {t("确认删除", "Confirm deletion")}
                  </button>
                </div>
              ) : (
                canManage &&
                !locked && (
                  <div className="lf-mem-actions">
                    {!item.confirmed && (
                      <button
                        type="button"
                        className="lf-mem-add"
                        onClick={() => void write(item, "confirm")}
                      >
                        {projectId
                          ? t("重新发布", "Publish again")
                          : t("确认使用", "Confirm")}
                      </button>
                    )}
                    <button
                      type="button"
                      onClick={() => {
                        reset();
                        setDraft({
                          item,
                          kind: item.kind,
                          content: item.content,
                        });
                      }}
                    >
                      {t("编辑", "Edit")}
                    </button>
                    {item.confirmed && (
                      <button
                        type="button"
                        onClick={() => void write(item, "pause")}
                      >
                        {projectId
                          ? t("暂停共享", "Unpublish")
                          : t("暂停", "Pause")}
                      </button>
                    )}
                    <button
                      type="button"
                      onClick={() => {
                        reset();
                        setDeleting(item.id);
                      }}
                    >
                      {t("删除", "Delete")}
                    </button>
                  </div>
                )
              )}
            </li>
          ))}
        </ul>
      )}
      {list.length > 0 && (
        <p className="lf-mem-hint">
          {t(
            "每次对话引用最近更新的已确认条目，最多 ",
            "Each turn uses up to ",
          )}
          {limit}
          {t(
            " 条。编辑和删除不会改写历史消息。",
            " recently confirmed entries. Changes do not rewrite past messages.",
          )}
        </p>
      )}
    </>
  );
}

export function mountMemories(container: HTMLElement, host: MemoryHost) {
  const root = createRoot(container);
  root.render(<AssistantMemories host={host} />);
  return () => root.unmount();
}
