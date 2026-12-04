import React from "react";
import { render, screen } from "@testing-library/react";
import { describe, expect, test, vi } from "vitest";
import userEvent from "@testing-library/user-event";
import ExecutionMachinePicker from "../src/ExecutionMachinePicker";

function fixture(overrides = {}) {
  const machines = [
    { id: "mac", name: "开发 Mac", status: "online" },
    { id: "linux", name: "测试 Linux", status: "offline" },
  ];
  return {
    user: { id: 1 },
    ready: true,
    machinesReady: true,
    machines,
    availableMachines: machines,
    defaultRunnerId: "mac",
    selectMachine: vi.fn(),
    refreshMachines: vi.fn(),
    ...overrides,
  };
}

async function openPicker(locale = "zh") {
  const trigger = screen.getByRole("button", { name: locale === "vi" ? /^Máy thực thi:/ : /^执行机器：/ });
  trigger.getBoundingClientRect = () => ({
    top: 500,
    bottom: 528,
    left: 200,
    right: 420,
    width: 220,
    height: 28,
  });
  const user = userEvent.setup();
  await user.click(trigger);
  return { trigger, user };
}

describe("execution machine picker", () => {
  test("localizes offline machine status in Vietnamese without changing its name or ID", async () => {
    const previous = localStorage.getItem("loopforge.lang");
    localStorage.setItem("loopforge.lang", "vi");
    try {
      const chat = fixture();
      render(<ExecutionMachinePicker chat={chat} />);
      const { user } = await openPicker("vi");
      const option = screen.getByRole("option", { name: /测试 Linux.*Ngoại tuyến, cần khởi động trước khi thực thi/ });
      await user.click(option);
      expect(chat.selectMachine).toHaveBeenCalledWith("linux");
    } finally {
      if (previous === null) localStorage.removeItem("loopforge.lang");
      else localStorage.setItem("loopforge.lang", previous);
    }
  });

  test("shows a Vietnamese sandbox driver description but never rewrites workspace IDs", () => {
    const previous = localStorage.getItem("loopforge.lang");
    localStorage.setItem("loopforge.lang", "vi");
    try {
      const chat = fixture({
        session: { workspaceRunId: "workspace-vi", executionTarget: { pool: "cloud" } },
        workspaceSandbox: { id: "sandbox-trusted", name: "Tên sandbox riêng", driver: "native" },
      });
      const { container } = render(<ExecutionMachinePicker chat={chat} />);
      const element = container.querySelector(".machine-sandbox");
      expect(element).toHaveTextContent("sandbox-trusted");
      expect(element).toHaveAttribute("title", "Cô lập nhẹ ở cấp hệ điều hành-sandbox-trusted");
      expect(container).not.toHaveTextContent("系统轻量隔离");
    } finally {
      if (previous === null) localStorage.removeItem("loopforge.lang");
      else localStorage.setItem("loopforge.lang", previous);
    }
  });

  test("an existing empty cloud draft still offers machine selection", async () => {
    render(<ExecutionMachinePicker chat={fixture({session:{id:"draft",messages:[],executionTarget:{pool:"cloud"}}})} />);
    const { user } = await openPicker();
    await user.click(screen.getByRole("option", { name: /测试 Linux 离线/ }));
  });
  test("shows the real personal default, searches bound machines and persists the choice", async () => {
    const chat = fixture();
    render(<ExecutionMachinePicker chat={chat} />);
    const { trigger, user } = await openPicker();
    expect(trigger).toHaveTextContent("开发 Mac");
    expect(trigger.querySelector(".connection-dot")).toHaveClass("online");
    expect(chat.refreshMachines).toHaveBeenCalledOnce();
    expect(screen.getByRole("option", { name: /开发 Mac/ })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    await user.type(screen.getByRole("combobox"), "Linux");
    expect(
      screen.queryByRole("option", { name: /LoopForge 云端/ }),
    ).not.toBeInTheDocument();
    await user.clear(screen.getByRole("combobox"));
    await user.type(screen.getByRole("combobox"), "没有这台机器");
    expect(screen.getByText("没有匹配的执行机器")).toBeInTheDocument();
    await user.clear(screen.getByRole("combobox"));
    await user.type(screen.getByRole("combobox"), "Linux");
    await user.click(screen.getByRole("option", { name: /测试 Linux 离线/ }));
    expect(chat.selectMachine).toHaveBeenCalledWith("linux");
    expect(trigger).toHaveAttribute("aria-expanded", "false");
  });

  test("switches back to cloud and exposes machine management", async () => {
    const chat = fixture(),
      manage = vi.fn();
    render(<ExecutionMachinePicker chat={chat} onManage={manage} />);
    const { user } = await openPicker();
    await user.click(screen.getByRole("option", { name: /LoopForge 云端/ }));
    expect(chat.selectMachine).toHaveBeenCalledWith("");
    await openPicker();
    await user.click(screen.getByRole("option", { name: "管理执行机器" }));
    expect(manage).toHaveBeenCalledOnce();
  });

  test("offers only cloud and selectable project machines", async () => {
    const shared = { id: "shared", name: "项目机器", status: "online", ownerUserId: 2 };
    const chat = fixture({ defaultRunnerId: "", availableMachines: [shared] });
    chat.machines = [...chat.machines, shared];
    render(<ExecutionMachinePicker chat={chat} />);
    await openPicker();
    expect(screen.getByRole("option", { name: /LoopForge 云端/ })).toBeInTheDocument();
    expect(screen.getByRole("option", { name: /项目机器 项目共享/ })).toBeInTheDocument();
    expect(screen.queryByRole("option", { name: /开发 Mac|测试 Linux/ })).not.toBeInTheDocument();
  });

  test("keeps a workspace on its actual machine after the personal default changes", () => {
    render(
      <ExecutionMachinePicker
        chat={fixture({
          defaultRunnerId: "linux",
          session: { workspaceRunId: "workspace-1", executionTarget:{pool:"runner",runnerId:"mac"} },
          workspaceExecution: {
            executionMode: "runner",
            executionRunnerId: "mac",
          },
        })}
      />,
    );
    expect(screen.getByText("开发 Mac")).toBeInTheDocument();
    expect(screen.queryByText("测试 Linux")).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: /^执行机器：/ }),
    ).not.toBeInTheDocument();
  });

  test("shows a cloud workspace independently of the selected personal machine", () => {
    render(
      <ExecutionMachinePicker
        chat={fixture({
          session: { runId: "run-1",executionTarget:{pool:"cloud",runnerId:"platform-1"} },
          workspaceExecution: {
            executionMode: "runner",
            executionPool: "cloud",
            executionRunnerId: "platform-1",
          },
        })}
      />,
    );
    expect(screen.getByText("LoopForge 云端")).toBeInTheDocument();
    expect(screen.queryByText("开发 Mac")).not.toBeInTheDocument();
  });

  test("shows an SVG and ID for the actual sandbox as a non-clickable status label", async () => {
    const chat = fixture({
      session: { workspaceRunId: "workspace-1", executionTarget: { pool: "cloud" } },
      sandboxProfileId: "preferred",
      workspaceSandbox: { id: "mac-tools", driver: "seatbelt" },
    });
    const { container, rerender } = render(<ExecutionMachinePicker chat={chat} />);
    const native = container.querySelector(".machine-sandbox");
    expect(native).toBeTruthy();
    expect(native.tagName).toBe("SPAN");
    expect(native).toHaveTextContent("mac-tools");
    expect(native.querySelector("svg")).toHaveAttribute("data-icon", "sandbox-shield");
    expect(native).toHaveAttribute("title", "系统轻量隔离-mac-tools");
    expect(screen.queryByRole("button", { name: /工作区沙箱/ })).not.toBeInTheDocument();
    const user = userEvent.setup();
    await user.click(native);
    expect(screen.queryByRole("dialog", { name: "工作区沙箱" })).not.toBeInTheDocument();

    rerender(<ExecutionMachinePicker chat={{ ...chat, workspaceSandbox: { id: "generic-docker", driver: "docker" } }} />);
    const docker = container.querySelector(".machine-sandbox");
    expect(docker).toHaveTextContent("generic-docker");
    expect(docker.querySelector("svg")).toHaveAttribute("data-icon", "sandbox-container");
    expect(docker).toHaveAttribute("title", "Docker-generic-docker");
    expect(container.textContent).not.toContain("mac-tools");

    rerender(<ExecutionMachinePicker chat={{ ...chat, workspaceSandbox: null }} />);
    expect(container.querySelector(".machine-sandbox")).toBeNull();
  });

  test.each(["busy", "machineSaving", "readOnly", "local"])(
    "disables changes when %s",
    (flag) => {
      render(<ExecutionMachinePicker chat={fixture({ [flag]: true })} />);
      expect(
        screen.getByRole("button", { name: /^执行机器：/ }),
      ).toBeDisabled();
    },
  );

  test("reports a failed load and offers retry without pretending cloud is selected", async () => {
    const chat = fixture({ machinesReady: false, machineError: "连接失败" });
    render(<ExecutionMachinePicker chat={chat} />);
    const { user, trigger } = await openPicker();
    expect(trigger).toHaveTextContent("执行机器加载失败");
    expect(
      screen.queryByRole("option", { name: /LoopForge 云端/ }),
    ).not.toBeInTheDocument();
    await user.click(screen.getByRole("option", { name: "重新加载" }));
    expect(chat.refreshMachines).toHaveBeenCalledTimes(2);
  });

  test("Escape closes the menu and returns focus to the trigger", async () => {
    render(<ExecutionMachinePicker chat={fixture()} />);
    const { user, trigger } = await openPicker();
    await user.keyboard("{Escape}");
    expect(trigger).toHaveFocus();
    expect(trigger).toHaveAttribute("aria-expanded", "false");
  });
});
