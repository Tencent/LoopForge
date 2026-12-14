import { useEffect, useState } from "react";
import type { Host } from "../workspace/client";
import type { Inventory } from "./Connections";

export function Resources({
  host,
  inventory,
}: {
  host: Host;
  inventory: Inventory;
}) {
  const { t, go } = host;
  const owner: Record<string, string> = {
    personal: t("个人机器", "Personal"),
    shared: t("项目共享", "Shared"),
    external: t("外部维护", "Externally managed"),
    managed: t("平台托管", "Managed"),
    platform: t("平台", "Platform"),
  };
  return (
    <>
      <section>
        <div className="lc-bar">
          <h2>{t("项目执行机器", "Execution targets")}</h2>
          <button className="button small ghost" onClick={() => go("runners")}>
            {t("添加执行机器", "Add runner")}
          </button>
        </div>
        <div className="lc-list">
          {inventory.resources.map((m) => (
            <article key={m.kind + ":" + m.id}>
              <div className="lc-row">
                <span className="lc-icon" aria-hidden>
                  <svg
                    width="21"
                    height="21"
                    viewBox="0 0 24 24"
                    fill="none"
                    stroke="currentColor"
                    strokeWidth="1.6"
                  >
                    <rect x="3" y="3" width="18" height="8" rx="2" />
                    <rect x="3" y="13" width="18" height="8" rx="2" />
                    <path d="M6 7h3m-3 10h3" />
                  </svg>
                </span>
                <div className="lc-label">
                  <h3>{m.name || m.id}</h3>
                  <p>
                    {[
                      m.kind === "opensandbox"
                        ? "OpenSandbox"
                        : m.kind === "cloud_pool"
                          ? t("云资源池", "Cloud pool")
                          : "",
                      owner[m.ownership],
                      ...m.drivers.map((d) =>
                        d === "docker"
                          ? "Docker"
                          : d === "native"
                            ? t("原生执行", "Native")
                            : d,
                      ),
                      m.conversation ? t("支持对话", "Chat") : "",
                      m.required ? t("强制使用资源池", "Pool required") : "",
                    ]
                      .filter(Boolean)
                      .join(" · ")}
                  </p>
                </div>
                <span className="lc-status" data-on={m.online}>
                  {m.online ? t("在线", "Online") : t("离线", "Offline")}
                </span>
              </div>
            </article>
          ))}
          {!inventory.resources.length && (
            <div className="lc-help">
              {t(
                "暂无可用执行机器，请联系项目负责人。",
                "Ask the project owner to connect a machine.",
              )}
            </div>
          )}
        </div>
        <p className="lc-foot">
          {t(
            "在线表示执行器已连接。Docker 镜像、模型与网络在任务启动时检查。",
            "Online indicates a connected runner. Images, models and network are checked at launch.",
          )}
        </p>
      </section>
      <section>
        <div className="lc-bar">
          <h2>{t("沙箱与隔离", "Sandbox isolation")}</h2>
          <button
            className="button ghost small"
            onClick={() => go("sandboxes")}
          >
            {t("沙箱设置", "Sandbox settings")}
          </button>
        </div>
        <div className="lc-list">
          <article className="lc-box">
            <h3>
              {t("接入已有 OpenSandbox", "Attach an existing OpenSandbox")}
            </h3>
            <p>
              {t(
                "外部沙箱由资源提供方维护。LoopForge 只接入执行器，不会续租或删除该沙箱。",
                "The provider manages this sandbox. LoopForge connects a runner without extending the lease or deleting the sandbox.",
              )}
            </p>
            {inventory.canAttach && inventory.attachmentConfigured ? (
              <Attach host={host} />
            ) : (
              <div className="lc-help">
                {t(
                  "请联系平台管理员绑定专用资源池，并登记已有沙箱的 ID 和授权标记。",
                  "Ask an administrator to assign a dedicated pool and register the sandbox ID and consent metadata.",
                )}
              </div>
            )}
          </article>
        </div>
      </section>
    </>
  );
}
type Attachment = {
  sandboxId: string;
  runnerId: string;
  serverUrl: string;
  pool: string;
  projectIds: string[];
  ticket?: string;
  ticketExpiresAt?: string;
  expiresAt?: string;
};
function Attach({ host }: { host: Host }) {
  const { active, t, request } = host;
  const [id, setId] = useState("");
  const [preview, setPreview] = useState<Attachment>();
  const [busy, setBusy] = useState(false);
  const [status, message] = useState("");
  const [controller] = useState(() => new AbortController());
  useEffect(() => () => controller.abort(), []);
  useEffect(() => {
    if (!preview?.ticket) return;
    const expires = Date.parse(preview.ticketExpiresAt || "");
    const expire = () => {
      setPreview(undefined);
      message(t("凭据已过期，请重新核对。", "Ticket expired. Check again."));
    };
    const timer = setTimeout(expire, Math.max(0, expires - Date.now()));
    function resumed() {
      if (Date.now() >= expires) expire();
    }
    document.addEventListener("visibilitychange", resumed);
    return () => {
      clearTimeout(timer);
      document.removeEventListener("visibilitychange", resumed);
    };
  }, [preview, t]);
  async function check(issueTicket: boolean) {
    if (!id.trim() || busy || (issueTicket && preview?.sandboxId !== id.trim()))
      return;
    setBusy(true);
    message("");
    try {
      const result = (await request("/api/runners/opensandbox/attachment", {
        silent: true,
        method: "POST",
        signal: AbortSignal.any([
          controller.signal,
          AbortSignal.timeout(30000),
        ]),
        body: JSON.stringify({
          sandboxId: id.trim(),
          projectId: active,
          issueTicket,
        }),
      })) as Attachment;
      if (
        !result.projectIds?.includes(active) ||
        result.sandboxId !== id.trim() ||
        (issueTicket &&
          (!result.ticket ||
            !(Date.parse(result.ticketExpiresAt || "") > Date.now())))
      )
        throw new Error(
          t(
            "授权信息已变化，请重新核对。",
            "Authorization changed. Check again.",
          ),
        );
      setPreview(result);
    } catch (e) {
      setPreview(undefined);
      message((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  function clear() {
    setPreview(undefined);
    message("");
  }
  return (
    <div className="lc-attach">
      <form
        onSubmit={(e) => {
          e.preventDefault();
          if (!preview) void check(false);
        }}
      >
        <input
          aria-label={t("沙箱 ID", "Sandbox ID")}
          disabled={busy}
          placeholder={t("已登记的沙箱 ID", "Approved sandbox ID")}
          value={id}
          onChange={(e) => {
            setId(e.target.value);
            clear();
          }}
        />
        <button
          className="button ghost"
          disabled={busy || !id.trim() || !!preview}
        >
          {t("检查沙箱", "Check sandbox")}
        </button>
      </form>
      {preview && (
        <div className="lc-help">
          <b>{preview.runnerId}</b>
          <p>
            {preview.pool} · {preview.serverUrl}
          </p>
          <p>
            {t("授权项目", "Authorized projects")} ·{" "}
            {preview.projectIds.join(", ")}
          </p>
          {preview.ticket ? (
            <>
              <p>
                {t(
                  "使用 AGENTFLOW_RUNNER_BOOTSTRAP_TOKEN 启动执行器。一次性凭据到期时间 ",
                  "Start the runner with AGENTFLOW_RUNNER_BOOTSTRAP_TOKEN. Single-use ticket expires ",
                )}
                {new Date(preview.ticketExpiresAt!).toLocaleTimeString()}
              </p>
              <button
                className="button primary"
                onClick={async () => {
                  try {
                    await navigator.clipboard.writeText(preview.ticket!);
                    message(t("凭据已复制", "Ticket copied"));
                  } catch {
                    message(
                      t("请允许浏览器使用剪贴板。", "Allow clipboard access."),
                    );
                  }
                }}
              >
                {t("复制接入凭据", "Copy ticket")}
              </button>
            </>
          ) : (
            <button
              disabled={busy}
              className="button primary"
              onClick={() => check(true)}
            >
              {t("签发一次性凭据", "Issue single-use ticket")}
            </button>
          )}
          <button disabled={busy} className="button ghost" onClick={clear}>
            {t("关闭", "Close")}
          </button>
        </div>
      )}
      <p role="status">{busy ? t("正在核对…", "Checking…") : status}</p>
    </div>
  );
}
