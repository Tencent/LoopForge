import React from "react";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test } from "vitest";
import { SubagentSession, subagentName, subagentStatus } from "../src/SubagentSession.jsx";

afterEach(() => { cleanup(); window.localStorage.clear(); });
const agent = { key: "a", dispatches: [{ id: "1", input: "用户任务", output: "代理回答", finishedAt: "done" }], models: { 1: "自定义模型" }, published: [{ title: "用户文件", source: "已发布" }] };

test("translates subagent UI while preserving task, reply and artifact", async () => {
  window.localStorage.setItem("loopforge.lang", "en");
  render(<SubagentSession agent={agent} />);
  expect(screen.getByLabelText("Received task").textContent).toContain("用户任务");
  expect(screen.getByLabelText("Subagent report").textContent).toContain("代理回答");
  expect(screen.getByLabelText("Execution model").textContent).toContain("自定义模型");
  expect(subagentStatus(agent, false).label).toBe("Completed");
  expect(subagentName(agent)).toBe("Subagent");
  await userEvent.click(screen.getByRole("tab", { name: /Artifacts/ }));
  expect(screen.getByText("用户文件")).toBeTruthy();
  expect(screen.getByText("Published")).toBeTruthy();
});

test("keeps Chinese by default", () => {
  render(<SubagentSession agent={agent} />);
  expect(screen.getByRole("tab", { name: "会话过程" })).toBeTruthy();
  expect(subagentStatus(agent, false).label).toBe("已完成");
});
