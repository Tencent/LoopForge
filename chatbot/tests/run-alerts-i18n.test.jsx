import React from "react";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import RunAlerts from "../src/RunAlerts.jsx";
import { credentialGuide, credentialHint } from "../src/credentials.js";

afterEach(() => { cleanup(); window.localStorage.clear(); });

const run = { id: "run-1", status: "failed", workflowSnapshot: { name: "我的流程", nodes: [{ id: "node", name: "用户节点", type: "agent" }] }, nodes: { node: { status: "failed", attempt: 1, error: "custom error from remote" } } };

test("translates run controls and keeps external details", () => {
  window.localStorage.setItem("loopforge.lang", "en");
  render(<RunAlerts runs={[run]} user={{ id: 1 }} onOpenNode={vi.fn()} onAsk={vi.fn()} />);
  expect(screen.getByText("Failed")).toBeTruthy();
  expect(screen.getByText("custom error from remote")).toBeTruthy();
  expect(screen.getByText("「用户节点」")).toBeTruthy();
  expect(screen.getByRole("button", { name: /Retry node/ })).toBeTruthy();
  expect(screen.getByRole("button", { name: "Dismiss alert" })).toBeTruthy();
  expect(credentialGuide("gitToken").steps[0]).toContain("Personal settings");
  expect(credentialHint("Git SSH 密钥").label).toBe("Git SSH key");
});

test("keeps Chinese by default", () => {
  render(<RunAlerts runs={[run]} user={{ id: 1 }} onOpenNode={vi.fn()} onAsk={vi.fn()} />);
  expect(screen.getByText("执行失败")).toBeTruthy();
  expect(credentialGuide("gitToken").steps[0]).toContain("个人配置");
});
