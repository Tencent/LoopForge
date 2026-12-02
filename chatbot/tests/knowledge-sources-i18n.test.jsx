import React from "react";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import KnowledgeSources from "../src/KnowledgeSources.jsx";

afterEach(() => { cleanup(); window.localStorage.clear(); });

const doc = { key: "1", citeIndex: 1, label: "用户文档.md", sourceName: "我的知识库", locators: ["片段名"], used: true, readFull: true };
const summary = { usedDocs: [doc], referencedDocs: [doc] };
const reads = [{ id: "1", tool: "search", query: "用户查询", evidences: [] }];

test("translates source UI but preserves external document names and query", () => {
  window.localStorage.setItem("loopforge.lang", "en");
  render(<KnowledgeSources knowledgeReads={reads} summary={summary} defaultOpen />);
  expect(screen.getByRole("region", { name: "Knowledge sources" })).toBeTruthy();
  expect(screen.getByText("Used 1 · Retrieved or read 1")).toBeTruthy();
  expect(screen.getAllByText("用户文档.md")).toHaveLength(2);
  expect(screen.getAllByText("Knowledge base: 我的知识库 · Passages: 片段名")).toHaveLength(2);
  expect(screen.getByText(/用户查询/)).toBeTruthy();
});

test("retains Chinese by default", () => {
  render(<KnowledgeSources knowledgeReads={reads} summary={summary} />);
  expect(screen.getByRole("region", { name: "知识库来源" })).toBeTruthy();
  expect(screen.getByText("实际使用 1 篇 · 检索读取 1 篇")).toBeTruthy();
});
