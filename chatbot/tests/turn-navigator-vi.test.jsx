import React from "react";
import { fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import TurnNavigator from "../src/TurnNavigator.jsx";
import { extractConversationTurns } from "../src/turn-navigator.js";

afterEach(() => localStorage.removeItem("loopforge.lang"));

test("Vietnamese outline translates system labels and fallback previews without changing user text", () => {
  localStorage.setItem("loopforge.lang", "vi");
  const turns = [
    {
      id: "u1", turnNumber: 1, localIndex: 0,
      promptText: "规则", promptFallback: false,
      replyPreview: "保存", replyFallback: false, replyPending: false,
    },
    {
      id: "u2", turnNumber: 2, localIndex: 2,
      promptText: "上传的文件", promptFallback: true,
      replyPreview: "", replyFallback: false, replyPending: true,
    },
  ];
  const { container } = render(<TurnNavigator turns={turns} activeIndex={1} />);
  const outline = container.querySelector(".turn-nav");
  expect(outline).toHaveAttribute("aria-label", "Mục lục hội thoại");
  fireEvent.click(container.querySelector(".turn-nav-rail-btn"), { detail: 0 });
  expect(screen.getByRole("region", { name: "Danh sách lượt hội thoại" })).toBeInTheDocument();
  expect(screen.getByRole("button", { name: "Tệp đã tải lên" })).toBeInTheDocument();
  expect(container.querySelector(".turn-nav-preview-text")).toHaveTextContent("Đang tạo phản hồi…");
  const authored = screen.getByRole("button", { name: "规则" }).querySelector(".turn-nav-item-text");
  expect(authored).toHaveTextContent("规则");
  expect(authored).toHaveAttribute("data-i18n-skip");
  fireEvent.pointerEnter(authored.closest("button"));
  const preview = container.querySelector(".turn-nav-preview-text");
  expect(preview).toHaveTextContent("保存");
  expect(preview).toHaveAttribute("data-i18n-skip");
});

test("English outline uses English controls and localizes empty-message fallbacks", () => {
  localStorage.setItem("loopforge.lang", "en");
  const turns = [
    {
      id: "empty", turnNumber: 1, localIndex: 0,
      promptText: "（空消息）", promptFallback: true,
      replyPreview: "", replyFallback: false, replyPending: false,
    },
  ];
  const { container } = render(<TurnNavigator turns={turns} activeIndex={0} />);
  expect(container.querySelector(".turn-nav")).toHaveAttribute("aria-label", "Conversation outline");
  fireEvent.click(container.querySelector(".turn-nav-rail-btn"), { detail: 0 });
  expect(screen.getByRole("region", { name: "Conversation outline list" })).toBeInTheDocument();
  expect(screen.getByRole("button", { name: "Empty message" })).toBeInTheDocument();
  expect(container.querySelector(".turn-nav-preview-text")).toHaveTextContent("No reply yet");
});

test("Vietnamese stopped and unfinished system copy keeps the original error details", () => {
  localStorage.setItem("loopforge.lang", "vi");
  const turns = extractConversationTurns([
    { role: "user", content: "Kiểm tra tài liệu" },
    { role: "assistant", content: JSON.stringify({ message: "", drafts: [], stopped: true }) },
    { role: "user", content: "规则" },
    { role: "assistant", content: "", unfinished: "保存" },
  ]);
  const { container } = render(<TurnNavigator turns={turns} activeIndex={0} />);
  fireEvent.click(container.querySelector(".turn-nav-rail-btn"), { detail: 0 });
  expect(container.querySelector(".turn-nav-preview-text")).toHaveTextContent("Đã dừng. Phần trên là nội dung trước khi dừng.");
  fireEvent.pointerEnter(screen.getByRole("button", { name: "规则" }));
  expect(container.querySelector(".turn-nav-preview-text")).toHaveTextContent("Lượt này chưa hoàn tất · 保存");
  expect(container.querySelector(".turn-nav-preview-text")).toHaveAttribute("data-i18n-skip");
});
