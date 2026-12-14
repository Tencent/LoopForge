import { useMemo, useState } from "react";
import {
  active,
  buildRows,
  bytes,
  date,
  language,
  percent,
  sum,
  visible,
} from "./model";
import type {
  Action,
  Entry,
  Filters,
  Host,
  Inventory,
  Row,
  Sort,
  Tab,
} from "./model";

type Act = (action: Action, list: Row[]) => void;
type View = {
  host: Host;
  data: Inventory;
  tab: Tab;
  selectTab: (tab: Tab) => void;
  act: Act;
};
const button = "button small ghost";

export function History({ events, host }: { events: Entry[]; host: Host }) {
  const { t, user } = host,
    label = language(t);
  if (!events.length)
    return (
      <p className="rc-empty">{t("还没有回收记录", "No cleanup history")}</p>
    );
  return (
    <div className="rc-grid rc-history">
      <table>
        <thead>
          <tr>
            {[
              t("时间", "Time"),
              t("操作人", "Operator"),
              "Run",
              t("操作", "Action"),
              t("结果", "Outcome"),
            ].map((k) => (
              <th key={k}>{k}</th>
            ))}
          </tr>
        </thead>
        <tbody>
          {events.map((e, i) => (
            <tr key={i}>
              <td data-col={t("时间", "Time")}>{date(e.at)}</td>
              <td data-col={t("操作人", "Operator")}>
                {e.userId ? user(e.userId) : t("执行机器", "Runner")}
              </td>
              <td data-col={t("运行", "Run")}>{e.runId}</td>
              <td data-col={t("操作", "Action")}>{label(e.action)}</td>
              <td data-col={t("结果", "Outcome")}>{label(e.outcome)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

export function InventoryView({ host, data, tab, selectTab, act }: View) {
  const { t, user } = host,
    label = language(t);
  const rows = useMemo(() => buildRows(data, user), [data, user]);
  const m = data.machine,
    tasks = data.tasks ?? {};
  const used = (tasks.running ?? 0) + (tasks.leased ?? 0);
  const counts = {
    containers: rows.reduce((n, w) => n + w.containers.length, 0),
    workspaces: rows.filter((w) => w.exists).length,
    events: data.events?.length ?? 0,
  };
  const live = rows.flatMap((w) =>
    w.containers.filter((c) => c.state === "running"),
  );
  const capacity = data.limit > 0;
  const localNote = live.length
    ? t("运行中容器合计", "Running containers")
    : t("没有运行中的容器", "No active containers");
  const stats = [
    [
      capacity ? t("任务并发", "Tasks") : t("运行中容器", "Running containers"),
      capacity ? used + " / " + data.limit : live.length,
      capacity
        ? t("排队", "Queued") + " " + (tasks.queued ?? 0)
        : t("工作区", "Workspaces") + " " + counts.workspaces,
    ],
    [
      t("可回收容器", "Reclaimable"),
      rows
        .filter((w) => w.release)
        .reduce((n, w) => n + w.containers.length, 0),
      t("容器总数", "Total") + " " + counts.containers,
    ],
    [
      m.cpu == null
        ? t("容器 CPU", "Container CPU")
        : t("主机 CPU", "Host CPU"),
      percent(m.cpu ?? (live.length ? sum(live.map((c) => c.cpu)) : 0)),
      m.cpu == null
        ? localNote
        : m.cores + t(" 核", " cores") + (m.load ? " · " + m.load : ""),
    ],
    [
      m.memory
        ? t("可用内存", "Free memory")
        : t("容器内存", "Container memory"),
      bytes(
        m.memory
          ? m.available
          : live.length
            ? sum(live.map((c) => c.memory))
            : 0,
      ),
      m.memory ? t("共", "Total") + " " + bytes(m.memory) : localNote,
    ],
    [
      t("可用磁盘", "Free disk"),
      bytes(m.free),
      t("共", "Total") + " " + bytes(m.disk || undefined),
    ],
  ];
  return (
    <div data-rc="body">
      <div className="rc-stats">
        {stats.map(([key, value, note]) => (
          <div key={key}>
            <small>{key}</small>
            <b>{value}</b>
            <small>{note}</small>
          </div>
        ))}
      </div>
      <div className="rc-tabs">
        {(["containers", "workspaces", "events"] as const).map((key) => (
          <button
            type="button"
            className={button}
            key={key}
            data-rc={key}
            aria-pressed={tab === key}
            onClick={() => selectTab(key)}
          >
            {label(key)} <span>{counts[key]}</span>
          </button>
        ))}
      </div>
      {tab === "events" ? (
        <History host={host} events={data.events ?? []} />
      ) : (
        <Listing key={tab} {...{ host, rows, tab, act }} />
      )}
    </div>
  );
}

const pageSize = 30;
function Listing({
  host,
  rows,
  tab,
  act,
}: {
  host: Host;
  rows: Row[];
  tab: Tab;
  act: Act;
}) {
  const { t } = host,
    label = language(t);
  const containers = tab === "containers",
    action = containers ? "release" : "archive",
    size = containers ? "writable" : "bytes";
  const [filters, set] = useState<Filters>({
    search: "",
    status: "",
    idle: "",
    sort: "memory",
  });
  const [page, setPage] = useState(0);
  const [picked, pick] = useState(new Set<string>());
  const filtered = useMemo(
    () => visible(rows, tab, filters),
    [rows, tab, filters],
  );
  const list = filtered.slice(page * pageSize, (page + 1) * pageSize);
  const chosen = list.filter((w) => picked.has(w.runId) && w[action]);
  const cs = chosen.flatMap((w) => w.containers);
  function update(change: Partial<Filters>) {
    set({ ...filters, ...change });
    jump(0);
  }
  function jump(to: number) {
    setPage(to);
    pick(new Set());
  }
  function toggle(id: string) {
    const next = new Set(picked);
    if (next.has(id)) next.delete(id);
    else next.add(id);
    pick(next);
  }
  const cols = [
    t("项目与运行", "Project and run"),
    t("状态", "Status"),
    t("空闲时间", "Idle"),
    ...(containers
      ? [
          t("容器", "Container"),
          "CPU",
          t("内存", "Memory"),
          t("可写层", "Writable"),
        ]
      : [
          t("文件大小", "Size"),
          t("最近使用", "Last used"),
          t("归档", "Checkpoint"),
        ]),
    t("操作", "Action"),
  ];
  return (
    <>
      <p className="rc-guide">
        {containers
          ? t(
              "仅回收容器会保留工作区文件，浏览器会话将结束。",
              "Releasing containers keeps files and ends browser sessions.",
            )
          : t(
              "归档成功后才清理文件。使用中的工作区受保护。",
              "Cleanup requires a saved archive. Active workspaces are protected.",
            )}
      </p>
      <div className="rc-filters">
        <input
          type="search"
          data-rc="search"
          placeholder={t(
            "搜索项目、用户、运行或容器",
            "Search projects, users, runs and containers",
          )}
          aria-label={t("搜索资源", "Search resources")}
          value={filters.search}
          onChange={(e) => update({ search: e.target.value })}
        />
        <select
          data-rc="filter"
          aria-label={t("状态", "Status")}
          value={filters.status}
          onChange={(e) => update({ status: e.target.value })}
        >
          <option value="">{t("全部状态", "All states")}</option>
          <option value="error">{t("归档失败", "Archive failed")}</option>
          <option value="eligible">{t("可回收", "Reclaimable")}</option>
          {[...new Set(rows.map((w) => w.activity))].map((k) => (
            <option value={k} key={k}>
              {label(k)}
            </option>
          ))}
        </select>
        <select
          data-rc="sort"
          aria-label={t("降序排列", "Sort descending")}
          value={filters.sort}
          onChange={(e) => update({ sort: e.target.value as Sort })}
        >
          <option value="memory">{t("内存", "Memory")} ↓</option>
          <option value="cpu">CPU ↓</option>
          <option value={size}>{t("磁盘", "Disk")} ↓</option>
          <option value="minutes">{t("空闲时间", "Idle time")} ↓</option>
        </select>
        <label>
          {t("空闲至少", "Idle for")}{" "}
          <input
            type="number"
            data-rc="idle"
            min={0}
            value={filters.idle}
            onChange={(e) => update({ idle: e.target.value })}
          />{" "}
          {t("分钟", "min")}
        </label>
      </div>
      {list.length === 0 ? (
        <p className="rc-empty">
          {filters.search || filters.status || filters.idle
            ? t("没有匹配的资源", "No matching resources")
            : containers
              ? t(
                  "这台机器当前没有容器。可在工作区查看保留的文件。",
                  "No containers. Check Workspaces for retained files.",
                )
              : t("这台机器当前没有工作区", "No workspaces on this machine")}
        </p>
      ) : (
        <>
          <div className="rc-bulk" data-rc="bulk">
            <button
              className={button}
              data-rc="select"
              disabled={!list.some((w) => w[action])}
              onClick={() =>
                pick(new Set(list.filter((w) => w[action]).map((w) => w.runId)))
              }
            >
              {t("选择本页可回收项", "Select eligible on page")}
            </button>
            {chosen.length > 0 && (
              <>
                <button
                  className={button}
                  data-rc="clear"
                  onClick={() => pick(new Set())}
                >
                  {t("清空", "Clear")}
                </button>
                <button
                  className="button small"
                  data-rc={action}
                  onClick={() => act(action, chosen)}
                >
                  {label(action)} ({chosen.length})
                </button>
                <small>
                  {t("已选内存", "Selected memory")}{" "}
                  {bytes(sum(cs.map((c) => c.memory)))} · {t("磁盘", "Disk")}{" "}
                  {bytes(sum(chosen.map((w) => w[size])))}
                </small>
              </>
            )}
            {filtered.length > pageSize && (
              <div className="rc-pages">
                <button
                  className={button}
                  disabled={!page}
                  onClick={() => jump(page - 1)}
                >
                  {t("上一页", "Previous")}
                </button>
                {page + 1} / {Math.ceil(filtered.length / pageSize)}
                <button
                  className={button}
                  disabled={(page + 1) * pageSize >= filtered.length}
                  onClick={() => jump(page + 1)}
                >
                  {t("下一页", "Next")}
                </button>
              </div>
            )}
          </div>
          <div className="rc-grid" data-rc="table">
            <table>
              <thead>
                <tr>
                  {cols.map((k) => (
                    <th key={k}>{k}</th>
                  ))}
                </tr>
              </thead>
              {list.map((w) => {
                const items = containers ? w.containers : [null],
                  span = items.length;
                return (
                  <tbody key={w.runId}>
                    {items.map((c, index) => (
                      <tr key={w.runId + "-" + c?.id}>
                        {!index && (
                          <>
                            <td data-col={cols[0]} rowSpan={span}>
                              <label>
                                <input
                                  type="checkbox"
                                  data-pick={w.runId}
                                  checked={picked.has(w.runId)}
                                  disabled={!w[action]}
                                  onChange={() => toggle(w.runId)}
                                  aria-label={
                                    t("选择", "Select") + " " + w.runId
                                  }
                                />{" "}
                                {w.project}
                                {w.issue ? " #" + w.issue : ""}
                              </label>
                              <a href={"#/runs/" + encodeURIComponent(w.runId)}>
                                {w.runId}
                              </a>
                              {w.owner && w.owner !== "—" && (
                                <small>
                                  {t("用户", "User")} · {w.owner}
                                </small>
                              )}
                            </td>
                            <td data-col={cols[1]} rowSpan={span}>
                              <span
                                className="rc-state"
                                data-active={active(w)}
                              >
                                {label(w.activity)}
                              </span>
                              {containers && w.failure && (
                                <small>{label(w.failure)}</small>
                              )}
                            </td>
                            <td data-col={cols[2]} rowSpan={span}>
                              {active(w) || w.minutes == null
                                ? "—"
                                : w.minutes === 0
                                  ? t("刚刚", "Just now")
                                  : w.minutes + t(" 分钟", " min")}
                            </td>
                          </>
                        )}
                        {c ? (
                          <>
                            <td data-col={cols[3]}>
                              <b>
                                {c.name.endsWith("-browser")
                                  ? t("浏览器", "Browser")
                                  : c.name.endsWith("-scripts")
                                    ? t("脚本", "Scripts")
                                    : t("主容器", "Main")}{" "}
                                · {c.name}
                              </b>
                              <small>
                                {label(c.state)} · {c.id.slice(0, 12)} ·{" "}
                                {date(c.created)}
                              </small>
                            </td>
                            <td data-col={cols[4]}>{percent(c.cpu)}</td>
                            <td data-col={cols[5]}>{bytes(c.memory)}</td>
                            <td data-col={cols[6]}>{bytes(c.writable)}</td>
                          </>
                        ) : (
                          <>
                            <td data-col={cols[3]}>{bytes(w.bytes)}</td>
                            <td data-col={cols[4]}>{date(w.lastUsed)}</td>
                            <td data-col={cols[5]}>
                              {w.failure ? label(w.failure) : date(w.saved)}
                            </td>
                          </>
                        )}
                        {!index && (
                          <td data-col={cols[cols.length - 1]} rowSpan={span}>
                            {w[action] ? (
                              <button
                                className={button}
                                data-rc={action}
                                data-id={w.runId}
                                onClick={() => act(action, [w])}
                              >
                                {label(action)}
                              </button>
                            ) : (
                              "—"
                            )}
                            {!containers && w.discard && (
                              <button
                                className={button}
                                data-rc="discard"
                                data-id={w.runId}
                                onClick={() => act("discard", [w])}
                              >
                                {label("discard")}
                              </button>
                            )}
                          </td>
                        )}
                      </tr>
                    ))}
                  </tbody>
                );
              })}
            </table>
          </div>
        </>
      )}
    </>
  );
}
