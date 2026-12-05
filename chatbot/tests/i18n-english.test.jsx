import React, { createRef } from "react";
import { fireEvent, render, screen, within } from "@testing-library/react";
import { readFileSync } from "node:fs";
import path from "node:path";
import { beforeAll, expect, test, vi } from "vitest";
import MessageHistory from "../src/MessageHistory.jsx";
import ArtifactPanel from "../src/ArtifactPanel.jsx";
import ChangesPanel from "../src/ChangesPanel.jsx";
import { ReplyTimeline } from "../src/ActivityTrace.jsx";
import { ArtifactPreview, RichContent } from "../src/RichContent.jsx";
import { sessionName } from "../src/session-status.js";
import HarnessSelect from "../src/HarnessSelect.jsx";
import { AgentBrowserLinks } from "../src/agent-browser-links.js";
import { approvalWaitReason } from "../src/runs.js";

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
