import React from "react";
import { render, screen, fireEvent } from "@testing-library/react";
import { afterEach, describe, expect, test, vi } from "vitest";
import SandboxPicker, { conversationSandboxOptions } from "../src/SandboxPicker.jsx";

const previous = localStorage.getItem("loopforge.lang");
afterEach(() => {
  if (previous === null) localStorage.removeItem("loopforge.lang");
  else localStorage.setItem("loopforge.lang", previous);
});

function fixture(overrides = {}) {
  return {
    projectId: "p1",
    projects: [{ id: "p1", name: "Private" }],
    sandboxes: [],
    sandboxProfileId: "",
    busy: false,
    sandboxBusy: false,
    readOnly: false,
    sandboxLocked: false,
    selectSandbox: vi.fn(),
    ...overrides,
  };
}

describe("sandbox selector localization and user-owned identities", () => {
  test("English default and unavailable environments use English text but leave IDs unchanged", () => {
    localStorage.setItem("loopforge.lang", "en");
    expect(conversationSandboxOptions([], { id: "p1" }, "")[0]).toEqual({
      value: "",
      label: "Let Agent choose",
    });
    expect(conversationSandboxOptions([], { id: "p1" }, "规则").at(-1)).toEqual({
      value: "规则",
      label: "Environment unavailable · 规则",
      disabled: true,
    });
    expect(conversationSandboxOptions([{ id: "rule", name: "规则", projectId: "p1" }], { id: "p1" })[1].label).toBe("规则");
  });

  test("English picker accessible name and add-sandbox action are localized", () => {
    localStorage.setItem("loopforge.lang", "en");
    const add = vi.fn();
    render(<SandboxPicker chat={fixture()} onCreate={add} />);
    const trigger = screen.getByRole("button", { name: "Execution environment: Let Agent choose" });
    fireEvent.click(trigger);
    expect(screen.getByText("Add sandbox")).toBeInTheDocument();
    expect(screen.queryByText("新增沙箱")).toBeNull();
  });

  test("locked task environment copy is English and custom sandbox names remain untouched", () => {
    localStorage.setItem("loopforge.lang", "en");
    const { container } = render(<SandboxPicker chat={fixture({sandboxLocked:true,workspaceSandbox:{id:"native-id",name:"规则",driver:"native"}})} />);
    const fixed = container.querySelector(".sandbox-fixed");
    expect(fixed).toHaveAttribute("title", "Task conversations use the task execution environment.");
    expect(fixed).toHaveTextContent("规则");
  });

  test("Vietnamese default sandbox label remains unchanged", () => {
    localStorage.setItem("loopforge.lang", "vi");
    expect(conversationSandboxOptions([], { id: "p1" }, "")[0].label).toBe("Để tác tử chọn");
  });
});
