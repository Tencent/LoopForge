import { describe, expect, it } from "vitest";
import { matchArtifactForStep } from "../src/artifact-links.js";

const artifacts = [{ path: ".loopforge/artifacts/plan.md", name: "plan.md" }];
const write = (detail) => ({ kind: "tool", tool: "Write", detail });
const edit = (detail) => ({ kind: "tool", tool: "Edit", detail });

describe("matchArtifactForStep", () => {
  it("links a writing step that names the artifact as a whole path argument", () => {
    expect(matchArtifactForStep(write("cat drafts/plan.md"), artifacts)).toBe(artifacts[0]);
    expect(matchArtifactForStep(write("plan.md"), artifacts)).toBe(artifacts[0]);
    expect(matchArtifactForStep(edit("sed -n 1,20p plan.md"), artifacts)).toBe(artifacts[0]);
    expect(matchArtifactForStep(write("查看 plan.md，继续改"), artifacts)).toBe(artifacts[0]);
  });

  it("matches a path next to a Chinese action without changing full filename matches", () => {
    for (const detail of ["查看plan.md", "写入plan.md", "生成plan.md，继续", "打开drafts/plan.md"]) {
      expect(matchArtifactForStep(write(detail), artifacts)).toBe(artifacts[0]);
    }
    const literal = { path: "docs/查看plan.md", name: "查看plan.md" };
    expect(matchArtifactForStep(write("查看plan.md"), [...artifacts, literal])).toBe(literal);
    expect(matchArtifactForStep(write("查看old-plan.md"), artifacts)).toBeNull();
  });

  it("ignores longer file names that merely contain the artifact name", () => {
    expect(matchArtifactForStep(write("cat drafts/old-plan.md"), artifacts)).toBeNull();
    expect(matchArtifactForStep(write("Write notes/test-plan.md"), artifacts)).toBeNull();
    expect(matchArtifactForStep(write("cp plan.md.bak x"), artifacts)).toBeNull();
    expect(matchArtifactForStep(write("updated old-plan.md"), artifacts)).toBeNull();
  });

  it("still finds a unique basename mentioned in step output", () => {
    expect(
      matchArtifactForStep({ kind: "tool", tool: "Write", detail: "write", output: "已写入 plan.md" }, artifacts),
    ).toBe(artifacts[0]);
  });

  it("never links a step that did not write a file", () => {
    for (const step of [
      { kind: "thinking", text: "已思考 No memory. Create docs dir and files." },
      { kind: "text", text: "已生成 plan.md" },
      { kind: "tool", tool: "Read", detail: '{"file_path":".loopforge/artifacts/plan.md"}' },
      { kind: "tool", tool: "Bash", detail: '{"command":"wc -l plan.md"}' },
    ]) expect(matchArtifactForStep(step, artifacts)).toBeNull();
  });

  it("does not pick between artifacts sharing a basename", () => {
    const two = [{ path: "a/plan.md" }, { path: "b/plan.md" }];
    expect(matchArtifactForStep(write("cat plan.md"), two)).toBeNull();
    expect(matchArtifactForStep(write("cat b/plan.md"), two)).toBe(two[1]);
  });

  it("returns null without step text or artifacts", () => {
    expect(matchArtifactForStep(null, artifacts)).toBeNull();
    expect(matchArtifactForStep(write("plan.md"), [])).toBeNull();
    expect(matchArtifactForStep(write(""), artifacts)).toBeNull();
  });
});
