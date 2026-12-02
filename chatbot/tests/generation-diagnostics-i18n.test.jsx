import React from "react";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
const { read } = vi.hoisted(() => ({ read: vi.fn() }));
vi.mock("../src/api.js", async (original) => ({ ...(await original()), api: read }));
import GenerationDiagnostics from "../src/GenerationDiagnostics.jsx";

afterEach(() => { cleanup(); localStorage.clear(); vi.clearAllMocks(); });

test("localizes diagnostics chrome but retains external errors and logs", async () => {
  localStorage.setItem("loopforge.lang", "en");
  read.mockResolvedValue({ generationId: "id", status: "failed", attempts: [{ id: "1", status: "failed", phase: "execution", process: { state: "running" }, stderr: ["外部日志"] }] });
  render(<GenerationDiagnostics sessionId="session" generationId="id" failure={{ phase: "provider", message: "外部错误" }} />);
  expect(screen.getByText("外部错误")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "View details" }));
  expect(await screen.findByText("Diagnostic ID")).toBeTruthy();
  expect(screen.getByText("Model service")).toBeTruthy();
  expect(screen.getByText(/Process: Running/)).toBeTruthy();
  expect(screen.getByText("外部日志")).toBeTruthy();
});
