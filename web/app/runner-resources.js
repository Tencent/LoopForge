// The settings shell owns navigation and dialogs. Only load the React
// resource console when a machine owner opens it.
let runnerResourcesModule;
const runnerResourcesPanel = (() => {
  let active,
    epoch = 0;
  const panel = document.querySelector("#runnerResources");
  function close() {
    epoch++;
    active?.dispose();
    active = undefined;
    if (panel) {
      panel.replaceChildren();
      panel.hidden = true;
    }
  }
  async function open(id, trigger) {
    close();
    const current = epoch;
    const machine = id ? state.runners?.find((r) => r.id === id) : undefined;
    if (!panel || (id && !machine)) return;
    panel.hidden = false;
    panel.textContent = lfT("正在打开资源管理…", "Opening resources…");
    try {
      const entry =
        runnerResourcesModule || (await import("/chatbot/resources.js"));
      if (current !== epoch) return;
      const users = new Map(
        (state.data?.users || []).map((u) => [u.id, u.loginName]),
      );
      active = entry.mount(panel, {
        t: lfT,
        request: api,
        confirm: afConfirm,
        prompt: afPrompt,
        machine: machine
          ? {
              id,
              name: machine.displayName || machine.name,
              status: machine.status,
            }
          : undefined,
        user: (id) => users.get(id) || String(id || "—"),
        close: () => {
          close();
          trigger.focus?.();
        },
      });
      panel.scrollIntoView?.({ block: "nearest" });
    } catch (err) {
      if (current !== epoch) return;
      panel.textContent = lfT(
        "资源管理加载失败，请重新打开。",
        "Failed to load resources. Please reopen.",
      );
    }
  }
  document.addEventListener("click", (event) => {
    const trigger = event.target.closest?.("[data-resources]");
    if (trigger?.closest("#runnersView"))
      void open(trigger.dataset.resources, trigger);
  });
  return { close };
})();
