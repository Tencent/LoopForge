import { useState, useEffect, useRef } from "react";
import { createRoot } from "react-dom/client";
import { flushSync } from "react-dom";
import {
  language,
  date,
  type Host,
  type Inventory,
  type Machine,
  type Entry,
  type Action,
  type Row,
  type Tab,
} from "./model";
import { History, InventoryView } from "./Inventory";

const endpoint = (id: string) =>
  "/api/runners/" + encodeURIComponent(id) + "/resources";
const message = (error: unknown) =>
  error instanceof Error ? error.message : String(error);
const button = "button small ghost";

async function confirmAction(host: Host, action: Action, list: Row[]) {
  const { t } = host,
    label = language(t);
  const warning =
    action === "release"
      ? t(
          "这会移除每组的全部容器，结束浏览器会话并删除容器可写层。工作区文件保留。",
          "Remove all containers in each group, including writable layers and browser sessions. Workspace files stay.",
        )
      : action === "archive"
        ? t(
            "归档成功并确认空闲后，才会从机器移除工作区。",
            "Remove idle workspaces only after successful archival.",
          )
        : t(
            "归档失败。继续将永久删除未保存的工作区文件，无法撤销。",
            "Archival failed. Continuing permanently deletes unsaved workspace files.",
          );
  const names = list.map((w) => w.runId).join(", ");
  if (
    !(await host.confirm({
      title: label(action) + " (" + list.length + ")",
      message: warning + " " + names,
      isDanger: true,
      confirmText: label(action),
    }))
  )
    return false;
  return (
    action !== "discard" ||
    (list.length === 1 &&
      (await host.prompt({
        title: label(action),
        label: t("输入 Run ID 确认", "Enter run ID to confirm"),
        message: names,
      })) === names)
  );
}

function Console({ host }: { host: Host }) {
  const { t, request } = host,
    label = language(t);
  const [machines, setMachines] = useState<Machine[]>([]);
  const [machine, choose] = useState("");
  const [data, setData] = useState<Inventory>();
  const [history, setHistory] = useState<Entry[]>();
  const [tab, selectTab] = useState<Tab>("containers");
  const [progress, setProgress] = useState("");
  const [error, setError] = useState("");
  const [working, setWorking] = useState(false);
  const epoch = useRef(0);
  const pending = useRef<AbortController | null>(null);
  const busy = useRef(false);

  function begin() {
    epoch.current++;
    pending.current?.abort();
    const ctrl = new AbortController();
    pending.current = ctrl;
    setData(undefined);
    setHistory(undefined);
    setError("");
    return ctrl.signal;
  }
  async function refresh(id: string, sizes = false, result = "") {
    if (!id || busy.current) return;
    const signal = begin();
    choose(id);
    setProgress(
      sizes
        ? t("正在测量磁盘占用…", "Measuring disk usage…")
        : t("正在读取资源…", "Sampling…"),
    );
    try {
      const sample = await request<Inventory>(
        endpoint(id) + (sizes ? "?sizes=1" : ""),
        { signal, timeoutMs: 70000, silent: true },
      );
      if (signal.aborted) return;
      if (!sample?.machine?.at)
        throw new Error(
          t("未收到资源数据，请刷新。", "Invalid sample. Please refresh."),
        );
      setData(sample);
      setProgress(
        [
          result,
          date(sample.machine.at),
          sample.machine.partial ? t("部分指标不可用", "Partial sample") : "",
        ]
          .filter(Boolean)
          .join(" · "),
      );
    } catch (e) {
      if (signal.aborted) return;
      setError(message(e));
      setProgress(result);
      try {
        const entries = await request<Entry[]>(endpoint(id) + "?history=1", {
          signal,
          silent: true,
        });
        if (!signal.aborted) setHistory(entries);
      } catch {
        /* Retain the original error and a visible retry. */
      }
    }
  }
  async function open() {
    const signal = begin();
    setProgress(t("正在读取执行机器…", "Loading machines…"));
    try {
      const options = host.machine
        ? [host.machine]
        : await request<Machine[]>("/api/runners/resource-machines", {
            signal,
            silent: true,
          });
      if (signal.aborted) return;
      setMachines(options);
      const first = options.find((m) => m.status === "online") ?? options[0];
      if (!first) {
        setProgress(t("没有可查询的执行机器", "No machines available"));
        return;
      }
      await refresh(first.id);
    } catch (e) {
      if (!signal.aborted) {
        setError(message(e));
        setProgress("");
      }
    }
  }
  useEffect(() => {
    void open();
    return () => {
      epoch.current++;
      pending.current?.abort();
    };
  }, []);
  async function act(action: Action, list: Row[]) {
    if (!list.length || busy.current || !list.every((w) => w[action])) return;
    const ticket = epoch.current;
    busy.current = true;
    setWorking(true);
    let done = 0,
      queued = 0,
      reason = "";
    let submitted = false;
    try {
      if (
        !(await confirmAction(host, action, list)) ||
        ticket !== epoch.current
      )
        return;
      submitted = true;
      for (const [index, w] of list.entries()) {
        if (ticket !== epoch.current) break;
        setProgress(label(action) + " · " + (index + 1) + " / " + list.length);
        const ctrl = new AbortController();
        const timer = setTimeout(() => ctrl.abort(), 310000);
        try {
          const res = await request<{ outcome: string }>(endpoint(machine), {
            method: "POST",
            signal: ctrl.signal,
            silent: true,
            body: JSON.stringify({
              action,
              runId: w.runId,
              revision: w.revision,
              ids: w.containers.map((c) => c.id),
              confirm: action === "discard" ? w.runId : "",
            }),
          });
          if (res?.outcome === "queued") queued++;
          else if (res?.outcome === "completed") done++;
          else reason = label("unconfirmed");
        } catch (e) {
          reason = message(e);
        } finally {
          clearTimeout(timer);
        }
      }
    } finally {
      busy.current = false;
      if (ticket === epoch.current) {
        setWorking(false);
        if (submitted)
          void refresh(
            machine,
            false,
            [
              label("completed") + " " + done,
              label("queued") + " " + queued,
              label("unconfirmed") + " " + (list.length - done - queued),
              reason,
            ]
              .filter(Boolean)
              .join(" · "),
          );
      }
    }
  }
  return (
    <>
      <div className="rc-head">
        <h2>{t("资源管理", "Resources")}</h2>
        {machines.length > 0 && (
          <select
            data-rc="machine"
            aria-label={t("执行机器", "Runner")}
            value={machine}
            disabled={working}
            onChange={(e) => {
              selectTab("containers");
              void refresh(e.target.value);
            }}
          >
            {machines.map((m) => (
              <option value={m.id} key={m.id}>
                {m.id === "platform-local"
                  ? t("本地工作区", "Local worker")
                  : m.name || m.id}
                {m.status !== "online" ? " · " + label("offline") : ""}
              </option>
            ))}
          </select>
        )}
        <span role="status" data-rc="status">
          {progress}
        </span>
        <button
          type="button"
          data-rc="refresh"
          className={button}
          disabled={working}
          onClick={() => (machine ? void refresh(machine) : void open())}
        >
          {t("刷新", "Refresh")}
        </button>
        <button
          type="button"
          data-rc="sizes"
          className={button}
          disabled={working || !data}
          onClick={() => void refresh(machine, true)}
        >
          {t("扫描磁盘大小", "Measure disk usage")}
        </button>
        <button
          type="button"
          data-rc="close"
          className={button}
          onClick={host.close}
        >
          {t("收起", "Close")}
        </button>
      </div>
      {error && <p role="alert">{error}</p>}
      {history && (
        <>
          <h3>{label("events")}</h3>
          <History events={history} host={host} />
        </>
      )}
      {data && (
        <div inert={working} aria-busy={working}>
          <InventoryView {...{ host, data, tab, selectTab, act }} />
        </div>
      )}
    </>
  );
}

export function mount(node: HTMLElement, host: Host) {
  const root = createRoot(node);
  flushSync(() => root.render(<Console host={host} />));
  return { dispose: () => root.unmount() };
}
