import { afterEach, expect, test } from "vitest";
import { activityFace, activityGroupSummary } from "../src/activity.js";

afterEach(() => window.localStorage.clear());

test("translates generated activity labels, not external content", () => {
  window.localStorage.setItem("loopforge.lang", "en");
  expect(activityFace({ kind: "tool", tool: "Read" }).done).toBe("Read");
  expect(activityFace({ kind: "tool", tool: "repositories_list" }).busy).toBe("Listing repositories");
  expect(activityFace({ kind: "tool", tool: "Agent", role: "用户角色" }).done).toBe("“用户角色” completed");
  expect(activityFace({ kind: "status", text: "外部状态" }).busy).toBe("外部状态");
  expect(activityGroupSummary([{ kind: "tool", tool: "Read" }, { kind: "tool", tool: "Bash" }])).toBe("Read, Ran");
});

test("retains Chinese summaries", () => {
  expect(activityFace({ kind: "tool", tool: "Read" }).done).toBe("已读取");
  expect(activityGroupSummary([{ kind: "tool", tool: "Read" }])).toBe("已读取文件");
});
