import { useEffect, useState } from "react";
import type { Host } from "../workspace/client";
import { Resources } from "./Resources";

type Service = {
  id: string;
  name: string;
  kind: "repository" | "tracker";
  configured: boolean;
  repositories?: number;
  capabilities: string[];
  writeEnabled?: boolean;
};
type Catalog = {
  projectId: string;
  canManage: boolean;
  canWrite: boolean;
  services: Service[];
};
type Machine = {
  kind: string;
  id: string;
  name: string;
  ownership: string;
  drivers: string[];
  required?: boolean;
  conversation: boolean;
  online: boolean;
};
export type Inventory = {
  projectId: string;
  canAttach: boolean;
  attachmentConfigured: boolean;
  resources: Machine[];
};
export function Connections({ host }: { host: Host }) {
  const { active, t, request } = host;
  const [view, show] = useState<"integrations" | "runners/resources">(
    "integrations",
  );
  const [data, setData] = useState<Catalog | Inventory>();
  const [error, setError] = useState("");
  const [revision, refresh] = useState(0);
  const project = host.projects.find((p) => p.id === active);
  const valid = !!project;
  useEffect(() => {
    if (!valid) return;
    const controller = new AbortController();
    request("/api/" + view + "?projectId=" + encodeURIComponent(active), {
      signal: controller.signal,
      silent: true,
      cache: "no-store",
    })
      .then((result) => {
        const output = result as Catalog | Inventory;
        if (
          output.projectId !== active ||
          !Array.isArray(
            view === "integrations"
              ? (output as Catalog).services
              : (output as Inventory).resources,
          )
        )
          throw new Error(
            t("数据已变化，请重新加载", "Data changed. Reload to retry."),
          );
        if (!controller.signal.aborted) setData(output);
      })
      .catch((e) => {
        if (!controller.signal.aborted) setError(e.message);
      });
    return () => controller.abort();
  }, [active, valid, request, view, revision, t]);
  function reload(next = view) {
    setData(undefined);
    setError("");
    show(next);
    refresh((n) => n + 1);
  }
  return (
    <div className="lc" data-i18n-skip="">
      <header>
        <div>
          <h1>{t("连接与资源", "Connections & resources")}</h1>
          <p>
            {project
              ? t(
                  "查看「" +
                    project.name +
                    "」的需求来源、代码仓库和执行机器。",
                  "Connect tools and manage execution for " +
                    project.name +
                    ".",
                )
              : t(
                  "选择一个项目，查看它能使用的连接和执行资源。",
                  "Select a project to see available tools and machines.",
                )}
          </p>
        </div>
        {valid ? (
          <button
            className="button ghost"
            onClick={() => reload()}
            disabled={!data && !error}
          >
            {t("刷新", "Refresh")}
          </button>
        ) : (
          <button
            className="button primary"
            onClick={() => host.go("directory")}
          >
            {t("选择项目", "Choose project")}
          </button>
        )}
      </header>
      {valid && (
        <>
          <nav aria-label={t("连接类型", "Connection type")}>
            {(["integrations", "runners/resources"] as const).map((v) => (
              <button
                key={v}
                aria-pressed={v === view}
                onClick={() => {
                  if (view !== v) reload(v);
                }}
              >
                {v === "integrations"
                  ? t("外部系统", "External tools")
                  : t("执行资源", "Execution resources")}
              </button>
            ))}
          </nav>
          {error ? (
            <div role="alert" className="lc-error">
              {error}{" "}
              <button className="button ghost" onClick={() => reload()}>
                {t("重试", "Retry")}
              </button>
            </div>
          ) : !data ? (
            <p role="status">
              {t("正在读取项目配置…", "Loading project configuration…")}
            </p>
          ) : "services" in data ? (
            <Services catalog={data} host={host} />
          ) : (
            <Resources host={host} inventory={data} />
          )}
        </>
      )}
    </div>
  );
}
function Services({ catalog, host }: { catalog: Catalog; host: Host }) {
  const { t } = host;
  return (
    <>
      {(["tracker", "repository"] as const).map((kind) => (
        <section key={kind}>
          <h2>
            {kind === "tracker"
              ? t("需求与工单", "Issue trackers")
              : t("代码与合并请求", "Code & merge requests")}
          </h2>
          <div className="lc-list">
            {catalog.services
              .filter((s) => s.kind === kind)
              .map((s) => (
                <Connection
                  key={s.id}
                  service={s}
                  host={host}
                  catalog={catalog}
                />
              ))}
          </div>
        </section>
      ))}
      <p className="lc-foot">
        {t(
          "这里显示项目绑定信息。导入或同步时会检查连接与授权。",
          "Bindings are shown here. Access is checked when you import or sync.",
        )}
      </p>
    </>
  );
}
function Connection({
  service: s,
  host,
  catalog,
}: {
  service: Service;
  host: Host;
  catalog: Catalog;
}) {
  const { go, t } = host;
  const [open, toggle] = useState(false);
  const tracker = s.id === "jira" || s.id === "gitlab";
  const repo = s.kind === "repository";
  const badges: Record<string, string> = {
    git: t("代码仓库", "Repositories"),
    merge: t("合并请求", "Merge requests"),
    import: t("导入需求", "Import issues"),
    schedule: t("定时同步", "Scheduled sync"),
    comment: t("澄清评论", "Clarification comments"),
    fields: s.writeEnabled
      ? t("确认后回写", "Confirm to update")
      : t("回写未启用", "Updates disabled"),
  };
  const initials: Record<string, string> = {
    jira: "J",
    gitlab: "GL",
    github: "GH",
    tapd: "T",
    gongfeng: "工",
    git: "Git",
  };
  const importer = repo
    ? "trackerSync"
    : s.id === "jira" || s.id === "gitlab" || s.id === "tapd"
      ? s.id
      : undefined;
  const canUse =
    importer &&
    s.configured &&
    catalog.canWrite &&
    (!repo || (host.admin && s.capabilities.includes("schedule")));
  return (
    <article data-connector={s.id}>
      <div className="lc-row">
        <span aria-hidden className={"lc-icon lc-" + s.id}>
          {initials[s.id] || s.name[0]}
        </span>
        <div className="lc-label">
          <h3>{s.id === "git" ? t("通用 Git", "Generic Git") : s.name}</h3>
          <p>
            {s.id === "git"
              ? t("通过 SSH 或 HTTPS 访问代码", "Access code over SSH or HTTPS")
              : s.capabilities.map((c) => badges[c] || c).join(" · ")}
          </p>
        </div>
        <span className="lc-status" data-on={s.configured}>
          {s.configured
            ? repo
              ? t(s.repositories + " 个仓库", s.repositories + " repositories")
              : t("已配置", "Configured")
            : t("未绑定", "Not linked")}
        </span>
        <div className="lc-actions">
          {canUse && (
            <button
              className="button small ghost"
              onClick={() => importer && go(importer)}
            >
              {repo
                ? t("全局同步设置", "Global sync settings")
                : t("导入", "Import")}
            </button>
          )}
          {catalog.canManage && !tracker ? (
            <button
              className="button small ghost"
              onClick={() => go(repo ? "repos" : "basic")}
            >
              {s.configured ? t("管理", "Manage") : t("去绑定", "Connect")}
            </button>
          ) : (
            <button
              className="button small ghost"
              aria-expanded={open}
              onClick={() => toggle(!open)}
            >
              {open ? t("收起", "Hide") : t("接入说明", "Setup")}
            </button>
          )}
        </div>
      </div>
      {open && (
        <div className="lc-help">
          {tracker ? (
            <>
              <b>{t("由平台管理员配置", "Platform administrator setup")}</b>
              <p>
                {t("在服务器的连接文件中添加项目 ID ", "Add project ID ")}
                <code>{catalog.projectId}</code>
                {t(
                  "，关联外部项目和专用凭据。",
                  " to the connection file with the remote project and its credential.",
                )}
              </p>
              <code>
                {s.id === "jira"
                  ? "AGENTFLOW_JIRA_CONNECTIONS_FILE"
                  : "AGENTFLOW_GITLAB_CONNECTIONS_FILE"}
              </code>
              <p>
                {t(
                  "默认只导入。管理员允许 writeBack 后，编辑者可以在需求详情中预览并确认回写标题和描述。",
                  "Import only by default. If writeBack is enabled, editors can review and confirm title and description changes in issue details.",
                )}
              </p>
              {s.id === "gitlab" && (
                <p>
                  {t(
                    "Git 仓库与合并请求单独配置，不会随工单授权。",
                    "Repository and merge request access are configured separately.",
                  )}
                </p>
              )}
            </>
          ) : (
            t(
              "请联系项目负责人绑定服务。",
              "Ask the project owner to configure this connection.",
            )
          )}
        </div>
      )}
    </article>
  );
}
