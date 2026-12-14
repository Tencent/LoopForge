import { useLayoutEffect, useRef, useState } from "react";
import { Icon } from "./Controls";
import { useHost, message, type Fields, type Provider, type Choice } from "./host";

function GitDetail({ provider, failed }: { provider: Provider; failed: boolean }) {
  const { t, translate, verification, oauth } = useHost();
  const result = verification?.result;
  const missing = result?.missing ?? [];
  const scopes = (result?.scopes ?? []).filter((scope) => !missing.includes(scope));
  return (
    <>
      <div className="credential-note is-warn git-token-pat-warning" hidden={!failed}>
        <Icon name="alert" />
        <span>
          {t("请填写 GitHub ", "Enter a GitHub ")}
          <b>{t("个人访问令牌（PAT）", "Personal Access Token (PAT)")}</b>
          {t("，为目标仓库授予 ", " with read & write access to ")}
          <b>Contents</b>
          {t(" 和 ", " and ")}
          <b>Pull requests</b>
          {t(
            " 的读写权限；少勾权限会导致克隆 / 推送仓库失败。",
            ". Missing scopes will cause clone or push failures.",
          )}
        </span>
      </div>
      <dl className="credential-kv" data-git-detail="">
        <dt>{translate("来源")}</dt>
        <dd>{translate(oauth ? "工蜂授权 · 到期自动续期" : "GitHub 授权 / 个人访问令牌")}</dd>
        <dt>{translate("权限")}</dt>
        <dd>
          {scopes.map((scope) => (
            <code key={scope} className="credential-scope">
              {scope}
            </code>
          ))}
          {missing.map((scope) => (
            <code key={scope} className="credential-scope is-miss" title={translate("缺少此权限")}>
              {scope}
            </code>
          ))}
          {!scopes.length && !missing.length && (
            <span className="is-muted">{translate("校验后显示")}</span>
          )}
        </dd>
        <dt>{translate("最近校验")}</dt>
        <dd>
          {verification?.busy ? (
            <span className="is-info">
              <Icon name="arc-spinner" size={13} />
              {t("校验中…", "Verifying…")}
            </span>
          ) : !result ? (
            <span className="is-muted">{translate("尚未校验")}</span>
          ) : (
            <>
              <span className={result.valid && !result.error ? "is-ok" : "is-err"}>
                {result.error ||
                  (result.valid
                    ? translate("令牌有效")
                    : t(
                        "令牌有效但缺少权限 " + missing.join("、"),
                        "Token is valid but missing scopes: " + missing.join(", "),
                      ))}
              </span>
              {verification?.ago ? " · " + translate(verification.ago) : ""}
            </>
          )}
        </dd>
        <dt>{translate("用于")}</dt>
        <dd>{translate(provider.description)}</dd>
      </dl>
    </>
  );
}

function OAuth() {
  const ref = useRef<HTMLDivElement>(null);
  const { mountOAuth } = useHost();
  useLayoutEffect(() => {
    mountOAuth(ref.current!);
  }, [mountOAuth]);
  return <div ref={ref} style={{ display: "contents" }} />;
}

function FieldSelect({
  name,
  label,
  note,
  options,
  value,
  change,
}: {
  name: string;
  label: string;
  note?: string;
  options: Choice[];
  value: string;
  change: (v: string) => void;
}) {
  return (
    <>
      <span>
        {label}
        {note && <em>{note}</em>}
      </span>
      <div className="credential-input is-plain is-select">
        <select
          name={name}
          aria-label={label}
          value={value}
          onInput={(e) => change(e.currentTarget.value)}
          onChange={(e) => change(e.currentTarget.value)}
        >
          {options.map((o) => (
            <option key={o.id} value={o.id}>
              {o.name}
            </option>
          ))}
        </select>
      </div>
    </>
  );
}

export function Editor({
  provider: p,
  open,
  close,
}: {
  provider: Provider;
  open: boolean;
  close: () => void;
}) {
  const host = useHost(),
    { t, translate, mountCatalog } = host;
  const git = p.key === "gitToken";
  const box = useRef<HTMLDivElement>(null);
  const catalog = useRef<HTMLDivElement>(null);
  const catalogAPI = useRef<ReturnType<typeof mountCatalog>>(undefined);
  const password = useRef<HTMLInputElement>(null);
  const [fields, setFields] = useState(p.initial);
  const [view, setView] = useState<"default" | "confirm" | "replace">("default");
  const [visible, setVisible] = useState(false);
  const [hasSecret, setHasSecret] = useState(false);
  const [catalogDirty, setCatalogDirty] = useState(false);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const pending = useRef(false);
  const [hint, setHint] = useState({ error: "", warning: "" });
  const [reset, setReset] = useState(0);
  const [submitted, setSubmitted] = useState(false);
  const initial = p.initial;
  const { extra, protocol, authMode, baseUrl } = fields;
  const site = !!p.environments;
  const base = host.address(extra);
  const link = host.siteLink(extra);
  const url = p.hasURL ? host.extraField(p.key, protocol) : null;
  const legacy = site && p.legacy;
  const extraError = p.hasURL ? host.extraError(p.key, extra, protocol) : "";
  const baseError = site ? host.baseError(baseUrl, extra) : "";
  const dirty =
    hasSecret ||
    legacy ||
    catalogDirty ||
    extra.trim() !== initial.extra ||
    protocol !== initial.protocol ||
    authMode !== initial.authMode ||
    baseUrl.trim() !== initial.baseUrl;
  const failed = p.status === "err" || !!error;
  const confirm = view === "confirm",
    replace = view === "replace";
  const pane = git ? "bar" : "foot";
  const wasOpen = useRef(false);
  function clear() {
    if (password.current) password.current.value = "";
    setVisible(false);
    setHasSecret(false);
    setError("");
    setView("default");
    setHint({ error: "", warning: "" });
    setFields(initial);
    setCatalogDirty(false);
    setSubmitted(false);
    setReset((n) => n + 1);
  }
  useLayoutEffect(() => {
    if (!open && (wasOpen.current || JSON.stringify(fields) !== JSON.stringify(initial))) clear();
    wasOpen.current = open;
  }, [open, initial]);
  useLayoutEffect(() => {
    const input = password.current;
    return () => {
      if (input) input.value = "";
    };
  }, []);
  useLayoutEffect(() => {
    if (!catalog.current) return;
    const api = mountCatalog(catalog.current, p.key, setCatalogDirty);
    catalogAPI.current = api;
    return () => {
      api.dispose();
      catalogAPI.current = undefined;
    };
  }, [mountCatalog, p.key, reset]);
  useLayoutEffect(() => {
    catalogAPI.current?.sync();
  }, [fields]);
  function change(patch: Partial<Fields>) {
    const next = { ...fields, ...patch };
    if (site && host.enterprise(next.extra) !== host.enterprise(extra)) next.baseUrl = "";
    const value = password.current?.value.trim() || "";
    setHint({
      error: host.secretError(p.key, value, next.authMode),
      warning: host.warning(p.key, value, next.baseUrl),
    });
    setHasSecret(!!value);
    setFields(next);
    setError("");
  }
  const focus = (selector: string) =>
    box.current?.querySelector<HTMLElement>(selector)?.focus({ preventScroll: true });
  function show(next: typeof view, selector: string) {
    setView(next);
    window.setTimeout(() => {
      if (box.current?.closest(".is-open")) focus(selector);
    }, 60);
  }
  async function write(deleting: boolean) {
    const node = box.current;
    if (!node || pending.current || !host.current() || (!deleting && !dirty)) return;
    const secret = password.current?.value.trim() ?? "";
    const models = deleting ? undefined : catalogAPI.current?.read();
    if (models === false) return;
    if (!deleting) {
      setSubmitted(true);
      if (hint.error || extraError || baseError) {
        focus(hint.error ? '[name="secret"]' : extraError ? '[name="extra"]' : '[name="baseUrl"]');
        return;
      }
    }
    setError("");
    pending.current = true;
    setBusy(true);
    try {
      if (deleting) await host.remove(p.key);
      else
        await host.update(p.key, {
          secret,
          extra: p.hasURL || site ? extra : undefined,
          protocol: p.protocols ? protocol : undefined,
          models,
          authMode: authMode && (secret || authMode !== initial.authMode) ? authMode : undefined,
          baseUrl:
            site &&
            (baseUrl.trim() !== initial.baseUrl ||
              host.enterprise(initial.extra) !== host.enterprise(extra))
              ? baseUrl.trim()
              : undefined,
        });
      if (!host.current()) return;
      if (node.isConnected) clear();
      host.saved(
        p.key,
        deleting
          ? t(p.short + " 已删除", p.short + " deleted")
          : git
            ? t("Git Token 校验通过，已保存", "Git token verified and saved")
            : t(p.name + " 配置已保存", p.name + " settings saved"),
      );
    } catch (failure) {
      if (node.isConnected && host.current()) {
        const text = message(failure);
        setError(secret ? text.replaceAll(secret, "••••") : text);
      }
    } finally {
      pending.current = false;
      setBusy(false);
    }
  }
  const secretHint =
    hint.error || hint.warning || (git ? translate("保存后替换当前的令牌，对下一次任务生效") : "");
  const secretField = (
    <label className="credential-field">
      <span>
        {git ? translate("新的个人访问令牌") : p.secretLabel || p.short}
        <em>{translate(git ? "保存前会校验有效性与权限" : "已配置 · 留空则不改")}</em>
      </span>
      <div className={"credential-input" + (hint.error ? " is-bad" : hint.warning ? " is-warn" : "")}>
        {/* Never bind the secret as a value attribute or keep it in component state. */}
        <input
          ref={password}
          name="secret"
          type={visible ? "text" : "password"}
          autoComplete="new-password"
          placeholder={translate(git ? "粘贴 GitHub 个人访问令牌（PAT）" : "输入新值以替换")}
          onInput={() => change({})}
        />
        <button
          type="button"
          className="credential-eye"
          data-credential-eye=""
          aria-label={translate(visible ? "隐藏" : "显示")}
          onClick={() => setVisible(!visible)}
        >
          <Icon name={visible ? "eye-off" : "eye"} size={15} />
        </button>
      </div>
      <small
        data-credential-hint="secret"
        className={hint.error ? "is-err" : hint.warning ? "is-warn" : ""}
      >
        {translate(secretHint)}
      </small>
    </label>
  );
  const actions = (
    <div className={git ? "credential-replace-acts" : undefined}>
      <button
        type="button"
        className="credential-btn ghost credential-ink"
        data-credential-act="cancel"
        onClick={() => {
          if (!git) return close();
          clear();
          show("default", '[data-credential-act="replace"]');
        }}
      >
        {translate("取消")}
      </button>
      <button
        type="button"
        className="credential-btn primary credential-ink"
        data-credential-act="save"
        disabled={busy || !dirty}
        onClick={() => void write(false)}
      >
        {busy && !confirm ? (
          <>
            <Icon name="arc-spinner" />
            {translate(git ? "校验中" : "保存中")}
          </>
        ) : (
          translate(git ? "校验并保存" : "保存")
        )}
      </button>
    </div>
  );
  return (
    <div
      ref={box}
      className={"credential-editor-form " + (git ? "is-detail" : "has-catalog")}
      inert={busy}
      aria-busy={busy}
      onKeyDown={(e) => {
        if (
          e.defaultPrevented ||
          e.key !== "Enter" ||
          e.nativeEvent.isComposing ||
          e.keyCode === 229 ||
          confirm
        )
          return;
        if (
          !(e.target instanceof Element) ||
          !e.target.matches("input,select") ||
          e.target.closest("[data-catalog-probe]")
        )
          return;
        e.preventDefault();
        void write(false);
      }}
    >
      {git ? (
        <GitDetail provider={p} failed={failed} />
      ) : (
        <>
          {initial.authMode && (
            <label className="credential-field">
              <FieldSelect
                name="authMode"
                label={t("认证方式", "Authentication method")}
                options={host.authOptions}
                value={authMode}
                change={(authMode) => change({ authMode })}
              />
            </label>
          )}
          {secretField}
          {p.environments && (
            <>
              <label className="credential-field">
                <FieldSelect
                  name="extra"
                  label={translate("网络环境")}
                  options={p.environments}
                  value={extra}
                  change={(extra) => change({ extra })}
                />
                <small className="credential-env-hint" data-credential-env-hint="">
                  {base.required ? (
                    t(
                      "使用该企业域签发的 API Key，并填写企业服务地址。测试连接由平台服务器发起。",
                      "Use an API key issued by this enterprise domain and enter its service URL. The platform server runs the connection test.",
                    )
                  ) : (
                    <>
                      {legacy && (
                        <span data-i18n-skip="">
                          {t(
                            "原来填写的「" +
                              p.rawSite +
                              "」无法识别，CodeBuddy 实际按国际站连接，点保存改为上面选择的环境。",
                            'The saved site "' +
                              p.rawSite +
                              '" is unrecognized. CodeBuddy uses the international site until you save a new selection.',
                          )}
                        </span>
                      )}
                      {t("Key 只能在创建它的站点使用", "Keys work only on the site that issued them")} ·{" "}
                      <a
                        href={link.url}
                        target="_blank"
                        rel="noopener noreferrer"
                        data-credential-key-link=""
                      >
                        {link.label} ↗
                      </a>
                    </>
                  )}
                </small>
              </label>
              <label className="credential-field">
                <span>
                  Base URL<em>{base.note}</em>
                </span>
                <div className={"credential-input is-plain" + (baseError ? " is-bad" : "")}>
                  <input
                    type="url"
                    name="baseUrl"
                    autoComplete="off"
                    spellCheck={false}
                    value={baseUrl}
                    required={base.required}
                    placeholder={base.placeholder}
                    onInput={(e) => change({ baseUrl: e.currentTarget.value })}
                    onChange={(e) => change({ baseUrl: e.currentTarget.value })}
                  />
                </div>
                <small data-credential-hint="baseUrl" className={baseError ? "is-err" : ""}>
                  {translate(baseError)}
                </small>
              </label>
            </>
          )}
          {url && (
            <label className="credential-field">
              <span>
                Base URL<em>{translate(url.note)}</em>
              </span>
              <div className={"credential-input is-plain" + (submitted && extraError ? " is-bad" : "")}>
                <input
                  type="url"
                  name="extra"
                  autoComplete="off"
                  spellCheck={false}
                  value={extra}
                  placeholder={url.placeholder}
                  onInput={(e) => change({ extra: e.currentTarget.value })}
                  onChange={(e) => change({ extra: e.currentTarget.value })}
                />
              </div>
              {submitted && extraError && (
                <small data-credential-hint="extra" className="is-err">
                  {translate(extraError)}
                </small>
              )}
            </label>
          )}
          {p.protocols && (
            <label className="credential-field">
              <FieldSelect
                name="protocol"
                label={translate("接口协议")}
                note={translate("Base URL 提供的 API")}
                options={p.protocols}
                value={protocol}
                change={(protocol) => change({ protocol })}
              />
            </label>
          )}
          <div ref={catalog} style={{ display: "contents" }} />
        </>
      )}
      <div className="credential-swap">
        <div
          className={
            (git ? "credential-bar" : "credential-editor-foot") + (confirm || replace ? " is-off" : "")
          }
          data-credential-pane={pane}
          inert={confirm || replace}
        >
          {git && (
            <>
              <OAuth />
              <button
                type="button"
                className={"credential-btn " + (failed ? "primary" : "secondary") + " credential-ink"}
                data-credential-act="replace"
                onClick={() => show("replace", '[name="secret"]')}
              >
                <Icon name="key" />
                <span>{translate("手动更换令牌")}</span>
              </button>
            </>
          )}
          <button
            type="button"
            className="credential-btn ghost danger credential-ink"
            data-credential-act="delete"
            onClick={() => show("confirm", '[data-credential-act="undelete"]')}
          >
            <Icon name="trash" />
            <span>{translate(git ? "删除凭证" : "删除")}</span>
          </button>
          {!git && actions}
        </div>
        {git && (
          <div
            className={"credential-replace" + (replace ? "" : " is-off")}
            data-credential-pane="form"
            inert={!replace}
          >
            {secretField}
            {actions}
            <p
              className="credential-vline git-token-verify-status is-err"
              data-git-verify-line=""
              role="status"
            >
              {!confirm && error}
            </p>
          </div>
        )}
        <div
          className={"credential-confirm" + (confirm ? "" : " is-off")}
          data-credential-pane="confirm"
          role="alert"
          inert={!confirm}
        >
          <div>
            {translate("删除")} <b>{p.short}</b>
            {t("？", "? ")}
            {translate(p.impact)}
          </div>
          <button
            type="button"
            className="credential-btn ghost credential-ink"
            data-credential-act="undelete"
            onClick={() => {
              setError("");
              show("default", '[data-credential-act="delete"]');
            }}
          >
            {translate("取消")}
          </button>
          <button
            type="button"
            className="credential-btn danger-solid credential-ink"
            data-credential-act="confirm-delete"
            disabled={busy}
            onClick={() => void write(true)}
          >
            {translate(busy && confirm ? "删除中" : "删除")}
          </button>
        </div>
      </div>
      {error && (!git || confirm) && (
        <p role="alert" className="credential-vline is-err">
          {error}
        </p>
      )}
    </div>
  );
}
