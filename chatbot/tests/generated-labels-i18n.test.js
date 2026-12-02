import { afterEach, expect, test } from "vitest";
import { artifactSourceLabel, collectArtifacts } from "../src/api.js";
import { sponsoredModelMessage } from "../src/useChat.js";

afterEach(() => localStorage.clear());

test("localizes generated artifact sources without changing stored markers or paths", () => {
  const [artifact] = collectArtifacts({ id: "s", messages: [{ role: "user", attachments: [{ id: "a", name: "文档.txt" }] }] });
  expect(artifact.source).toBe("上传的文件");
  expect(artifactSourceLabel(artifact.source)).toBe("上传的文件");
  localStorage.setItem("loopforge.lang", "en");
  expect(artifactSourceLabel(artifact.source)).toBe("Uploaded file");
  expect(artifact.source).toBe("上传的文件");
  expect(artifactSourceLabel("代码引用 · 路径/file.js:10")).toBe("Code reference · 路径/file.js:10");
  expect(artifactSourceLabel("external source 名称")).toBe("external source 名称");
});

test("localizes the shared model warning and preserves model names", () => {
  expect(sponsoredModelMessage(["模型-A"])).toContain("平台共享 CodeBuddy");
  localStorage.setItem("loopforge.lang", "en");
  expect(sponsoredModelMessage(["模型-A"])).toContain("Shared CodeBuddy supports these models: 模型-A");
});
