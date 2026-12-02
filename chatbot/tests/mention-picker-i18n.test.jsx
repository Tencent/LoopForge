import React, { createRef } from "react";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import MentionPicker from "../src/MentionPicker.jsx";

afterEach(() => { cleanup(); window.localStorage.clear(); });

function showPicker() {
  render(<MentionPicker trigger={{ query: "", end: 0 }} editor={createRef()} onClose={vi.fn()} onSelect={vi.fn()} />);
}

test("shows translated reference categories and accessible labels", () => {
  window.localStorage.setItem("loopforge.lang", "en");
  showPicker();
  expect(screen.getByRole("dialog", { name: "Reference a platform object" })).toBeTruthy();
  expect(screen.getByRole("textbox", { name: "Search references" })).toBeTruthy();
  expect(screen.getByRole("option", { name: /Requirement Find requirements and acceptance criteria/ })).toBeTruthy();
  expect(screen.getByRole("option", { name: /Repository Add repository context/ })).toBeTruthy();
});

test("retains Chinese categories by default", () => {
  showPicker();
  expect(screen.getByRole("dialog", { name: "引用平台对象" })).toBeTruthy();
  expect(screen.getByRole("option", { name: /需求 查找需求与验收条件/ })).toBeTruthy();
});
