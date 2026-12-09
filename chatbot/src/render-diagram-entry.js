import DOMPurify from "dompurify";

export async function renderDiagram(id, source) {
  const { default: mermaid } = await import("mermaid");
  mermaid.initialize({
    startOnLoad: false,
    securityLevel: "strict",
    htmlLabels: false,
    flowchart: { htmlLabels: false },
    theme:
      document.documentElement.dataset.theme === "dark" ? "dark" : "neutral",
    fontFamily: "system-ui, sans-serif",
  });
  const rendered = await mermaid.render(id, source);
  return DOMPurify.sanitize(rendered.svg, {
    USE_PROFILES: { svg: true },
    FORBID_TAGS: ["script", "foreignObject"],
  });
}
