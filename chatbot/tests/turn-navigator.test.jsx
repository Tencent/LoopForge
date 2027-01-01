import React, { createRef } from "react";
import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { readFileSync } from "node:fs";
import path from "node:path";
import { describe, expect, test, vi } from "vitest";
import { confirmationCaption } from "../src/api.js";
import MessageHistory from "../src/MessageHistory.jsx";
import TurnNavigator from "../src/TurnNavigator.jsx";
import {
  extractConversationTurns,
  findActiveTurnIndex,
  stripMarkdownForPreview,
  tickProximity,
} from "../src/turn-navigator.js";

describe("turn-navigator model", () => {
  test("extracts user turns, skips internal confirmation receipts, and summarizes assistant replies", () => {
    const messages = [
      { role: "user", content: "https://doc.weixin.qq.com/sheet/e3_ATAATA" },
      {
        role: "assistant",
        content: JSON.stringify({
          message: "## 表格进度\n\n已更新 **4 行** 并标记 [PR #12](https://example.com/12) [[knowledge:doc-1]]。",
          drafts: [],
        }),
      },
      {
        role: "user",
        content:
          "已确认并执行 agents_save。请核对这条草稿的保存回执，继续完成原始请求；不要重复刚才的写入，下一项需要确认时提交草稿，全部完成时总结实际结果。",
      },
      {
        role: "assistant",
        content: JSON.stringify({
          message: "保存完成，已继续更新第 12.03 行。",
          drafts: [],
        }),
      },
      {
        role: "assistant",
        content: JSON.stringify({
          message: "",
          drafts: [{ tool: "issues_dispatch", proposal: { reason: "走 LOOP" }, decision: "expired" }],
        }),
      },
      {
        role: "user",
        trigger: "proposal_timeout",
        content: "LOOP 建议超时未确认，这件事由你直接完成。",
      },
      { role: "user", content: "看看现在的PR情况，来修改一下表格" },
      {
        role: "assistant",
        content: "对照了最新 PR 状态，表格已改了 4 行。",
      },
    ];
    // Simulate a saved receipt before the internal confirmation message so confirmationCaption matches.
    messages[1] = {
      role: "assistant",
      content: JSON.stringify({
        message: "已准备保存角色。",
        drafts: [{ tool: "agents_save", saved: true }],
      }),
    };

    const turns = extractConversationTurns(messages);
    expect(turns).toHaveLength(2);
    expect(turns[0]).toMatchObject({
      turnNumber: 1,
      localIndex: 0,
      promptText: "https://doc.weixin.qq.com/sheet/e3_ATAATA",
      promptFallback: false,
      replyPreview: "保存完成，已继续更新第 12.03 行。",
    });
    expect(turns[1]).toMatchObject({
      turnNumber: 2,
      localIndex: 6,
      promptText: "看看现在的PR情况，来修改一下表格",
      replyPreview: "对照了最新 PR 状态，表格已改了 4 行。",
    });
  });

  test("strips link markup in linear time when a link target never closes", () => {
    // A streamed half link, or a link with a title, leaves "](" followed by a run of
    // URL characters and no closing ")". That input used to backtrack exponentially
    // (about 4 s at 29 characters, doubling per character) and froze the chat page.
    // 29 characters: seconds on the old pattern, well under a millisecond now.
    const url = `https://example.com/${"a".repeat(9)}`;
    const started = performance.now();
    expect(stripMarkdownForPreview(`[文档](${url} "title")`)).toBe(`[文档](${url} "title")`);
    expect(stripMarkdownForPreview(`回复写到一半：[文档](${url}`)).toBe(`回复写到一半：[文档](${url}`);
    expect(performance.now() - started).toBeLessThan(1000);

    expect(stripMarkdownForPreview("见 [链接](https://a.b/x) 和 [维基](https://w.org/A_(b)_c)。")).toBe(
      "见 链接 和 维基。",
    );
  });

  test("strips markdown syntax cleanly and handles attachments, references, and live streaming", () => {
    expect(
      stripMarkdownForPreview(
        "# 标题\n> 引用\n- 第一项 `foo_bar` 与 **加粗** 和 [链接](https://a.b) [[knowledge:k1]]",
      ),
    ).toBe("标题 引用 第一项 foo_bar 与 加粗 和 链接");

    const turns = extractConversationTurns(
      [
        { role: "user", content: "", attachments: [{ id: "a1", name: "report.png" }] },
        { role: "assistant", content: "" },
        { role: "user", content: "", references: [{ type: "issue", id: "i1", name: "修复登录" }] },
        { role: "user", content: "正在问的新问题" },
      ],
      { busy: true, live: { answer: "", thinking: "思考中", activity: [] } },
    );

    expect(turns[0].promptText).toBe("report.png");
    expect(turns[0].promptFallback).toBe(false);
    expect(turns[1].promptText).toBe("@修复登录");
    expect(turns[2].replyPreview).toBe("");
    expect(turns[2].replyPending).toBe(true);

    const streamingTurns = extractConversationTurns(
      [{ role: "user", content: "实时回复测试" }],
      { busy: true, live: { answer: "已经输出了 **一半** 内容", activity: [] } },
    );
    expect(streamingTurns[0].replyPending).toBe(false);
    expect(streamingTurns[0].replyPreview).toBe("已经输出了 一半 内容");
  });

  test("never leaks raw JSON without a message field and marks pending when last turn is still running without text", () => {
    const messages = [
      { role: "user", content: "第A轮：正常回复" },
      { role: "assistant", content: "登录报错已修复。" },
      { role: "user", content: "第B轮：只出草稿的问题" },
      {
        role: "assistant",
        content: JSON.stringify({
          drafts: [{ tool: "update_issue", content: "draft body" }],
        }),
      },
      { role: "user", content: "第C轮：只有空JSON和计划" },
      {
        role: "assistant",
        content: JSON.stringify({
          drafts: [{ content: "draft body" }],
          plan: "x",
        }),
      },
      { role: "user", content: "第D轮：刚插入空助手占位且仍在生成" },
      {
        role: "assistant",
        content: JSON.stringify({ drafts: [] }),
        activity: [{ kind: "tool", tool: "Read", detail: "app.js" }],
      },
    ];

    const turns = extractConversationTurns(messages, {
      busy: true,
      live: { answer: "", activity: [{ kind: "tool", tool: "Read" }] },
    });

    expect(turns).toHaveLength(4);
    expect(turns[0].replyPreview).toBe("登录报错已修复。");
    expect(turns[1].replyPreview).toBe("执行 update_issue");
    expect(turns[1].replyPreview).not.toContain("{");
    expect(turns[2].replyPreview).toBe("");
    expect(turns[2].replyPending).toBe(false);
    expect(turns[3].replyPreview).toBe("");
    expect(turns[3].replyPending).toBe(true);

    // Also treats generation.status === "running" as streaming when busy is false.
    const refreshedTurns = extractConversationTurns(
      [
        { role: "user", content: "刷新后仍在跑" },
        { role: "assistant", content: JSON.stringify({ drafts: [] }) },
      ],
      { busy: false, generation: { status: "running" } },
    );
    expect(refreshedTurns[0].replyPending).toBe(true);
  });

  test("computes graduated tick proximity and viewport active turn", () => {
    expect([0, 1, 2, 3, 4].map((i) => tickProximity(i, 3))).toEqual([3, 2, 1, 0, 1]);

    const turns = [
      { localIndex: 0 },
      { localIndex: 2 },
      { localIndex: 4 },
    ];
    const positions = new Map([
      [0, { top: -320 }],
      [2, { top: 80 }],
      [4, { top: 420 }],
    ]);
    expect(
      findActiveTurnIndex(turns, positions, {
        scrollTop: 320,
        scrollHeight: 1500,
        clientHeight: 600,
      }),
    ).toBe(1);

    // At the bottom of the scroll viewport, the bottom turn becomes active.
    expect(
      findActiveTurnIndex(turns, positions, {
        scrollTop: 900,
        scrollHeight: 1500,
        clientHeight: 600,
      }),
    ).toBe(2);
  });
});

describe("TurnNavigator component", () => {
  const sampleTurns = [
    {
      id: "turn-0",
      turnNumber: 1,
      localIndex: 0,
      promptText: "第一轮问题：检查表格",
      promptFallback: false,
      replyPreview: "第一轮回复：已检查完成，共有 3 处异常。",
      replyFallback: false,
      replyPending: false,
    },
    {
      id: "turn-2",
      turnNumber: 2,
      localIndex: 2,
      promptText: "第二轮问题：修改 PR 状态",
      promptFallback: false,
      replyPreview: "第二轮回复：对照了最新 PR 状态，表格已改了 4 行。",
      replyFallback: false,
      replyPending: false,
    },
  ];

  test("renders nothing when there are no turns", () => {
    const { container } = render(<TurnNavigator turns={[]} activeIndex={-1} />);
    expect(container.querySelector(".turn-nav")).toBeNull();
  });

  test("opens on hover, previews hovered turns, and jumps on click", async () => {
    vi.useFakeTimers();
    const onJump = vi.fn();
    const { container } = render(
      <TurnNavigator turns={sampleTurns} activeIndex={1} onJump={onJump} />,
    );

    const railBtn = screen.getByRole("button", { name: "对话目录" });
    expect(container.querySelectorAll(".turn-nav-tick")).toHaveLength(2);
    expect(container.querySelector(".turn-nav-popover")).toBeNull();

    fireEvent.pointerEnter(railBtn, { pointerType: "mouse" });
    act(() => {
      vi.advanceTimersByTime(60);
    });

    const popover = container.querySelector(".turn-nav-popover");
    expect(popover).not.toBeNull();
    expect(within(popover).getByText("第二轮回复：对照了最新 PR 状态，表格已改了 4 行。")).toBeInTheDocument();

    const firstRow = within(popover).getByRole("button", { name: "第一轮问题：检查表格" });
    const secondRow = within(popover).getByRole("button", { name: "第二轮问题：修改 PR 状态" });
    expect(secondRow).toHaveAttribute("aria-current", "true");
    expect(firstRow).not.toHaveAttribute("aria-current");

    fireEvent.pointerEnter(firstRow);
    expect(within(popover).getByText("第一轮回复：已检查完成，共有 3 处异常。")).toBeInTheDocument();
    // Current turn keeps aria-current="true" while hovering another row.
    expect(secondRow).toHaveAttribute("aria-current", "true");

    fireEvent.click(firstRow, { detail: 1 });
    expect(onJump).toHaveBeenCalledWith(sampleTurns[0], 0, { fromKeyboard: false });
    expect(railBtn).toHaveAttribute("aria-expanded", "false");
    vi.useRealTimers();
  });

  test("supports keyboard navigation with arrows, Enter, and Escape", async () => {
    const onJump = vi.fn();
    render(<TurnNavigator turns={sampleTurns} activeIndex={1} onJump={onJump} />);

    const railBtn = screen.getByRole("button", { name: "对话目录" });
    railBtn.focus();
    fireEvent.keyDown(railBtn, { key: "ArrowDown" });

    const secondRow = await screen.findByRole("button", { name: "第二轮问题：修改 PR 状态" });
    await waitFor(() => expect(secondRow).toHaveFocus());

    fireEvent.keyDown(secondRow, { key: "ArrowUp" });
    const firstRow = screen.getByRole("button", { name: "第一轮问题：检查表格" });
    expect(firstRow).toHaveFocus();
    expect(screen.getByText("第一轮回复：已检查完成，共有 3 处异常。")).toBeInTheDocument();

    fireEvent.keyDown(firstRow, { key: "Escape" });
    expect(railBtn).toHaveAttribute("aria-expanded", "false");
    expect(railBtn).toHaveFocus();

    fireEvent.keyDown(railBtn, { key: "Home" });
    const homeRow = await screen.findByRole("button", { name: "第一轮问题：检查表格" });
    await waitFor(() => expect(homeRow).toHaveFocus());
    fireEvent.click(homeRow, { detail: 0 });
    expect(onJump).toHaveBeenCalledWith(sampleTurns[0], 0, { fromKeyboard: true });
  });
});

describe("MessageHistory integration", () => {
  test("reveals and scrolls to an earlier turn beyond the initial 40-message tail", async () => {
    const messages = [];
    for (let i = 0; i < 30; i += 1) {
      messages.push({ role: "user", content: `问题 ${i + 1}` });
      messages.push({ role: "assistant", content: `回答 ${i + 1}` });
    }
    const scrollRef = createRef();
    const followRef = { current: true };
    const { container } = render(
      <MessageHistory
        messages={messages}
        scroll={scrollRef}
        follow={followRef}
        renderMessage={(message, index) => (
          <article key={index} className={`message ${message.role}`} data-message-index={index}>
            <div className="user-bubble" data-i18n-skip="">{message.content}</div>
          </article>
        )}
      />,
    );

    // Initially only the tail 40 messages (indices 20..59) are mounted.
    expect(container.querySelector('[data-message-index="0"]')).toBeNull();
    expect(container.querySelectorAll(".turn-nav-tick")).toHaveLength(30);

    const scrollToSpy = vi.fn();
    Object.defineProperty(scrollRef.current, "scrollHeight", { configurable: true, value: 3000 });
    Object.defineProperty(scrollRef.current, "clientHeight", { configurable: true, value: 600 });
    scrollRef.current.scrollTop = 1200;
    scrollRef.current.getBoundingClientRect = () => ({ top: 100, height: 600 });
    scrollRef.current.scrollTo = scrollToSpy;

    const railBtn = screen.getByRole("button", { name: "对话目录" });
    fireEvent.click(railBtn, { detail: 0 });

    const firstTurnBtn = await screen.findByRole("button", { name: "问题 1" });
    fireEvent.click(firstTurnBtn, { detail: 1 });

    await waitFor(() => {
      expect(container.querySelector('[data-message-index="0"]')).not.toBeNull();
    });
    const renderedIndexes = [...container.querySelectorAll("[data-message-index]")].map(
      (node) => node.dataset.messageIndex,
    );
    expect(new Set(renderedIndexes).size).toBe(renderedIndexes.length);
    expect(scrollToSpy).toHaveBeenCalledWith({ top: 1076, behavior: "auto" });
    expect(followRef.current).toBe(false);
  });

  test("keeps follow=false when scrolling up from bottom or mid-smooth-jump", async () => {
    const messages = [
      { role: "user", content: "第一轮" },
      { role: "assistant", content: "第一轮回复" },
      { role: "user", content: "第二轮" },
      { role: "assistant", content: "第二轮回复" },
    ];
    const scrollRef = createRef();
    const followRef = { current: true };
    const { container } = render(
      <MessageHistory
        messages={messages}
        scroll={scrollRef}
        follow={followRef}
        renderMessage={(message, index) => (
          <article key={index} className={`message ${message.role}`} data-message-index={index}>
            <div className="user-bubble" data-i18n-skip="">{message.content}</div>
          </article>
        )}
      />,
    );

    const scroller = scrollRef.current;
    Object.defineProperty(scroller, "scrollHeight", { configurable: true, value: 1800 });
    Object.defineProperty(scroller, "clientHeight", { configurable: true, value: 600 });
    scroller.getBoundingClientRect = () => ({ top: 60, height: 600 });
    scroller.scrollTo = vi.fn();

    // Start settled at the bottom, then wheel up by 40px (still within 110px of bottom).
    scroller.scrollTop = 1200;
    fireEvent.scroll(scroller);
    expect(followRef.current).toBe(true);

    fireEvent.wheel(scroller, { deltaY: -80 });
    scroller.scrollTop = 1160;
    fireEvent.scroll(scroller);
    expect(followRef.current).toBe(false);

    // Return to bottom and jump smoothly to turn 0; intermediate scroll frames near
    // the bottom 110px zone must not flip follow back to true.
    scroller.scrollTop = 1200;
    fireEvent.scroll(scroller);
    expect(followRef.current).toBe(true);

    const firstArticle = container.querySelector('[data-message-index="0"]');
    firstArticle.getBoundingClientRect = () => ({ top: -1000, height: 48 });

    fireEvent.click(screen.getByRole("button", { name: "对话目录" }), { detail: 0 });
    fireEvent.click(await screen.findByRole("button", { name: "第一轮" }), { detail: 1 });
    expect(followRef.current).toBe(false);

    scroller.scrollTop = 1150;
    fireEvent.scroll(scroller);
    expect(followRef.current).toBe(false);
  });

  test("scrolls smoothly to an already-mounted turn using relative viewport offsets", async () => {
    const messages = [
      { role: "user", content: "第一轮" },
      { role: "assistant", content: "第一轮回复" },
      { role: "user", content: "第二轮" },
      { role: "assistant", content: "第二轮回复" },
    ];
    const scrollRef = createRef();
    const followRef = { current: true };
    const { container } = render(
      <MessageHistory
        messages={messages}
        scroll={scrollRef}
        follow={followRef}
        renderMessage={(message, index) => (
          <article key={index} className={`message ${message.role}`} data-message-index={index}>
            <div className="user-bubble" data-i18n-skip="">{message.content}</div>
          </article>
        )}
      />,
    );

    const scrollToSpy = vi.fn();
    Object.defineProperty(scrollRef.current, "scrollHeight", { configurable: true, value: 1800 });
    Object.defineProperty(scrollRef.current, "clientHeight", { configurable: true, value: 600 });
    scrollRef.current.scrollTop = 900;
    scrollRef.current.scrollTo = scrollToSpy;
    scrollRef.current.getBoundingClientRect = () => ({ top: 60, height: 600 });
    const firstArticle = container.querySelector('[data-message-index="0"]');
    firstArticle.getBoundingClientRect = () => ({ top: -720, height: 48 });

    fireEvent.click(screen.getByRole("button", { name: "对话目录" }), { detail: 0 });
    fireEvent.click(await screen.findByRole("button", { name: "第一轮" }), { detail: 1 });

    expect(scrollToSpy).toHaveBeenCalledWith({ top: 96, behavior: "smooth" });
    expect(followRef.current).toBe(false);
    expect(firstArticle.classList.contains("is-turn-nav-target")).toBe(true);
  });

  test("English i18n translates outline controls while preserving user and assistant text", async () => {
    const prevLang = document.documentElement.dataset.lang;
    document.documentElement.dataset.lang = "en";
    for (const file of ["i18n-en.js", "i18n.js"]) {
      window.eval(readFileSync(path.resolve(process.cwd(), "../web", file), "utf8"));
    }
    try {
      const turns = [
        {
          id: "turn-0",
          turnNumber: 1,
          localIndex: 0,
          promptText: "取消",
          promptFallback: false,
          replyPreview: "保存",
          replyFallback: false,
          replyPending: false,
        },
        {
          id: "turn-2",
          turnNumber: 2,
          localIndex: 2,
          promptText: "第二问",
          promptFallback: false,
          replyPreview: "",
          replyFallback: false,
          replyPending: false,
        },
      ];
      const { container } = render(
        <TurnNavigator turns={turns} activeIndex={0} />,
      );
      const railBtn = container.querySelector(".turn-nav-rail-btn");
      fireEvent.click(railBtn, { detail: 0 });
      await new Promise((resolve) => setTimeout(resolve, 0));

      expect(container.querySelector(".turn-nav").getAttribute("aria-label")).toBe("Conversation outline");
      expect(container.querySelector(".turn-nav-item-text").textContent).toBe("取消");
      expect(container.querySelector(".turn-nav-preview-text").textContent).toBe("保存");

      fireEvent.pointerEnter(container.querySelector('[data-turn-nav-item="1"]'));
      await new Promise((resolve) => setTimeout(resolve, 0));
      expect(container.querySelector(".turn-nav-preview-text").textContent).toBe("No reply yet");
    } finally {
      document.documentElement.dataset.lang = prevLang || "";
    }
  });
});

test("the confirmation receipt caption is English in English mode", async () => {
  const previousLang = document.documentElement.dataset.lang;
  document.documentElement.dataset.lang = "en";
  window.eval(readFileSync(path.resolve(process.cwd(), "../web/i18n-en.js"), "utf8"));
  window.eval(readFileSync(path.resolve(process.cwd(), "../web/i18n.js"), "utf8"));
  try {
    const previous = {
      role: "assistant",
      content: JSON.stringify({
        message: "Ready to approve.",
        drafts: [{ tool: "runs_approve", saved: true }],
      }),
    };
    const message = {
      role: "user",
      content:
        "已确认并执行 runs_approve。请核对这条草稿的保存回执，继续完成原始请求；不要重复刚才的写入，下一项需要确认时提交草稿，全部完成时总结实际结果。",
    };
    expect(confirmationCaption(message, previous)).toBe(
      'Confirmed “Approve step”. Continuing.',
    );
    const savePrevious = {
      role: "assistant",
      content: JSON.stringify({
        message: "Draft ready.",
        drafts: [{ tool: "issues_save", saved: true }],
      }),
    };
    const saveMessage = {
      role: "user",
      content:
        "已确认并执行 issues_save。请核对这条草稿的保存回执，继续完成原始请求；不要重复刚才的写入，下一项需要确认时提交草稿，全部完成时总结实际结果。",
    };
    expect(confirmationCaption(saveMessage, savePrevious)).toBe(
      'Confirmed “Save requirement”. Continuing.',
    );
  } finally {
    document.documentElement.dataset.lang = previousLang || "";
  }
});
