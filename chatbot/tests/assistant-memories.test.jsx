import { it, expect, vi, afterEach } from "vitest";
import {
  render,
  screen,
  fireEvent,
  cleanup,
  act,
  waitFor,
} from "@testing-library/react";
import {
  AssistantMemories,
  mountMemories,
} from "../src/workspace/AssistantMemories";
afterEach(cleanup);
const personal = {
  id: "x",
  projectId: "",
  content: "提交说明用中文",
  kind: "preference",
  confirmed: false,
  revision: 1,
  creatorId: 5,
  source: "assistant",
  sessionId: "s1",
  sourceLabel: "周报语言",
  updatedAt: "2026-12-12T02:00:00Z",
};
const shared = {
  ...personal,
  projectId: "a",
  id: "y",
  content: "项目约定",
  kind: "convention",
  confirmed: true,
  source: "manual",
  sessionId: "",
};
const fixture = (request) => ({
  request,
  t: (zh) => zh,
  enabled: true,
  active: "a",
  projects: [
    { id: "a", name: "项目 A" },
    { id: "b", name: "项目 B" },
  ],
  author: (id) => "作者 " + id,
});
const scope = (items, canManage = true) => ({
  items,
  canManage,
  contextLimit: 8,
});
it("confirms only the selected private suggestion with source and revision, pauses, edits and deletes", async () => {
  let data = [personal],
    mutations = [];
  const request = async (url, options) => {
    if (options.method) {
      const payload = options.body ? JSON.parse(options.body) : undefined;
      mutations.push([url, options.method, payload]);
      data = payload
        ? [{ ...data[0], ...payload, revision: payload.revision + 1 }]
        : [];
    }
    return scope(data);
  };
  render(<AssistantMemories host={fixture(request)} />);
  expect((await screen.findByText(/周报语言/)).getAttribute("href")).toBe(
    "#/collaboration/s1",
  );
  fireEvent.click(screen.getByText("确认使用"));
  fireEvent.click(await screen.findByText("暂停"));
  expect(mutations[0]).toEqual([
    "/api/assistant/memories/x",
    "PUT",
    {
      content: personal.content,
      projectId: "",
      kind: "preference",
      confirmed: true,
      revision: 1,
    },
  ]);
  await screen.findByText("已暂停");
  fireEvent.click(screen.getByText("编辑"));
  expect(screen.getByText("项目团队").disabled).toBe(true);
  fireEvent.change(screen.getByLabelText("记忆内容"), {
    target: { value: "每周五总结" },
  });
  fireEvent.click(screen.getByText("确认保存"));
  await screen.findByText("每周五总结");
  fireEvent.click(await screen.findByText("删除"));
  expect(mutations).toHaveLength(3);
  fireEvent.click(screen.getByText("确认删除"));
  await screen.findByText("记忆已删除");
  expect(mutations.at(-1)).toEqual([
    "/api/assistant/memories/x?projectId=&revision=4",
    "DELETE",
    undefined,
  ]);
});
it("cancels stale reads and never shows private entries in project scope", async () => {
  let finish, signal;
  const request = vi.fn((url, opts) => {
    if (opts.method === "POST") return Promise.resolve({});
    if (url.endsWith("=a")) return Promise.resolve(scope([shared], false));
    if (url.endsWith("=b")) return Promise.resolve(scope([], true));
    signal = opts.signal;
    return new Promise((resolve) => {
      finish = resolve;
    });
  });
  render(<AssistantMemories host={fixture(request)} />);
  fireEvent.click(screen.getByText("项目团队"));
  await screen.findByText("项目约定");
  expect(signal.aborted).toBe(true);
  await act(async () => finish(scope([personal])));
  expect(screen.queryByText(personal.content)).toBeNull();
  expect(screen.queryByText("编辑")).toBeNull();
  expect(screen.queryByText("＋ 添加记忆")).toBeNull();
  fireEvent.change(screen.getByLabelText("选择项目"), {
    target: { value: "b" },
  });
  fireEvent.click(await screen.findByText("＋ 添加记忆"));
  expect(screen.getByText(/可见范围 · 项目 B/)).toBeTruthy();
  fireEvent.change(screen.getByLabelText("记忆内容"), {
    target: { value: "退款必须审批" },
  });
  fireEvent.click(screen.getByText("确认并发布到项目"));
  await screen.findByText("已发布到当前项目");
  const post = request.mock.calls.find(([, opts]) => opts.method === "POST");
  expect(JSON.parse(post[1].body)).toEqual({
    projectId: "b",
    kind: "convention",
    confirmed: true,
    content: "退款必须审批",
    revision: 0,
  });
});
it("retains unsaved content on errors and aborts a read when the settings host unmounts", async () => {
  const request = vi.fn(async (_, opts) => {
    if (opts.method) throw Error("保存失败");
    return scope([]);
  });
  const host = { ...fixture(request), enabled: false };
  const box = document.createElement("div");
  document.body.append(box);
  let dispose;
  await act(async () => {
    dispose = mountMemories(box, host);
  });
  expect(screen.getByText(/个人记忆已关闭/)).toBeTruthy();
  fireEvent.click(await screen.findByText("＋ 添加记忆"));
  fireEvent.change(screen.getByLabelText("记忆内容"), {
    target: { value: "保留草稿" },
  });
  fireEvent.click(screen.getByText("确认保存"));
  await screen.findByText("保存失败");
  expect(screen.getByLabelText("记忆内容").value).toBe("保留草稿");
  const signal = request.mock.calls[0][1].signal;
  await act(async () => dispose());
  await waitFor(() => expect(signal.aborted).toBe(true));
  expect(box.childElementCount).toBe(0);
  box.remove();
});
