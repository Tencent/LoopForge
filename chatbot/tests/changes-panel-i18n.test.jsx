import React from "react";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import ChangesPanel from "../src/ChangesPanel.jsx";

afterEach(() => { cleanup(); localStorage.clear(); });

test("translates changes controls while preserving file and diff content", () => {
  localStorage.setItem("loopforge.lang", "en");
  const file = { path: "用户.js", name: "用户.js", status: "M", label: "修改", patch: { hunks: [{ header: "@@", lines: [{ kind: "add", text: "用户内容" }] }] } };
  render(<ChangesPanel changes={{ status: "ready", files: [file] }} />);
  expect(screen.getByLabelText("Modified")).toBeTruthy();
  expect(screen.getByRole("button", { name: "Refresh changes" })).toBeTruthy();
  fireEvent.click(screen.getByText("用户.js"));
  expect(screen.getByText("Back to changes")).toBeTruthy();
  expect(screen.getByText("用户内容")).toBeTruthy();
});

test("keeps Chinese empty state", () => {
  render(<ChangesPanel changes={{ status: "ready", files: [] }} />);
  expect(screen.getByText("工作区没有未提交改动。")).toBeTruthy();
});
