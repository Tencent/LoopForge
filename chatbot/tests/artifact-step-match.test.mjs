import { describe, expect, it } from "vitest";
import { matchArtifactForStep } from "../src/artifact-links.js";

const artifacts = [{ path: ".loopforge/artifacts/plan.md", name: "plan.md" }];

describe("matchArtifactForStep", () => {
  it("links a step that names the artifact as a whole path argument", () => {
    expect(matchArtifactForStep({ detail: "cat drafts/plan.md" }, artifacts)).toBe(artifacts[0]);
    expect(matchArtifactForStep({ detail: "Write plan.md" }, artifacts)).toBe(artifacts[0]);
    expect(matchArtifactForStep({ detail: "sed -n 1,20p plan.md" }, artifacts)).toBe(artifacts[0]);
    expect(matchArtifactForStep({ detail: "查看 plan.md，继续改" }, artifacts)).toBe(artifacts[0]);
  });

  it("matches a path next to a Chinese action without changing full filename matches", () => {
    for (const detail of ["查看plan.md", "写入plan.md", "生成plan.md，继续", "打开drafts/plan.md"]) {
      expect(matchArtifactForStep({ detail }, artifacts)).toBe(artifacts[0]);
    }
    const literal = { path: "docs/查看plan.md", name: "查看plan.md" };
    expect(matchArtifactForStep({ detail: "查看plan.md" }, [...artifacts, literal])).toBe(literal);
    expect(matchArtifactForStep({ detail: "查看old-plan.md" }, artifacts)).toBeNull();
  });

  it("ignores longer file names that merely contain the artifact name", () => {
    expect(matchArtifactForStep({ detail: "cat drafts/old-plan.md" }, artifacts)).toBeNull();
    expect(matchArtifactForStep({ detail: "Write notes/test-plan.md" }, artifacts)).toBeNull();
    expect(matchArtifactForStep({ detail: "cp plan.md.bak x" }, artifacts)).toBeNull();
    expect(matchArtifactForStep({ detail: "updated old-plan.md" }, artifacts)).toBeNull();
  });

  it("still finds a unique basename mentioned in step output", () => {
    expect(
      matchArtifactForStep({ detail: "write", output: "已写入 plan.md" }, artifacts),
    ).toBe(artifacts[0]);
  });

  it("does not pick between artifacts sharing a basename", () => {
    const two = [{ path: "a/plan.md" }, { path: "b/plan.md" }];
    expect(matchArtifactForStep({ detail: "cat plan.md" }, two)).toBeNull();
    expect(matchArtifactForStep({ detail: "cat b/plan.md" }, two)).toBe(two[1]);
  });

  it("returns null without step text or artifacts", () => {
    expect(matchArtifactForStep(null, artifacts)).toBeNull();
    expect(matchArtifactForStep({ detail: "plan.md" }, [])).toBeNull();
    expect(matchArtifactForStep({ detail: "" }, artifacts)).toBeNull();
  });
});
