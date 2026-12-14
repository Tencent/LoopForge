import React from "react";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { Connections } from "../src/integrations/Connections";
import { TrackerDialog } from "../src/integrations/TrackerDialog";
afterEach(cleanup);
const t = (zh) => zh;
const services = [
  {
    id: "gitlab",
    name: "GitLab",
    kind: "tracker",
    configured: true,
    capabilities: ["import", "fields"],
  },
];
function host(request) {
  return {
    request,
    t,
    active: "P",
    projects: [{ id: "P", name: "新项目" }],
    go: vi.fn(),
  };
}
function modal(request, props = {}) {
  const options = {
    t,
    request,
    projectId: "P",
    provider: "gitlab",
    onSaved: vi.fn(),
    lock: vi.fn(),
    close: vi.fn(),
    current: () => true,
    ...props,
  };
  render(<TrackerDialog {...options} />);
  return options;
}
test("viewer sees bindings but cannot import or configure", async () => {
  const h = host(async () => ({
    projectId: "P",
    canWrite: false,
    canManage: false,
    services,
  }));
  render(<Connections host={h} />);
  await screen.findByText("GitLab");
  expect(screen.queryByText("导入")).toBeNull();
  fireEvent.click(screen.getByText("接入说明"));
  await screen.findByText("AGENTFLOW_GITLAB_CONNECTIONS_FILE");
  expect(h.go).not.toHaveBeenCalled();
});
test("catalog fails closed on project changes and can retry", async () => {
  let id = "other";
  const h = host(async () => ({ projectId: id, canWrite: true, services }));
  render(<Connections host={h} />);
  await screen.findByRole("alert");
  expect(screen.queryByText("GitLab")).toBeNull();
  id = "P";
  fireEvent.click(screen.getByText("重试"));
  fireEvent.click(await screen.findByText("导入"));
  expect(h.go).toHaveBeenCalledWith("gitlab");
});
test("pending catalog request is cancelled before the resource tab renders", async () => {
  let signal;
  const h = host((url, o) => {
    if (url.includes("integrations")) {
      signal = o.signal;
      return new Promise(() => {});
    }
    return Promise.resolve({ projectId: "P", canAttach: false, resources: [] });
  });
  render(<Connections host={h} />);
  fireEvent.click(screen.getByText("执行资源"));
  await screen.findByText("接入已有 OpenSandbox");
  expect(signal.aborted).toBe(true);
  expect(screen.queryByText("签发一次性凭据")).toBeNull();
});
test("sandbox ID change invalidates consent and a ticket never appears in markup", async () => {
  const requests = [];
  const h = host(async (url, options) => {
    if (!options.body)
      return {
        projectId: "P",
        canAttach: true,
        attachmentConfigured: true,
        resources: [],
      };
    const body = JSON.parse(options.body);
    requests.push(body);
    return {
      projectIds: ["P"],
      runnerId: "R",
      pool: "pool",
      sandboxId: body.sandboxId,
      ...(body.issueTicket
        ? {
            ticket: "sensitive-ticket",
            ticketExpiresAt: new Date(Date.now() + 60000).toISOString(),
          }
        : {}),
    };
  });
  render(<Connections host={h} />);
  fireEvent.click(screen.getByText("执行资源"));
  const input = await screen.findByLabelText("沙箱 ID");
  fireEvent.change(input, { target: { value: "one" } });
  fireEvent.click(screen.getByText("检查沙箱"));
  await screen.findByText("签发一次性凭据");
  fireEvent.change(input, { target: { value: "two" } });
  expect(screen.queryByText("签发一次性凭据")).toBeNull();
  fireEvent.click(screen.getByText("检查沙箱"));
  fireEvent.click(await screen.findByText("签发一次性凭据"));
  await screen.findByText("复制接入凭据");
  expect(requests.map((x) => [x.sandboxId, x.issueTicket])).toEqual([
    ["one", false],
    ["two", false],
    ["two", true],
  ]);
  expect(document.body.innerHTML).not.toContain("sensitive-ticket");
  fireEvent.click(screen.getByText("关闭"));
  expect(screen.queryByText("复制接入凭据")).toBeNull();
});
test("imports only selected immutable keys, discards edits when searching", async () => {
  const request = vi.fn(async (path) =>
    path.endsWith("preview")
      ? {
          items: [
            { key: "43", revision: "r", title: "数据导出", status: "open" },
          ],
          next: "next",
        }
      : { created: 1, updated: 0, unchanged: 0 },
  );
  const ui = modal(request);
  fireEvent.click(await screen.findByRole("checkbox"));
  expect(screen.getByText("下一页").disabled).toBe(true);
  fireEvent.change(screen.getByRole("textbox"), { target: { value: "9" } });
  expect(screen.getByText("导入 (0)").disabled).toBe(true);
  fireEvent.change(screen.getByRole("textbox"), { target: { value: "" } });
  fireEvent.click(screen.getByRole("checkbox"));
  fireEvent.click(screen.getByText("导入 (1)"));
  await waitFor(() => expect(ui.close).toHaveBeenCalledOnce());
  expect(JSON.parse(request.mock.calls[1][1].body)).toEqual({
    projectId: "P",
    selected: [{ key: "43", revision: "r" }],
  });
});
const preview = {
  provider: "gitlab",
  key: "43",
  revision: "abc",
  changes: [{ field: "title", before: "旧标题", after: "新标题" }],
};
test("only a confirmation sends the revision; conflicts force another preview", async () => {
  const request = vi.fn(async (path) => {
    if (path.endsWith("preview")) return preview;
    throw new Error("需要重新核对");
  });
  const ui = modal(request, { issueId: "i" });
  await screen.findByText("旧标题");
  await screen.findByText("新标题");
  expect(request).toHaveBeenCalledTimes(1);
  fireEvent.click(screen.getByText("确认回写 GitLab"));
  await screen.findByRole("alert");
  expect(screen.queryByText("确认回写 GitLab")).toBeNull();
  expect(request.mock.calls[1][0]).toBe("/api/issues/i/tracker-push");
  expect(JSON.parse(request.mock.calls[1][1].body)).toEqual({
    projectId: "P",
    confirmed: true,
    revision: "abc",
  });
  expect(ui.onSaved).not.toHaveBeenCalled();
  fireEvent.click(screen.getByText("重新预览"));
  await screen.findByText("确认回写 GitLab");
  expect(request).toHaveBeenCalledTimes(3);
});
test("changed project prevents a pending confirmation", async () => {
  let current = true;
  const request = vi.fn(async () => preview);
  modal(request, { issueId: "i", current: () => current });
  await screen.findByText("确认回写 GitLab");
  current = false;
  fireEvent.click(screen.getByText("确认回写 GitLab"));
  await screen.findByRole("alert");
  expect(request).toHaveBeenCalledOnce();
});

test("global repository polling is only offered to platform administrators", async () => {
  const h = host(async () => ({
    projectId: "P",
    canWrite: true,
    canManage: true,
    services: [
      {
        id: "github",
        name: "GitHub",
        kind: "repository",
        capabilities: ["schedule"],
        repositories: 1,
        configured: true,
      },
    ],
  }));
  const page = render(<Connections host={h} />);
  await screen.findByText("GitHub");
  expect(screen.queryByText("全局同步设置")).toBeNull();
  page.rerender(<Connections host={{ ...h, admin: true }} />);
  fireEvent.click(await screen.findByText("全局同步设置"));
  expect(h.go).toHaveBeenCalledWith("trackerSync");
});

test("GitHub previews the linked issue and requires explicit confirmation", async () => {
  const request = vi.fn(async (url) =>
    url.endsWith("preview")
      ? { ...preview, provider: "github", key: "example/repo#7" }
      : { provider: "github", synced: true },
  );
  const ui = modal(request, { provider: "github", issueId: "gh-repo-7" });
  const confirm = await screen.findByText("确认回写 GitHub");
  expect(request.mock.calls.map(([url]) => url)).toEqual([
    "/api/issues/gh-repo-7/tracker-preview",
  ]);
  fireEvent.click(confirm);
  await waitFor(() => expect(ui.onSaved).toHaveBeenCalledOnce());
  expect(request.mock.calls[1][0]).toBe("/api/issues/gh-repo-7/tracker-push");
  expect(JSON.parse(request.mock.calls[1][1].body)).toEqual({
    projectId: "P",
    revision: "abc",
    confirmed: true,
  });
});
