import { useEffect, useRef, useState } from "react";
import type { Host } from "./client";
export type Task = {
  id: string;
  title: string;
  description?: string;
  agentId?: string;
  userId?: number;
  dependsOn?: string[];
  status:
    | "blocked"
    | "ready"
    | "running"
    | "failed"
    | "human"
    | "review"
    | "done";
  runId?: string;
  runStatus?: string;
  output?: string;
  error?: string;
  question?: boolean;
  artifacts?: { id: string; name: string; path: string; size: number }[];
};
export type Room = {
  issueId: string;
  projectId: string;
  revision: number;
  canWrite: boolean;
  hasMore?: boolean;
  autoHandoff?: boolean;
  handoffs?: Record<
    string,
    { taskId: string; digest: string; others?: number }
  >;
  actorId: number;
  agents: { id: string; name: string; description?: string }[];
  people: { id: number; name: string }[];
  agentIds: string[];
  userIds: number[];
  tasks: Task[];
  messages: {
    id: string;
    kind: "human" | "agent" | "system";
    userId?: number;
    agentId?: string;
    name: string;
    text: string;
    taskId?: string;
    runId?: string;
    createdAt: string;
  }[];
};
type Owner = { agentId: string } | { userId: number };
export type Command =
  | { action: "coordinate"; enabled: boolean }
  | {
      action: "approve_next";
      taskId: string;
      nextTaskId: string;
      handoffDigest: string;
      text: string;
    }
  | { action: "team"; agentIds: string[]; userIds: number[] }
  | { action: "message"; text: string; taskId?: string }
  | { action: "ask"; text: string; agentId: string; taskId?: string }
  | ({
      action: "task";
      title: string;
      description: string;
      dependsOn: string[];
    } & Owner)
  | ({ action: "assign"; taskId: string } & Owner)
  | { action: "start"; taskId: string }
  | {
      action: "approve" | "reject" | "takeover" | "submit";
      taskId: string;
      text: string;
    };
export type Save = (cmd: Command, revision?: number) => Promise<boolean>;

// The room is keyed by issue. Poll only while visible, and never apply an
// older GET after a write. A stale edit requires a new explicit submission.
export function useRoom(host: Host, id: string) {
  const { request, t } = host;
  const url = "/api/issues/" + encodeURIComponent(id) + "/squad";
  const [data, set] = useState<Room>();
  const [error, fail] = useState("");
  const [notice, notify] = useState("");
  const [busy, writing] = useState(false);
  const [tick, refresh] = useState(0);
  const [loadingOlder, setLoadingOlder] = useState(false);
  const lock = useRef(false);
  const epoch = useRef(0);
  const snapshot = useRef<Room | undefined>(undefined);
  function invalidate() {
    snapshot.current = undefined;
    set(undefined);
  }

  const retry = () => refresh((x) => x + 1);
  function receive(value: unknown) {
    const next = value as Room;
    if (next.issueId !== id || next.projectId !== host.active)
      throw Error(
        t("需求与当前项目不匹配", "Issue is outside the active project"),
      );
    next.agentIds ??= [];
    next.userIds ??= [];
    next.tasks ??= [];
    next.messages ??= [];
    next.agents ??= [];
    next.people ??= [];
    if (!snapshot.current || snapshot.current.revision <= next.revision) {
      const previous = snapshot.current;
      // Poll returns a bounded tail. Retain the contiguous prefix the reader
      // loaded by hand, but never stitch together two disjoint windows.
      if (
        previous &&
        previous.actorId === next.actorId &&
        previous.projectId === next.projectId &&
        next.hasMore &&
        next.messages.length
      ) {
        const start = previous.messages.findIndex(
          (m) => m.id === next.messages[0].id,
        );
        if (start >= 0) {
          next.messages = [
            ...previous.messages.slice(0, start),
            ...next.messages,
          ];
          next.hasMore = previous.hasMore;
        }
      }
      snapshot.current = next;
      set(next);
    }
    fail("");
  }
  async function older() {
    const head = data?.messages[0]?.id;
    if (!data?.hasMore || loadingOlder || !head) return;
    setLoadingOlder(true);
    try {
      const page = (await request(url + "?before=" + encodeURIComponent(head), {
        silent: true,
      })) as Pick<Room, "messages" | "hasMore">;
      const current = snapshot.current;
      if (
        current &&
        current.messages[0]?.id === head &&
        current.actorId === data.actorId
      ) {
        const next = {
          ...current,
          messages: [...(page.messages || []), ...current.messages],
          hasMore: !!page.hasMore,
        };
        snapshot.current = next;
        set(next);
      }
    } catch (e) {
      if ([401, 403, 404].includes((e as { status: number }).status))
        invalidate();
      fail((e as Error).message);
    } finally {
      setLoadingOlder(false);
    }
  }
  const running = !!data?.tasks.some((task) => task.status === "running");
  useEffect(() => {
    const ctrl = new AbortController();
    let checks = 0;
    let timer: number,
      reading = false;
    async function read() {
      if (reading || ctrl.signal.aborted || document.hidden || lock.current)
        return;
      const ticket = epoch.current;
      reading = true;
      try {
        const previous = snapshot.current;
        // Refresh the role directory periodically even when the issue is unchanged.
        const path =
          previous && checks++ % 12 !== 0
            ? url + "?since=" + previous.revision
            : url;
        const opts = { silent: true, signal: ctrl.signal };
        let raw = (await request(path, opts)) as Room & { unchanged?: boolean };
        if (ctrl.signal.aborted || ticket !== epoch.current) return;
        if (raw.unchanged) {
          if (
            previous &&
            previous.actorId === raw.actorId &&
            previous.canWrite === raw.canWrite &&
            raw.projectId === previous.projectId &&
            raw.issueId === id &&
            raw.revision === previous.revision
          ) {
            fail("");
            return;
          }
          invalidate();
          raw = (await request(url, opts)) as Room;
        }
        if (!ctrl.signal.aborted && ticket === epoch.current) receive(raw);
      } catch (e) {
        if (!ctrl.signal.aborted && ticket === epoch.current) {
          if ([403, 404, 401].includes((e as { status: number }).status))
            invalidate();
          fail((e as Error).message);
        }
      } finally {
        reading = false;
        if (!ctrl.signal.aborted)
          timer = window.setTimeout(read, running ? 3000 : 8000);
      }
    }
    function visible() {
      clearTimeout(timer);
      if (!document.hidden) void read();
    }
    void read();
    document.addEventListener("visibilitychange", visible);
    return () => {
      ctrl.abort();
      clearTimeout(timer);
      document.removeEventListener("visibilitychange", visible);
    };
  }, [url, tick, running, request]);
  const save: Save = async (cmd, revision = data?.revision) => {
    if (!data || lock.current) return false;
    lock.current = true;
    epoch.current++;
    writing(true);
    notify("");
    try {
      const raw = await request(url, {
        method: "POST",
        silent: true,
        signal: AbortSignal.timeout(45000),
        body: JSON.stringify({ ...cmd, revision }),
      });
      receive(raw);
      return true;
    } catch (e) {
      const err = e as Error & { status?: number };
      if (err.status === 403 || err.status === 401) invalidate();
      notify(
        err.status === 409
          ? t(
              "其他成员已更新进度。请核对最新内容再提交。",
              "Someone updated this room. Review changes before resubmitting.",
            )
          : err.name === "TimeoutError"
            ? t(
                "提交超时。请刷新核对结果后再试。",
                "Request timed out. Refresh and check the result before retrying.",
              )
            : err.message,
      );
      return false;
    } finally {
      lock.current = false;
      writing(false);
      retry();
    }
  };
  return {
    data,
    error,
    notice,
    notify,
    busy,
    save,
    retry,
    older,
    loadingOlder,
  };
}
