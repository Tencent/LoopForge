import { useState } from "react";
import { client, httpsLink, useResource } from "./client";
import type { Manifest, Host, Plugin } from "./client";
import { Icon, LoadState } from "./kit";

export function parseManifest(source: string, t: Host["t"]): Manifest {
  let p;
  try {
    p = JSON.parse(source);
  } catch {
    throw Error(t("请粘贴有效的 JSON 清单。", "Paste a valid JSON manifest."));
  }
  const text = (s: unknown) => (typeof s === "string" ? s.trim() : "");
  if (
    p?.api !== "loopforge/v1" ||
    !text(p.id) ||
    !text(p.name) ||
    !text(p.version)
  )
    throw Error(
      t(
        "请检查 api、id、name 和 version。",
        "Check api, id, name and version.",
      ),
    );
  const allowed = [
    "api",
    "id",
    "version",
    "name",
    "description",
    "ui",
    "mcpServerId",
  ];
  if (Object.keys(p).some((key) => !allowed.includes(key)))
    throw Error(
      t(
        "清单只接受插件基本信息。请移除额外字段，在下方单独授权。",
        "Remove extra fields. Grant access separately below.",
      ),
    );
  const ui = text(p.ui),
    mcpServerId = text(p.mcpServerId);
  if ((!ui && !mcpServerId) || (ui && !httpsLink(ui)))
    throw Error(
      t(
        "请提供不含凭据、参数或片段的 HTTPS 地址或 MCP 服务标识。",
        "Provide an HTTPS URL without credentials, query or fragment, or an MCP server ID.",
      ),
    );
  // Import metadata only. An uploaded document cannot grant its own access.
  return {
    api: p.api,
    id: p.id.trim(),
    name: p.name.trim(),
    version: p.version.trim(),
    description: text(p.description),
    ui,
    mcpServerId,
  };
}
const example = JSON.stringify(
  {
    api: "loopforge/v1",
    id: "release-review",
    name: "Release review",
    version: "1.0.0",
    ui: "https://example.com/review",
  },
  null,
  2,
);

function Editor({
  host,
  current,
  done,
}: {
  host: Host;
  current?: Plugin;
  done: (saved: boolean) => void;
}) {
  const { projects, t } = host;
  const [raw, setRaw] = useState("");
  const [selected, setSelected] = useState(current?.projectIds || []);
  const [enabled, setEnabled] = useState(current?.enabled ?? true);
  const [busy, setBusy] = useState(false);
  const [error, report] = useState("");
  let manifest: Manifest | undefined = current,
    validation = "";
  if (!current && raw.trim())
    try {
      manifest = parseManifest(raw, t);
    } catch (e) {
      validation = String((e as Error).message);
    }
  const save = async () => {
    if (!manifest || busy) return;
    setBusy(true);
    report("");
    try {
      const grant = { enabled, projectIds: enabled ? selected : [] };
      const api = client(host.request);
      if (current) await api.grant(current, grant);
      else await api.install(manifest, grant);
      done(true);
    } catch (e) {
      report((e as Error).message);
    } finally {
      setBusy(false);
    }
  };
  return (
    <section className="ws-box ws-editor">
      <header>
        <h2>{current ? current.name : t("导入插件", "Import plugin")}</h2>
        <button disabled={busy} onClick={() => done(false)}>
          {t("取消", "Cancel")}
        </button>
      </header>
      <fieldset disabled={busy}>
        {!current && (
          <label>
            {t("粘贴 JSON 清单", "Paste JSON manifest")}
            <textarea
              value={raw}
              spellCheck={false}
              placeholder={example}
              onChange={(e) => setRaw(e.target.value)}
            />
          </label>
        )}
        {validation && <p role="alert">{validation}</p>}
        {manifest && (
          <p className="ws-summary">
            {manifest.name} · {manifest.version}
            <br />
            {manifest.ui} {manifest.mcpServerId}
          </p>
        )}
        <label>
          <input
            type="checkbox"
            checked={enabled}
            onChange={(e) => setEnabled(e.target.checked)}
          />
          {t("启用插件", "Enable plugin")}
        </label>
        {enabled ? (
          <>
            <p>
              {t(
                "仅对勾选的项目开放。授权新版本会替换该项目的旧版本。",
                "Only checked projects get access. A new version replaces the previous version for that project.",
              )}
            </p>
            <div className="ws-choices">
              {projects.map((p) => (
                <label key={p.id}>
                  <input
                    type="checkbox"
                    checked={selected.includes(p.id)}
                    onChange={(e) =>
                      setSelected(
                        e.target.checked
                          ? [...selected, p.id]
                          : selected.filter((x) => x !== p.id),
                      )
                    }
                  />
                  {p.key} · {p.name}
                </label>
              ))}
              {!projects.length &&
                t(
                  "创建项目后可以再授权。",
                  "Grant access after creating a project.",
                )}
            </div>
          </>
        ) : (
          <p>
            {t(
              "保存后，所有项目将失去此版本的访问权限。",
              "Saving removes this version from all projects.",
            )}
          </p>
        )}
        {error && <p role="alert">{error}</p>}
        <button
          className="ws-primary"
          disabled={!manifest || busy}
          onClick={save}
        >
          {busy ? t("正在保存…", "Saving…") : t("保存并应用", "Save and apply")}
        </button>
      </fieldset>
    </section>
  );
}
function Changes({ host, id }: { host: Host; id: string }) {
  const { t } = host;
  const { data, error, reload } = useResource(id, (s) =>
    client(host.request).history(id, s),
  );
  const labels: Record<string, string> = {
    grant: "更改授权",
    install: "导入",
    disable: "停用",
    enable: "启用",
    switch: "切换版本",
  };
  if (!data) return <LoadState error={error} retry={reload} t={t} />;
  return (
    <ol>
      {data.map((row, i) => (
        <li key={i}>
          <time>{new Date(row.updatedAt).toLocaleString()}</time> ·{" "}
          {t(labels[row.action] || row.action, row.action)} v{row.version} ·{" "}
          {t("操作者", "User")} #{row.actorId}
          <small>
            {row.projectIds
              ?.map((id) => host.projects.find((p) => p.id === id)?.name || id)
              .join(" · ") || t("未授权项目", "No projects")}
          </small>
        </li>
      ))}
    </ol>
  );
}
function History({ host, id }: { host: Host; id: string }) {
  const [open, toggle] = useState(false);
  return (
    <details onToggle={(event) => toggle(event.currentTarget.open)}>
      <summary>{host.t("授权历史", "Access history")}</summary>
      {open && <Changes host={host} id={id} />}
    </details>
  );
}
export function Plugins({ host }: { host: Host }) {
  const { t } = host;
  const { data, error, reload } = useResource(
    host.admin ? "plugins" : "",
    (s) => client(host.request).plugins(s),
  );
  const [edit, setEdit] = useState<Plugin | "new" | null>(null);
  const [saved, setSaved] = useState(false);
  if (!host.admin) return null;
  return (
    <div className="ws-wrap ws-plugins" data-i18n-skip="">
      <header className="ws-title">
        <h1>{t("插件管理", "Plugins")}</h1>
        {!edit && (
          <button
            className="ws-primary"
            onClick={() => {
              setSaved(false);
              setEdit("new");
            }}
          >
            <Icon name="plus" />
            {t("导入插件", "Import plugin")}
          </button>
        )}
      </header>
      <p>
        {t(
          "通过清单接入团队工具。外部页面会在新标签页打开，MCP 服务沿用原有权限。",
          "Add team tools using a manifest. Links open in a new tab. MCP permissions still apply.",
        )}
      </p>
      {saved && (
        <p role="status">{t("插件设置已保存。", "Plugin settings saved.")}</p>
      )}
      {edit ? (
        <Editor
          host={host}
          current={edit === "new" ? undefined : edit}
          done={(changed) => {
            setEdit(null);
            setSaved(changed);
            if (changed) reload();
          }}
        />
      ) : !data ? (
        <LoadState t={t} error={error} retry={reload} />
      ) : data.length ? (
        data.map((p) => (
          <section key={p.id + "@" + p.version} className="ws-box">
            <header>
              <h2>
                {p.name} <small>v{p.version}</small>
              </h2>
              <button
                onClick={() => {
                  setSaved(false);
                  setEdit(p);
                }}
              >
                {t("管理授权", "Manage access")}
                <Icon name="right" />
              </button>
            </header>
            <p>{p.description}</p>
            <p>
              {p.enabled
                ? t(
                    "已授权 " + (p.projectIds?.length || 0) + " 个项目",
                    (p.projectIds?.length || 0) + " projects",
                  )
                : t("已停用", "Disabled")}{" "}
              · {httpsLink(p.ui)?.host || p.mcpServerId}
            </p>
            <History host={host} id={p.id} />
          </section>
        ))
      ) : (
        <div className="ws-box ws-first">
          <i>
            <Icon name="plugin" />
          </i>
          <h3>{t("还没有插件", "No plugins yet")}</h3>
          <p>
            {t(
              "导入清单后，选择可以使用它的项目。",
              "Import a manifest and choose which projects can access it.",
            )}
          </p>
        </div>
      )}
    </div>
  );
}
