import { test } from "vitest";
import assert from "node:assert/strict";
import { conversationEngine } from "../src/engines.js";

const reply = [{ role: "user", content: "hi" }, { role: "assistant", model: "gpt-5.4", content: "ok" }];

test("an unprefixed reply stays on the session executor saved before model prefixes", () => {
  assert.equal(conversationEngine(reply, [], "codex"), "codex");
  assert.equal(conversationEngine(reply, [], "claude"), "claude-code");
  assert.equal(conversationEngine(reply, [], "agy"), "agy");
  assert.equal(conversationEngine(reply, [], "codebuddy"), "codebuddy");
  assert.equal(conversationEngine(reply), "codebuddy");
  assert.equal(conversationEngine([{ role: "assistant", model: "codex:gpt-5.4", content: "ok" }], [], "codebuddy"), "codex");
  assert.equal(conversationEngine([{ role: "assistant", model: "gpt-5.4", speakerAgentId: "role", content: "ok" }], [], "codex"), "");
});

import { EXECUTORS, engineBrand, engineDetail, engineMissingKeyMessage } from "../src/engines.js";

test("Grok Build is presented as OAuth on a personal Runner, not an API-key CLI", () => {
  const grok = EXECUTORS.find((item) => item.id === "grok");
  assert.ok(grok);
  assert.equal(grok.label, "Grok Build");
  assert.equal(engineBrand("grok"), "grok");
  assert.match(engineDetail({ id: "grok", name: "Grok Build", configured: false }, []), /Runner/i);
  assert.match(engineMissingKeyMessage({ id: "grok", name: "Grok Build" }), /Runner/i);
});

import { CREDENTIALS } from "../src/credentials.js";

test("Grok Build does not expose a misleading personal API-key credential", () => {
  assert.equal(CREDENTIALS["agentCli.grok"], undefined);
});
