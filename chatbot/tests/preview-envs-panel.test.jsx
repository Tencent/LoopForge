import React from "react";
import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import PreviewEnvsPanel, { previewDeployBody, previewEnvDestroyLabel, previewEnvsBusy } from "../src/PreviewEnvsPanel.jsx";

const ready = { id: "pe-1", repositoryId: "app", status: "ready", sha: "0123456789abcdef", branch: "feature", url: "http://pe-1.example:8088", adminPassword: "pw-1" };

function mockFetch(routes) {
  const calls = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path, options = {}) => {
      const method = options.method || "GET";
      calls.push(`${method} ${path}`);
      const answer = routes[`${method} ${path}`];
      const [status, body] = typeof answer === "function" ? answer() : answer || [404, { error: "nope" }];
      return { ok: status < 300, status, json: async () => body };
    }),
  );
  return calls;
}

afterEach(() => vi.unstubAllGlobals());

test("lists environments with the preview account and publishes a preview", async () => {
  let items = [ready];
  const calls = mockFetch({
    "GET /api/assistant/sessions/conv-1/preview-envs": () => [200, { enabled: true, adminUser: "preview", items }],
    "POST /api/assistant/sessions/conv-1/preview-envs": () => {
      items = [{ ...ready, status: "deploying" }];
      return [202, { items, skipped: ["- lib：已跳过，提交 abc 中没有 .loopforge/preview/compose.yaml"] }];
    },
  });
  render(<PreviewEnvsPanel sessionId="conv-1" workspaceRunId="ws-1" />);
  expect(await screen.findByText("pw-1")).toBeInTheDocument();
  expect(screen.getByText("01234567")).toBeInTheDocument();
  expect(screen.getByText("可访问")).toBeInTheDocument();
  expect(screen.getByRole("button", { name: "打开预览" })).toBeInTheDocument();
  fireEvent.click(screen.getByRole("button", { name: "发布预览" }));
  expect(await screen.findByText(/已开始部署 1 个预览环境/)).toBeInTheDocument();
  expect(screen.getByText(/lib：已跳过/)).toBeInTheDocument();
  await waitFor(() => expect(screen.getByText("部署中")).toBeInTheDocument());
  expect(calls).toContain("POST /api/assistant/sessions/conv-1/preview-envs");
});

test("shows why publishing is unavailable and hides writes when read-only", async () => {
  mockFetch({ "GET /api/assistant/sessions/conv-2/preview-envs": [200, { enabled: false, reason: "Compose 预览环境未启用：缺少 X", items: [] }] });
  const { unmount } = render(<PreviewEnvsPanel sessionId="conv-2" workspaceRunId="ws" />);
  expect(await screen.findByText("Compose 预览环境未启用：缺少 X")).toBeInTheDocument();
  expect(screen.getByRole("button", { name: "发布预览" })).toBeDisabled();
  unmount();
  mockFetch({ "GET /api/assistant/sessions/conv-3/preview-envs": [200, { enabled: true, items: [{ ...ready, adminPassword: "" }] }] });
  render(<PreviewEnvsPanel sessionId="conv-3" workspaceRunId="ws" readOnly />);
  expect(await screen.findByText("仅项目成员可见")).toBeInTheDocument();
  expect(screen.queryByRole("button", { name: "发布预览" })).toBeNull();
  expect(screen.queryByRole("button", { name: "销毁" })).toBeNull();
});

test("reports a refused publish and destroys after confirmation", async () => {
  const calls = mockFetch({
    "GET /api/assistant/sessions/conv-4/preview-envs": [200, { enabled: true, items: [ready] }],
    "POST /api/assistant/sessions/conv-4/preview-envs": [409, { error: "预览环境 pe-1 正在部署，完成后再发布" }],
    "DELETE /api/preview-envs/pe-1": [202, { ...ready, status: "destroying" }],
  });
  render(<PreviewEnvsPanel sessionId="conv-4" workspaceRunId="ws" />);
  await screen.findByText("pw-1");
  fireEvent.click(screen.getByRole("button", { name: "发布预览" }));
  expect(await screen.findByRole("alert")).toHaveTextContent("正在部署");
  fireEvent.click(screen.getByRole("button", { name: "销毁" }));
  await act(async () => fireEvent.click(screen.getByRole("button", { name: "确认销毁" })));
  await waitFor(() => expect(calls).toContain("DELETE /api/preview-envs/pe-1"));
});

test("polls only while an environment is changing and offers destroy by state", () => {
  expect(previewEnvsBusy([{ status: "ready" }])).toBe(false);
  expect(previewEnvsBusy([{ status: "deploying" }])).toBe(true);
  const now = Date.parse("2026-11-30T12:00:00Z");
  expect(previewEnvDestroyLabel({ status: "failed" }, now)).toBe("销毁");
  expect(previewEnvDestroyLabel({ status: "destroying", lastError: "x" }, now)).toBe("重试销毁");
  expect(previewEnvDestroyLabel({ status: "deploying", updatedAt: "2026-11-30T11:59:00Z" }, now)).toBe("");
  expect(previewEnvDestroyLabel({ status: "deploying", updatedAt: "2026-11-30T10:00:00Z" }, now)).toBe("销毁");
  expect(previewEnvDestroyLabel({ status: "destroyed" }, now)).toBe("");
});

test("the side panel offers a 预览 tab that opens the conversation's environments", async () => {
  mockFetch({ "GET /api/assistant/sessions/s1/preview-envs": [200, { enabled: true, items: [ready] }] });
  const { default: ArtifactPanel } = await import("../src/ArtifactPanel.jsx");
  const onViewChange = vi.fn();
  const chat = { session: { id: "s1", projectId: "p1" }, projectId: "p1", projects: [] };
  const panel = (view) => (
    <div className="chat-shell">
      <ArtifactPanel artifacts={[]} runs={[]} selected={null} setSelected={vi.fn()} chat={chat} onClose={vi.fn()} open view={view} onViewChange={onViewChange} workspaceRunId="ws" />
    </div>
  );
  const { rerender } = render(panel("artifacts"));
  fireEvent.click(screen.getByRole("tab", { name: /预览/ }));
  expect(onViewChange).toHaveBeenCalledWith("preview");
  rerender(panel("preview"));
  expect(await screen.findByText("pw-1")).toBeInTheDocument();
  expect(screen.getByRole("button", { name: "发布预览" })).toBeEnabled();
});

test("asks which pushed branch to publish and resends with it", async () => {
  const bodies = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path, options = {}) => {
      if ((options.method || "GET") === "GET") return { ok: true, status: 200, json: async () => ({ enabled: true, items: [] }) };
      bodies.push(options.body);
      if (bodies.length === 1)
        return { ok: false, status: 422, json: async () => ({ error: "多个已推送分支", code: "branch_choice", choices: [{ repositoryId: "r", name: "app", branches: ["base", "feature"] }] }) };
      return { ok: true, status: 202, json: async () => ({ items: [{ ...ready, status: "deploying", branch: "feature" }] }) };
    }),
  );
  render(<PreviewEnvsPanel sessionId="conv-5" workspaceRunId="ws" />);
  await screen.findByText(/还没有预览环境/);
  fireEvent.click(screen.getByRole("button", { name: "发布预览" }));
  expect(await screen.findByRole("radiogroup", { name: "app 要发布的分支" })).toBeInTheDocument();
  expect(screen.queryByRole("alert")).toBeNull();
  // One ambiguous repository publishes on the click.
  fireEvent.click(screen.getByRole("radio", { name: "feature" }));
  expect(await screen.findByText(/已开始部署 1 个预览环境/)).toBeInTheDocument();
  expect(bodies).toEqual(["{}", '{"branches":{"r":"feature"}}']);
});

test("groups branch candidates by repository and sends one branch per repository", async () => {
  const bodies = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path, options = {}) => {
      if ((options.method || "GET") === "GET") return { ok: true, status: 200, json: async () => ({ enabled: true, items: [] }) };
      bodies.push(options.body);
      if (bodies.length === 1)
        return {
          ok: false,
          status: 422,
          json: async () => ({
            error: "多个已推送分支",
            code: "branch_choice",
            choices: [
              { repositoryId: "web", name: "web", branches: ["feat-a", "feat-b"] },
              { repositoryId: "api", name: "api", branches: ["feat-a", "fix-c"] },
            ],
          }),
        };
      return { ok: true, status: 202, json: async () => ({ items: [{ ...ready, status: "deploying" }, { ...ready, id: "pe-2", status: "deploying" }] }) };
    }),
  );
  render(<PreviewEnvsPanel sessionId="conv-6" workspaceRunId="ws" />);
  await screen.findByText(/还没有预览环境/);
  fireEvent.click(screen.getByRole("button", { name: "发布预览" }));
  const web = await screen.findByRole("radiogroup", { name: "web 要发布的分支" });
  const api = screen.getByRole("radiogroup", { name: "api 要发布的分支" });
  const publish = screen.getByRole("button", { name: "发布所选分支" });
  expect(publish).toBeDisabled();
  fireEvent.click(within(web).getByRole("radio", { name: "feat-b" }));
  expect(within(web).getByRole("radio", { name: "feat-b" })).toHaveAttribute("aria-checked", "true");
  expect(bodies).toHaveLength(1); // nothing sent until every repository has a branch
  expect(publish).toBeDisabled();
  fireEvent.click(within(api).getByRole("radio", { name: "feat-a" }));
  fireEvent.click(publish);
  expect(await screen.findByText(/已开始部署 2 个预览环境/)).toBeInTheDocument();
  expect(JSON.parse(bodies[1])).toEqual({ branches: { web: "feat-b", api: "feat-a" } });
});

test("previewDeployBody keeps only chosen branches", () => {
  expect(previewDeployBody(null)).toEqual({});
  expect(previewDeployBody({ web: "feat", api: "" })).toEqual({ branches: { web: "feat" } });
});
