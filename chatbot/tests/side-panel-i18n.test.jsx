import React from "react";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import SidePanel, { DraftCard } from "../src/SidePanel.jsx";

afterEach(() => { cleanup(); localStorage.clear(); });

test("localizes sidebar controls and form validation", () => {
  localStorage.setItem("loopforge.lang", "en");
  render(<SidePanel chat={{ projects: [], session: { messages: [] } }} tab="sop" setTab={vi.fn()} setSelected={vi.fn()} onClose={vi.fn()} />);
  expect(screen.getByLabelText("Artifacts and LOOP")).toBeTruthy();
  expect(screen.getByPlaceholderText("New workflow or task")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Create LOOP" }));
  expect(screen.getByRole("alert").textContent).toContain("First select or link a project");
});

test("localizes proposal actions while preserving its external reason", () => {
  localStorage.setItem("loopforge.lang", "en");
  const artifact = { id: "1", name: "用户名称", kind: "operation", draft: { tool: "issues_save", body: {}, proposal: { timing: "start", reason: "用户原因" } } };
  render(<DraftCard artifact={artifact} context={{}} onPreview={vi.fn()} onDecide={vi.fn()} />);
  expect(screen.getByText("用户名称")).toBeTruthy();
  expect(screen.getByText(/用户原因/)).toBeTruthy();
  expect(screen.getByRole("button", { name: "Let the AI assistant do it" })).toBeTruthy();
});
