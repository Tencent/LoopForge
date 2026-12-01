import { test } from "node:test";
import assert from "node:assert/strict";
import * as execution from "../../chatbot/src/execution-target.js";

const online = { id: "runner-a", status: "online" };
const other = { id: "runner-b", status: "online" };
const resolve = (overrides = {}) => execution.resolveExecutionMachine({
  chosen: null, draftTarget: null, suggestedRunner: "", availableMachines: [online, other], ...overrides,
});

test("a previously selected runner that disappears does not fall back to another runner", () => {
  assert.deepEqual(resolve({ chosen: "runner-a", suggestedRunner: "runner-b", availableMachines: [other] }), { runnerId: "runner-a", blocker: "unavailable" });
});
test("a persisted draft target that is no longer accessible does not fall back to cloud", () => {
  assert.deepEqual(resolve({ draftTarget: { pool: "runner", runnerId: "runner-a" }, availableMachines: [] }), { runnerId: "runner-a", blocker: "unavailable" });
});
test("an offline runner cannot be dispatched", () => {
  assert.deepEqual(resolve({ chosen: "runner-a", availableMachines: [{ ...online, status: "offline" }] }), { runnerId: "runner-a", blocker: "offline" });
});
test("a suggested runner missing from authorized inventory is blocked", () => {
  assert.deepEqual(resolve({ suggestedRunner: "runner-a", availableMachines: [] }), { runnerId: "runner-a", blocker: "unavailable" });
});
test("an accessible online runner is retained and allowed", () => {
  assert.deepEqual(resolve({ chosen: "runner-a", suggestedRunner: "runner-b" }), { runnerId: "runner-a", blocker: "" });
});
test("an explicit cloud choice overrides the draft and default runner", () => {
  assert.deepEqual(resolve({ chosen: "", draftTarget: { pool: "runner", runnerId: "runner-a" }, suggestedRunner: "runner-b" }), { runnerId: "", blocker: "" });
});
test("a cloud draft remains cloud rather than using the suggested runner", () => {
  assert.deepEqual(resolve({ draftTarget: { pool: "cloud" }, suggestedRunner: "runner-b" }), { runnerId: "", blocker: "" });
});
test("a runner draft without an ID cannot silently fall back", () => {
  assert.deepEqual(resolve({ draftTarget: { pool: "runner" }, suggestedRunner: "runner-b" }), { runnerId: "", blocker: "unavailable" });
});
