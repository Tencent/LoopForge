import { afterEach, expect, test } from "vitest";
import { operationSummary, operationValidation, reviewedOperation } from "../src/operations.js";
import { actionName, projectEntryTarget } from "../src/platform.js";

afterEach(() => localStorage.clear());

test("localizes operation details without translating project and repository names", () => {
  localStorage.setItem("loopforge.lang", "en");
  const draft = { tool: "issues_import_tapd", body: { projectId: "p", url: "https://example.test", repositoryIds: ["r"], title: "用户需求" } };
  const result = operationSummary(draft, { projects: [{ id: "p", name: "用户项目" }], references: [{ id: "r", type: "repository", name: "用户仓库" }] });
  expect(result.title).toBe("Import TAPD requirement");
  expect(result.fields).toContainEqual(["Project", "用户项目"]);
  expect(result.fields).toContainEqual(["Repositories", "用户仓库"]);
  expect(result.fields).toContainEqual(["Name", "用户需求"]);
  expect(operationValidation({ tool: "issues_import_tapd", body: {} })).toBe("First specify the target project for the import.");
  expect(() => reviewedOperation(draft, { expected: {} })).toThrow("The operation has changed");
  expect(actionName("repositories_delete")).toBe("Delete repository");
  expect(projectEntryTarget({ tool: "projects_save", saved: true, body: { id: "p", name: "用户项目" } }).label).toContain("用户项目");
});

test("retains Chinese labels by default", () => {
  expect(actionName("runs_approve")).toBe("批准节点");
  expect(operationValidation({})).toBe("缺少操作名称，无法执行。");
});
