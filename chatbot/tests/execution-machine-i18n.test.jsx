import React from "react";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";
import ExecutionMachinePicker from "../src/ExecutionMachinePicker.jsx";

afterEach(() => { cleanup(); window.localStorage.clear(); });

const machine = { id: "1", name: "我的机器", status: "offline", ownerUserId: 2 };
const chat = () => ({ user: { id: 1 }, machinesReady: true, machines: [machine], availableMachines: [machine], defaultRunnerId: "1", selectMachine: vi.fn(), refreshMachines: vi.fn() });

test("translates picker UI while preserving machine names", async () => {
  window.localStorage.setItem("loopforge.lang", "en");
  const instance = chat();
  render(<ExecutionMachinePicker chat={instance} onManage={vi.fn()} />);
  const trigger = screen.getByRole("button", { name: "Execution machine: 我的机器" });
  await userEvent.click(trigger);
  expect(screen.getByRole("option", { name: /我的机器 Shared with project · Offline/ })).toBeTruthy();
  expect(screen.getByRole("option", { name: /LoopForge cloud/ })).toBeTruthy();
  expect(screen.getByRole("option", { name: "Manage execution machines" })).toBeTruthy();
});

test("retains Chinese by default", () => {
  render(<ExecutionMachinePicker chat={chat()} />);
  expect(screen.getByRole("button", { name: "执行机器：我的机器" })).toBeTruthy();
});
