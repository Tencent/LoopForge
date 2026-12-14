import { it, expect, vi, afterEach } from "vitest";
import {
  render,
  screen,
  fireEvent,
  cleanup,
  act,
} from "@testing-library/react";
import { Overview } from "../src/workspace/Overview";
import { Plugins, parseManifest } from "../src/workspace/Plugins";
afterEach(cleanup);
const t = (zh) => zh;
const projects = ["a", "b"].map((id) => ({
  id,
  name: "Project " + id,
  key: id,
  people: 1,
  repositories: 0,
}));
const base = {
  page: "workspace",
  t,
  projects,
  active: "a",
  admin: false,
  go: vi.fn(),
  status: t,
};
const sample = {
  api: "loopforge/v1",
  id: "release",
  version: "1.0.0",
  name: "发布检查",
  ui: "https://example.org/review",
};
const activity = (id, canWrite) => ({
  projectId: id,
  canWrite,
  counts: { todo: 1 },
  recent: [{ id: "one", title: "Issue " + id, number: 42, status: "todo" }],
});
it("cancels stale reads, enforces viewer controls and links to current details", async () => {
  let finish, signal;
  const request = (path, options) => {
    if (path.endsWith("/plugins")) return Promise.resolve({ items: [] });
    if (path.includes("/a/")) {
      signal = options.signal;
      return new Promise((resolve) => {
        finish = resolve;
      });
    }
    return Promise.resolve(activity("b", false));
  };
  const { rerender } = render(<Overview host={{ ...base, request }} />);
  rerender(<Overview host={{ ...base, request, active: "b" }} />);
  expect(signal.aborted).toBe(true);
  await act(async () => finish(activity("a", true)));
  fireEvent.click(await screen.findByText("Issue b"));
  expect(base.go).toHaveBeenCalledWith("issues", "one");
  expect(screen.queryByText("Issue a")).toBeNull();
  expect(screen.queryByText("新建需求")).toBeNull();
});
it("offers a working retry without treating an error as zero requirements", async () => {
  let first = true;
  const request = async (path) => {
    if (path.endsWith("/plugins")) return { items: [] };
    if (first) {
      first = false;
      throw Error("offline");
    }
    return activity("a", true);
  };
  render(<Overview host={{ ...base, request }} />);
  fireEvent.click(await screen.findByText("重新加载"));
  fireEvent.click(await screen.findByText("新建需求"));
  expect(base.go).toHaveBeenCalledWith("newIssue");
});
it("never reads projects for an empty account", () => {
  const request = vi.fn();
  render(<Overview host={{ ...base, projects: [], request }} />);
  fireEvent.click(screen.getByText("加入已有项目"));
  expect(base.go).toHaveBeenCalledWith("directory");
  expect(request).not.toHaveBeenCalled();
});
it("rejects untrusted grants, commands, credentials and insecure navigation", () => {
  for (const extra of [
    { projectIds: ["a"] },
    { actions: [] },
    { command: "echo" },
    { ui: "javascript:alert(1)" },
    { ui: "https://n:p@example.org" },
    { ui: "https://example.org/?key=token" },
    { ui: "https://example.org/#bad" },
  ]) {
    expect(() =>
      parseManifest(JSON.stringify({ ...sample, ...extra }), t),
    ).toThrow();
  }
});
it("does not fetch the admin list for members", () => {
  const request = vi.fn();
  render(<Plugins host={{ ...base, request }} />);
  expect(request).not.toHaveBeenCalled();
});
it("grants only the checked project and reads the saved version back", async () => {
  let body;
  const request = async (path, options) => {
    if (options.method) {
      body = JSON.parse(options.body);
      return body;
    }
    return { items: body ? [body] : [] };
  };
  render(<Plugins host={{ ...base, admin: true, request }} />);
  fireEvent.click(await screen.findByText("导入插件"));
  fireEvent.change(screen.getByRole("textbox"), {
    target: { value: JSON.stringify(sample) },
  });
  fireEvent.click(screen.getByLabelText("a · Project a"));
  fireEvent.click(screen.getByText("保存并应用"));
  await screen.findByText("管理授权");
  expect(body.projectIds).toEqual(["a"]);
  expect(body.enabled).toBe(true);
});

it("uses the same status names for the summary and individual requirements", async () => {
  const request = async (path) =>
    path.endsWith("/plugins")
      ? { items: [] }
      : {
          ...activity("a", true),
          counts: { backlog: 1, in_review: 2 },
          recent: [
            { id: "pending", title: "Pending", number: 2, status: "backlog" },
          ],
        };
  const status = (key) => ({ backlog: "待规划", in_review: "评审中" })[key];
  render(<Overview host={{ ...base, request, status }} />);
  await screen.findByText("Pending");
  expect(screen.getAllByText("待规划")).toHaveLength(2);
  expect(screen.getByText("评审中")).toBeTruthy();
});
