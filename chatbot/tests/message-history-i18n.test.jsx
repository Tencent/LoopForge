import React, { createRef } from "react";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, test } from "vitest";
import MessageHistory from "../src/MessageHistory.jsx";

afterEach(() => {
  cleanup();
  window.localStorage.clear();
});

describe("message history language", () => {
  test.each([
    ["zh", "正在恢复对话…", "正在补齐更早的消息…", "显示更早的消息"],
    ["en", "Restoring conversation…", "Loading earlier messages…", "Show earlier messages"],
  ])("renders application labels in %s without translating user content", (lang, loading, earlier, more) => {
    window.localStorage.setItem("loopforge.lang", lang);
    const messages = Array.from({ length: 41 }, (_, index) => ({ id: index, text: "用户原文" }));
    render(<MessageHistory messages={messages} renderMessage={(message) => <p key={message.id}>{message.text}</p>}
      scroll={createRef()} follow={{ current: false }} loading earlier />);
    expect(screen.getByText(loading)).toBeTruthy();
    expect(screen.getByText(earlier)).toBeTruthy();
    expect(screen.getByRole("button", { name: more })).toBeTruthy();
    expect(screen.getAllByText("用户原文")).toHaveLength(40);
  });
});
