import React from "react";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, test, vi } from "vitest";

const { apiMock, writeMock } = vi.hoisted(() => ({
  apiMock: vi.fn(async (path) => {
    if (path.includes("/telemetry")) return { events: [], nextAfter: 0, hasMore: false };
    if (path.startsWith("/api/workflows?"))
      return [{ id: "wf1", name: "流程一", projectId: "p1", nodes: [] }];
    if (path.startsWith("/api/runs?"))
      return [{
        id: "r1", status: "succeeded", workflowId: "wf1", input: "完成任务",
        workflowSnapshot: { name: "交付流程", nodes: [{ id: "n1", name: "实现" }] },
        nodes: { n1: { status: "succeeded", output: "完成" } },
        artifacts: [{ id: "out", name: "out.md", mediaType: "text/markdown" }],
      }];
    if (path.includes("/references"))
      return { items: [{ id: "ISSUE-1", name: "需求一" }], nextOffset: 0 };
    if (path.startsWith("/api/issues/"))
      return { id: "ISSUE-1", title: "需求一" };
    if (path.startsWith("/api/runs/"))
      return {
        id: "r1", status: "succeeded", input: "完成任务",
        workflowSnapshot: { name: "交付流程", nodes: [{ id: "n1", name: "实现" }] },
        nodes: { n1: { status: "succeeded", output: "完成" } },
        artifacts: [{ id: "out", name: "out.md", mediaType: "text/markdown" }],
      };
    return [];
  }),
  writeMock: vi.fn(async (_path, body) => ({ id: "created", ...body })),
}));
vi.mock("../src/api.js", async (original) => ({
  ...(await original()),
  api: apiMock,
  write: writeMock,
}));
vi.mock("mermaid", () => ({
  default: {
    initialize: vi.fn(),
    render: vi.fn(async () => ({ svg: "<svg><text>diagram</text></svg>" })),
  },
}));
vi.mock("../src/presentation.js", async (original) => ({
  ...(await original()),
  exportPresentation: vi.fn(async () => {}),
}));

import ActivityTrace from "../src/ActivityTrace.jsx";
import ArtifactPanel from "../src/ArtifactPanel.jsx";
import IssueContext from "../src/IssueContext.jsx";
import {
  ArtifactPreview,
  Attachment,
  CodeBlock,
  CopyButton,
  Diagram,
  ImageLightbox,
  RichContent,
  Slides,
  ZoomableImage,
  safeSVG,
} from "../src/RichContent.jsx";
import RunAlerts from "../src/RunAlerts.jsx";
import SessionContextMenu from "../src/SessionContextMenu.jsx";
import SidePanel, { DraftCard } from "../src/SidePanel.jsx";
import SopRunPanel from "../src/SopRunPanel.jsx";
import {
  CredentialAction,
  Dialog,
  IconButton,
  Menu,
  SelectMenu,
} from "../src/ui.jsx";
import { finalReply, mergeActivity, savedActivity } from "../src/activity.js";

const chat = {
  user: { id: 1 },
  projects: [{ id: "p1", name: "项目一" }],
  projectId: "p1",
  issueId: "",
  session: { id: "s1", projectId: "p1", messages: [] },
  busy: false,
  readOnly: false,
  linkIssue: vi.fn(async () => true),
  applyDraft: vi.fn(async () => ({})),
};
const run = {
  id: "r1",
  status: "failed",
  workflowSnapshot: {
    name: "交付流程",
    nodes: [{ id: "n1", name: "实现", type: "agent" }],
  },
  nodes: {
    n1: {
      nodeId: "n1",
      status: "failed",
      error: "未配置 CodeBuddy API Key",
      output: "失败",
    },
  },
  artifacts: [
    { id: "a1", nodeId: "n1", path: "result.md", mediaType: "text/markdown", size: 12, attempt: 1 },
  ],
};

describe("content and panels", () => {
  test("renders live status detail in the execution step target", () => {
    const detail = "正在连接模型服务";
    render(
      <ActivityTrace
        live
        startedAt="2026-01-01T00:00:00Z"
        steps={[{ kind: "status", text: "准备中", detail }]}
      />,
    );
    const target = document.querySelector(".execution-step-target");
    expect(target).toHaveTextContent(detail);
    expect(target).toHaveAttribute("title", detail);
  });
  const indentedCode = "    first()\n    second()";

  test.each([
    ["one delta", [indentedCode]],
    ["split indentation", ["    ", "first()\n    second()"]],
  ])("renders a code-only reply from %s", (_, deltas) => {
    const steps = mergeActivity(
      [],
      deltas.map((text, sequence) => ({
        data: { kind: "answer", text },
        sequence,
      })),
    );
    expect(finalReply("", steps)).toBe(indentedCode);
    const answer = finalReply(indentedCode, savedActivity({ activity: steps }));
    expect(answer).toBe(indentedCode);
    const { container } = render(<RichContent message={answer} />);
    expect(container.querySelector("pre code")?.textContent).toBe(
      "first()\nsecond()",
    );
    expect(screen.getByRole("button", { name: "复制代码" })).toBeInTheDocument();
  });

  test("renders recovered indented code as the final answer after tool activity", () => {
    const intro = "Minimal example:";
    const code = indentedCode;
    const full = `${intro}\n\n${code}`;
    const steps = [
      { kind: "text", text: intro },
      { kind: "tool", id: "t1" },
      { kind: "text", text: code },
    ];
    const answer = finalReply(full, steps);
    expect(answer).toBe(code);
    const trimmedSteps = [...steps.slice(0, -1), { kind: "text", text: code.trimStart() }];
    expect(finalReply(full, trimmedSteps)).toBe(code);
    render(<RichContent message={answer} />);
    expect(screen.getByRole("button", { name: "复制代码" })).toBeInTheDocument();
  });

  test("renders rich content formats and preview controls", async () => {
    const user = userEvent.setup();
    expect(safeSVG("<svg><script>x</script><path /></svg>")).not.toContain("script");
    render(
      <>
        <RichContent message={"# 标题\n\n[链接](https://example.com)\n\n```js\nconst x = 1\n```"} />
        <CopyButton value="copy me" />
        <Diagram source="graph TD; A-->B" />
        <Slides source={"# 演示\n---\n## 第二页"} />
        <CodeBlock language="html" source="<h1>预览</h1>" />
        <Attachment attachment={{ id: "f1", name: "file.txt", size: 20 }} sessionId="s1" />
        <ZoomableImage src="/image.png" alt="示例图" />
        <ImageLightbox src="/large.png" alt="大图" onClose={vi.fn()} />
        <ArtifactPreview artifact={{ id: "x", name: "note.md", kind: "code", content: "hello", source: "测试" }} />
        <ArtifactPreview artifact={{ id: "svg", name: "shape.svg", kind: "svg", content: "<svg><circle /></svg>", source: "测试" }} />
        <ArtifactPreview artifact={{ id: "mmd", name: "flow.mmd", kind: "mermaid", content: "graph TD;A-->B", source: "测试" }} />
        <ArtifactPreview artifact={{ id: "html", name: "page.html", kind: "html", content: "<h1>网页</h1>", source: "测试" }} />
        <ArtifactPreview artifact={{ id: "slides", name: "deck.md", kind: "slides", content: "# Deck\n---\nPage", source: "测试" }} />
        <ArtifactPreview artifact={{ id: "img", name: "pic.png", kind: "attachment", mimeType: "image/png", url: "/pic.png", source: "测试" }} />
      </>,
    );
    expect(screen.getByText("标题")).toBeInTheDocument();
    await user.click(screen.getAllByRole("button", { name: "下一页" })[0]);
    await waitFor(() => expect(screen.getByText("diagram")).toBeInTheDocument());
    await user.click(screen.getAllByLabelText("复制")[0]);
    for (const toggle of screen.getAllByRole("button", { name: "查看源码" }).slice(0, 3))
      await user.click(toggle);
    fireEvent.doubleClick(screen.getByAltText("示例图"));
    expect(screen.getByRole("dialog", { name: /查看大图 示例图/ })).toBeInTheDocument();
    await user.click(screen.getAllByLabelText("关闭大图").at(-1));
    const sourceTabs = screen.queryAllByRole("tab", { name: "源码" });
    if (sourceTabs.length) await user.click(sourceTabs[0]);
    const downloads = screen.queryAllByLabelText("下载文件");
    if (downloads.length) await user.click(downloads[0]);
  });

  test("offers the original image for download from the lightbox", async () => {
    const user = userEvent.setup();
    const { container } = render(
      <Attachment
        attachment={{ id: "img1", name: "截图.png", mimeType: "image/png", size: 20 }}
        sessionId="s1"
        onOpen={vi.fn()}
      />,
    );
    fireEvent.load(container.querySelector("img"));
    await user.click(screen.getByRole("button", { name: /截图\.png/ }));
    const dialog = screen.getByRole("dialog", { name: /查看大图 截图\.png/ });
    const link = within(dialog).getByRole("link", { name: "下载图片" });
    expect(link).toHaveAttribute("href", "/api/assistant/attachments/img1?sessionId=s1");
    expect(link).toHaveAttribute("download", "截图.png");
    link.addEventListener("click", (e) => e.preventDefault());
    await user.click(link);
    expect(screen.getByRole("dialog")).toBeInTheDocument();
  });

  test("lets the server name markdown images downloaded from the lightbox", () => {
    render(
      <ImageLightbox src="/api/assistant/attachments/a1?sessionId=s1" alt="图片" onClose={vi.fn()} />,
    );
    expect(screen.getByRole("link", { name: "下载图片" })).toHaveAttribute("download", "");
  });

  test("loads local and remote artifact contents", async () => {
    const originalFetch = globalThis.fetch;
    globalThis.fetch = vi.fn(async (url) => ({
      ok: !String(url).includes("broken"),
      text: async () => "remote body",
    }));
    render(
      <>
        <ArtifactPreview artifact={{
          id: "local-attachment-1",
          name: "local.txt",
          mimeType: "text/plain",
          localDataUrl: `data:text/plain;base64,${btoa("local body")}`,
        }} />
        <ArtifactPreview artifact={{
          id: "remote",
          name: "remote.md",
          mimeType: "text/markdown",
          kind: "markdown",
          url: "/remote.md",
        }} />
        <ArtifactPreview artifact={{
          id: "binary",
          name: "archive.zip",
          mimeType: "application/zip",
          url: "/archive.zip",
        }} />
      </>,
    );
    expect(await screen.findByText("local body")).toBeInTheDocument();
    expect(await screen.findByText("remote body")).toBeInTheDocument();
    expect(screen.getByText("此类型文件可通过右上角下载查看。")).toBeInTheDocument();
    globalThis.fetch = originalFetch;
  });

  test("offers oversized text artifacts for download instead of loading them", async () => {
    const originalFetch = globalThis.fetch;
    globalThis.fetch = vi.fn(async () => ({ ok: true, text: async () => "body" }));
    render(
      <>
        <ArtifactPreview artifact={{
          id: "big",
          name: "big.log",
          mimeType: "text/plain",
          url: "/big.log",
          size: 6 * 1024 * 1024,
        }} />
        <ArtifactPreview artifact={{
          id: "small",
          name: "small.log",
          mimeType: "text/plain",
          url: "/small.log",
          size: 1024,
        }} />
      </>,
    );
    expect(await screen.findByText("body")).toBeInTheDocument();
    expect(screen.getByText("文件较大，不在页面内预览，可通过右上角下载查看。")).toBeInTheDocument();
    expect(globalThis.fetch).toHaveBeenCalledTimes(1);
    expect(globalThis.fetch).toHaveBeenCalledWith("/small.log");
    globalThis.fetch = originalFetch;
  });

  test("offers binary content declared as Markdown for download", async () => {
    const originalFetch = globalThis.fetch;
    globalThis.fetch = vi.fn(async () => ({ ok: true, text: async () => "PK\u0003\u0004\u0000\u0000garbage" }));
    render(
      <ArtifactPreview artifact={{
        id: "zip",
        name: "pkg.zip",
        mimeType: "text/markdown",
        url: "/pkg.zip",
        size: 2048,
      }} />,
    );
    expect(await screen.findByText("此类型文件可通过右上角下载查看。")).toBeInTheDocument();
    expect(screen.queryByText(/garbage/)).not.toBeInTheDocument();
    globalThis.fetch = originalFetch;
  });

  test("previews an attached HTML file in the script-only sandbox", async () => {
    const user = userEvent.setup();
    const originalFetch = globalThis.fetch;
    globalThis.fetch = vi.fn(async () => ({ ok: true, text: async () => "<h1>Demo</h1>" }));
    render(
      <ArtifactPreview artifact={{
        id: "demo",
        name: "sidebar-demo.html",
        kind: "attachment",
        mimeType: "text/html",
        url: "/api/assistant/attachments/demo?sessionId=s1",
      }} />,
    );
    const frame = await screen.findByTitle("HTML 产物预览");
    expect(frame).toHaveAttribute("sandbox", "allow-scripts");
    expect(frame).toHaveAttribute("src", "/chatbot/preview.html");
    await user.click(screen.getByRole("tab", { name: "源码" }));
    expect(screen.getByText("<h1>Demo</h1>")).toBeInTheDocument();
    globalThis.fetch = originalFetch;
  });

  test("previews an HTML prototype attachment matched by .html extension even when mimeType is text/plain", async () => {
    const originalFetch = globalThis.fetch;
    globalThis.fetch = vi.fn(async () => ({
      ok: true,
      text: async () => "<!doctype html><html><body><button>OK</button></body></html>",
    }));
    render(
      <ArtifactPreview artifact={{
        id: "proto-ext",
        name: "checkout-prototype.html",
        kind: "attachment",
        mimeType: "text/plain",
        url: "/api/runs/r1/artifacts/proto-ext",
      }} />,
    );
    const frame = await screen.findByTitle("HTML 产物预览");
    expect(frame).toHaveAttribute("sandbox", "allow-scripts");
    expect(frame).toHaveAttribute("src", "/chatbot/preview.html");
    globalThis.fetch = originalFetch;
  });

  test("exercises common UI primitives", async () => {
    const user = userEvent.setup();
    const close = vi.fn();
    const anchor = document.createElement("button");
    document.body.append(anchor);
    render(
      <>
        <IconButton label="图标按钮" onClick={close}>x</IconButton>
        <CredentialAction text="未配置 CodeBuddy API Key" />
        <Menu label="菜单" onClose={close}>
          <button role="menuitem">第一项</button>
          <button role="menuitem">第二项</button>
        </Menu>
        <Dialog title="对话框" onClose={close} footer={<button>确定</button>}>
          <input aria-label="输入" />
        </Dialog>
        <SelectMenu
          label="选项"
          value=""
          options={[
            { id: "a", label: "甲", icon: "doc", section: "常用", description: "第一项" },
            { id: "b", label: "乙", section: "其他" },
          ]}
          onSelect={close}
          onClose={close}
          anchorRef={{ current: anchor }}
          searchable
          actions={[{ id: "new", label: "新建", icon: "plus", onSelect: close }]}
          open
        />
        <SessionContextMenu x={10} y={10} anchor={anchor} activeSessionId="s1" onClose={close}>
          <button role="menuitem">会话项</button>
        </SessionContextMenu>
      </>,
    );
    await user.click(screen.getByLabelText("图标按钮"));
    const combobox = screen.getByRole("combobox");
    await user.type(combobox, "甲");
    const select = document.querySelector(".select-menu");
    fireEvent.keyDown(select, { key: "ArrowDown" });
    fireEvent.keyDown(select, { key: "Home" });
    fireEvent.keyDown(select, { key: "Enter" });
    fireEvent.keyDown(document, { key: "Escape" });
    const menu = screen.getByRole("menu", { name: "菜单" });
    screen.getByRole("menuitem", { name: "第一项" }).focus();
    fireEvent.keyDown(menu, { key: "End" });
    fireEvent.keyDown(menu, { key: "Home" });
    fireEvent.keyDown(menu, { key: "ArrowUp" });
    fireEvent.pointerDown(document.body);
    fireEvent.mouseDown(document.querySelector(".dialog-backdrop"));
    expect(close).toHaveBeenCalled();
  });

  test("closes a controlled select and runs its action row", async () => {
    const user = userEvent.setup();
    const action = vi.fn();
    function ControlledSelect() {
      const [open, setOpen] = React.useState(true);
      const anchor = React.useRef(null);
      return (
        <div className="chat-shell">
          <button ref={(node) => {
            anchor.current = node;
            if (node)
              node.getBoundingClientRect = () => ({
                top: 200, bottom: 230, left: 200, right: 300,
                width: 100, height: 30,
              });
          }}>anchor</button>
          <SelectMenu
            label="受控选项"
            value="a"
            options={[]}
            actions={[{ id: "new", label: "新建项目", icon: "plus", onSelect: action }]}
            onSelect={vi.fn()}
            onClose={() => setOpen(false)}
            anchorRef={anchor}
            open={open}
            emptyText="没有选项"
          />
        </div>
      );
    }
    render(<ControlledSelect />);
    expect(screen.getByText("没有选项")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("option", { name: "新建项目" }));
    expect(action).toHaveBeenCalled();
  });

  test("links an issue through the selector", async () => {
    const user = userEvent.setup();
    render(<IssueContext chat={chat} open hideTrigger onClose={vi.fn()} />);
    expect(await screen.findByText("需求一")).toBeInTheDocument();
    await user.click(screen.getByText("需求一"));
    expect(chat.linkIssue).toHaveBeenCalledWith("ISSUE-1");
  });

  test("reopening the linked requirement shows the latest description without writing to the chat", async () => {
    const original = apiMock.getMockImplementation();
    const writes = writeMock.mock.calls.length;
    let description = "初版方案";
    apiMock.mockImplementation(async (path) => path === "/api/issues/ISSUE-1"
      ? { issue: { id: "ISSUE-1", title: "需求一", description } }
      : original(path));
    try {
      const view = (open) => <IssueContext chat={{ ...chat, issueId: "ISSUE-1" }} open={open} hideTrigger />;
      const { rerender } = render(view(true));
      expect(await screen.findByText("初版方案")).toBeInTheDocument();
      rerender(view(false));
      description = "开发补充验收细节";
      rerender(view(true));
      expect(await screen.findByText("开发补充验收细节")).toBeInTheDocument();
      expect(screen.queryByText("初版方案")).not.toBeInTheDocument();
      expect(writeMock).toHaveBeenCalledTimes(writes);
    } finally { apiMock.mockImplementation(original); }
  });

  test("unlinks an existing issue", async () => {
    const user = userEvent.setup();
    const existingChat = { ...chat, issueId: "ISSUE-1", linkIssue: vi.fn(async () => true) };
    render(<IssueContext chat={existingChat} open hideTrigger onClose={vi.fn()} />);
    await user.click(await screen.findByText("解除关联"));
    expect(existingChat.linkIssue).toHaveBeenCalledWith("");
  });

  test("falls back to unavailable status when issue lookup returns 404 and clears search", async () => {
    const user = userEvent.setup();
    const originalImpl = apiMock.getMockImplementation();
    apiMock.mockImplementation(async (path) => {
      if (path === "/api/issues/missing-issue") {
        const err = new Error("not found");
        err.status = 404;
        throw err;
      }
      return originalImpl(path);
    });
    try {
      const missingChat = {
        ...chat,
        activeId: "s1",
        session: { id: "s1", projectId: "p1", issueId: "missing-issue" },
        issueId: "missing-issue",
        linkIssue: vi.fn(async () => true),
      };
      render(<IssueContext chat={missingChat} open hideTrigger onClose={vi.fn()} />);
      expect(await screen.findByText("原关联需求已不可用。可解除关联，也可选择其他需求。")).toBeInTheDocument();
      expect(screen.queryByRole("link")).not.toBeInTheDocument();
      const input = screen.getByLabelText("搜索关联需求");
      await user.type(input, "需求");
      expect(input).toHaveValue("需求");
      await user.click(screen.getByRole("button", { name: "清空搜索" }));
      expect(input).toHaveValue("");
    } finally {
      apiMock.mockImplementation(originalImpl);
    }
  });

  test("renders side panel tabs, draft card and artifact directory", async () => {
    const user = userEvent.setup();
    const setSelected = vi.fn();
    const draft = {
      id: "d1",
      name: "保存需求",
      kind: "operation",
      draft: { tool: "issues_save", body: { projectId: "p1", title: "需求" } },
    };
    const { rerender } = render(
      <>
        <SidePanel chat={chat} tab="sop" setTab={vi.fn()} selected={null} setSelected={setSelected} onClose={vi.fn()} />
        <DraftCard artifact={draft} onApply={vi.fn(async () => ({}))} onPreview={vi.fn()} context={chat} />
      </>,
    );
    expect(await screen.findByText("流程一")).toBeInTheDocument();
    expect(apiMock).toHaveBeenCalledWith("/api/workflows?projectId=p1&includeShared=true");
    await user.type(screen.getByPlaceholderText("新流程或这次要做的事"), "新任务");
    await user.click(screen.getByText("派发 LOOP"));
    await waitFor(() => expect(writeMock).toHaveBeenCalled());
    await user.type(screen.getByPlaceholderText("新流程或这次要做的事"), "复制流程");
    await user.click(screen.getByText("创建 LOOP"));
    const runRow = await screen.findByRole("button", { name: /交付流程/ });
    await user.click(runRow);
    expect(await screen.findByText("完成任务")).toBeInTheDocument();

    rerender(
      <div className="chat-shell">
        <header className="conversation-header" />
        <main className="conversation-main" />
        <ArtifactPanel
          artifacts={[
            { id: "f1", name: "readme.md", kind: "code", content: "text", source: "会话" },
            { id: "sop1", name: "流程", kind: "sop", asset: { id: "wf1", status: "published" } },
            draft,
          ]}
          runs={[run]}
          selected={null}
          setSelected={setSelected}
          chat={chat}
          onClose={vi.fn()}
          open
        />
      </div>,
    );
    await user.type(screen.getByLabelText("搜索产物"), "readme");
    await user.click(screen.getByText("readme.md"));
    expect(setSelected).toHaveBeenCalled();
    rerender(
      <div className="chat-shell">
        <header className="conversation-header" />
        <main className="conversation-main" />
        <ArtifactPanel
          artifacts={[{ id: "f1", name: "readme.md", kind: "code", content: "text", source: "会话" }]}
          runs={[run]}
          selected={{ kind: "run", id: "r1", runId: "r1", name: "交付流程" }}
          setSelected={setSelected}
          chat={chat}
          onClose={vi.fn()}
          open
        />
      </div>,
    );
    expect(screen.getByLabelText("LOOP 运行过程")).toBeInTheDocument();
  });

  test("renders file artifacts and validates LOOP actions without a project", async () => {
    const user = userEvent.setup();
    const select = vi.fn();
    const artifactChat = {
      ...chat,
      projectId: "",
      projects: [],
      session: {
        id: "s-files",
        projectId: "",
        messages: [{
          role: "assistant",
          content: JSON.stringify({
            message: "```mermaid\ngraph LR\nA-->B\n```",
            drafts: [{ tool: "workflows_save", body: { name: "文件流程" } }],
          }),
          attachments: [{ id: "file1", name: "report.txt", mimeType: "text/plain", size: 2048 }],
        }],
      },
    };
    const { rerender } = render(
      <SidePanel
        chat={artifactChat}
        tab="files"
        setTab={vi.fn()}
        selected={null}
        setSelected={select}
        onClose={vi.fn()}
      />,
    );
    await user.click(screen.getByText("report.txt"));
    expect(select).toHaveBeenCalled();
    rerender(
      <SidePanel
        chat={artifactChat}
        tab="sop"
        setTab={vi.fn()}
        selected={null}
        setSelected={select}
        onClose={vi.fn()}
      />,
    );
    await user.type(screen.getByPlaceholderText("新流程或这次要做的事"), "任务");
    await user.click(screen.getByText("派发 LOOP"));
    expect(screen.getByRole("alert")).toHaveTextContent("请先点右上角的项目名称选择或绑定项目");
  });

  test("renders selected draft and definition previews", async () => {
    const draft = {
      id: "d2",
      name: "角色草稿",
      kind: "role",
      draft: {
        tool: "agents_save",
        body: { id: "role1", name: "评审角色", description: "负责评审", prompt: "认真检查" },
      },
    };
    const { rerender } = render(
      <SidePanel
        chat={{ ...chat, session: { ...chat.session, messages: [{ role: "assistant", content: JSON.stringify({ message: "草稿", drafts: [draft.draft] }) }] } }}
        tab="files"
        setTab={vi.fn()}
        selected={draft}
        setSelected={vi.fn()}
        onClose={vi.fn()}
      />,
    );
    expect(screen.getByText("评审角色")).toBeInTheDocument();
    rerender(
      <div className="chat-shell">
        <header className="conversation-header" />
        <main className="conversation-main" />
        <ArtifactPanel
          artifacts={[draft]}
          runs={[run]}
          selected={draft}
          setSelected={vi.fn()}
          chat={chat}
          onClose={vi.fn()}
          open
        />
      </div>,
    );
    expect(screen.getAllByText("评审角色").length).toBeGreaterThan(0);
  });

  test("loads saved definitions and previews executed operations", async () => {
    apiMock.mockResolvedValueOnce({
      id: "wf-saved",
      name: "已保存流程",
      description: "流程说明",
      status: "published",
      nodes: [{ id: "n1", name: "实现", type: "agent" }],
    });
    const { rerender } = render(
      <div className="chat-shell">
        <header className="conversation-header" />
        <main className="conversation-main" />
        <ArtifactPanel
          artifacts={[]}
          runs={[run]}
          selected={{ id: "saved-sop", kind: "sop", name: "流程", asset: { id: "wf-saved" } }}
          setSelected={vi.fn()}
          chat={chat}
          onClose={vi.fn()}
          open
        />
      </div>,
    );
    expect(await screen.findByText("已保存流程")).toBeInTheDocument();
    rerender(
      <div className="chat-shell">
        <header className="conversation-header" />
        <main className="conversation-main" />
        <ArtifactPanel
          artifacts={[]}
          runs={[run]}
          selected={{
            id: "operation1",
            kind: "operation",
            name: "执行结果",
            draft: { tool: "runs_start", saved: true, savedResult: { data: { runId: "r1" } }, body: {} },
          }}
          setSelected={vi.fn()}
          chat={chat}
          onClose={vi.fn()}
          open
        />
      </div>,
    );
    expect(screen.getByLabelText("会话产物")).toBeInTheDocument();
  });

  test("scopes artifact knowledge reads to the selected run", () => {
    const otherRunReads = [
      {
        id: "kr_other",
        serverId: "srv",
        tool: "search_knowledge",
        status: "hit",
        evidences: [{ id: "ev_other_1", title: "另一轮的文档.md", cited: true }],
      },
    ];
    const artifact = {
      id: "kb-art",
      name: "报告.md",
      kind: "code",
      mimeType: "text/markdown",
      content: "端口配置见 [[knowledge:ev_other_1]]。",
      runId: "r-target",
      nodeId: "n1",
    };
    const runs = [
      { id: "r-target", nodes: { n1: { status: "succeeded" } } },
      {
        id: "r-other",
        nodes: { n1: { status: "succeeded", knowledgeReads: otherRunReads } },
      },
    ];
    const panel = (selected) => (
      <div className="chat-shell">
        <header className="conversation-header" />
        <main className="conversation-main" />
        <ArtifactPanel
          artifacts={[artifact]}
          runs={runs}
          selected={selected}
          setSelected={vi.fn()}
          chat={chat}
          onClose={vi.fn()}
          open
        />
      </div>
    );
    const { container, rerender } = render(panel(artifact));
    expect(container.textContent).toContain("端口配置见");
    // The selected run has no reads for this node: never borrow another run's.
    expect(screen.queryByText("产物引用来源")).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: /引用 \[1\] 另一轮的文档\.md/ }),
    ).not.toBeInTheDocument();
    // Without a runId the nodeId fallback keeps working.
    rerender(panel({ ...artifact, runId: undefined }));
    expect(screen.getByText("产物引用来源")).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: /引用 \[1\] 另一轮的文档\.md/ }),
    ).toBeInTheDocument();
  });

  test("loads repository choices and applies an import draft", async () => {
    const user = userEvent.setup();
    apiMock.mockResolvedValueOnce([
      { id: "repo1", name: "仓库一", projectId: "p1" },
      { id: "repo2", name: "仓库二", projectId: "p1" },
    ]);
    const apply = vi.fn(async () => ({}));
    render(
      <DraftCard
        artifact={{
          id: "import1",
          messageIndex: 1,
          draftIndex: 0,
          name: "导入 TAPD 需求",
          kind: "operation",
          draft: {
            tool: "issues_import_tapd",
            body: { projectId: "p1", workspaceId: "tapd", repositoryIds: [] },
            warnings: ["导入前请检查"],
          },
        }}
        onApply={apply}
        onPreview={vi.fn()}
        context={{ projectId: "p1", projects: chat.projects, references: [] }}
      />,
    );
    await user.click(await screen.findByLabelText("仓库一"));
    const confirm = screen.queryByRole("button", { name: /^确认/ });
    if (confirm && !confirm.disabled) await user.click(confirm);
    expect(screen.getByText("导入前请检查")).toBeInTheDocument();
  });

  test("an existing project edited from another chat shows its private LOOP name", async () => {
    const previous = apiMock.getMockImplementation();
    apiMock.mockImplementation(async (path) => {
      const url = new URL(path, "http://localhost");
      const match = url.pathname === "/api/assistant/references" &&
        url.searchParams.get("projectId") === "target-project" && url.searchParams.get("q") === "private-sop";
      return match ? [{ type: "sop", id: "private-sop", name: "Target-only LOOP" }] : [];
    });
    try {
      render(<DraftCard artifact={{ id: "edit-project", kind: "operation", name: "Edit project",
        draft: { tool: "projects_save", body: { id: "target-project", name: "Target", workflowId: "private-sop" } },
      }} context={{ projectId: "chat-project", projects: [{ id: "target-project", name: "Target" }] }} />);
      expect(await screen.findByText("Target-only LOOP")).toBeInTheDocument();
      expect(screen.queryByText("private-sop")).not.toBeInTheDocument();
    } finally { apiMock.mockImplementation(previous); }
  });

  test("a confirmation card shows LOOP, repository and requirement names, not IDs", async () => {
    const defaultApi = apiMock.getMockImplementation();
    apiMock.mockImplementation(async (path) => {
      if (!path.startsWith("/api/assistant/references?")) return [];
      const q = new URLSearchParams(path.split("?")[1]);
      const rows = {
        "sop:sop-mx2wdu0t-00nl": { type: "sop", id: "sop-mx2wdu0t-00nl", name: "后端交付 LOOP" },
        "repository:repo-1796": { type: "repository", id: "repo-1796", name: "loopforge-sweep" },
        "issue:gh-3": { type: "issue", id: "gh-3", name: "wrap_words 强制断行" },
      };
      const row = q.get("projectId") === "p1" && rows[`${q.get("type")}:${q.get("q")}`];
      return row ? [row] : [];
    });
    try {
      render(
        <DraftCard
          artifact={{
            id: "named1",
            messageIndex: 1,
            draftIndex: 0,
            name: "wrap_words 强制断行",
            kind: "operation",
            draft: {
              tool: "issues_save",
              body: { id: "gh-3", projectId: "p1", title: "wrap_words 强制断行", repositoryId: "repo-1796", workflowId: "sop-mx2wdu0t-00nl" },
            },
          }}
          onApply={vi.fn()}
          onPreview={vi.fn()}
          context={{ projectId: "p1", projects: chat.projects, references: [] }}
        />,
      );
      expect(await screen.findByText("后端交付 LOOP")).toBeInTheDocument();
      expect(screen.getByText("loopforge-sweep")).toBeInTheDocument();
      // The resolved target only repeats the title, so it is not listed again.
      expect(screen.queryByText("目标")).not.toBeInTheDocument();
      expect(screen.queryByText("sop-mx2wdu0t-00nl")).not.toBeInTheDocument();
      // Lookups are scoped to the draft's project, by type and ID.
      const calls = apiMock.mock.calls.map(([path]) => path).filter((path) => path.startsWith("/api/assistant/references?"));
      expect(calls).toEqual(
        expect.arrayContaining([
          "/api/assistant/references?projectId=p1&type=sop&q=sop-mx2wdu0t-00nl",
          "/api/assistant/references?projectId=p1&type=repository&q=repo-1796",
          "/api/assistant/references?projectId=p1&type=issue&q=gh-3",
        ]),
      );
    } finally {
      apiMock.mockImplementation(defaultApi);
    }
  });

  // A conversation that saves a requirement and then dispatches it shows two
  // cards for the same ID within seconds. The second card must name what the
  // first one wrote, not what the lookup saw before the write.
  function referencesMock(names) {
    return async (path) => {
      if (!path.startsWith("/api/assistant/references?")) return [];
      const q = new URLSearchParams(path.split("?")[1]);
      const name = q.get("projectId") === "p1" && q.get("type") === "issue" && names[q.get("q")];
      return name ? [{ type: "issue", id: q.get("q"), name }] : [];
    };
  }
  const dispatchCard = (id) => ({
    id: `dispatch-${id}`, kind: "operation", name: "派发 LOOP",
    draft: { tool: "issues_dispatch", path: { id }, body: { rerun: false } },
  });

  test("a LOOP rerun requires explicit review and never follows a different draft", async () => {
    const user = userEvent.setup();
    const apply = vi.fn();
    const card = dispatchCard("existing");
    const view = (artifact) => <DraftCard artifact={artifact} onApply={apply} onPreview={vi.fn()} />;
    const { rerender } = render(view(card));
    const choice = () => screen.getByRole("checkbox", { name: /重新运行/ });
    expect(choice()).not.toBeChecked();
    await user.click(choice());
    expect(apply).not.toHaveBeenCalled();
    expect(screen.getByRole("button", { name: "确认重新运行 LOOP" })).toBeEnabled();
    rerender(view(dispatchCard("different")));
    expect(choice()).not.toBeChecked();
    await user.click(choice());
    await user.click(screen.getByRole("button", { name: "确认重新运行 LOOP" }));
    expect(apply).toHaveBeenCalledTimes(1);
    expect(apply.mock.calls[0][2]).toMatchObject({
      expected: { path: { id: "different" }, body: { rerun: false } },
      bodyPatch: { rerun: true },
    });
    rerender(view({ ...card, draft: { ...card.draft, saved: true, savedResult: { dispatchMode: "rerun" } } }));
    expect(screen.queryByRole("checkbox")).not.toBeInTheDocument();
    expect(screen.getByText(/保留原运行记录/)).toBeInTheDocument();
    rerender(view({ ...card, draft: { ...card.draft, body: { rerun: true } } }));
    expect(choice()).not.toBeChecked();
    expect(screen.getByRole("button", { name: "确认重新运行 LOOP" })).toBeDisabled();
    await user.click(choice());
    expect(screen.getByRole("button", { name: "确认重新运行 LOOP" })).toBeEnabled();
  });

  test("a requirement created with its own ID is named on the next card", async () => {
    const defaultApi = apiMock.getMockImplementation();
    const names = {};
    apiMock.mockImplementation(referencesMock(names));
    try {
      const save = {
        id: "save-new-id", kind: "operation", name: "format_amount 千分位",
        draft: { tool: "issues_save", body: { id: "req-created-in-chat", projectId: "p1", title: "format_amount 千分位" } },
      };
      const first = render(<DraftCard artifact={save} context={{ projectId: "p1", projects: chat.projects }} />);
      await waitFor(() => expect(apiMock).toHaveBeenCalledWith(
        "/api/assistant/references?projectId=p1&type=issue&q=req-created-in-chat"));
      // Not found yet: the card is about to create it.
      expect(await screen.findByText("req-created-in-chat")).toBeInTheDocument();
      names["req-created-in-chat"] = "format_amount 千分位";
      first.rerender(<DraftCard artifact={{ ...save, draft: { ...save.draft, saved: true } }} context={{ projectId: "p1", projects: chat.projects }} />);
      first.unmount();

      render(<DraftCard artifact={dispatchCard("req-created-in-chat")} context={{ projectId: "p1", projects: chat.projects }} />);
      expect(await screen.findByText("format_amount 千分位")).toBeInTheDocument();
      expect(screen.queryByText("req-created-in-chat")).not.toBeInTheDocument();
    } finally {
      apiMock.mockImplementation(defaultApi);
    }
  });

  test("a requirement renamed in the conversation shows its new name on the next card", async () => {
    const defaultApi = apiMock.getMockImplementation();
    const names = { "req-renamed-in-chat": "旧标题" };
    apiMock.mockImplementation(referencesMock(names));
    try {
      const save = {
        id: "save-rename", kind: "operation", name: "新标题",
        draft: { tool: "issues_save", body: { id: "req-renamed-in-chat", projectId: "p1", title: "新标题" } },
      };
      const first = render(<DraftCard artifact={save} context={{ projectId: "p1", projects: chat.projects }} />);
      expect(await screen.findByText("旧标题")).toBeInTheDocument();
      names["req-renamed-in-chat"] = "新标题";
      first.rerender(<DraftCard artifact={{ ...save, draft: { ...save.draft, saved: true } }} context={{ projectId: "p1", projects: chat.projects }} />);
      first.unmount();

      render(<DraftCard artifact={dispatchCard("req-renamed-in-chat")} context={{ projectId: "p1", projects: chat.projects }} />);
      expect(await screen.findByText("新标题")).toBeInTheDocument();
      expect(screen.queryByText("旧标题")).not.toBeInTheDocument();
    } finally {
      apiMock.mockImplementation(defaultApi);
    }
  });

  // The model may put the save and the dispatch in one reply: both cards are
  // on screen before the save runs, so the dispatch card must look the name up
  // again once the save card reports it wrote the requirement.
  test.each([
    ["created with its own ID", "req-same-reply-new", undefined, "需求在同一条回复里新建"],
    ["renamed", "req-same-reply-rename", "改名前的标题", "改名后的标题"],
  ])("a dispatch card shown with the save card names the requirement once it is %s", async (_, id, before, after) => {
    const defaultApi = apiMock.getMockImplementation();
    const names = before ? { [id]: before } : {};
    apiMock.mockImplementation(referencesMock(names));
    try {
      const save = {
        id: `save-${id}`, kind: "operation", name: after,
        draft: { tool: "issues_save", body: { id, projectId: "p1", title: after } },
      };
      const context = { projectId: "p1", projects: chat.projects };
      const cards = (saved) => (
        <>
          <DraftCard artifact={saved ? { ...save, draft: { ...save.draft, saved: true } } : save} context={context} />
          <DraftCard artifact={dispatchCard(id)} context={context} />
        </>
      );
      const view = render(cards(false));
      const dispatch = () => within(view.container.querySelectorAll(".draft-card")[1]);
      await waitFor(() => expect(apiMock).toHaveBeenCalledWith(
        `/api/assistant/references?projectId=p1&type=issue&q=${id}`));
      // Before the save the dispatch card can only show what exists now.
      expect(await dispatch().findByText(before || id)).toBeInTheDocument();
      names[id] = after;
      view.rerender(cards(true));
      expect(await dispatch().findByText(after)).toBeInTheDocument();
      expect(screen.queryByText(id)).not.toBeInTheDocument();
      if (before) expect(screen.queryByText(before)).not.toBeInTheDocument();
    } finally {
      apiMock.mockImplementation(defaultApi);
    }
  });

  test("a LOOP proposal is declined or muted from its card", async () => {
    const user = userEvent.setup();
    const decide = vi.fn(async () => ({}));
    const artifact = (draft) => ({
      id: "sop2",
      messageIndex: 3,
      draftIndex: 0,
      name: "积分排行榜",
      kind: "operation",
      draft: {
        tool: "issues_save",
        body: { projectId: "p1", title: "积分排行榜", kind: "requirement", workflowId: "delivery" },
        proposal: { reason: "后续可以走 LOOP 完整交付", timing: "end" },
        ...draft,
      },
    });
    const context = { projectId: "p1", projects: chat.projects, references: [] };
    const { rerender } = render(
      <DraftCard artifact={artifact({})} onApply={vi.fn()} onDecide={decide} onPreview={vi.fn()} context={context} />,
    );
    expect(screen.getByText(/可选的后续工作：后续可以走 LOOP/)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "不需要" }));
    expect(decide).toHaveBeenLastCalledWith(3, 0, "declined");
    await user.click(screen.getByRole("button", { name: "本会话不再建议" }));
    expect(decide).toHaveBeenLastCalledWith(3, 0, "muted");

    rerender(
      <DraftCard
        artifact={artifact({ proposal: { reason: "整件需求走 LOOP", timing: "start" } })}
        onApply={vi.fn()}
        onDecide={decide}
        onPreview={vi.fn()}
        context={context}
      />,
    );
    expect(screen.getByRole("button", { name: "让 AI 助手自己做" })).toBeInTheDocument();
    expect(screen.queryByRole("timer")).not.toBeInTheDocument();

    const expiresAt = new Date(Date.now() + 125_000).toISOString();
    rerender(
      <DraftCard
        artifact={artifact({ proposal: { reason: "整件需求走 LOOP", timing: "start", expiresAt } })}
        onApply={vi.fn()}
        onDecide={decide}
        onPreview={vi.fn()}
        context={context}
      />,
    );
    expect(screen.getByRole("timer")).toHaveTextContent(/^2:0[45] 后未确认，AI 助手将直接执行$/);

    rerender(
      <DraftCard
        artifact={artifact({
          proposal: { reason: "整件需求走 LOOP", timing: "start", expiresAt: new Date(Date.now() - 1000).toISOString() },
        })}
        onApply={vi.fn()}
        onDecide={decide}
        onPreview={vi.fn()}
        context={context}
      />,
    );
    expect(screen.getByRole("timer")).toHaveTextContent("已超时，AI 助手即将直接执行");

    rerender(
      <DraftCard
        artifact={artifact({ proposal: { reason: "整件需求走 LOOP", timing: "start", expiresAt }, decision: "expired" })}
        onApply={vi.fn()}
        onDecide={decide}
        onPreview={vi.fn()}
        context={context}
      />,
    );
    expect(screen.getByRole("button", { name: "已超时，AI 助手直接执行" })).toBeDisabled();
    expect(screen.queryByRole("button", { name: "建需求并走 LOOP" })).not.toBeInTheDocument();
    expect(screen.queryByRole("timer")).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "让 AI 助手自己做" })).not.toBeInTheDocument();

    rerender(
      <DraftCard artifact={artifact({ decision: "declined" })} onApply={vi.fn()} onDecide={decide} onPreview={vi.fn()} context={context} />,
    );
    expect(screen.getByText(/未采纳/)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "建需求并走 LOOP" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "本会话不再建议" })).not.toBeInTheDocument();

    rerender(
      <DraftCard
        artifact={artifact({ decision: "rejected", review: { outcome: "deny", model: "claude-code:claude-haiku-4-5", rationale: "缺少发布授权" } })}
        onApply={vi.fn()}
        onDecide={decide}
        onPreview={vi.fn()}
        context={context}
      />,
    );
    expect(screen.getByText(/AI 已拒绝/)).toBeInTheDocument();
    expect(screen.getByText(/帮我批准 · claude-code:claude-haiku-4-5：缺少发布授权/)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "建需求并走 LOOP" })).not.toBeInTheDocument();

    rerender(
      <DraftCard
        artifact={artifact({ decision: "rejected", review: { outcome: "unavailable", model: "rule", rationale: "审查暂时不可用" } })}
        onApply={vi.fn()}
        onDecide={decide}
        onPreview={vi.fn()}
        context={context}
      />,
    );
    expect(screen.getByText(/审查不可用/)).toBeInTheDocument();
    expect(screen.getByText(/帮我批准 · 规则快路径：审查暂时不可用/)).toBeInTheDocument();
    expect(screen.queryByText(/AI 已拒绝/)).not.toBeInTheDocument();

    rerender(
      <DraftCard
        artifact={artifact({ decision: "rejected" })}
        onApply={vi.fn()}
        onDecide={decide}
        onPreview={vi.fn()}
        context={context}
      />,
    );
    expect(screen.getByText(/AI 已拒绝/)).toBeInTheDocument();

    for (const [model, label] of [
      ["policy", "熔断保护"],
      ["api:my-model", "自定义审查"],
      ["", "AI 审查"],
    ]) {
      rerender(
        <DraftCard
          artifact={artifact({ decision: "rejected", review: { outcome: "deny", model, rationale: "拒绝" } })}
          onApply={vi.fn()}
          onDecide={decide}
          onPreview={vi.fn()}
          context={context}
        />,
      );
      expect(screen.getByText(new RegExp(`帮我批准 · ${label}：拒绝`))).toBeInTheDocument();
    }
  });

  test("a LOOP proposal card names the LOOP route", async () => {
    const user = userEvent.setup();
    const apply = vi.fn(async () => ({}));
    const decide = vi.fn(async () => ({}));
    render(
      <DraftCard
        artifact={{
          id: "sop1",
          messageIndex: 1,
          draftIndex: 0,
          name: "积分排行榜",
          kind: "operation",
          draft: {
            tool: "issues_save",
            body: { projectId: "p1", title: "积分排行榜", kind: "requirement", workflowId: "delivery" },
            proposal: { reason: "新功能，LOOP 用途对得上", timing: "start" },
          },
        }}
        onApply={apply}
        onDecide={decide}
        onPreview={vi.fn()}
        context={{ projectId: "p1", projects: [{ id: "p1", name: "项目一" }], references: [] }}
      />,
    );
    expect(screen.getByText(/建议整件事走 LOOP：新功能/)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "建需求并走 LOOP" }));
    expect(apply).toHaveBeenCalledWith(1, 0, expect.anything());
    await user.click(screen.getByRole("button", { name: "让 AI 助手自己做" }));
    expect(decide).toHaveBeenLastCalledWith(1, 0, "declined");
  });

  test("opens LOOP node conversation and its artifacts", async () => {
    const user = userEvent.setup();
    render(<SopRunPanel runs={[run]} onClose={vi.fn()} />);
    await user.click(screen.getByText("实现"));
    expect(await screen.findByText("会话过程")).toBeInTheDocument();
    await user.click(screen.getByRole("tab", { name: /产物/ }));
    await user.click(screen.getByText("result.md"));
    expect(screen.getByText("返回节点产物")).toBeInTheDocument();
  });

  test("switches among runs and renders mixed node statuses", async () => {
    const user = userEvent.setup();
    const mixed = {
      id: "r2",
      status: "running",
      input: "执行混合流程",
      workflowSnapshot: {
        name: "混合流程",
        nodes: [
          { id: "done", name: "已完成节点", type: "agent" },
          { id: "active", name: "运行节点", type: "agent" },
          { id: "pending", name: "待执行节点", type: "agent" },
        ],
      },
      nodes: {
        done: { nodeId: "done", status: "succeeded", output: "完成输出" },
        active: { nodeId: "active", status: "running", activity: "处理中" },
      },
      artifacts: [],
    };
    render(<SopRunPanel runs={[run, mixed]} onClose={vi.fn()} embedded />);
    await user.click(screen.getByLabelText(/^选择会话关联运行：/));
    await user.click(screen.getByRole("option", { name: "混合流程" }));
    expect(screen.getAllByText("混合流程").length).toBeGreaterThan(0);
    expect(screen.getByText("待执行")).toBeInTheDocument();
    await user.click(screen.getByText("运行节点"));
    expect(await screen.findByText("执行混合流程")).toBeInTheDocument();
    await user.click(screen.getByRole("tab", { name: /产物/ }));
    expect(screen.getByText("这个节点尚未生成产物。")).toBeInTheDocument();
  });

  test("shows and operates a failed run alert", async () => {
    const user = userEvent.setup();
    const onAsk = vi.fn();
    render(
      <RunAlerts
        runs={[run]}
        user={{ id: 1 }}
        users={[]}
        readOnly={false}
        onOpenNode={vi.fn()}
        onAsk={onAsk}
        onChanged={vi.fn()}
      />,
    );
    expect(screen.getByText(/执行失败/)).toBeInTheDocument();
    await user.click(screen.getByText("重试节点"));
    await user.click(screen.getByText("让 AI 分析"));
    expect(onAsk).toHaveBeenCalled();
  });

  test("a CodeBuddy key alert links to the key page of the owner's network environment", () => {
    const { unmount } = render(
      <RunAlerts
        runs={[run]}
        user={{ id: 1 }}
        users={[{ id: 1, codeBuddyInternetEnvironment: "internal" }]}
        readOnly={false}
        onOpenNode={vi.fn()}
        onAsk={vi.fn()}
        onChanged={vi.fn()}
      />,
    );
    expect(screen.getByRole("link", { name: /国内站创建 Key/ })).toHaveAttribute(
      "href",
      "https://copilot.tencent.com/profile/",
    );
    unmount();
    render(
      <RunAlerts
        runs={[{ ...run, executionContext: { responsibleUserId: 2 } }]}
        user={{ id: 1, codeBuddyInternetEnvironment: "internal" }}
        users={[{ id: 2, loginName: "owner", codeBuddyInternetEnvironment: "ioa" }]}
        readOnly={false}
        onOpenNode={vi.fn()}
        onAsk={vi.fn()}
        onChanged={vi.fn()}
      />,
    );
    expect(screen.getByRole("link", { name: /iOA创建 Key/ })).toHaveAttribute(
      "href",
      "https://tencent.sso.copilot.tencent.com/profile/keys",
    );
  });

  test("renders a waiting approval alert", () => {
    render(
      <RunAlerts
        runs={[{ ...run, status: "waiting", nodes: { n1: { nodeId: "n1", status: "waiting_approval" } } }]}
        user={{ id: 1 }}
        users={[]}
        readOnly
        onOpenNode={vi.fn()}
        onAsk={vi.fn()}
        onChanged={vi.fn()}
      />,
    );
    expect(screen.getAllByText(/等待人工确认/).length).toBeGreaterThan(0);
    expect(screen.getByText("去确认")).toBeInTheDocument();
  });

  test("lists a submitted merge request in the artifact panel and opens it on 工蜂", () => {
    const mr = {
      id: "mr-example/agent-flow/631",
      name: "agent-flow !631",
      kind: "merge-request",
      url: "https://git.example.com/example/agent-flow/merge_requests/631",
      external: true,
      source: "MR · example/agent-flow",
    };
    render(
      <div className="chat-shell">
        <header className="conversation-header" />
        <main className="conversation-main" />
        <ArtifactPanel
          artifacts={[mr]}
          runs={[]}
          selected={null}
          setSelected={vi.fn()}
          chat={chat}
          onClose={vi.fn()}
          open
        />
      </div>,
    );
    expect(screen.getByText("合并请求")).toBeInTheDocument();
    const link = screen.getByTitle("agent-flow !631 · 在代码仓库打开");
    expect(link.getAttribute("href")).toBe(mr.url);
    expect(link.getAttribute("target")).toBe("_blank");
  });

});
