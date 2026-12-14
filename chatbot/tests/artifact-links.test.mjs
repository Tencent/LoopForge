import { describe, expect, test } from "vitest";
import { matchArtifactForPath, matchArtifactForStep } from "../src/artifact-links.js";

const plan = { id: "a-plan", path: "docs/plan.md", own: true };
const risk = { id: "a-risk", path: "docs/risk.md", own: true };

describe("matchArtifactForStep", () => {
  test("links only the step that writes the file", () => {
    const write = { kind: "tool", tool: "Write", detail: '{"file_path":"docs/plan.md"}', finishedAt: "x" };
    expect(matchArtifactForStep(write, [plan, risk])).toBe(plan);
    const publish = { kind: "tool", tool: "mcp__agentflow_session__workbench_publish_artifact", detail: '{"path":"docs/risk.md"}' };
    expect(matchArtifactForStep(publish, [plan, risk])).toBe(risk);
  });

  test("thinking, narration, reads and commands that mention the path get no link", () => {
    for (const step of [
      { kind: "thinking", text: "先写 docs/plan.md，再补 docs/risk.md" },
      { kind: "thinking", text: "计划输出 docs/plan.md" },
      { kind: "text", text: "已生成 docs/plan.md" },
      { kind: "tool", tool: "Read", detail: '{"file_path":"docs/plan.md"}' },
      { kind: "tool", tool: "Bash", detail: '{"command":"wc -l docs/plan.md"}' },
    ]) expect(matchArtifactForStep(step, [plan, risk])).toBeNull();
  });

  test("a write that names two artifacts is ambiguous", () => {
    const both = { kind: "tool", tool: "MultiEdit", detail: "docs/plan.md docs/risk.md" };
    expect(matchArtifactForStep(both, [plan, risk])).toBeNull();
  });
});

describe("matchArtifactForPath", () => {
  const own = { id: "own", path: "result.md", own: true };
  const upstream = { id: "up", path: "result.md" };
  const other = { id: "up2", path: "result.md" };

  test("an exact path shared by several artifacts prefers the node's own file", () => {
    expect(matchArtifactForPath("result.md", [upstream, own])).toBe(own);
  });

  test("still ambiguous after preferring own files: no link", () => {
    expect(matchArtifactForPath("result.md", [upstream, other])).toBeNull();
    expect(matchArtifactForPath("result.md", [own, { ...upstream, own: true }])).toBeNull();
  });

  test("a unique exact or base-name match still links", () => {
    expect(matchArtifactForPath("./docs/plan.md", [plan, risk])).toBe(plan);
    expect(matchArtifactForPath("risk.md", [plan, risk])).toBe(risk);
  });
});
