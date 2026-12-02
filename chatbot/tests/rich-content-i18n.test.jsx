import React from "react";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import { ArtifactPreview, CopyButton, Slides } from "../src/RichContent.jsx";

afterEach(() => { cleanup(); localStorage.clear(); });

test("localizes artifact controls and preserves artifact content", () => {
  localStorage.setItem("loopforge.lang", "en");
  render(<ArtifactPreview artifact={{ name: "用户文件.md", kind: "code", content: "用户内容" }} />);
  expect(screen.getByLabelText("Artifact toolbar")).toBeTruthy();
  expect(screen.getByLabelText("Copy content")).toBeTruthy();
  expect(screen.getByText("用户文件.md")).toBeTruthy();
  expect(screen.getByText("用户内容")).toBeTruthy();
});

test("localizes slide navigation while retaining Chinese defaults", () => {
  localStorage.setItem("loopforge.lang", "en");
  const view = render(<Slides source={'# 用户标题\n\n内容'} />);
  expect(screen.getByLabelText("Slide 1")).toBeTruthy();
  expect(screen.getByText("Download PowerPoint")).toBeTruthy();
  expect(screen.getByRole("heading", { name: "用户标题" })).toBeTruthy();
  view.unmount();
  localStorage.clear();
  render(<CopyButton value="text" />);
  expect(screen.getByLabelText("复制")).toBeTruthy();
});
