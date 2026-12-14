import { useEffect, useImperativeHandle, useRef, useState, type Ref } from "react";
import { useHost, type GitHost, type Group, type Provider } from "./host";
import { Icon, Logo, Selector } from "./Controls";
import { DefaultsSection, useCatalog } from "./Defaults";
import { Editor } from "./Editor";

function Subline({ provider: p }: { provider: Provider }) {
  const { t, translate, verification, enterprise } = useHost();
  const dot = <i className="credential-dot" />;
  if (p.key === "gitToken") {
    const result = verification?.result;
    return (
      <>
        <span>https://github.com</span>
        {dot}
        {verification?.busy ? (
          <span className="is-info">{translate("正在校验…")}</span>
        ) : !result ? (
          <span>{translate(p.use)}</span>
        ) : result.error ? (
          <span className="is-err">{result.error}</span>
        ) : !result.valid ? (
          <span className="is-err">
            {t(
              "缺少权限 " + result.missing?.join("、"),
              "Missing scopes: " + result.missing?.join(", "),
            )}
          </span>
        ) : (
          <>
            <span className="is-ok">{translate("令牌有效")}</span>
            {!!result.scopes?.length && (
              <>
                {dot}
                <span className="credential-mono">{result.scopes.join(" · ")}</span>
              </>
            )}
          </>
        )}
      </>
    );
  }
  const { extra, baseUrl, protocol } = p.initial;
  if (p.environments) {
    const url = <span title={baseUrl}>{baseUrl}</span>;
    if (enterprise(p.rawSite || ""))
      return (
        <>
          <span>{p.site}</span>
          {dot}
          {baseUrl ? (
            url
          ) : (
            <span className="is-err">{t("缺少企业服务地址", "Missing enterprise service URL")}</span>
          )}
        </>
      );
    if (baseUrl) return url;
    return (
      <>
        <span>{translate("网络环境")}</span>
        {p.site ? (
          <span>{p.site}</span>
        ) : (
          <span className="is-err">
            {t(
              "「" + p.rawSite + "」无法识别，按国际站连接",
              "Unrecognized site “" + p.rawSite + "”. Using the international site.",
            )}
          </span>
        )}
      </>
    );
  }
  if (!p.hasURL) return <span>{translate(p.use)}</span>;
  const protocolLabel = p.protocols?.find((item) => item.id === protocol)?.name;
  return (
    <span>
      {[
        p.authLabel,
        extra || translate("官方服务"),
        protocolLabel,
        p.count ? t(p.count + " 个自定义模型", p.count + " custom models") : "",
      ]
        .filter(Boolean)
        .join(" · ")}
    </span>
  );
}

function Badge({ status }: { status: Provider["status"] }) {
  const { translate } = useHost();
  const tone = { saved: "neutral", ok: "success", busy: "info", err: "error" }[status];
  const label = { saved: "已保存", ok: "已配置", busy: "校验中", err: "有错误" }[status];
  return (
    <span
      className="hui-badge credential-status"
      data-size="sm"
      data-tone={tone}
      data-status={status}
      role="status"
    >
      {status === "ok" ? (
        <span className="hui-lamp" aria-hidden="true">
          <i />
        </span>
      ) : (
        <Icon
          size={12}
          name={status === "saved" ? "key" : status === "busy" ? "arc-spinner" : "alert"}
        />
      )}
      <span className="hui-badge-label">{translate(label)}</span>
    </span>
  );
}

function Row({
  provider: p,
  active,
  missing,
  open,
  toggle,
}: {
  provider: Provider;
  active: boolean;
  missing: boolean;
  open: boolean;
  toggle: () => void;
}) {
  const { translate, verify } = useHost();
  const main = useRef<HTMLDivElement>(null);
  return (
    <div
      className={"credential-row is-configured" + (open ? " is-open" : "")}
      data-credential-row={p.key}
    >
      <div
        ref={main}
        className="credential-row-main credential-ink"
        role="button"
        tabIndex={0}
        aria-expanded={open}
        onClick={toggle}
        onKeyDown={(e) => {
          if (e.target === e.currentTarget && ["Enter", " "].includes(e.key)) {
            e.preventDefault();
            toggle();
          }
        }}
      >
        <Logo brand={p} />
        <div className="credential-row-who">
          <b>
            {p.name}
            {active && <span className="credential-default-badge">{translate("默认")}</span>}
          </b>
          <small>
            <Subline provider={p} />
          </small>
          {missing && (
            <small className="credential-runtime-status">{translate("平台服务器未安装 CLI")}</small>
          )}
        </div>
        <div className="credential-row-end">
          <Badge status={p.status} />
          {p.key === "gitToken" && (
            <span className="credential-tip" data-tip={translate("重新校验")}>
              <button
                type="button"
                className="credential-btn ghost icon credential-ink git-token-verify"
                data-credential-act="verify"
                aria-label={translate("重新校验")}
                disabled={p.status === "busy"}
                onClick={(e) => {
                  e.stopPropagation();
                  verify();
                }}
              >
                <Icon name="refresh" size={15} />
              </button>
            </span>
          )}
          <span className="credential-row-action" aria-hidden="true">
            <span data-credential-fold-label="">{translate(open ? "收起" : "编辑")}</span>
            <span className="credential-chevron">
              <Icon name="chevron-down" />
            </span>
          </span>
        </div>
      </div>
      <div className="credential-editor" inert={!open}>
        <div>
          <div className="credential-editor-inner">
            <Editor
              provider={p}
              open={open}
              close={() => {
                toggle();
                main.current?.focus({ preventScroll: true });
              }}
            />
          </div>
        </div>
      </div>
    </div>
  );
}
type Entry = GitHost & { kind: "ssh" | "http" };
function useGitHosts(revision: number) {
  const { request, userId, configuredSSH, current } = useHost();
  const [rows, setRows] = useState<Entry[]>([]);
  const [error, setError] = useState(false);
  const [retry, setRetry] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    const load = async (kind: Entry["kind"]): Promise<Entry[]> => {
      const path =
        "/api/users/" + userId + (kind === "http" ? "/git-http-credentials" : "/git-ssh-keys");
      const values = await request<GitHost[]>(path, { silent: true, signal: controller.signal });
      if (!Array.isArray(values) || values.some((value) => typeof value?.host !== "string"))
        throw new Error();
      return values.map((value) => ({ ...value, kind }));
    };
    setError(false);
    void Promise.allSettled([load("http"), configuredSSH ? load("ssh") : Promise.resolve([])]).then(
      (results) => {
        if (controller.signal.aborted || !current()) return;
        setError(results.some((r) => r.status === "rejected"));
        setRows(results.flatMap((r) => (r.status === "fulfilled" ? r.value : [])));
      },
    );
    return () => controller.abort();
  }, [configuredSSH, userId, current, request, revision, retry]);
  return { rows, error, retry: () => setRetry((i) => i + 1) };
}

function GitRows({ data, github }: { data: ReturnType<typeof useGitHosts>; github: boolean }) {
  const { gitOptions, editGit, t, translate } = useHost();
  return (
    <div data-credential-git-rows="">
      {data.rows
        .filter((item) => item.host !== "github.com" || item.kind !== "http" || !github)
        .map((item) => {
          const ssh = item.kind === "ssh";
          const platform =
            gitOptions.find((o) => o.id === (ssh ? "gitSshKey" : item.platform)) ||
            gitOptions.find((o) => o.id === "other")!;
          const endpoint = item.host.startsWith("http://")
            ? item.host
            : (ssh ? "ssh://" : "https://") + item.host;
          return (
            <div key={item.kind + item.id} className="credential-row">
              <div className="credential-row-main">
                <Logo brand={platform} />
                <div className="credential-row-who">
                  <b data-i18n-skip="">{item.name}</b>
                  <small>
                    <span>
                      {translate(platform.name)} · {endpoint}
                    </span>
                  </small>
                </div>
                <div className="credential-row-end">
                  <button
                    type="button"
                    className="credential-btn ghost credential-row-link"
                    aria-haspopup="dialog"
                    data-credential-git-kind={item.kind}
                    data-credential-git-id={item.id}
                    onClick={() => editGit(item.kind, item.id)}
                  >
                    {translate(item.managed ? "查看" : "编辑")}
                    <Icon name="chevron-right" />
                  </button>
                </div>
              </div>
            </div>
          );
        })}
      {data.error && (
        <div className="credential-row">
          <p className="credential-default-status" role="alert">
            {t("部分 Git 配置未能读取。", "Some Git settings could not be loaded.")}
            <button className="credential-btn secondary" onClick={data.retry}>
              {t("重试", "Retry")}
            </button>
          </p>
        </div>
      )}
    </div>
  );
}

function Add({ group, firstUse }: { group: Group; firstUse: boolean }) {
  const { providers, gitOptions, t, add, translate } = useHost();
  const git = group === "platform";
  const label = git
    ? translate("新增 Git 配置")
    : firstUse
      ? t("查看全部执行器", "All executors")
      : t("新增执行器", "Add executor");
  const options = git
    ? gitOptions.map((o) => ({ ...o, name: translate(o.name) }))
    : providers.filter((p) => p.group === "model" && !p.configured).map((p) => ({ ...p, id: p.key }));
  if (!options.length) return null;
  return (
    <div className="credential-add-row">
      <Selector
        options={options}
        value=""
        group={group}
        label={label}
        change={(key) => {
          if (key) add(key);
        }}
      />
    </div>
  );
}

export type Handle = { toggle: (key: string | null, open?: boolean) => void };
export function Panel({
  controls,
  revision,
  gitRevision,
}: {
  controls: Ref<Handle>;
  revision: number;
  gitRevision: number;
}) {
  const { providers, add, go, configuredSSH, configuredHTTP, t, translate } = useHost();
  const [open, setOpen] = useState<string | null>(null);
  const [entering, setEntering] = useState(true);
  const models = providers.filter((p) => p.group === "model" && p.configured);
  const git = providers.filter((p) => p.group === "platform" && p.configured);
  const firstUse = !models.length;
  const data = useCatalog(revision, !firstUse);
  const hosts = useGitHosts(gitRevision);
  const count =
    models.length +
    git.length +
    Number(configuredSSH) +
    Number(hosts.rows.some((row) => row.kind === "http" && row.host !== "github.com" && !row.managed));
  const toggle = (key: string | null, visible?: boolean) =>
    setOpen((previous) => {
      if (key && visible === false && previous !== key) return previous;
      return (visible ?? previous !== key) ? key : null;
    });
  useImperativeHandle(controls, () => ({ toggle }));
  useEffect(() => {
    const timer = setTimeout(() => setEntering(false), 900);
    return () => clearTimeout(timer);
  }, []);
  const rows = (list: Provider[]) =>
    list.map((p) => (
      <Row
        key={p.key}
        provider={p}
        active={!!p.engine && p.engine === data.engine?.id}
        missing={!!data.catalog?.engines.find((e) => e.id === p.engine)?.serverMissing}
        open={open === p.key}
        toggle={() => toggle(p.key)}
      />
    ));
  return (
    <section className={"credential-panel" + (entering ? " is-entering" : "")} id="credentialPanel">
      <div className="credential-list">
        <section
          className="credential-group"
          data-credential-group="model"
          aria-labelledby="credential-group-model"
        >
          <header className="credential-group-title">
            <h2 id="credential-group-model" className="credential-group-heading">
              {t("模型与执行器", "Models and executors")}
            </h2>
            <p className="credential-group-note">
              {firstUse
                ? t(
                    "选择执行器并填写 API Key，保存后可选默认模型。",
                    "Choose an executor and enter your API key. After saving, choose a default model.",
                  )
                : t(
                    "展开执行器可测试连接、更新密钥或管理模型目录。",
                    "Expand an executor to test its connection, update its key or manage models.",
                  )}
            </p>
            <button
              type="button"
              className="credential-btn ghost"
              data-credential-chat=""
              onClick={() => go("chat")}
            >
              {t("返回对话", "Back to chat")}
              <Icon name="arrow-right" />
            </button>
          </header>
          <div className="credential-group-body">
            {firstUse && (
              <>
                <div data-credential-availability="" role="status" hidden={!data.status}>
                  {data.status}
                </div>
                <div
                  className="credential-starters"
                  role="group"
                  aria-label={t("使用 API Key 连接", "Connect with an API key")}
                >
                  {["codexApiKey", "claudeCodeApiKey", "codeBuddyApiKey", "agentCli.dsh"].map((key) => {
                    const p = providers.find((item) => item.key === key)!;
                    return (
                      <button
                        key={key}
                        type="button"
                        className="credential-starter"
                        data-credential-start={key}
                        aria-label={t("新增 " + p.name, "Add " + p.name)}
                        aria-haspopup="dialog"
                        onClick={() => add(key)}
                      >
                        <Logo brand={p} />
                        <span>{p.name}</span>
                        <Icon name="plus" />
                      </button>
                    );
                  })}
                </div>
              </>
            )}
            <div className="credential-rows">{rows(models)}</div>
            <Add group="model" firstUse={firstUse} />
            <a
              className="credential-row-main credential-subscription"
              href="#/runners"
              aria-labelledby="credentialSubscriptionTitle credentialSubscriptionAction"
              aria-describedby="credentialSubscriptionHelp"
            >
              <Logo brand={{ icon: "monitor" }} />
              <span className="credential-row-who">
                <b id="credentialSubscriptionTitle">{translate("使用已有订阅")}</b>
                <small id="credentialSubscriptionHelp">
                  {translate("Claude Code、Codex 和 Antigravity 可用账号登录")}
                </small>
              </span>
              <span className="credential-row-end credential-row-action">
                <span id="credentialSubscriptionAction">{translate("配置执行机器")}</span>
                <Icon name="arrow-right" />
              </span>
            </a>
          </div>
        </section>
        {!firstUse && <DefaultsSection data={data} />}
        <section
          className="credential-group"
          data-credential-group="platform"
          aria-labelledby="credential-group-platform"
        >
          <header className="credential-group-title">
            <h2 id="credential-group-platform" className="credential-group-heading">
              {translate("Git 配置")}
            </h2>
            <p className="credential-group-note">
              {git.length || configuredHTTP || configuredSSH
                ? t(
                    "按仓库地址的协议、主机和端口匹配",
                    "Matches the protocol, host, and port of your repository URL",
                  )
                : t(
                    "支持 GitHub 授权、HTTPS 令牌和 SSH 密钥。",
                    "Connect GitHub or add HTTPS tokens and SSH keys.",
                  )}
            </p>
          </header>
          <div className="credential-group-body">
            <div className="credential-rows">
              {rows(git)}
              <GitRows data={hosts} github={!!git.length} />
            </div>
            <Add group="platform" firstUse={false} />
          </div>
        </section>
        <div className="credential-task-preparation" data-i18n-skip="">
          <div>
            <b data-credential-configured-count="">
              {count
                ? t(
                    "已保存 " + count + " 类个人凭据",
                    count + " personal credential " + (count === 1 ? "type" : "types") + " saved",
                  )
                : t("尚未保存个人凭据", "No personal credentials saved yet")}
            </b>
            <p>
              {t(
                "无需配齐全部凭据。访问私有仓库或需要推送代码时，再添加 Git 授权。",
                "You do not have to set up every credential. Add Git access when you need to use a private repository or push code.",
              )}
            </p>
          </div>
          <button
            type="button"
            className="button ghost small"
            data-credential-check-workflow=""
            onClick={() => go("sops")}
          >
            {t("到流程模板检查运行条件", "Check run requirements in templates")}
          </button>
        </div>
      </div>
    </section>
  );
}
