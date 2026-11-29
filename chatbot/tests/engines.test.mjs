import { test } from "vitest";
import assert from "node:assert/strict";
import { conversationEngine, engineDetail, engineMissingKeyMessage, EXECUTORS } from "../src/engines.js";

const reply = [{ role: "user", content: "hi" }, { role: "assistant", model: "gpt-5.4", content: "ok" }];

test("Qoder CLI uses PAT wording and stays locked to its native sessions", () => {
  const qoder = EXECUTORS.find(engine => engine.id === "qoder");
  assert.equal(qoder.label, "Qoder CLI");
  assert.match(qoder.detail, /PAT/);
  assert.match(engineMissingKeyMessage(qoder), /Qoder CLI PAT/);
  assert.match(engineDetail({...qoder, configured:false}, []), /PAT/);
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
