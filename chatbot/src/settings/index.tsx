import { createRef, useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import { flushSync } from "react-dom";
import { SettingsContext, useHost, type Host, message } from "./host";
import { Panel, type Handle } from "./Panel";

function Guest() {
  const { login, localLogin, request, translate, current } = useHost();
  const [enabled, setEnabled] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  useEffect(() => {
    const ctrl = new AbortController();
    request<{ enabled: boolean }>("/api/auth/local", { signal: ctrl.signal, silent: true })
      .then((info) => {
        if (!ctrl.signal.aborted && current()) setEnabled(!!info.enabled);
      })
      .catch(() => {});
    return () => ctrl.abort();
  }, [request, current]);
  async function enter() {
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      await localLogin();
    } catch (error) {
      if (current()) setError(message(error));
    } finally {
      setBusy(false);
    }
  }
  return (
    <section className="personal-settings-card">
      <h2>{translate("登录账号")}</h2>
      <p>{translate("登录后即可管理自己的 Git Token 和 API Key。")}</p>
      <button className="button primary" id="settingsLogin" onClick={login}>
        {translate("账号登录")}
      </button>
      <button
        className="button ghost"
        id="localAcceptanceLogin"
        hidden={!enabled}
        disabled={busy}
        onClick={() => void enter()}
      >
        {translate("本地验收登录")}
      </button>
      {error && <p role="alert">{error}</p>}
    </section>
  );
}

// The classic shell can route to a field immediately after mount or a save.
// Commit those changes synchronously before handing focus back to it.
export function mount(container: HTMLElement, initial: Host) {
  const root = createRoot(container);
  const controls = createRef<Handle>();
  let revision = 0,
    gitRevision = 0;
  function render(host: Host, refresh: "all" | "platform" | "model" | "none" = "all") {
    if (refresh === "all" || refresh === "model") revision++;
    if (refresh === "all" || refresh === "platform") gitRevision++;
    flushSync(() =>
      root.render(
        <SettingsContext.Provider value={host}>
          {host.userId ? (
            <Panel key={host.userId} controls={controls} revision={revision} gitRevision={gitRevision} />
          ) : (
            <Guest />
          )}
        </SettingsContext.Provider>,
      ),
    );
  }
  render(initial);
  return {
    render,
    toggle: (key: string | null, open?: boolean) => flushSync(() => controls.current?.toggle(key, open)),
    dispose: () => root.unmount(),
  };
}
