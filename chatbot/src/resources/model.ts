export type T = (zh: string, en: string) => string;
export type Machine = { id: string; name: string; status: string };
export type Action = "release" | "archive" | "discard";
export type Tab = "containers" | "workspaces" | "events";
type Measurement = { cpu?: number; memory?: number; writable?: number };
type Container = Measurement & {
  id: string;
  name: string;
  created?: string;
  state: string;
};
type Workspace = {
  runId: string;
  exists: boolean;
  containers: Container[];
  bytes?: number;
  busy?: boolean;
};
type State = Partial<Record<Action, boolean>> & {
  revision?: number;
  status?: string;
  project?: string;
  issue?: number;
  user?: number;
  task?: string;
  failure?: string;
  saved?: string;
  lastUsed?: string;
};
export type Entry = {
  at: string;
  runId: string;
  userId?: number;
  action: string;
  outcome: string;
};
export type Inventory = {
  machine: {
    at: string;
    cores: number;
    load?: string;
    cpu?: number;
    disk?: number;
    free?: number;
    memory?: number;
    available?: number;
    workspaces?: Workspace[];
    partial?: boolean;
  };
  runs: Record<string, State>;
  tasks: { running?: number; leased?: number; queued?: number };
  limit: number;
  events?: Entry[];
};
export interface Host {
  machine?: Machine;
  t: T;
  user: (id?: number) => string;
  request: <R>(
    url: string,
    options?: RequestInit & { timeoutMs?: number; silent?: boolean },
  ) => Promise<R>;
  confirm: (options: {
    title: string;
    message: string;
    isDanger: boolean;
    confirmText: string;
  }) => Promise<boolean>;
  prompt: (options: {
    title: string;
    label: string;
    message: string;
  }) => Promise<string | null>;
  close: () => void;
}
export function bytes(value?: number) {
  if (value == null || value < 0) return "—";
  const unit = Math.min(4, Math.floor(Math.log2(Math.max(1, value)) / 10));
  return (
    (value / 1024 ** unit).toFixed(unit === 0 ? 0 : unit === 1 ? 1 : 2) +
    " " +
    ["B", "KiB", "MiB", "GiB", "TiB"][unit]
  );
}
export const percent = (n?: number) => (n == null ? "—" : n.toFixed(1) + "%");
export const date = (v?: string) =>
  v && Date.parse(v) > 0 ? new Date(v).toLocaleString() : "—";
export function sum(values: (number | undefined)[]) {
  if (!values.length || values.some((v) => v == null || v < 0))
    return undefined;
  return values.reduce<number>((s, v) => s + (v ?? 0), 0);
}
export function buildRows(data: Inventory, user: Host["user"]) {
  return (data.machine.workspaces ?? []).map((w) => {
    const s = data.runs[w.runId] ?? {};
    const containers = w.containers ?? [];
    const last = Date.parse(s.lastUsed ?? "");
    const minutes =
      last > 0
        ? Math.max(0, Math.floor((Date.parse(data.machine.at) - last) / 60000))
        : undefined;
    const activity = w.busy ? "busy" : s.task || s.status || "unknown";
    const owner = user(s.user);
    const known = !w.busy && Number.isInteger(s.revision);
    const text = [
      s.project,
      s.issue,
      w.runId,
      owner,
      ...containers.flatMap((c) => [c.id, c.name]),
    ]
      .join(" ")
      .toLowerCase();
    return {
      ...w,
      ...s,
      containers,
      minutes,
      activity,
      owner,
      text,
      release: known && !!s.release && containers.length > 0,
      archive: known && !!s.archive && w.exists,
      discard: known && !!s.discard && w.exists,
      cpu: sum(containers.map((c) => c.cpu)),
      memory: sum(containers.map((c) => c.memory)),
      writable: sum(containers.map((c) => c.writable)),
    };
  });
}
export type Row = ReturnType<typeof buildRows>[number];
export type Sort = "memory" | "cpu" | "minutes" | "bytes" | "writable";
export type Filters = {
  search: string;
  status: string;
  idle: string;
  sort: Sort;
};
export const active = (row: Row) =>
  ["busy", "leased", "running"].includes(row.activity);
export function visible(rows: Row[], tab: Tab, filters: Filters) {
  const { sort, status, search } = filters;
  const idle = Number(filters.idle);
  const containers = tab === "containers";
  return rows
    .filter(
      (w) =>
        (containers ? w.containers.length : w.exists) &&
        (!idle || (!active(w) && (w.minutes ?? -1) >= idle)) &&
        (!status ||
          status === w.activity ||
          (status === "error" && w.failure) ||
          (status === "eligible" && (containers ? w.release : w.archive))) &&
        w.text.includes(search.trim().toLowerCase()),
    )
    .sort(
      (a, b) =>
        (b[sort] ?? -1) - (a[sort] ?? -1) || a.runId.localeCompare(b.runId),
    );
}
export function language(t: T) {
  const labels: Record<string, string> = {
    containers: t("容器", "Containers"),
    workspaces: t("工作区", "Workspaces"),
    events: t("回收记录", "History"),
    release: t("仅回收容器", "Release containers"),
    archive: t("归档并清理", "Archive and clean"),
    discard: t("强制清理", "Discard files"),
    leased: t("已分配", "Leased"),
    queued: t("等待调度", "Queued"),
    running: t("执行中", "Running"),
    waiting: t("等待中", "Waiting"),
    succeeded: t("成功", "Succeeded"),
    cancelled: t("已取消", "Cancelled"),
    failed: t("失败", "Failed"),
    paused: t("暂停", "Paused"),
    cleanup: t("清理中", "Cleanup"),
    success: t("已完成", "Completed"),
    canceled: t("已取消", "Canceled"),
    busy: t("使用中", "Busy"),
    unknown: t("归属未确认", "Unmatched"),
    pending: t("处理中", "Pending"),
    completed: t("已完成", "Completed"),
    unconfirmed: t("结果待核对", "Unconfirmed"),
    idle: t("空闲", "Idle"),
    exited: t("已停止", "Exited"),
    limit: t("归档超限", "Archive too large"),
    count: t("文件数超限", "Too many files"),
    disk: t("磁盘空间不足", "Out of disk space"),
    permission: t("归档权限不足", "Permission denied"),
    timeout: t("归档超时", "Archive timeout"),
    offline: t("执行机器不可用", "Runner offline"),
    checkpoint: t("归档失败", "Archive failed"),
  };
  return (s: string) => (Object.hasOwn(labels, s) ? labels[s] : s);
}
