import React from "react";
import { render, screen } from "@testing-library/react";
import { describe, expect, test, vi } from "vitest";
import userEvent from "@testing-library/user-event";
import SandboxPicker, { conversationSandboxOptions } from "../src/SandboxPicker";

const project = { id: "p" };
const sandboxes = [
  { id: "business", name: "PHP 业务环境", projectId: "p", driver: "docker" },
  { id: "shared", name: "共享环境", shared: true, driver: "docker" },
  { id: "private", name: "其他业务私有环境", projectId: "other", driver: "docker" },
];

describe("conversation environment selection", () => {
  test("uses the project menu and opens sandbox creation without changing the choice", async () => {
    const create = vi.fn(), select = vi.fn();
    render(<SandboxPicker chat={{ projectId: "p", projects: [project], sandboxes,
      sandboxProfileId: "", selectSandbox: select }} onCreate={create} />);
    const trigger = screen.getByRole("button", { name: /^运行环境/ });
    trigger.getBoundingClientRect = () => ({top:500,bottom:528,left:200,right:450,width:250,height:28});
    const user = userEvent.setup();
    await user.click(trigger);
    const menu = screen.getByRole("listbox", { name: "沙箱" });
    expect(menu.closest(".select-menu")).toBeInTheDocument();
    await user.click(screen.getByRole("option", { name: "新增沙箱" }));
    expect(create).toHaveBeenCalledOnce();
    expect(select).not.toHaveBeenCalled();
  });

  test("defaults to the agent's choice and lists only accessible sandboxes", () => {
    const options = conversationSandboxOptions(sandboxes, project);
    expect(options.map((o) => o.value)).toEqual(["", "business", "shared"]);
    expect(options[0].label).toBe("由 Agent 选择");
    const missing = conversationSandboxOptions(sandboxes, project, "deleted").at(-1);
    expect(missing).toMatchObject({ value: "deleted", disabled: true });
  });

  test("lists native sandboxes after the Docker ones", () => {
    const rows = [{ id: "light", name: "轻量沙箱", projectId: "p", driver: "native" }, ...sandboxes];
    const options = conversationSandboxOptions(rows, project, "");
    expect(options.map((o) => o.value)).toEqual(["", "business", "shared", "light"]);
    expect(options.find((o) => o.value === "light")).toMatchObject({ kind: "native" });
  });

  test("keeps custom sandbox names while localizing the system Docker sandbox", () => {
    vi.stubGlobal("lfTranslate", (text) => text === "Docker 隔离沙箱" ? "Docker sandbox" : text);
    try {
      const rows = [
        { id: "generic-docker", name: "Docker 隔离沙箱", shared: true },
        { id: "my-docker", name: "Docker 隔离沙箱", projectId: "p" },
      ];
      expect(conversationSandboxOptions(rows, project).slice(1).map((option) => option.label))
        .toEqual(["Docker sandbox", "Docker 隔离沙箱"]);
    } finally {
      vi.unstubAllGlobals();
    }
  });

  test("a task conversation shows the task environment", () => {
    render(<SandboxPicker chat={{
      projectId: "p", projects: [project],
      sandboxes, sandboxLocked: true, workspaceSandbox: sandboxes[0], selectSandbox: vi.fn(),
    }} />);
    expect(screen.getByText("PHP 业务环境")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /^运行环境/ })).not.toBeInTheDocument();
  });

  test("selection is unavailable while saving or generating", () => {
    render(<SandboxPicker chat={{ projectId: "p", projects: [project], sandboxes,
      sandboxProfileId: "", sandboxBusy: true, selectSandbox: vi.fn(),
    }} />);
    expect(screen.getByRole("button", { name: /^运行环境/ })).toBeDisabled();
  });

  test("a project participant can change another creator's conversation environment", async () => {
    const select = vi.fn();
    render(<SandboxPicker chat={{ projectId: "p", projects: [project], sandboxes,
      user: { id: 2 }, session: { userId: 1 }, sandboxProfileId: "", selectSandbox: select,
    }} />);
    const trigger = screen.getByRole("button", { name: /^运行环境/ });
    expect(trigger).toBeEnabled();
    trigger.getBoundingClientRect = () => ({top:500,bottom:528,left:200,right:450,width:250,height:28});
    const user = userEvent.setup();
    await user.click(trigger);
    await user.click(screen.getByRole("option", { name: /^PHP 业务环境/ }));
    expect(select).toHaveBeenCalledWith("business");
  });
});

describe("microsandbox environment picker FR-003", () => {
  const richSandboxes = [
    { id: "nat-1", name: "轻量", projectId: "p", driver: "native" },
    { id: "bwrap-1", name: "Bwrap", projectId: "p", driver: "bwrap" },
    { id: "dock-1", name: "容器", projectId: "p", driver: "docker" },
    { id: "msb-1", name: "微沙箱", projectId: "p", driver: "microsandbox" },
    { id: "msb-shared", name: "共享微沙箱", projectId: "other", shared: true, driver: "microsandbox" },
    { id: "msb-private", name: "他项目私有", projectId: "other", driver: "microsandbox" },
  ];

  test("first option is 由 Agent 选择 then Microsandbox, Docker, native sections with shared label", () => {
    const options = conversationSandboxOptions(richSandboxes, project, "");
    expect(options[0]).toMatchObject({ value: "", label: "由 Agent 选择", kind: "auto" });
    const sandboxOpts = options.slice(1);
    expect(sandboxOpts.map((o) => o.value)).toEqual(["msb-1", "msb-shared", "dock-1", "nat-1", "bwrap-1"]);
    expect(sandboxOpts.map((o) => o.section)).toEqual(["Microsandbox", "Microsandbox", "Docker", "系统轻量隔离", "系统轻量隔离"]);
    expect(sandboxOpts.find((o) => o.value === "msb-shared").label).toContain("共享");
    expect(sandboxOpts.find((o) => o.value === "msb-1").label).not.toContain("共享");
    expect(options.some((o) => o.value === "msb-private")).toBe(false);

    const withMissing = conversationSandboxOptions(richSandboxes, project, "gone-msb");
    expect(withMissing.at(-1)).toMatchObject({ value: "gone-msb", disabled: true });
    expect(withMissing.at(-1).section).toBeUndefined();
  });

  test("menu shows group labels with empty groups hidden and shared items annotated", async () => {
    const msbOnly = richSandboxes.filter((s) => s.driver === "microsandbox");
    render(<SandboxPicker chat={{ projectId: "p", projects: [project], sandboxes: msbOnly,
      sandboxProfileId: "msb-1", selectSandbox: vi.fn() }} />);
    const trigger = screen.getByRole("button", { name: /^运行环境/ });
    trigger.getBoundingClientRect = () => ({ top: 500, bottom: 528, left: 200, right: 450, width: 250, height: 28 });
    const user = userEvent.setup();
    await user.click(trigger);
    const labels = [...document.querySelectorAll(".menu-section-label")].map((el) => el.textContent);
    expect(labels).toEqual(["Microsandbox"]);
    expect(screen.getByRole("option", { name: /共享微沙箱/ }).textContent).toContain("共享");
  });

  test("selecting microsandbox shows static hint without readiness requests or timers", async () => {
    vi.useFakeTimers();
    const fetchSpy = vi.fn();
    vi.stubGlobal("fetch", fetchSpy);
    try {
      const select = vi.fn().mockResolvedValue(undefined);
      const { rerender } = render(<SandboxPicker chat={{ projectId: "p", projects: [project],
        sandboxes: richSandboxes, sandboxProfileId: "msb-1", selectSandbox: select }} />);
      const hint = screen.getByText("仅支持已就绪的 Microsandbox 执行机器。");
      expect(hint).toBeInTheDocument();
      expect(hint.closest(".sandbox-context")).toBeNull();
      expect(hint.closest(".sandbox-picker-wrap")).not.toBeNull();
      vi.advanceTimersByTime(60000);
      expect(fetchSpy).not.toHaveBeenCalled();
      expect(vi.getTimerCount()).toBe(0);

      // Echo after reopening with a different saved sandbox still shows the hint.
      rerender(<SandboxPicker chat={{ projectId: "p", projects: [project],
        sandboxes: richSandboxes, sandboxProfileId: "msb-shared", selectSandbox: select }} />);
      expect(screen.getByText("仅支持已就绪的 Microsandbox 执行机器。")).toBeInTheDocument();
      expect(screen.getByRole("button", { name: /运行环境/ })).toHaveTextContent("共享微沙箱");

      // Switching to Docker clears the microsandbox-only hint.
      rerender(<SandboxPicker chat={{ projectId: "p", projects: [project],
        sandboxes: richSandboxes, sandboxProfileId: "dock-1", selectSandbox: select }} />);
      expect(screen.queryByText("仅支持已就绪的 Microsandbox 执行机器。")).not.toBeInTheDocument();
    } finally {
      vi.unstubAllGlobals();
      vi.useRealTimers();
    }
  });

  test("personal conversation without projectId hides picker even when flag enabled", () => {
    const { container } = render(<SandboxPicker chat={{ projectId: "", projects: [project],
      sandboxes: richSandboxes, sandboxProfileId: "", selectSandbox: vi.fn() }} />);
    expect(container.firstChild).toBeNull();
  });

  test("unavailable microsandbox selection is not silently replaced and shows no hint", () => {
    render(<SandboxPicker chat={{ projectId: "p", projects: [project], sandboxes: richSandboxes,
      sandboxProfileId: "deleted-msb", selectSandbox: vi.fn() }} />);
    expect(screen.getByRole("button", { name: /运行环境/ })).toHaveTextContent("环境已不可用 · deleted-msb");
    expect(screen.queryByText("仅支持已就绪的 Microsandbox 执行机器。")).not.toBeInTheDocument();
  });
});
