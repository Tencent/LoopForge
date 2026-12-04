import React from "react";
import { fireEvent, render, screen } from "@testing-library/react";
import { expect, test, vi } from "vitest";
import ArtifactPanel from "../src/ArtifactPanel.jsx";
import ChangesPanel from "../src/ChangesPanel.jsx";
import RunAlerts from "../src/RunAlerts.jsx";
import { mergeChanges } from "../src/changes.js";

const locales = [
  ["vi", "Lưu thành bản nháp quy trình", "Chẩn đoán kỹ thuật"],
  ["en", "Save as workflow draft", "Technical diagnostics"],
  ["zh", "存为流程草稿", "技术诊断"],
];

test.each(locales)("artifact preview action is localized in %s without rewriting attachment name", (lang, draft) => {
  localStorage.setItem("loopforge.lang", lang);
  const attachment = { id: "attachment-1", kind: "attachment", name: "规则.md", content: "# 规则", source: "会话附件" };
  const prepare = vi.fn();
  render(
    <ArtifactPanel
      artifacts={[attachment]}
      runs={[]}
      selected={attachment}
      setSelected={vi.fn()}
      chat={{ session: { id: "s1", projectId: "p1", messages: [] }, projectId: "p1", projects: [] }}
      onClose={vi.fn()}
      onPrepareWorkflowDraft={prepare}
      open
    />,
  );
  fireEvent.click(screen.getByRole("button", { name: draft }));
  expect(prepare).toHaveBeenCalledWith({ attachment });
  expect(screen.getAllByText("规则.md").length).toBeGreaterThan(0);
});

test.each(locales)("Git changes preview action is localized in %s without rewriting workspace path", async (lang, draft) => {
  localStorage.setItem("loopforge.lang", lang);
  const files = mergeChanges([{ path: "docs/规则.md", index: "?", worktree: "?" }], []);
  const prepare = vi.fn();
  render(
    <ChangesPanel
      changes={{
        status: "ready",
        files,
        repositories: [],
        additions: 0,
        deletions: 0,
        truncated: false,
        warning: "",
        reason: "",
        refresh: vi.fn(),
        loadFile: vi.fn(async () => ({
          binary: false,
          additions: 1,
          deletions: 0,
          hunks: [{ header: "@@ -0,0 +1 @@", lines: [{ kind: "add", text: "# 规则", newNo: 1 }] }],
        })),
      }}
      onPrepareWorkflowDraft={prepare}
    />,
  );
  fireEvent.click(screen.getByText("规则.md"));
  fireEvent.click(await screen.findByRole("button", { name: draft }));
  expect(prepare).toHaveBeenCalledWith({ workspacePath: "docs/规则.md" });
});

test.each(locales)("run diagnostics summary is localized in %s while raw diagnostic stays intact", (lang, _draft, diagnostics) => {
  localStorage.setItem("loopforge.lang", lang);
  const run = {
    id: "run-1",
    status: "failed",
    workflowSnapshot: { name: "规则", nodes: [{ id: "node-1", name: "规则", type: "agent" }] },
    nodes: {
      "node-1": {
        nodeId: "node-1",
        status: "failed",
        recoveryState: "missing_node_result",
        error: "CLI: 规则",
      },
    },
  };
  render(
    <RunAlerts
      runs={[run]}
      user={{ id: 1 }}
      users={[]}
      readOnly
      onOpenNode={vi.fn()}
      onAsk={vi.fn()}
      onChanged={vi.fn()}
    />,
  );
  expect(screen.getByText(diagnostics, { selector: "summary" })).toBeInTheDocument();
  expect(screen.getByText("CLI: 规则", { selector: "pre" })).toBeInTheDocument();
  expect(screen.getByText("规则", { selector: ".run-alert-title strong span" })).toBeInTheDocument();
});
