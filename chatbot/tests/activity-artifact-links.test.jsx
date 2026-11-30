import { describe, expect, test } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import ActivityTrace from "../src/ActivityTrace.jsx";
import { ArtifactLinks } from "../src/artifact-links.js";

const artifacts = [
  { id: "a-plan", path: "docs/plan.md", name: "plan.md", own: true },
  { id: "a-risk", path: "docs/risk.md", name: "risk.md", own: true },
];

const steps = [
  { id: "s-think", kind: "thinking", text: "已思考 No memory. Create docs dir and files. 先写 docs/plan.md，再补 docs/risk.md", finishedAt: "2026-11-30T10:00:00Z" },
  { id: "s-wc", kind: "tool", tool: "Bash", detail: '{"command":"wc -l docs/plan.md docs/risk.md"}', finishedAt: "2026-11-30T10:00:01Z" },
  { id: "s-write-plan", kind: "tool", tool: "Write", detail: '{"file_path":"docs/plan.md"}', finishedAt: "2026-11-30T10:00:02Z" },
  { id: "s-write-risk", kind: "tool", tool: "Write", detail: '{"file_path":"docs/risk.md"}', finishedAt: "2026-11-30T10:00:03Z" },
];

function renderTrace(onOpen = () => {}) {
  return render(
    <ArtifactLinks.Provider value={{ artifacts, open: onOpen }}>
      <ActivityTrace steps={steps} startedAt="2026-11-30T10:00:00Z" finishedAt="2026-11-30T10:00:04Z" live />
    </ArtifactLinks.Provider>,
  );
}

describe("node transcript artifact links", () => {
  test("only steps that wrote a file get 查看产物", async () => {
    renderTrace();
    const user = userEvent.setup();
    const toggles = document.querySelectorAll("summary");
    for (const t of toggles) if (!t.closest("details")?.open) await user.click(t);
    const links = screen.getAllByText("查看产物");
    expect(links).toHaveLength(2);
    const buttons = links.map((el) => el.closest("button"));
    expect(buttons.every(Boolean)).toBe(true);
    // The thinking line and the wc command mention both paths but wrote nothing.
    const stepText = document.body.textContent;
    expect(stepText).toContain("No memory. Create docs dir and files.");
    for (const el of links) {
      const row = el.closest(".execution-step-title");
      expect(row.textContent).not.toContain("No memory");
      expect(row.textContent).not.toContain("wc -l");
    }
  });

  test("a thinking-only path mention never links", () => {
    render(
      <ArtifactLinks.Provider value={{ artifacts, open: () => {} }}>
        <ActivityTrace steps={[steps[0]]} startedAt="2026-11-30T10:00:00Z" finishedAt="2026-11-30T10:00:04Z" />
      </ArtifactLinks.Provider>,
    );
    expect(screen.queryByText("查看产物")).toBeNull();
  });
});
