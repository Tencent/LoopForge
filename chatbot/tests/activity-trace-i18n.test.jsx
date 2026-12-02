import React from "react";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { ReplyTimeline, SubagentProcess } from "../src/ActivityTrace.jsx";

afterEach(() => { cleanup(); window.localStorage.clear(); });

test("shows localized status and retains external approval text", () => {
  window.localStorage.setItem("loopforge.lang", "en");
  render(<ReplyTimeline live approvals={[{ id: "1", summary: "外部数据" }]} />);
  expect(screen.getByText("Awaiting approval")).toBeTruthy();
  expect(screen.getByText("Awaiting approval: 外部数据")).toBeTruthy();
  expect(screen.getByLabelText("Execution activity")).toBeTruthy();
});

test("shows localized empty process and Chinese default", () => {
  window.localStorage.setItem("loopforge.lang", "en");
  const view = render(<SubagentProcess step={{}} />);
  expect(screen.getByText("The subagent has not produced any activity yet.")).toBeTruthy();
  window.localStorage.clear();
  view.rerender(<SubagentProcess step={{}} />);
  expect(screen.getByText("子 Agent 还没有产生过程。")).toBeTruthy();
});
