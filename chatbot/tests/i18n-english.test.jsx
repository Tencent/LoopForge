import React, { createRef } from "react";
import { fireEvent, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { readFileSync } from "node:fs";
import path from "node:path";
import { beforeAll, expect, test, vi } from "vitest";
import MessageHistory from "../src/MessageHistory.jsx";
import ArtifactPanel from "../src/ArtifactPanel.jsx";
import ChangesPanel from "../src/ChangesPanel.jsx";
import { ReplyTimeline } from "../src/ActivityTrace.jsx";
import NativeApprovalPanel from "../src/NativeApprovalPanel.jsx";
import { ArtifactPreview, RichContent } from "../src/RichContent.jsx";
import { sessionName } from "../src/session-status.js";
import HarnessSelect from "../src/HarnessSelect.jsx";
import { AgentBrowserLinks } from "../src/agent-browser-links.js";
import { approvalWaitReason, loopRunStatusLabel } from "../src/runs.js";
import { conversationSandboxOptions } from "../src/SandboxPicker.jsx";
import { EXECUTORS } from "../src/engines.js";
import { api, collectArtifacts, projectPickerOptions, restoreStream, UNJOINED_PROJECTS_SECTION } from "../src/api.js";
import { activityFace } from "../src/activity.js";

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

test("English approvals keep configured names in the card, trace and tooltip", async () => {
  const startedAt = "2026-01-01T00:00:00Z";
  const item = {
    id: "approval-1",
    tool: "新对话",
    summary: "HTTP 写请求设置 · 新对话（1 个字段已隐藏：token）",
    input: { arguments: { token: "[redacted]" } },
    createdAt: startedAt,
  };
  const step = { id: "tool-1", kind: "tool", tool: item.tool, startedAt };
  const expected = "HTTP 写请求设置 · 新对话 (1 hidden field: token)";
  const { container } = render(
    <>
      <NativeApprovalPanel approvals={{ items: [item] }} />
      <ReplyTimeline steps={[step]} approvals={[item]} startedAt={startedAt} live />
      <ReplyTimeline steps={[{ ...step, tool: "other" }]} approvals={[item]} startedAt={startedAt} live />
      <ReplyTimeline steps={[]} approvals={[item]} startedAt={startedAt} live />
    </>,
  );
  await settle();
  expect(window.lfTranslate(expected)).not.toBe(expected);
  expect(container.querySelector(".native-approval-summary")).toHaveTextContent(expected);
  expect(container.querySelector(".native-approval-kind")).toHaveTextContent("External MCP write");
  expect(container.querySelector(".native-approval-tool")).toHaveAttribute("title", item.tool);
  expect(container.querySelector(".execution-step-badge")).toHaveAttribute("title", expected);
  expect(container.querySelector(".execution-waiting")).toHaveTextContent(`Awaiting approval: ${expected}`);
  expect(container.querySelector(".execution-current-text")).toHaveTextContent(`Awaiting approval: ${expected}`);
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

test.each([
  ["已连接模型，开始思考…", "Connected to the model. Thinking…"],
  ["执行器已启动，正在等待模型响应…", "Executor started. Waiting for the model…"],
  ["执行器正在重试模型请求…", "The executor is retrying the model request…"],
  ["正在提交回答…", "Submitting the reply…"],
  ["继续执行尚未完成的步骤…", "Continuing the remaining steps…"],
  ["工作区启动失败，已回到平台模式，继续本轮对话。", "The workspace failed to start. This reply is continuing in platform mode."],
  ["对话上下文接近上限，已自动压缩早期历史并重建会话继续回答。", "The conversation is nearing its context limit. Earlier messages were condensed and the session restarted so the reply can continue."],
  ["部分执行记录超过保存上限，已省略。", "Some activity details were omitted because they exceeded the storage limit."],
  ["正在调整为要求的 1 页…", "Adjusting to the requested 1 page…"],
  ["正在调整为要求的 3 页…", "Adjusting to the requested 3 pages…"],
])("restoring a live reply localizes the status %s", async (text, english) => {
  const startedAt = "2026-01-01T00:00:00Z";
  const { activity } = restoreStream({ activity: [{ kind: "status", text, at: startedAt }] });

  render(<>
    <h1 id="issueDetailTitle">{text}</h1>
    <ReplyTimeline steps={activity} startedAt={startedAt} live />
  </>);
  await settle();

  expect(screen.getByText(english)).toBeInTheDocument();
  expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent(text);
  expect(activityFace(activity[0], false).busy).toBe(text);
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

function artifactPanel(overrides = {}) {
  const chat = { session: { id: "s1", projectId: "p1", messages: [] }, projectId: "p1", projects: [] };
  return (
    <ArtifactPanel
      artifacts={[]}
      runs={[]}
      selected={null}
      setSelected={vi.fn()}
      chat={chat}
      onClose={vi.fn()}
      {...overrides}
    />
  );
}

test("generated run action names are localized without changing supplied names", async () => {
  const session = {
    messages: [{ role: "assistant", content: JSON.stringify({ message: "Review this operation.", drafts: [
      { tool: "runs_reject" },
      { tool: "runs_approve" },
      { tool: "workflows_save", body: { name: "退回节点" } },
    ] }) }],
  };
  const artifacts = collectArtifacts(session);
  expect(artifacts.map(({ name }) => name)).toEqual(["Send back step", "Approve step", "退回节点"]);
  render(artifactPanel({ artifacts }));
  const panel = await screen.findByRole("complementary", { name: "Conversation artifacts" });
  expect(within(panel).getByText("Send back step")).toBeInTheDocument();
  expect(within(panel).getByText("退回节点")).toBeInTheDocument();
});

test("the English artifacts panel explains an empty conversation and disables unavailable workspace tabs", async () => {
  render(artifactPanel());
  const panel = await screen.findByRole("complementary", { name: "Conversation artifacts" });
  const inside = within(panel);
  expect(inside.getByText("No artifacts yet.")).toBeInTheDocument();
  expect(inside.getByText("Documents, images, code files, and LOOP deliverables from this conversation will appear here.")).toBeInTheDocument();
  expect(inside.getByRole("tab", { name: "Artifacts 0" })).toHaveAttribute("aria-selected", "true");
  for (const name of ["Changes 0", "Browser", "IDE"]) {
    expect(inside.getByRole("tab", { name })).toBeDisabled();
    expect(inside.getByRole("tab", { name })).toHaveAttribute("title", "This conversation does not have a workspace yet");
  }
  expect(panel.textContent).not.toMatch(HAN);
});

test("artifact search matches English category labels and uses a distinct empty result", async () => {
  const file = { id: "f1", kind: "file", name: "保存", content: "取消", source: "会话附件" };
  render(artifactPanel({ artifacts: [file] }));
  const search = await screen.findByRole("searchbox", { name: "Search artifacts" });
  fireEvent.change(search, { target: { value: "Files" } });
  expect(screen.getByText("保存")).toBeInTheDocument();
  expect(screen.getByText("1 result")).toBeInTheDocument();
  fireEvent.change(search, { target: { value: "missing artifact" } });
  expect(screen.getByText("No matching artifacts.")).toBeInTheDocument();
  expect(screen.getByText("0 results")).toBeInTheDocument();
  expect(screen.queryByText("No artifacts yet.")).toBeNull();
  fireEvent.click(await screen.findByRole("button", { name: "Clear artifact search" }));
  expect(search).toHaveValue("");
  expect(screen.getByText("保存")).toBeInTheDocument();
});

test("an English artifact preview distinguishes a pending download from a loaded empty file", async () => {
  let complete;
  const response = new Promise((resolve) => { complete = resolve; });
  vi.stubGlobal("fetch", vi.fn(() => response));
  try {
    render(<ArtifactPreview artifact={{ id: "empty", name: "empty.csv", mimeType: "text/csv", url: "/empty.csv" }} />);
    expect(screen.getByRole("status")).toHaveTextContent("Loading preview…");
    complete({ ok: true, text: async () => "" });
    expect(await screen.findByText("This file is empty.")).toBeInTheDocument();
    expect(screen.queryByRole("status")).toBeNull();
  } finally {
    vi.unstubAllGlobals();
  }
});

test("product controls inside English Markdown preserve user text and link targets", () => {
  const open = vi.fn();
  render(
    <AgentBrowserLinks.Provider value={open}>
      <RichContent message={[
        "[保存](https://example.com)",
        "[退款页面](http://localhost:5173/)",
        "![退款截图](https://images.example.org/refunds.png)",
        "```csv\n退款,90\n```",
      ].join("\n\n")} />
    </AgentBrowserLinks.Provider>,
  );
  expect(screen.getByText("Example address")).toBeInTheDocument();
  expect(screen.getByText("保存")).toBeInTheDocument();
  const preview = screen.getByTitle("Open http://localhost:5173/ in the agent browser");
  expect(preview).toHaveTextContent("退款页面");
  fireEvent.click(preview);
  expect(open).toHaveBeenCalledWith("http://localhost:5173/");
  expect(screen.getByText("退款截图 · View in artifacts")).toBeInTheDocument();
  expect(screen.getByRole("button", { name: "Copy code" })).toBeInTheDocument();
  expect(screen.getByText("退款,90")).toBeInTheDocument();
});

test.each([
  ["changes", "This conversation has no workspace yet."],
  ["browser", "Ask the assistant to open a workspace or a web page to view and interact with its browser here."],
  ["ide", "Ask the assistant to open a workspace to browse and edit its code in VS Code here."],
])("the English %s panel explains an unavailable workspace", async (view, description) => {
  const { container } = render(artifactPanel({ view }));
  expect(await screen.findByText(description)).toBeInTheDocument();
  expect(container.querySelector("#conversation-artifacts").textContent).not.toMatch(HAN);
});

test("the English changes panel explains when the server cannot read Git", async () => {
  render(<ChangesPanel changes={{
    status: "ready",
    gitUnavailable: true,
    warning: "当前无法读取 Git 变更和历史，工作区文件仍可浏览。",
  }} />);
  await settle();
  expect(screen.getByRole("alert")).toHaveTextContent("Git changes and history are unavailable. You can still browse workspace files.");
  expect(screen.queryByText("No uncommitted workspace changes.")).toBeNull();
});

test("the English browser translates the complete offline reason sent by the runtime", () => {
  expect(window.lfTranslate("Agent 浏览器尚未启动：Agent 用到时会自动启动，也可以现在手动启动")).toBe(
    "The agent browser starts automatically when needed. You can also start it now.",
  );
});

test("the English LOOP approval explains the gate without translating supplied names or instructions", () => {
  const workflowSnapshot = {
    name: "退款确认",
    nodes: [
      { id: "report", name: "保存" },
      { id: "gate", rejectTo: "report", taskPrompt: "请检查金额" },
      { id: "finish", name: "发布" },
    ],
  };
  const run = { workflowSnapshot, nodes: { report: { status: "succeeded" } } };
  expect(approvalWaitReason(run, "gate")).toBe(
    "The LOOP “退款确认” is waiting for approval at this step. Review the results from “保存”. Approving continues to “发布”. Send the work back to “保存” if it needs changes. Approval requirements: 请检查金额",
  );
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

test("loopRunStatusLabel recognizes English and Chinese manually passed script steps and SandboxPicker translates built-in Docker sandbox names", () => {
  expect(
    loopRunStatusLabel(
      { status: "succeeded", activity: "Manually passed script to continue downstream" },
      { step: true },
    ),
  ).toBe("Skipped manually");
  expect(
    loopRunStatusLabel(
      { status: "succeeded", activity: "人工跳过脚本，继续下游" },
      { step: true },
    ),
  ).toBe("Skipped manually");
  expect(
    loopRunStatusLabel(
      { status: "succeeded", activity: "Step completed" },
      { step: true },
    ),
  ).toBe("Execution finished");

  const opts = conversationSandboxOptions(
    [{ id: "generic-docker", name: "通用后端容器沙箱", driver: "docker", shared: true }],
    { id: "p1" },
  );
  expect(opts.find((o) => o.value === "generic-docker")?.label).toBe("Docker sandbox");
});
