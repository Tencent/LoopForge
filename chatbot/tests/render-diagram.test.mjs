import { afterEach, describe, expect, test, vi } from "vitest";

const initializeMock = vi.fn();
const renderMock = vi.fn();

vi.mock("mermaid", () => ({
  default: {
    initialize: initializeMock,
    render: renderMock,
  },
}));

import { renderDiagram } from "../src/render-diagram-entry.js";

describe("renderDiagram", () => {
  afterEach(() => {
    initializeMock.mockReset();
    renderMock.mockReset();
    delete document.documentElement.dataset.theme;
  });

  test("configures strict mode, theme, and sanitizes dangerous SVG tags", async () => {
    document.documentElement.dataset.theme = "dark";
    renderMock.mockResolvedValue({
      svg: '<svg viewBox="0 0 200 100" xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script><foreignObject><div>x</div></foreignObject><rect width="100" height="50"/></svg>',
    });

    const svg = await renderDiagram("artifact-diagram-1", "flowchart LR\nA-->B");

    expect(initializeMock).toHaveBeenCalledWith(
      expect.objectContaining({
        startOnLoad: false,
        securityLevel: "strict",
        htmlLabels: false,
        flowchart: { htmlLabels: false },
        theme: "dark",
      }),
    );
    expect(renderMock).toHaveBeenCalledWith(
      "artifact-diagram-1",
      "flowchart LR\nA-->B",
    );
    expect(svg).toContain("<svg");
    expect(svg).toContain("<rect");
    expect(svg).not.toContain("<script");
    expect(svg).not.toContain("foreignObject");
  });

  test("uses neutral theme when document is not in dark mode", async () => {
    renderMock.mockResolvedValue({
      svg: '<svg viewBox="0 0 120 60" xmlns="http://www.w3.org/2000/svg"><g/></svg>',
    });

    await renderDiagram("artifact-diagram-2", "graph TD\nA-->B");

    expect(initializeMock).toHaveBeenCalledWith(
      expect.objectContaining({ theme: "neutral" }),
    );
  });
});
