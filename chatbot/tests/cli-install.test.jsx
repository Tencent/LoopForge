import { readFileSync } from "node:fs";
import path from "node:path";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, test, vi } from "vitest";
import { CLIInstallAction, cliInstallHint, displayCLIInstallNotice, isCLIInstallNotice } from "../src/cli-install.jsx";

afterEach(() => {
  sessionStorage.clear();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

function jsonResponse(body, status = 200) {
  return { ok: status < 400, status, json: async () => body };
}

test("offers install only for a missing CLI failure", () => {
  expect(cliInstallHint("请先在个人配置中配置自己的 CodeBuddy API Key")).toBeNull();
  expect(
    cliInstallHint(
      "Claude Code（claude-code）没有安装在当前服务器上。安装后即可在对话里使用。",
    ),
  ).toEqual({ label: "Claude Code", engine: "claude-code" });
});

test("a missing installation directory points to server setup and rechecks without submitting", async ({ onTestFinished }) => {
  const previous = document.documentElement.dataset.lang;
  document.documentElement.dataset.lang = "zh";
  onTestFinished(() => { document.documentElement.dataset.lang = previous || ""; });
  expect(displayCLIInstallNotice("CodeBuddy 已安装，请重新发送。", { firstUse: true })).toBe("CodeBuddy 已就绪，可以发送消息了。");
  const request = vi.fn()
    .mockResolvedValueOnce(jsonResponse({ engine: "codebuddy", status: "failed", phase: "preparing", error: "安装 CodeBuddy 失败：没有配置 CLI 安装目录" }))
    .mockResolvedValueOnce(jsonResponse({ engine: "codebuddy", status: "installed" }));
  vi.stubGlobal("fetch", request);
  const done = vi.fn();
  render(<CLIInstallAction executor={{ engine: "codebuddy", label: "CodeBuddy" }} onResult={done} />);
  expect(await screen.findByRole("alert")).toHaveTextContent("AGENTFLOW_RUNTIME_CLI_DIR");
  expect(screen.queryByRole("button", { name: "重试安装" })).not.toBeInTheDocument();
  await userEvent.click(screen.getByRole("button", { name: "重新检查" }));
  await waitFor(() => expect(done).toHaveBeenCalledWith("CodeBuddy 已安装，请重新发送。", "codebuddy"));
  expect(request.mock.calls.every(([, options]) => options?.method !== "POST")).toBe(true);
});

test("shows English installation progress, retry, and completion notices", async () => {
  const previous = document.documentElement.dataset.lang;
  document.documentElement.dataset.lang = "en";
  const error = "Could not download the installation script (HTTP 503)";
  const startedAt = new Date(Date.now() - 5000).toISOString();
  const fetchMock = vi.fn()
    .mockResolvedValueOnce(jsonResponse({ engine: "pi", status: "missing" }))
    .mockResolvedValueOnce(jsonResponse({ engine: "pi", status: "installing", phase: "downloading", downloadedBytes: 512, totalBytes: 1024, startedAt }, 202))
    .mockResolvedValueOnce(jsonResponse({ engine: "pi", status: "failed", phase: "downloading", error }))
    .mockResolvedValueOnce(jsonResponse({ engine: "pi", status: "installed" }));
  vi.stubGlobal("fetch", fetchMock);
  try {
    const done = vi.fn();
    const action = userEvent.setup();
    render(<CLIInstallAction executor={{ engine: "pi", label: "Pi" }} onResult={done} />);
    await action.click(await screen.findByRole("button", { name: "Install Pi" }));
    expect(screen.getByRole("progressbar", { name: "Installation script download progress" })).toHaveAttribute("aria-valuenow", "512");
    expect(screen.getByText("Downloading the installation script…")).toBeInTheDocument();
    expect(screen.getByText(/Elapsed time:/)).toBeInTheDocument();
    expect(await screen.findByText(error, {}, { timeout: 2500 })).toBeInTheDocument();
    expect(screen.getByText("Download and installation failed")).toBeInTheDocument();
    await action.click(screen.getByRole("button", { name: "Retry installation" }));
    expect(screen.getByText("Pi is installed. Send your message again.")).toBeInTheDocument();
    expect(done).toHaveBeenCalledWith("Pi 已安装，请重新发送。", "pi");
    expect(displayCLIInstallNotice("Pi 已安装，请重新发送。")).toBe("Pi is installed. Send your message again.");
  } finally {
    if (previous) document.documentElement.dataset.lang = previous;
    else delete document.documentElement.dataset.lang;
  }
});

test("acknowledges the click, follows the install and asks to send again", async () => {
  let acknowledge;
  const submission = new Promise((resolve) => { acknowledge = resolve; });
  let started = false;
  const fetchMock = vi.fn(async (_url, options) => {
    if (options?.method === "POST") {
      started = true;
      return submission;
    }
    return jsonResponse({ engine: "opencode", status: started ? "installed" : "missing" });
  });
  vi.stubGlobal("fetch", fetchMock);
  const done = vi.fn();
  render(
    <CLIInstallAction
      text="OpenCode（opencode）没有安装在当前服务器上。安装后即可在对话里使用。"
      onResult={done}
    />,
  );
  const install = await screen.findByRole("button", { name: "安装 OpenCode" });
  await userEvent.click(install);
  expect(screen.getByText("正在提交安装…")).toBeInTheDocument();
  expect(fetchMock).toHaveBeenCalledWith(
    "/api/assistant/cli-install",
    expect.objectContaining({
      method: "POST",
      credentials: "same-origin",
      headers: expect.objectContaining({ Prefer: "respond-async" }),
    }),
  );
  expect(JSON.parse(fetchMock.mock.calls.find((call) => call[1]?.method === "POST")[1].body)).toEqual({
    engine: "opencode",
  });
  acknowledge(jsonResponse({
    engine: "opencode", status: "installing", phase: "installing",
    startedAt: new Date(Date.now() - 8000).toISOString(),
  }, 202));
  expect(await screen.findByText("正在下载和安装 OpenCode…")).toBeInTheDocument();
  expect(screen.getByText(/已用时/)).toBeInTheDocument();
  expect(screen.getByRole("progressbar")).not.toHaveAttribute("aria-valuenow");
  expect(screen.queryByRole("button", { name: "安装 OpenCode" })).toBeNull();
  expect(screen.getByText("安装在服务器上继续，关闭页面也不会中断。")).toBeInTheDocument();
  await waitFor(() => expect(done).toHaveBeenCalledWith("OpenCode 已安装，请重新发送。", "opencode"),
    { timeout: 2500 });
  expect(fetchMock.mock.calls.filter(([, options]) => options?.method === "POST")).toHaveLength(1);
});

test("restores a measured download from the server and follows the change to verification", async () => {
  let checks = 0;
  const fetchMock = vi.fn(async () => jsonResponse(++checks === 1
    ? { engine: "cursor", status: "installing", phase: "downloading", downloadedBytes: 512, totalBytes: 1024 }
    : { engine: "cursor", status: "installing", phase: "verifying" }));
  vi.stubGlobal("fetch", fetchMock);
  render(<CLIInstallAction executor={{ engine: "cursor", label: "Cursor CLI" }} />);

  const bar = await screen.findByRole("progressbar", { name: "安装脚本下载进度" });
  expect(bar).toHaveAttribute("aria-valuenow", "512");
  expect(bar).toHaveAttribute("aria-valuemax", "1024");
  expect(screen.getByText("512 B / 1 KB")).toBeInTheDocument();
  expect(screen.queryByRole("button")).toBeNull();
  await screen.findByText("正在验证 Cursor CLI…", {}, { timeout: 2500 });
  expect(screen.getByRole("progressbar")).not.toHaveAttribute("aria-valuenow");
  expect(fetchMock.mock.calls.every(([, options]) => !options?.method)).toBe(true);
});

test("shows that the server is being checked before offering an install", () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(() => new Promise(() => {})),
  );
  render(
    <CLIInstallAction text="Pi（pi）没有安装在当前服务器上。安装后即可在对话里使用。" />,
  );
  expect(screen.getByText("正在检查安装状态…")).toBeInTheDocument();
  expect(screen.queryByRole("button")).toBeNull();
});

test("recovers the server result when the install request times out", async () => {
  let started = false;
  const done = vi.fn();
  vi.stubGlobal("fetch", vi.fn(async (_url, options) => {
    if (options?.method === "POST") {
      started = true;
      return jsonResponse(null, 504);
    }
    return jsonResponse({ engine: "cursor", status: started ? "installed" : "missing" });
  }));
  render(
    <CLIInstallAction
      text="Cursor CLI（cursor）没有安装在当前服务器上。安装后即可在对话里使用。"
      onResult={done}
    />,
  );
  const install = await screen.findByRole("button", { name: "安装 Cursor CLI" });
  await waitFor(() => expect(install).toBeEnabled());
  await userEvent.click(install);
  await waitFor(() => expect(done).toHaveBeenCalledWith("Cursor CLI 已安装，请重新发送。", "cursor"));
  expect(screen.queryByText(/504/)).toBeNull();
});

test("a reload confirms a remembered install with the server", () => {
  sessionStorage.setItem("loopforge.cli-install.opencode", "installing");
  vi.stubGlobal("fetch", vi.fn(() => new Promise(() => {})));
  render(
    <CLIInstallAction text="OpenCode（opencode）没有安装在当前服务器上。安装后即可在对话里使用。" />,
  );
  expect(screen.getByText("正在确认安装状态…")).toBeInTheDocument();
  expect(screen.queryByRole("button")).toBeNull();
});

test("a finished install replaces the generation failure", async () => {
  const done = vi.fn();
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => jsonResponse({ engine: "opencode", status: "installed" })),
  );
  render(
    <CLIInstallAction
      text="OpenCode（opencode）没有安装在当前服务器上。安装后即可在对话里使用。"
      onResult={done}
    />,
  );
  await waitFor(() => expect(done).toHaveBeenCalledWith("OpenCode 已安装，请重新发送。", "opencode"));
});

test("shows the failed stage and lets the user retry", async () => {
  let attempts = 0;
  const error = "安装失败：registry unreachable";
  const done = vi.fn();
  vi.stubGlobal(
    "fetch",
    vi.fn(async (_url, options) => {
      if (options?.method === "POST") {
        attempts += 1;
        return attempts === 1
          ? jsonResponse({ engine: "pi", status: "installing", phase: "installing" }, 202)
          : jsonResponse({ engine: "pi", status: "installed" });
      }
      return jsonResponse(attempts
        ? { engine: "pi", status: "failed", phase: "installing", error }
        : { engine: "pi", status: "missing" });
    }),
  );
  render(
    <CLIInstallAction text="Pi（pi）没有安装在当前服务器上。安装后即可在对话里使用。" onResult={done} />,
  );
  const install = await screen.findByRole("button", { name: "安装 Pi" });
  await waitFor(() => expect(install).toBeEnabled());
  await userEvent.click(install);
  expect(await screen.findByText(error, {}, { timeout: 2500 })).toBeInTheDocument();
  expect(screen.getByText("下载与安装失败")).toBeInTheDocument();
  await userEvent.click(screen.getByRole("button", { name: "重试安装" }));
  await waitFor(() => expect(done).toHaveBeenCalledWith("Pi 已安装，请重新发送。", "pi"));
  expect(attempts).toBe(2);
});

test("a failed status request offers another check before it offers installation", async () => {
  const fetchMock = vi.fn()
    .mockRejectedValueOnce(new Error("offline"))
    .mockResolvedValue(jsonResponse({ engine: "pi", status: "missing" }));
  vi.stubGlobal("fetch", fetchMock);
  render(<CLIInstallAction executor={{ engine: "pi", label: "Pi" }} />);
  await userEvent.click(await screen.findByRole("button", { name: "重新检查" }));
  expect(await screen.findByRole("button", { name: "安装 Pi" })).toBeEnabled();
  expect(fetchMock.mock.calls.every(([, options]) => !options?.method)).toBe(true);
});

test("the install action and its notice are English in English mode", async () => {
  const previousLang = document.documentElement.dataset.lang;
  document.documentElement.dataset.lang = "en";
  window.eval(readFileSync(path.resolve(process.cwd(), "../web/i18n-en.js"), "utf8"));
  window.eval(readFileSync(path.resolve(process.cwd(), "../web/i18n.js"), "utf8"));
  let acknowledge;
  const submission = new Promise((resolve) => { acknowledge = resolve; });
  let started = false;
  vi.stubGlobal("fetch", vi.fn(async (_url, options) => {
    if (options?.method === "POST") {
      started = true;
      return submission;
    }
    return jsonResponse({ engine: "opencode", status: started ? "installed" : "missing" });
  }));
  const done = vi.fn();
  const view = render(
    <CLIInstallAction
      text="OpenCode（opencode）没有安装在当前服务器上。安装后即可在对话里使用。"
      onResult={done}
    />,
  );
  try {
    const install = await screen.findByRole("button", { name: "Install OpenCode" });
    await userEvent.click(install);
    acknowledge(jsonResponse({
      engine: "opencode", status: "installing", phase: "installing",
      startedAt: new Date(Date.now() - 8000).toISOString(),
    }, 202));
    await waitFor(() => expect(done).toHaveBeenCalledWith(
      "OpenCode 已安装，请重新发送。", "opencode",
    ), { timeout: 2500 });
    expect(screen.queryByRole("button", { name: "安装 OpenCode" })).toBeNull();
    expect(isCLIInstallNotice("OpenCode installed. Send your message again.")).toBe(true);
    expect(isCLIInstallNotice("OpenCode 已安装，请重新发送。")).toBe(true);
    expect(displayCLIInstallNotice("OpenCode 已安装，请重新发送。")).toBe("OpenCode is installed. Send your message again.");
    expect(displayCLIInstallNotice("OpenCode installed. Send your message again.")).toBe("OpenCode installed. Send your message again.");
    expect(isCLIInstallNotice("Something else went wrong.")).toBe(false);
  } finally {
    view.unmount();
    document.documentElement.dataset.lang = previousLang || "";
  }
});
