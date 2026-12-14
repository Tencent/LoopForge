import { Fragment, useEffect, useLayoutEffect, useRef, useState } from "react";
import { useHost, message, type Catalog, type Defaults, type Executor, type Host } from "./host";
import { Selector, Icon } from "./Controls";

const efforts: Record<string, string> = {
  none: "关闭",
  minimal: "极低",
  low: "低",
  medium: "中",
  high: "高",
  xhigh: "极高",
  max: "最大",
  ultra: "Ultra",
  ultracode: "Ultracode",
  thinking: "开启",
};
const approvals = { confirm: "请求批准", assisted: "帮我批准", auto: "完全权限" };
function preferred(engines: Executor[], catalog: Catalog) {
  return (
    engines.find((e) => e.id === catalog.preferences?.executor) ??
    engines.find((e) => e.models.length) ??
    engines[0]
  );
}
function modelSelection(catalog: Catalog, engine: Executor, model: string) {
  const prefs = catalog.preferences;
  const levels = engine.models.find((item) => item.id === model)?.efforts ?? [];
  const saved = prefs?.executor === engine.id && model === engine.id + ":" + prefs.model;
  return {
    executor: engine.id,
    model,
    effort: saved && prefs.effort && levels.includes(prefs.effort) ? prefs.effort : "",
  };
}
function initial(host: Host, catalog: Catalog, engine: Executor): Defaults {
  const approval = catalog.preferences?.approval ?? "confirm";
  return {
    ...modelSelection(catalog, engine, host.preferred(catalog, engine)),
    approval: Object.hasOwn(approvals, approval) ? approval : "confirm",
  };
}

export function useCatalog(revision: number, hasCLI: boolean) {
  const { current, request, executors, publish, t } = useHost();
  const [catalog, setCatalog] = useState<Catalog>();
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  const [retry, refresh] = useState(0);
  const generation = useRef(0);
  useEffect(() => {
    const controller = new AbortController();
    const token = ++generation.current;
    const alive = () => current() && !controller.signal.aborted && token === generation.current;
    setLoading(true);
    setError("");
    if (!hasCLI) {
      setCatalog(undefined);
      publish(null);
    }
    async function load() {
      try {
        const next = await request<Catalog>("/api/assistant/models" + (retry ? "?refresh=1" : ""), {
          silent: true,
          signal: controller.signal,
        });
        if (!alive()) return;
        if (!Array.isArray(next?.engines) || next.engines.some((item) => !item?.id))
          throw new Error(t("未能读取模型列表。", "Could not load models."));
        const usable = executors(next);
        setCatalog(next);
        publish(next);
        if (hasCLI && !usable.length)
          setError(
            t(
              "未找到可用的个人执行器，请检查上方凭据。",
              "No personal executor available. Check your credentials above.",
            ),
          );
      } catch (error) {
        if (alive()) setError(t("模型列表加载失败。", "Could not load models. ") + message(error));
      } finally {
        if (alive()) setLoading(false);
      }
    }
    void load();
    return () => controller.abort();
  }, [revision, hasCLI, retry, current, request, executors, publish, t]);
  const engines = catalog ? executors(catalog) : [];
  const engine = catalog && preferred(engines, catalog);
  const shared = catalog?.sponsoredModel || catalog?.sponsoredModels?.length;
  const status = error ? (
    <>
      <span>{error}</span>
      <button
        type="button"
        className="credential-btn secondary"
        data-credential-retry=""
        onClick={() => refresh((i) => i + 1)}
      >
        {t("重试", "Retry")}
      </button>
    </>
  ) : loading ? (
    hasCLI || retry ? (
      t("正在读取模型列表…", "Loading models…")
    ) : (
      ""
    )
  ) : !hasCLI && shared ? (
    t(
      "管理员已开放共享 CodeBuddy 模型，可在对话中选择。",
      "Shared CodeBuddy models are available in chat.",
    )
  ) : (
    ""
  );
  const saved = (defaults: Defaults) => {
    generation.current++;
    const next = { ...catalog!, preferences: defaults };
    setCatalog(next);
    setLoading(false);
    setError("");
    publish(next, true);
  };
  return { catalog, engine, engines, status, ready: !loading && !error, saved };
}

export function DefaultsSection({ data }: { data: ReturnType<typeof useCatalog> }) {
  const host = useHost(),
    { translate, t } = host;
  const { catalog, engine, engines, ready, status } = data;
  const [draft, setDraft] = useState<Defaults>();
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);
  const [error, setError] = useState("");
  const pending = useRef(false);
  const form = useRef<HTMLFormElement>(null);
  const focus = () =>
    form.current?.querySelector<HTMLSelectElement>('[name="executor"]')?.focus({ preventScroll: true });
  useLayoutEffect(() => {
    if (saved) focus();
  }, [saved]);
  const base = catalog && engine ? initial(host, catalog, engine) : undefined;
  const value = draft ?? base;
  const selected = engines.find((e) => e.id === value?.executor);
  const levels = selected?.models.find((m) => m.id === value?.model)?.efforts ?? [];
  const valid =
    !!value &&
    Object.hasOwn(approvals, value.approval) &&
    !!selected &&
    (!value?.model ? !selected.models.length : selected.models.some((m) => m.id === value.model)) &&
    (!value?.effort || levels.includes(value.effort));
  const dirty = !!draft && JSON.stringify(draft) !== JSON.stringify(base);
  function change(next?: Partial<Defaults>) {
    setDraft(next ? { ...value!, ...next } : undefined);
    setError("");
    setSaved(false);
  }
  async function submit() {
    if (!valid || !dirty || !value || pending.current || !ready || !host.current()) return;
    pending.current = true;
    setSaving(true);
    setError("");
    const prefix = value.executor + ":";
    const defaults = {
      ...value,
      model: value.model.startsWith(prefix) ? value.model.slice(prefix.length) : value.model,
    };
    try {
      await host.request("/api/users/" + host.userId + "/credentials", {
        method: "PUT",
        body: JSON.stringify({ assistantDefaults: defaults }),
      });
      if (!form.current || !host.current()) return;
      data.saved(defaults);
      setDraft(undefined);
      setSaved(true);
    } catch (failure) {
      if (host.current()) setError(message(failure));
    } finally {
      pending.current = false;
      setSaving(false);
    }
  }
  const modelHint = t(
    "用于新对话和未指定模型的 AI 功能。LOOP 中选择「跟随责任人默认执行器」的角色，优先使用本次运行责任人的个人默认模型。",
    "Used for new chats and AI features with no model selected. LOOP roles set to “Owner's default executor” use the run owner's personal default model when available.",
  );
  const fields = [
    {
      name: "executor",
      label: "默认执行器",
      icon: "terminal",
      options: engines.map((e) => ({
        ...host.providers.find((k) => k.key === e.credential),
        id: e.id,
        name: e.name || e.id,
      })),
      change: (id: string) => {
        const next = engines.find((item) => item.id === id);
        if (next && catalog) change(modelSelection(catalog, next, host.preferred(catalog, next)));
      },
    },
    {
      name: "model",
      label: "默认模型",
      icon: "sparkles",
      hint: modelHint,
      options: selected?.models.length
        ? selected.models.map((m) => ({ id: m.id, name: m.name || m.id }))
        : [{ id: "", name: translate("暂无可选模型") }],
      disabled: !selected?.models.length,
      change: (id: string) => {
        if (selected && catalog) change(modelSelection(catalog, selected, id));
      },
    },
    {
      name: "effort",
      label: "思考强度",
      icon: "brain",
      disabled: !levels.length,
      options: ["", ...levels].map((id) => ({ id, name: translate(!id ? "默认" : efforts[id] || id) })),
      change: (effort: string) => change({ effort }),
    },
    {
      name: "approval",
      label: "操作确认方式",
      icon: "gate",
      options: Object.entries(approvals).map(([id, name]) => ({ id, name: translate(name) })),
      change: (approval: string) => change({ approval }),
    },
  ] as const;
  return (
    <section
      className="credential-group credential-defaults"
      aria-labelledby="credentialDefaultsTitle"
      data-credential-defaults=""
    >
      <header className="credential-group-title">
        <h2 id="credentialDefaultsTitle" className="credential-group-heading">
          {translate("AI 默认设置")}
        </h2>
        <span className="credential-default-feedback" role="status" data-default-feedback="">
          {saved ? translate("已保存") : ""}
        </span>
      </header>
      {status && (
        <p className="credential-default-status" role="status">
          {status}
        </p>
      )}
      {value && base && (
        <form
          className="credential-default-form"
          data-ai-defaults-form=""
          ref={form}
          onReset={(e) => {
            e.preventDefault();
            change();
            focus();
          }}
          onSubmit={(e) => {
            e.preventDefault();
            void submit();
          }}
        >
          <fieldset disabled={saving}>
            <div className="credential-group-body">
              {fields.map((field) => {
                const id = "credentialDefault-" + field.name;
                const label = translate(field.label);
                return (
                  <Fragment key={id}>
                    <div className="credential-default-field">
                      <label className="credential-default-label" id={id + "-label"} htmlFor={id}>
                        <Icon name={field.icon} size={16} />
                        <span>{label}</span>
                      </label>
                      <Selector
                        {...field}
                        id={id}
                        label={label}
                        value={value[field.name]}
                        disabled={saving || ("disabled" in field && field.disabled)}
                      />
                    </div>
                    {"hint" in field && (
                      <p className="credential-group-note credential-default-hint" id={id + "-hint"}>
                        {field.hint}
                      </p>
                    )}
                  </Fragment>
                );
              })}
            </div>
            <div className="credential-default-actions" data-default-actions="" hidden={!dirty}>
              <button type="reset" className="credential-btn secondary">
                {translate("取消")}
              </button>
              <button
                type="submit"
                className="credential-btn primary"
                data-save-ai-defaults=""
                disabled={!valid || !ready || saving}
              >
                {saving ? translate("保存中") : translate("保存设置")}
              </button>
            </div>
          </fieldset>
          <p
            className="credential-default-error"
            role="alert"
            data-default-error=""
            hidden={!error && valid}
          >
            {error ||
              (!valid
                ? t(
                    "所选模型已不可用，请重新选择。",
                    "Your selection is no longer available. Choose again.",
                  )
                : "")}
          </p>
        </form>
      )}
    </section>
  );
}
