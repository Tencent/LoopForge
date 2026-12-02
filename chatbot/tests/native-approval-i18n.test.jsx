import React from "react";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import NativeApprovalPanel, { approvalKind } from "../src/NativeApprovalPanel.jsx";

afterEach(() => { cleanup(); window.localStorage.clear(); });

test("renders approval controls and risk in English while preserving external data", () => {
  window.localStorage.setItem("loopforge.lang", "en");
  const item = { id: "1", tool: "外部工具", summary: "服务 · 操作", input: { command: "echo 用户内容 [redacted]" } };
  const decide = vi.fn();
  render(<NativeApprovalPanel approvals={{ items: [item], decide }} />);
  expect(screen.getByRole("region", { name: "External writes awaiting approval" })).toBeTruthy();
  expect(screen.getByText("服务 · 操作")).toBeTruthy();
  expect(screen.getByText("外部工具")).toBeTruthy();
  expect(screen.getByText("echo 用户内容 [redacted]")).toBeTruthy();
  expect(screen.getByText("Contains hidden sensitive fields")).toBeTruthy();
  screen.getByRole("button", { name: "Approve this action" }).click();
  expect(decide).toHaveBeenCalledWith(item, "allow");
  expect(approvalKind("git push").risk).toContain("remote repository");
});

test("keeps Chinese by default", () => {
  expect(approvalKind("git push").risk).toContain("远端仓库");
});
