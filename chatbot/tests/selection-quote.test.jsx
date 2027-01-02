import React, { createRef } from "react";
import { act, fireEvent, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import MessageHistory from "../src/MessageHistory.jsx";
import {
  computeSelectionPopoverPosition,
  formatMessageWithQuotes,
  isSelectableMessageRange,
  normalizeSelectionQuote,
  quotePreviewLabel,
  splitLeadingQuotes,
} from "../src/selection-quote.js";

const chat = {
  user: { id: "u1", loginName: "tester", chineseName: "测试用户" },
  users: [{ id: "u1", loginName: "tester", chineseName: "测试用户" }],
  projects: [{ id: "p1", name: "示例项目", ownerId: "u1", members: ["u1"] }],
  models: [{ id: "m1", name: "GPT-Test", provider: "openai", effort: true }],
  sessions: [],
  session: null,
  activeId: "chat-quote-1",
  revealId: null,
  projectId: "p1",
  issueId: "",
  model: "m1",
  effort: "",
  executor: "codebuddy",
  executors: [{ id: "codebuddy", icon: "sparkles", label: "CodeBuddy", detail: "CodeBuddy" }],
  setExecutor: vi.fn(),
  sponsoredModel: "m1",
  sponsored: false,
  modelCredentialSource: "",
  generation: null,
  live: { answer: "", thinking: "", tools: [], activity: [] },
  error: "",
  ready: true,
  busy: false,
  submitting: false,
  readOnly: false,
  open: vi.fn(),
  newChat: vi.fn(),
  setError: vi.fn(),
  setModel: vi.fn(),
  setEffort: vi.fn(),
  setSession: vi.fn(),
  send: vi.fn(async () => true),
  stop: vi.fn(),
  rename: vi.fn(),
  archive: vi.fn(),
  remove: vi.fn(),
  edit: vi.fn(),
  regenerate: vi.fn(),
  selectProject: vi.fn(async () => true),
  linkIssue: vi.fn(),
  applyDraft: vi.fn(),
  refresh: vi.fn(),
};

vi.mock("../src/useChat.js", () => ({ useChat: () => chat }));
vi.mock("../src/useLocalConversations.js", () => ({
  useLocalConversations: (value) => value,
}));
vi.mock("../src/runs.js", async (original) => ({
  ...(await original()),
  useConversationRuns: () => [],
}));
vi.mock("mermaid", () => ({
  default: { initialize: vi.fn(), render: vi.fn(async () => ({ svg: "<svg />" })) },
}));

import App from "../src/App.jsx";

function selectNodeContents(node) {
  const selection = window.getSelection();
  selection.removeAllRanges();
  const range = document.createRange();
  range.selectNodeContents(node);
  range.getBoundingClientRect = () => ({
    left: 120,
    top: 80,
    right: 260,
    bottom: 102,
    width: 140,
    height: 22,
  });
  selection.addRange(range);
  act(() => {
    document.dispatchEvent(new Event("selectionchange"));
  });
  return range;
}

beforeEach(() => {
  localStorage.clear();
  delete document.documentElement.dataset.lang;
  window.getSelection()?.removeAllRanges();
});

afterEach(() => {
  delete document.documentElement.dataset.lang;
  window.getSelection()?.removeAllRanges();
});

describe("selection-quote helpers", () => {
  test("normalizes quotes, formats Markdown blockquotes, and splits leading quotes", () => {
    expect(normalizeSelectionQuote("   \n\t  ")).toBe("");
    expect(normalizeSelectionQuote("  Shift Left 和 Skill 评测  ")).toBe("Shift Left 和 Skill 评测");
    expect(normalizeSelectionQuote("\n  const a = 1;\n  const b = 2;\n")).toBe(
      "  const a = 1;\n  const b = 2;",
    );
    expect(quotePreviewLabel("第一行\n   第二行   非常长的一段摘录文字用于胶囊缩略展示", 14)).toBe(
      "第一行 第二行 非常长的一段…",
    );

    const formatted = formatMessageWithQuotes(
      ["Shift Left 和 Skill 评测", "line 1\n\nline 3"],
      "这两条的优先级怎么排？",
    );
    expect(formatted).toBe(
      "> Shift Left 和 Skill 评测\n\n> line 1\n>\n> line 3\n\n这两条的优先级怎么排？",
    );

    expect(splitLeadingQuotes(formatted)).toEqual({
      quotes: ["Shift Left 和 Skill 评测", "line 1\n\nline 3"],
      body: "这两条的优先级怎么排？",
    });
    expect(splitLeadingQuotes("普通消息不含引用 > 符号")).toEqual({
      quotes: [],
      body: "普通消息不含引用 > 符号",
    });
  });

  test("positions popover above selection and flips below near top boundary", () => {
    const stageRect = { left: 0, top: 0, width: 600, height: 400 };
    const normal = computeSelectionPopoverPosition(
      { left: 200, top: 90, bottom: 112, width: 120, height: 22 },
      stageRect,
      { width: 110, height: 34 },
    );
    expect(normal).toEqual({ left: 205, top: 48, placement: "above" });

    const nearTop = computeSelectionPopoverPosition(
      { left: 10, top: 18, bottom: 38, width: 40, height: 20 },
      stageRect,
      { width: 110, height: 34 },
    );
    expect(nearTop).toEqual({ left: 8, top: 46, placement: "below" });
  });

  test("restricts selectable range to a single message body and excludes action chrome", () => {
    const host = document.createElement("div");
    host.innerHTML = `
      <article class="message assistant">
        <div class="message-body"><p id="p1">第一条回复正文</p></div>
      </article>
      <article class="message user">
        <div class="message-body">
          <div class="message-author"><span id="author">tester</span></div>
          <div class="user-bubble" id="u1">用户正文</div>
          <div class="user-actions"><button id="btn">复制</button></div>
        </div>
      </article>`;
    document.body.appendChild(host);
    try {
      const valid = document.createRange();
      valid.selectNodeContents(host.querySelector("#p1"));
      expect(isSelectableMessageRange(valid, host)).toBe(true);

      const crossMessage = document.createRange();
      crossMessage.setStart(host.querySelector("#p1").firstChild, 0);
      crossMessage.setEnd(host.querySelector("#u1").firstChild, 2);
      expect(isSelectableMessageRange(crossMessage, host)).toBe(false);

      const inButton = document.createRange();
      inButton.selectNodeContents(host.querySelector("#btn"));
      expect(isSelectableMessageRange(inButton, host)).toBe(false);

      const inAuthor = document.createRange();
      inAuthor.selectNodeContents(host.querySelector("#author"));
      expect(isSelectableMessageRange(inAuthor, host)).toBe(false);
    } finally {
      host.remove();
    }
  });
});

describe("SelectionQuotePopover in MessageHistory", () => {
  test("shows English/Chinese action on text selection and dismisses on click or Escape", () => {
    const onQuote = vi.fn();
    const scroll = createRef();
    const follow = { current: true };
    document.documentElement.dataset.lang = "en";

    const { container } = render(
      <MessageHistory
        messages={[{ role: "assistant", content: "Check schema compatibility first" }]}
        scroll={scroll}
        follow={follow}
        onQuoteSelection={onQuote}
        renderMessage={(m, index) => (
          <article key={index} className={`message ${m.role}`} data-message-index={index}>
            <div className="message-body">
              <p data-testid="target-text">{m.content}</p>
            </div>
          </article>
        )}
      />,
    );

    const stage = container.querySelector(".message-stage");
    stage.getBoundingClientRect = () => ({ left: 0, top: 0, right: 640, bottom: 480, width: 640, height: 480 });

    selectNodeContents(screen.getByTestId("target-text"));
    const toolbar = screen.getByRole("toolbar", { name: "Selected text actions" });
    expect(toolbar.textContent).not.toMatch(/[㐀-鿿]/);

    const button = within(toolbar).getByRole("button", { name: "Add to chat" });
    fireEvent.mouseDown(button);
    fireEvent.click(button);

    expect(onQuote).toHaveBeenCalledWith("Check schema compatibility first");
    expect(screen.queryByRole("toolbar")).toBeNull();

    // Re-select and dismiss via Escape
    selectNodeContents(screen.getByTestId("target-text"));
    expect(screen.getByRole("toolbar")).toBeInTheDocument();
    fireEvent.keyDown(window, { key: "Escape" });
    expect(screen.queryByRole("toolbar")).toBeNull();
  });
});

describe("App end-to-end quote to conversation flow", () => {
  test("adds selected quote chip to composer, formats Markdown quote on send, and renders user quote block", async () => {
    const user = userEvent.setup();
    Object.assign(chat, {
      activeId: "chat-quote-1",
      projectId: "p1",
      readOnly: false,
      busy: false,
      session: {
        id: "chat-quote-1",
        projectId: "p1",
        messages: [
          {
            role: "user",
            content: "> 先做只读校验\n\n如果校验不过怎么处理？",
          },
          {
            role: "assistant",
            content: "建议先完成 schema 兼容性校验与回归单测，通过人工门禁后再推送。",
          },
        ],
      },
    });
    chat.send.mockClear();

    const { container } = render(<App />);

    // Existing quoted user message renders structured blockquote inside .user-bubble
    const existingQuote = container.querySelector(".user-bubble .user-bubble-quote");
    expect(existingQuote).not.toBeNull();
    expect(existingQuote.textContent).toBe("先做只读校验");

    // Select text inside the assistant reply and click "添加到对话"
    const stage = container.querySelector(".message-stage");
    stage.getBoundingClientRect = () => ({ left: 0, top: 0, right: 800, bottom: 500, width: 800, height: 500 });
    const paragraph = screen.getByText(/建议先完成 schema 兼容性校验与回归单测/);
    selectNodeContents(paragraph);

    const addBtn = screen.getByRole("button", { name: "添加到对话" });
    fireEvent.mouseDown(addBtn);
    fireEvent.click(addBtn);

    // Chip appears in .composer-attachments
    const chip = container.querySelector(".composer-quote-chip");
    expect(chip).not.toBeNull();
    expect(chip.textContent).toContain("建议先完成 schema 兼容性校验与回归单测");

    // Type follow-up question and send
    const input = screen.getByLabelText("消息");
    await user.type(input, "这里失败会自动打回吗？");
    await user.click(screen.getByRole("button", { name: "发送消息" }));

    expect(chat.send).toHaveBeenCalledTimes(1);
    expect(chat.send).toHaveBeenCalledWith(
      expect.objectContaining({
        text: "> 建议先完成 schema 兼容性校验与回归单测，通过人工门禁后再推送。\n\n这里失败会自动打回吗？",
      }),
    );

    // Quote chip cleared after successful send
    expect(container.querySelector(".composer-quote-chip")).toBeNull();
  });
});
