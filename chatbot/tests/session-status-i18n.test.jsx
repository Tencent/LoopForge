import { afterEach, expect, test } from "vitest";
import { runSessionState, sessionReplyStatus, sessionTooltip, sidebarReplyStatus } from "../src/session-status.js";

afterEach(() => window.localStorage.clear());

test("localizes reply and run statuses without changing user-supplied names", () => {
  window.localStorage.setItem("loopforge.lang", "en");
  expect(sessionReplyStatus({ id: "1", generationStatus: "completed" }).label).toBe("Reply complete");
  expect(sessionReplyStatus({ id: "1" }, { busy: true, approvalCount: 1 }).label).toBe("Awaiting approval");
  expect(sidebarReplyStatus(sessionReplyStatus({ id: "1", generationStatus: "completed" }), true).label).toBe("Unread reply");
  const run = { shared: true, runId: "1", runStatus: "waiting", runStatusLabel: "待处理", title: "用户会话", sopName: "用户流程" };
  expect(runSessionState(run).label).toBe("Awaiting action");
  expect(sessionTooltip(run, { projectName: "用户项目" })).toBe("用户会话 · 用户项目 · 用户流程 · Awaiting action");
  expect(sessionTooltip({})).toBe("New conversation");
  expect(runSessionState({ ...run, runStatusLabel: "自定义" }).label).toBe("自定义");
});

test("preserves original Chinese statuses", () => {
  expect(sessionReplyStatus({ generationStatus: "completed" }).label).toBe("回复完成");
  expect(runSessionState({ shared: true, runId: "1", runStatus: "waiting" }).label).toBe("待处理");
  expect(sessionTooltip({})).toBe("新对话");
});
