import { client, httpsLink, useResource } from "./client";
import type { Host, Action, Project, Activity } from "./client";
import { Icon, LoadState, Landscape } from "./kit";
import type { SymbolName } from "./kit";

function Progress({
  data,
  status,
}: {
  data: Activity;
  status: Host["status"];
}) {
  const order = [
    "done",
    "closed",
    "completed",
    "in_review",
    "in_progress",
    "blocked",
    "todo",
    "backlog",
    "cancelled",
  ];
  const groups = [...new Set([...order, ...Object.keys(data.counts)])]
    .filter((key) => data.counts[key] > 0)
    .map((key) => [key, status(key), data.counts[key]] as const);
  if (!groups.length) return null;
  return (
    <div className="ws-progress">
      <div className="ws-track" aria-hidden="true">
        {groups.map(([name, , count]) => (
          <i key={name} data-tone={name} style={{ flex: count }} />
        ))}
      </div>
      <div className="ws-legend">
        {groups.map(([name, label, count]) =>
          count > 0 ? (
            <span key={name}>
              <i data-tone={name} />
              {label} <b>{count}</b>
            </span>
          ) : null,
        )}
      </div>
    </div>
  );
}

function Extensions({ host, id }: { host: Host; id: string }) {
  const { go, t, admin } = host;
  const { data, error, reload } = useResource(id, (s) =>
    client(host.request).plugins(s, id),
  );
  if (!data)
    return error ? <LoadState t={t} error={error} retry={reload} /> : null;
  if (!admin && !data.length) return null;
  return (
    <section className="ws-box">
      <header>
        <h2>{t("项目插件", "Project plugins")}</h2>
        {admin && (
          <button onClick={() => go("plugins")}>
            {t("管理", "Manage")} <Icon name="right" />
          </button>
        )}
      </header>
      {data.length === 0 ? (
        <p className="ws-hint">
          {t(
            "接入团队已有的工具，授权后项目成员可以直接使用。",
            "Connect tools for members of this project.",
          )}
        </p>
      ) : (
        data.map((p) => {
          const link = httpsLink(p.ui);
          return (
            <div className="ws-extension" key={p.id}>
              {link && (
                <a href={link.href} target="_blank" rel="noopener noreferrer">
                  <span>
                    {p.name}
                    <small>{link.host}</small>
                  </span>
                  <Icon name="out" />
                </a>
              )}
              {p.mcpServerId && (
                <button onClick={() => go("mcp")}>
                  {link ? "MCP" : p.name} · {p.mcpServerId}
                  <Icon name="right" />
                </button>
              )}
            </div>
          );
        })
      )}
    </section>
  );
}

function Tools({ host, project }: { host: Host; project: Project }) {
  const { t, go } = host;
  const tools: [SymbolName, Action, string, string][] = [
    [
      "chat",
      "squad",
      t("小队群聊", "Squad chat"),
      t("与成员和多个 AI 分工、交接和验收", "Work with people and AI on one issue"),
    ],
    [
      "branch",
      "repos",
      t("代码仓库", "Repositories"),
      project.repositories
        ? t(
            "已连接 " + project.repositories + " 个仓库",
            project.repositories + " connected",
          )
        : t("按需连接，写需求时再选仓库", "Connect now and choose per issue"),
    ],
    [
      "people",
      "members",
      t("项目成员", "Members"),
      project.people
        ? t(project.people + " 人参与", project.people + " members")
        : t("查看项目访问权限", "Check project access"),
    ],
    [
      "flow",
      "sops",
      t("交付流程", "Workflows"),
      t("选择模板，安排执行和评审", "Plan execution and review"),
    ],
    [
      "timer",
      "aiSchedules",
      t("定时任务", "Schedules"),
      t("自动执行周期性工作", "Run recurring work"),
    ],
    [
      "docs",
      "runs",
      t("运行记录", "Run history"),
      t("查看执行过程和产物", "Inspect steps and artifacts"),
    ],
  ];
  return (
    <section className="ws-box">
      <header>
        <h2>{t("协作工具", "Project tools")}</h2>
      </header>
      {tools.map(([icon, key, title, hint]) => (
        <button key={key} className="ws-tool" onClick={() => go(key)}>
          <i>
            <Icon name={icon} />
          </i>
          <span>
            {title}
            <small>{hint}</small>
          </span>
          <Icon name="right" />
        </button>
      ))}
    </section>
  );
}

export function Overview({ host }: { host: Host }) {
  const { t, go, active, projects } = host;
  const project = projects.find((p) => p.id === active);
  const { data, error, reload } = useResource(project?.id || "", (s) =>
    client(host.request).activity(active, s),
  );
  const ready = data?.projectId === active ? data : undefined;
  const readOnly = ready && !ready.canWrite;
  return (
    <div className="ws-wrap" data-i18n-skip="">
      <header className="ws-title">
        <h1>{t("项目空间", "Project space")}</h1>
        <div>
          <button onClick={() => go("directory")}>
            <Icon name="folder" />
            {t("项目目录", "Browse projects")}
          </button>
          <button onClick={() => go("newProject")}>
            <Icon name="plus" />
            {t("新建项目", "New project")}
          </button>
        </div>
      </header>
      <section className="ws-banner">
        <Landscape />
        {project ? (
          <>
            <div className="ws-overline">
              {project.key}
              {readOnly && <span>{t("只读", "View only")}</span>}
            </div>
            <h2>{project.name}</h2>
            <p>
              {project.description ||
                t(
                  "在这里跟进需求、协调分工，查看每一次交付。",
                  "Track requirements, coordinate work and review deliveries.",
                )}
            </p>
            <div className="ws-actions">
              {ready?.canWrite && (
                <button className="ws-primary" onClick={() => go("newIssue")}>
                  <Icon name="plus" />
                  {t("新建需求", "New requirement")}
                </button>
              )}
              <button onClick={() => go("issues")}>
                {t("全部需求", "All requirements")}
                <Icon name="arrow" />
              </button>
              {project.manager && (
                <button onClick={() => go("basic")}>
                  {t("项目设置", "Project settings")}
                </button>
              )}
            </div>
          </>
        ) : (
          <>
            <h2>{t("从一个项目开始", "Start a project")}</h2>
            <p>
              {t(
                "你可以先记录需求，等要改代码时再连接仓库。",
                "Record your first requirement now. Add a repository when you need to change code.",
              )}
            </p>
            <div className="ws-actions">
              <button className="ws-primary" onClick={() => go("newProject")}>
                {t("创建第一个项目", "Create your first project")}
              </button>
              <button onClick={() => go("directory")}>
                {t("加入已有项目", "Join a project")}
              </button>
            </div>
          </>
        )}
      </section>
      {project && (
        <div className="ws-grid">
          <div>
            <section className="ws-box">
              <header>
                <h2>
                  {t("需求进度", "Requirements")}
                  {ready && (
                    <span>
                      {Object.values(ready.counts).reduce((n, v) => n + v, 0)}
                    </span>
                  )}
                </h2>
                <button
                  aria-label={t("刷新进度", "Refresh progress")}
                  onClick={reload}
                >
                  <Icon name="refresh" />
                </button>
              </header>
              {!ready ? (
                <LoadState error={error} t={t} retry={reload} />
              ) : ready.recent.length ? (
                <>
                  <Progress data={ready} status={host.status} />
                  <h3>{t("最近更新", "Recently updated")}</h3>
                  {ready.recent.map((item) => (
                    <button
                      className="ws-row"
                      key={item.id}
                      onClick={() => go("issues", item.id)}
                    >
                      <span>#{item.number || "—"}</span>
                      <strong>{item.title}</strong>
                      <span>
                        <i data-tone={item.status} />
                        {host.status(item.status)}
                      </span>
                      <time dateTime={item.updatedAt || undefined}>
                        {item.updatedAt
                          ? new Date(item.updatedAt).toLocaleDateString(
                              undefined,
                              { month: "short", day: "numeric" },
                            )
                          : ""}
                      </time>
                    </button>
                  ))}
                </>
              ) : (
                <div className="ws-first">
                  <i>
                    <Icon name="docs" />
                  </i>
                  <h3>{t("还没有需求", "No requirements yet")}</h3>
                  <p>
                    {readOnly
                      ? t(
                          "成员提交需求后，你可以在这里跟进进度。",
                          "Requirements will appear here once added.",
                        )
                      : t(
                          "说说你想解决的问题，和 AI 一起制定方案。",
                          "Describe the problem and let AI help define a solution and acceptance criteria.",
                        )}
                  </p>
                  {!readOnly && (
                    <button onClick={() => go("chat")}>
                      <Icon name="chat" />
                      {t("和 AI 讨论想法", "Brainstorm with AI")}
                    </button>
                  )}
                </div>
              )}
            </section>
            <Extensions host={host} id={project.id} />
          </div>
          <Tools host={host} project={project} />
        </div>
      )}
    </div>
  );
}
