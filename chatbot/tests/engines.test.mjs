import { test } from "vitest";
import assert from "node:assert/strict";
import { conversationEngine, engineDetail, engineMissingKeyMessage, EXECUTORS } from "../src/engines.js";

const reply = [{ role: "user", content: "hi" }, { role: "assistant", model: "gpt-5.4", content: "ok" }];

test("Qoder CLI uses PAT wording and stays locked to its native sessions", () => {
  const qoder = EXECUTORS.find(engine => engine.id === "qoder");
  assert.equal(qoder.label, "Qoder CLI");
  assert.match(qoder.detail, /PAT/);
  const engine = {...qoder, name:qoder.label, configured:false};
  assert.equal(engineMissingKeyMessage(engine), "请先在个人配置中配置 Qoder CLI 凭据后再使用 Qoder CLI 模型");
  assert.equal(engineDetail(engine, []), "未配置 Qoder CLI 凭据，选择后去个人配置填写");
  assert.equal(engineMissingKeyMessage({id:"cursor", name:"Cursor CLI"}), "请先在个人配置中配置 Cursor CLI 凭据后再使用 Cursor CLI 模型");
  assert.equal(conversationEngine([{role:"assistant", model:"qoder:Auto", content:"ok"}], [], "codex"), "qoder");
});

test("an unprefixed reply stays on the session executor saved before model prefixes", () => {
  assert.equal(conversationEngine(reply, [], "codex"), "codex");
  assert.equal(conversationEngine(reply, [], "claude"), "claude-code");
  assert.equal(conversationEngine(reply, [], "agy"), "agy");
  assert.equal(conversationEngine(reply, [], "codebuddy"), "codebuddy");
  assert.equal(conversationEngine(reply), "codebuddy");
  assert.equal(conversationEngine([{ role: "assistant", model: "codex:gpt-5.4", content: "ok" }], [], "codebuddy"), "codex");
  assert.equal(conversationEngine([{ role: "assistant", model: "gpt-5.4", speakerAgentId: "role", content: "ok" }], [], "codex"), "");
});
