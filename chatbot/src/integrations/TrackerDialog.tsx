import { useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import type { Host } from "../workspace/client";

type Config = Pick<Host, "request" | "t"> & {
  provider: "jira" | "gitlab" | "github";
  projectId: string;
  issueId?: string;
  current: () => boolean;
  onSaved: (message: string) => void;
};
type Item = { key: string; revision: string; title: string; status: string };
type Page = { items: Item[]; next?: string };
type Receipt = {
  created: number;
  updated: number;
  unchanged: number;
  conflicts?: string[];
};
type Preview = {
  provider: string;
  key: string;
  revision: string;
  unchanged: boolean;
  changes?: Array<{ field: string; before: string; after: string }>;
};

export function openTracker(config: Config) {
  const dialog = document.createElement("dialog");
  dialog.className = "jira-import";
  dialog.setAttribute("aria-labelledby", "jira-import-title");
  dialog.setAttribute("data-i18n-skip", "");
  document.body.append(dialog);
  const root = createRoot(dialog);
  const close = () => dialog.close();
  dialog.addEventListener(
    "close",
    () => {
      root.unmount();
      dialog.remove();
    },
    { once: true },
  );
  root.render(
    <TrackerDialog
      {...config}
      close={close}
      lock={(busy) => {
        dialog.oncancel = busy ? (e) => e.preventDefault() : null;
      }}
    />,
  );
  dialog.showModal();
}

export function TrackerDialog({
  t,
  request,
  provider,
  projectId,
  issueId,
  current,
  onSaved,
  close,
  lock,
}: Config & { close: () => void; lock: (busy: boolean) => void }) {
  const target = { jira: "Jira", gitlab: "GitLab", github: "GitHub" }[provider];
  const [query, setQuery] = useState("");
  const [page, setPage] = useState<Page>({ items: [] });
  const [path, setPath] = useState([""]);
  const [key, setKey] = useState("");
  const [selected, choose] = useState<string[]>([]);
  const [preview, setPreview] = useState<Preview>();
  const [busy, setBusy] = useState<"read" | "write" | "">("read");
  const [error, setError] = useState("");
  const [feedback, setFeedback] = useState("");
  const [controller] = useState(() => new AbortController());
  async function post<T>(action: string, data: object): Promise<T> {
    const guard = () => {
      if (!current())
        throw new Error(
          t("项目已切换，请重新打开。", "Project changed. Reopen this dialog."),
        );
    };
    guard();
    const endpoint = issueId
      ? encodeURIComponent(issueId) + "/tracker-" + action
      : provider + "/" + action;
    const timeout = AbortSignal.timeout(35000);
    const result = await request("/api/issues/" + endpoint, {
      method: "POST",
      body: JSON.stringify({ projectId, ...data }),
      silent: true,
      signal: AbortSignal.any([controller.signal, timeout]),
    }).catch((e) => {
      if (timeout.aborted)
        throw new Error(
          t(
            "请求超时，请重新查询并核对结果。",
            "Timed out. Refresh and check the result.",
          ),
        );
      throw e;
    });
    guard();
    return result as T;
  }
  function reset() {
    choose([]);
    setPage({ items: [] });
    setPreview(undefined);
    setError("");
    setFeedback("");
  }
  async function read(history = [""], search = query.trim()) {
    reset();
    setBusy("read");
    setPath(history);
    setKey(search);
    setQuery(search);
    try {
      if (issueId) {
        const result = await post<Preview>("preview", {});
        if (result.provider !== provider || !result.revision)
          throw new Error(
            t(
              "工单来源已变化，请重新打开。",
              "Issue source changed. Reopen the issue.",
            ),
          );
        setPreview(result);
      } else {
        const result = await post<Page>("preview", {
          key: search,
          cursor: history.at(-1),
        });
        setPage({ ...result, items: result.items ?? [] });
        if (!result.items?.length)
          setFeedback(t("没有匹配的工单", "No matching issues"));
      }
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy("");
    }
  }
  useEffect(() => {
    void read();
    return () => controller.abort();
  }, []);
  async function save() {
    if (busy || (!preview && !selected.length)) return;
    lock(true);
    setBusy("write");
    setError("");
    try {
      if (issueId && preview && !preview.unchanged) {
        const result = await post<{ synced: boolean }>("push", {
          confirmed: true,
          revision: preview.revision,
        });
        if (!result.synced)
          throw new Error(
            t("结果待核实，请重新预览。", "Result unverified. Preview again."),
          );
        onSaved(t("已回写并核对 ", "Updated and verified ") + target);
      } else if (!issueId) {
        const result = await post<Receipt>("import", {
          selected: page.items
            .filter((item) => selected.includes(item.key))
            .map(({ key, revision }) => ({ key, revision })),
        });
        const message =
          t("新增 ", "Created ") +
          result.created +
          t(" · 更新 ", " · Updated ") +
          result.updated +
          t(" · 无变化 ", " · Unchanged ") +
          result.unchanged;
        onSaved(message);
        if (result.conflicts?.length) {
          reset();
          setPath([""]);
          setFeedback(
            message +
              t("。保留本地修改，已跳过 ", ". Skipped local edits for ") +
              result.conflicts.join(", "),
          );
          return;
        }
      }
      close();
    } catch (e) {
      reset();
      setError((e as Error).message);
    } finally {
      lock(false);
      setBusy("");
    }
  }
  return (
    <>
      <h2 id="jira-import-title">
        {issueId
          ? t("预览回写 ", "Preview update to ") + target
          : t("从 " + target + " 导入", "Import from " + target)}
      </h2>
      <p>
        {issueId
          ? t(
              "仅更新有差异的标题、描述。确认前请核对外部内容。",
              "Review changed titles and descriptions before updating.",
            )
          : t(
              "保留本地修改。导入后不会自动执行或回写。",
              "Keeps local edits. Import does not trigger runs or remote changes.",
            )}
      </p>
      {!issueId && (
        <form
          onSubmit={(e) => {
            e.preventDefault();
            if (!busy) void read();
          }}
        >
          <input
            aria-label={target + t(" 编号", " key")}
            value={query}
            maxLength={84}
            onChange={(e) => {
              setQuery(e.target.value);
              choose([]);
            }}
            disabled={!!busy}
            placeholder={t(
              "输入编号，留空查看最近更新",
              "Issue key or blank for recent updates",
            )}
          />
          <button className="button ghost" disabled={!!busy}>
            {t("查询", "Search")}
          </button>
        </form>
      )}
      <p className="jira-feedback" role="status">
        {busy === "read"
          ? t("正在读取…", "Loading…")
          : busy === "write"
            ? t("正在核对版本并保存…", "Verifying and saving…")
            : feedback}
      </p>
      {error && (
        <div role="alert" className="lc-error">
          {error}{" "}
          <button className="button ghost small" onClick={() => read()}>
            {t("重新预览", "Preview again")}
          </button>
        </div>
      )}
      {preview && (
        <section className="lc-review">
          <strong>{preview.key}</strong>
          {preview.unchanged
            ? t(" · 内容一致，无需回写", " · Already up to date")
            : preview.changes?.map((c) => (
                <div key={c.field}>
                  <h3>
                    {c.field === "title"
                      ? t("标题", "Title")
                      : t("描述", "Description")}
                  </h3>
                  <span>{t("外部当前值", "Current remote value")}</span>
                  <pre>{c.before || "—"}</pre>
                  <span>{t("将写入", "Proposed value")}</span>
                  <pre>{c.after || "—"}</pre>
                </div>
              ))}
        </section>
      )}
      {!issueId && (
        <div className="jira-rows" key={path.length}>
          {page.items.map((i) => (
            <label key={i.key}>
              <input
                type="checkbox"
                disabled={!!busy || query.trim() !== key}
                checked={selected.includes(i.key)}
                onChange={(e) =>
                  choose(
                    e.target.checked
                      ? [...selected, i.key]
                      : selected.filter((k) => k !== i.key),
                  )
                }
              />
              <b>{i.key}</b>
              <span>{i.title}</span>
              <small>{i.status}</small>
            </label>
          ))}
        </div>
      )}
      <footer>
        {path.length > 1 && (
          <button
            className="button ghost"
            disabled={!!busy || selected.length > 0}
            onClick={() => read(path.slice(0, -1), key)}
          >
            {t("上一页", "Back")}
          </button>
        )}
        {page.next && (
          <button
            className="button ghost"
            disabled={!!busy || selected.length > 0}
            onClick={() => read([...path, page.next!], key)}
          >
            {t("下一页", "Next")}
          </button>
        )}
        <button
          className="button ghost"
          disabled={busy === "write"}
          onClick={close}
        >
          {t("关闭", "Close")}
        </button>
        {(!issueId || (preview && !preview.unchanged)) && (
          <button
            className="button primary"
            onClick={save}
            disabled={!!busy || (!issueId && !selected.length)}
          >
            {issueId
              ? t("确认回写 ", "Update ") + target
              : t("导入", "Import") + " (" + selected.length + ")"}
          </button>
        )}
      </footer>
    </>
  );
}
