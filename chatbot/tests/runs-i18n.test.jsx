import { afterEach, expect, test } from "vitest";
import { approvalWaitReason, loopRunStatusLabel, runProblems } from "../src/runs.js";

afterEach(() => window.localStorage.clear());

const run = { id: "run-1", status: "waiting", workflowSnapshot: { name: "我的流程", nodes: [{ id: "a", name: "设计" }, { id: "b", name: "审批", type: "approval", taskPrompt: "用户填写的要求" }, { id: "c", name: "部署" }] }, nodes: { a: { status: "succeeded" }, b: { status: "waiting_approval" } } };

test("translates generated run explanations while retaining user data", () => {
  window.localStorage.setItem("loopforge.lang", "en");
  expect(loopRunStatusLabel({ status: "running" })).toBe("Running");
  expect(loopRunStatusLabel({ status: "custom状态" })).toBe("custom状态");
  expect(approvalWaitReason(run, "b")).toBe("LOOP “我的流程” has a manual approval gate at this step: “设计” completed; an authorized member must review the results and approve before continuing to “部署”. Approval instructions: 用户填写的要求");
  expect(runProblems(run)[0].reason).toContain("manual approval gate");
});

test("preserves original Chinese output", () => {
  expect(loopRunStatusLabel({ status: "running" })).toBe("运行中");
  expect(approvalWaitReason(run, "b")).toContain("确认要求：用户填写的要求");
});
