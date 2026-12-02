import React from "react";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { CLIInstallAction, cliInstallNotice, isCLIInstallNotice } from "../src/cli-install.jsx";

afterEach(() => { cleanup(); localStorage.clear(); sessionStorage.clear(); vi.unstubAllGlobals(); });

test("translates installation controls without changing the saved notice protocol", async () => {
  localStorage.setItem("loopforge.lang", "en");
  vi.stubGlobal("fetch", vi.fn(async () => ({ ok: true, json: async () => ({ status: "missing" }) })));
  render(<CLIInstallAction executor={{ engine: "custom", label: "用户工具" }} />);
  expect(await screen.findByRole("button", { name: "Install 用户工具" })).toBeTruthy();
  expect(isCLIInstallNotice(cliInstallNotice("用户工具"))).toBe(true);
});

test("shows progress in English", async () => {
  localStorage.setItem("loopforge.lang", "en");
  vi.stubGlobal("fetch", vi.fn(async () => ({ ok: true, json: async () => ({ status: "installing", phase: "downloading", totalBytes: 1024, downloadedBytes: 512 }) })));
  render(<CLIInstallAction executor={{ engine: "custom", label: "用户工具" }} />);
  expect(await screen.findByRole("progressbar", { name: "Installation script download progress" })).toBeTruthy();
  expect(screen.getByLabelText("Installation stages")).toBeTruthy();
});
