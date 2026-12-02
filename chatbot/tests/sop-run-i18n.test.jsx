import React from "react";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
vi.mock("../src/api", async (original) => ({ ...(await original()), api: vi.fn(async () => ({ events: [], hasMore: false })) }));
import SopRunPanel from "../src/SopRunPanel.jsx";

afterEach(() => { cleanup(); localStorage.clear(); });

test("shows workflow navigation in English without translating workflow names", async () => {
  localStorage.setItem("loopforge.lang", "en");
  const run = { id: "run", status: "running", workflowSnapshot: { name: "用户流程", nodes: [{ id: "node", name: "用户节点", type: "agent" }] }, nodes: { node: { nodeId: "node", status: "running" } }, artifacts: [] };
  render(<SopRunPanel runs={[run]} onClose={vi.fn()} />);
  expect(screen.getByLabelText("LOOP run progress")).toBeTruthy();
  expect(screen.getByText("用户流程")).toBeTruthy();
  fireEvent.click(screen.getByText("用户节点"));
  expect(await screen.findByText("Conversation")).toBeTruthy();
  fireEvent.click(screen.getByRole("tab", { name: /Artifacts/ }));
  expect(screen.getByText("This node has not produced any artifacts yet.")).toBeTruthy();
});
