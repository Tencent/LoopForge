import React from "react";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import ArtifactPanel from "../src/ArtifactPanel.jsx";

afterEach(() => { cleanup(); localStorage.clear(); });

test("localizes artifact navigation and searches user-provided names", () => {
  localStorage.setItem("loopforge.lang", "en");
  render(<ArtifactPanel artifacts={[{ id: "f", kind: "code", name: "用户文件.md", content: "内容", source: "代码引用 · 用户文件.md:2" }]} runs={[]} selected={null} setSelected={vi.fn()} chat={{ session: { messages: [] } }} onClose={vi.fn()} />);
  expect(screen.getByLabelText("Conversation artifacts")).toBeTruthy();
  expect(screen.getByRole("tab", { name: /Artifacts/ })).toBeTruthy();
  fireEvent.change(screen.getByLabelText("Search artifacts"), { target: { value: "用户文件" } });
  expect(screen.getByText("用户文件.md")).toBeTruthy();
  expect(screen.getByText("Code reference · 用户文件.md:2")).toBeTruthy();
  fireEvent.change(screen.getByLabelText("Search artifacts"), { target: { value: "missing" } });
  expect(screen.getByText("No matching artifacts.")).toBeTruthy();
});

test("keeps Chinese navigation by default", () => {
  render(<ArtifactPanel artifacts={[]} runs={[]} selected={null} setSelected={vi.fn()} chat={{ session: { messages: [] } }} onClose={vi.fn()} />);
  expect(screen.getByLabelText("会话产物")).toBeTruthy();
  expect(screen.getByText("此会话还没有产物。")).toBeTruthy();
});
