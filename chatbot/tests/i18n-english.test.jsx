import React, { createRef } from "react";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { readFileSync } from "node:fs";
import path from "node:path";
import { beforeAll, expect, test, vi } from "vitest";
import MessageHistory from "../src/MessageHistory.jsx";
import ArtifactPanel from "../src/ArtifactPanel.jsx";
import { ReplyTimeline } from "../src/ActivityTrace.jsx";
import { RichContent } from "../src/RichContent.jsx";
import { api } from "../src/api.js";
import { sessionName } from "../src/session-status.js";
import HarnessSelect from "../src/HarnessSelect.jsx";
import { EXECUTORS } from "../src/engines.js";
import { projectPickerOptions, UNJOINED_PROJECTS_SECTION } from "../src/api.js";

// Each name and message below is also a dictionary key, so only the chat's
// markup keeps it as typed.
const HAN = /[㐀-鿿]/;
const settle = () => new Promise((resolve) => setTimeout(resolve, 0));

beforeAll(() => {
  document.documentElement.dataset.lang = "en";
  for (const file of ["i18n-en.js", "i18n.js"]) {
    window.eval(readFileSync(path.resolve(process.cwd(), "../web", file), "utf8"));
  }
});

test("API requests and gateway errors use the workbench language", async () => {
  const fetch = vi.fn(async () => ({
    ok: false,
    status: 503,
    json: async () => { throw new SyntaxError("Invalid JSON"); },
  }));
  vi.stubGlobal("fetch", fetch);
  try {
    await expect(api("/api/health")).rejects.toThrow("Request failed (HTTP 503).");
    expect(fetch).toHaveBeenCalledWith("/api/health", expect.objectContaining({
      headers: expect.objectContaining({ "X-LoopForge-Language": "en" }),
    }));
  } finally {
    vi.unstubAllGlobals();
  }
});

test("the message list translates reply status but keeps what people and the model wrote", async () => {
  const start = "2026-01-01T00:00:00Z";
  const { container } = render(
    <MessageHistory
      messages={[{ role: "user", content: "取消" }, { role: "assistant", content: "保存" }]}
      scroll={createRef()}
      follow={{ current: true }}
      renderMessage={(message, index) => (
        <article key={index} data-message-index={index}>
          {message.role === "user" ? (
            <div className="user-bubble" data-i18n-skip="">{message.content}</div>
          ) : (
            <>
              <ReplyTimeline
                steps={[{ id: "a", kind: "tool", tool: "Bash", detail: "echo 保存", startedAt: start }]}
                startedAt={start}
                live
                approvals={[{ id: "ap", actorId: 1, tool: "Bash", summary: "git push", input: {}, createdAt: start }]}
              />
              <RichContent message={message.content} />
            </>
          )}
        </article>
      )}
    />,
  );
  await settle();
  expect(container.querySelector(".user-bubble").textContent).toBe("取消");
  expect(container.querySelector(".markdown").textContent.trim()).toBe("保存");
  expect(container.querySelector(".execution-step-target").textContent).toBe("echo 保存");
  expect(container.querySelector(".execution-body").getAttribute("aria-label")).not.toMatch(HAN);
  expect(container.querySelector(".live-elapsed").textContent).toMatch(/^Awaiting approval/);
});

test("live and saved traces localize the thinking controls and retain original details", async () => {
  const startedAt = "2026-01-01T00:00:00Z";
  const finishedAt = "2026-01-01T00:00:03Z";
  const thinking = { id: "thought", kind: "thinking", text: 'The user wrote "你好".', startedAt };
  const { container, rerender } = render(
    <ReplyTimeline steps={[thinking]} startedAt={startedAt} live />,
  );
  expect(screen.getAllByText("Thinking")).toHaveLength(2);
  rerender(<ReplyTimeline
    steps={[{ ...thinking, finishedAt }]}
    startedAt={startedAt}
    finishedAt={finishedAt}
    outcome="completed"
  />);
  await userEvent.setup().click(screen.getByText("Reply completed"));
  expect(screen.getAllByText("Thought")).toHaveLength(2);
  const execution = container.querySelector(".execution-body");
  expect(execution).toHaveAttribute("aria-label", "Activity");
  const row = execution.querySelector(".execution-item");
  await userEvent.setup().click(within(row).getByText("Thought"));
  expect(await within(row).findByText("Duration: 3s")).toBeInTheDocument();
  expect(row.querySelector(".execution-thought .markdown")).toHaveTextContent(thinking.text);
});

test("the artifact panel translates its own controls but keeps file names and content", async () => {
  const file = { id: "f1", kind: "file", name: "保存", content: "取消", source: "会话附件" };
  const chat = { session: { id: "s1", projectId: "p1", messages: [] }, projectId: "p1", projects: [] };
  const panel = (selected) => (
    <ArtifactPanel artifacts={[file]} runs={[]} selected={selected} setSelected={vi.fn()} chat={chat} onClose={vi.fn()} open view="artifacts" />
  );
  const { container, rerender } = render(panel(null));
  await settle();
  const aside = container.querySelector("#conversation-artifacts");
  expect(aside.getAttribute("aria-label")).not.toMatch(HAN);
  expect(container.querySelector('input[type="search"]').getAttribute("placeholder")).not.toMatch(HAN);
  expect(container.querySelector(".artifact-file-row strong").textContent).toBe("保存");
  expect(container.querySelector(".artifact-section h3").textContent).not.toMatch(HAN);

  rerender(panel(file));
  await settle();
  expect(container.querySelector(".artifact-preview-file-name").textContent.trim()).toBe("保存");
  expect(container.querySelector("pre.artifact-source").textContent).toBe("取消");
  expect(container.querySelector('[aria-label="下载文件"]')).toBeNull();
});

test("a conversation still called 新对话 is product copy, a title someone gave it is not", async () => {
  expect(sessionName({ title: "新对话" })).toBe("");
  expect(sessionName({ title: "新对话", titleEdited: false })).toBe("");
  expect(sessionName({ title: "新对话", titleEdited: true })).toBe("新对话");
  expect(sessionName({ title: "保存" })).toBe("保存");
  expect(sessionName({ title: "新对话", displayTitle: "修复登录" })).toBe("修复登录");
  expect(sessionName({})).toBe("");

  const Row = ({ session }) => {
    const named = sessionName(session);
    return (
      <span key={named ? "named" : "default"} data-i18n-skip={named ? "" : undefined}>
        {named || "新对话"}
      </span>
    );
  };
  const { container, rerender } = render(
    <div>
      <div className="default-row"><Row session={{ title: "新对话", titleEdited: false }} /></div>
      <div className="edited-row"><Row session={{ title: "新对话", titleEdited: true }} /></div>
    </div>,
  );
  await settle();
  expect(container.querySelector(".default-row").textContent).toBe("New chat");
  expect(container.querySelector(".edited-row").textContent).toBe("新对话");

  // Renaming a default session to the same literal text flips it to user copy.
  rerender(
    <div>
      <div className="default-row"><Row session={{ title: "新对话", titleEdited: true }} /></div>
      <div className="edited-row"><Row session={{ title: "新对话", titleEdited: true }} /></div>
    </div>,
  );
  await settle();
  expect(container.querySelector(".default-row").textContent).toBe("新对话");
});

test("the missing CLI notice keeps the CLI name and spaces both sentences", () => {
  expect(window.lfTranslate("保存 未安装在平台服务器上。请联系管理员安装。")).toBe(
    "保存 is not installed on the platform server. Ask an administrator to install it.",
  );
  expect(window.lfTranslate("保存 未安装在平台服务器上。")).toBe("保存 is not installed on the platform server.");
});

test("a picker keeps a LOOP name as typed while its fixed hint is translated", async () => {
  // 保存 is a dictionary key: as a LOOP name it must not read like the LOOP named "Save".
  const options = [
    { value: "w-zh", label: "保存", asTyped: true, meta: "取消" },
    { value: "w-en", label: "Save", asTyped: true },
  ];
  const { container } = render(<HarnessSelect value="w-zh" options={options} onChange={() => {}} />);
  await settle();
  expect(container.querySelector(".harness-select-value").textContent).toBe("保存");
  container.querySelector(".harness-select").click();
  await settle();
  const labels = [...document.querySelectorAll(".harness-select-option-label")].map((node) => node.textContent);
  expect(labels).toEqual(["保存", "Save"]);
  expect(document.querySelector(".harness-select-option-meta").textContent).toBe("Cancel");
});

test("the composer pickers translate the CLI, model and project copy", async () => {
  // The CLI picker renders every engine's static detail; English mode must
  // translate each of them, including the runner-login and empty-catalog copy.
  for (const executor of EXECUTORS) {
    const detail = window.lfTranslate(executor.detail);
    expect(detail, executor.detail).not.toMatch(HAN);
    expect(detail).not.toBe(executor.detail);
  }
  for (const copy of ["使用执行机器上的本机登录态。", "暂无可用模型"]) {
    expect(window.lfTranslate(copy), copy).not.toMatch(HAN);
  }
  // The model picker's credential actions and hints.
  for (const copy of [
    "管理个人 CodeBuddy Key",
    "配置个人 CodeBuddy Key",
    "当前可使用平台启用的共享模型。添加个人 Key 可使用个人账号的模型。",
    "管理执行机器模型",
    "去添加模型",
    "本机账号尚未提供具体模型。请检查 CLI 登录与账号模型目录。",
    "凭据尚未提供具体模型。可以输入模型 ID，或在个人配置中添加模型。",
    "该执行器尚未提供具体模型。请在个人配置检查凭据和模型目录。",
    "可使用平台共享模型",
    "使用平台共享模型",
    "当前 CLI 暂无可用模型，请在个人配置中获取或添加模型。",
  ]) {
    expect(window.lfTranslate(copy), copy).not.toMatch(HAN);
  }
  // The project picker's own option copy; project names stay as typed.
  const projects = [
    { id: "p1", name: "保存", ownerId: 7 },
    { id: "p2", name: "取消", ownerId: 7 },
  ];
  const options = projectPickerOptions(projects, { id: 7 }, { projectId: "p1" }, "p1");
  const personal = options.find((option) => option.id === "");
  expect(personal.label).toBe("个人对话");
  expect(window.lfTranslate(personal.description)).not.toMatch(HAN);
  expect(window.lfTranslate(options.find((option) => option.id === "p2").description)).not.toMatch(HAN);
  expect(window.lfTranslate(UNJOINED_PROJECTS_SECTION)).not.toMatch(HAN);
  await settle();
});

test("HarnessSelect translates its placeholder and search label", async () => {
  const { container } = render(
    <HarnessSelect value="" searchable options={[{ value: "w-zh", label: "保存", asTyped: true }]} onChange={() => {}} />,
  );
  await settle();
  expect(container.querySelector(".harness-select-value").textContent).toBe("Select…");
  container.querySelector(".harness-select").click();
  await settle();
  const search = document.querySelector('input[type="search"]');
  expect(search.getAttribute("aria-label")).toBe("Search options");
  expect(search.getAttribute("placeholder")).toBe("Search…");
});

test("the SOP designer composer hint translates its no-models and draft states", async () => {
  // The hint row under the SOP composer already translated "去添加模型", so
  // its neighbouring copy must translate too or English mode renders the
  // no-models state half Chinese and half English.
  for (const copy of [
    "当前没有可用模型。",
    "刷新模型",
    "仅生成草稿，确认后在画布上保存",
    "配置执行器",
  ]) {
    expect(window.lfTranslate(copy), copy).not.toMatch(HAN);
  }
  await settle();
});
