import React from "react";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, test, vi } from "vitest";
import ModelPicker from "../src/ModelPicker.jsx";
import PermissionPicker from "../src/PermissionPicker.jsx";
import SandboxPicker, { conversationSandboxOptions, sandboxDriverPresentation } from "../src/SandboxPicker.jsx";

afterEach(() => {
  cleanup();
  window.localStorage.clear();
});

describe("picker labels in English", () => {
  test("translates built-in choices without changing custom sandbox names or values", () => {
    window.localStorage.setItem("loopforge.lang", "en");
    const project = { id: "p" };
    const sandboxes = [{ id: "custom", name: "测试环境", projectId: "p", driver: "native" }];
    const options = conversationSandboxOptions(sandboxes, project);
    expect(options).toEqual([
      { value: "", label: "Let the agent choose" },
      { value: "custom", label: "测试环境", kind: "native" },
    ]);
    expect(sandboxDriverPresentation("native").label).toBe("Lightweight system isolation");
    render(<SandboxPicker chat={{ projectId: "p", projects: [project], sandboxes, sandboxProfileId: "custom" }} />);
    expect(screen.getByRole("button", { name: "Execution environment: 测试环境" })).toBeTruthy();
  });

  test("shows translated model and approval controls", () => {
    window.localStorage.setItem("loopforge.lang", "en");
    render(<><ModelPicker models={[]} value="" open={false} onOpenChange={vi.fn()} onCustomModel={vi.fn()} />
      <PermissionPicker value="confirm" onSelect={vi.fn()} onOpenChange={vi.fn()} /></>);
    expect(screen.getByRole("button", { name: "Select model" }).textContent).toContain("Enter model ID");
    expect(screen.getByRole("button", { name: "Action approval mode" }).textContent).toContain("Ask for approval");
  });
});
