import { useEffect, useState } from "react";

export type Project = {
  id: string;
  key: string;
  name: string;
  description?: string;
  manager: boolean;
  repositories: number;
  people: number;
};
export type Activity = {
  projectId: string;
  canWrite: boolean;
  counts: Record<string, number>;
  recent: {
    id: string;
    title: string;
    number: number;
    status: string;
    updatedAt: string | null;
  }[];
};
export type Plugin = {
  api: "loopforge/v1";
  id: string;
  version: string;
  name: string;
  description?: string;
  ui?: string;
  mcpServerId?: string;
  enabled: boolean;
  projectIds?: string[];
};
export type Manifest = Pick<
  Plugin,
  "api" | "id" | "version" | "name" | "description" | "ui" | "mcpServerId"
>;
export type Grant = { enabled: boolean; projectIds: string[] };
export type Action =
  | "squad"
  | "overview"
  | "run"
  | "agents"
  | "newProject"
  | "directory"
  | "newIssue"
  | "issues"
  | "runs"
  | "chat"
  | "repos"
  | "members"
  | "basic"
  | "plugins"
  | "approvals"
  | "aiSchedules"
  | "sops"
  | "mcp"
  | "runners"
  | "sandboxes"
  | "jira"
  | "gitlab"
  | "trackerSync"
  | "tapd"
  | "settings";
export type Host = {
  squad?: string;
  page: "workspace" | "plugins" | "integrations";
  projects: Project[];
  active: string;
  admin: boolean;
  request: (
    url: string,
    options: RequestInit & { silent: boolean },
  ) => Promise<unknown>;
  select: (id: string) => void;
  go: (action: Action, id?: string) => void;
  t: (zh: string, en: string) => string;
  status: (id: string) => string;
};

export function client(request: Host["request"]) {
  async function read<T>(path: string, signal: AbortSignal) {
    return (await request(path, { signal, silent: true })) as T;
  }
  function save(method: string, url: string, body: unknown) {
    return request(url, {
      method,
      body: JSON.stringify(body),
      silent: true,
    }) as Promise<Plugin>;
  }
  return {
    activity: (id: string, signal: AbortSignal) =>
      read<Activity>(
        "/api/projects/" + encodeURIComponent(id) + "/overview",
        signal,
      ),
    plugins: async (signal: AbortSignal, id?: string) =>
      (
        await read<{ items: Plugin[] }>(
          id
            ? "/api/projects/" + encodeURIComponent(id) + "/plugins"
            : "/api/plugins",
          signal,
        )
      ).items,
    history: async (id: string, signal: AbortSignal) =>
      (
        await read<{
          items: (Plugin & {
            actorId: number;
            updatedAt: string;
            action: string;
          })[];
        }>("/api/plugins/" + encodeURIComponent(id) + "/history", signal)
      ).items,
    install: (plugin: Manifest, grant: Grant) =>
      save("POST", "/api/plugins", { ...plugin, ...grant }),
    grant: (p: Plugin, grant: Grant) =>
      save(
        "PUT",
        "/api/plugins/" +
          encodeURIComponent(p.id) +
          "/versions/" +
          encodeURIComponent(p.version),
        grant,
      ),
  };
}

// A result belongs to both a project and a request. Never show the last
// project's rows even for the frame before React runs the next effect.
type Result<T> = { key: string; data?: T; error?: string };
export function useResource<T>(
  scope: string,
  read: (signal: AbortSignal) => Promise<T>,
) {
  const [revision, reset] = useState(0);
  const [result, commit] = useState<Result<T>>({ key: "" });
  const key = scope + "#" + revision;
  useEffect(() => {
    if (!scope) return;
    const ctrl = new AbortController();
    read(ctrl.signal).then(
      (data) => {
        if (!ctrl.signal.aborted) commit({ key, data });
      },
      (err) => {
        if (!ctrl.signal.aborted)
          commit({ key, error: err?.message || "Request failed" });
      },
    );
    return () => ctrl.abort();
  }, [key]);
  return {
    data: key === result.key ? result.data : undefined,
    error: key === result.key ? result.error : undefined,
    reload: () => reset((n) => n + 1),
  };
}

export function httpsLink(raw?: string) {
  if (!raw) return;
  try {
    const url = new URL(raw);
    if (
      url.protocol === "https:" &&
      !url.username &&
      !url.password &&
      !/[?#]/.test(raw)
    )
      return url;
  } catch {}
}
