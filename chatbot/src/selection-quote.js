export const MAX_QUOTES = 8;
export const MAX_QUOTE_CHARS = 2000;

export function normalizeSelectionQuote(rawText) {
  if (typeof rawText !== "string") return "";
  const normalized = rawText
    .replace(/\r\n?/g, "\n")
    .replace(/^(?:[ \t]*\n)+/, "")
    .replace(/(?:\n[ \t]*)+$/, "");
  if (!normalized.trim()) return "";
  const trimmed = normalized.includes("\n") ? normalized : normalized.trim();
  if (trimmed.length <= MAX_QUOTE_CHARS) return trimmed;
  return `${trimmed.slice(0, MAX_QUOTE_CHARS).trimEnd()}…`;
}

export function quotePreviewLabel(quote, maxChars = 32) {
  const clean = String(quote ?? "").replace(/\s+/g, " ").trim();
  if (!clean) return "";
  if (clean.length <= maxChars) return clean;
  return `${clean.slice(0, maxChars)}…`;
}

export function formatQuoteBlock(quote) {
  return String(quote ?? "")
    .replace(/\r\n?/g, "\n")
    .split("\n")
    .map((line) => (line.length ? `> ${line}` : ">"))
    .join("\n");
}

export function formatMessageWithQuotes(quotes, text) {
  const rawText = String(text ?? "");
  const valid = Array.isArray(quotes)
    ? quotes.map(normalizeSelectionQuote).filter(Boolean)
    : [];
  if (!valid.length) return rawText;
  const quoteSection = valid.map(formatQuoteBlock).join("\n\n");
  if (!rawText.trim()) return quoteSection;
  return `${quoteSection}\n\n${rawText}`;
}

export function splitLeadingQuotes(content) {
  const raw = String(content ?? "");
  const normalized = raw.replace(/\r\n?/g, "\n");
  if (!/^>(?: |\n|$)/.test(normalized)) {
    return { quotes: [], body: raw };
  }
  const lines = normalized.split("\n");
  const quotes = [];
  let current = [];
  let index = 0;

  while (index < lines.length) {
    const line = lines[index];
    if (/^> ?/.test(line)) {
      current.push(line.replace(/^> ?/, ""));
      index += 1;
      continue;
    }
    if (line.trim() === "" && current.length) {
      quotes.push(current.join("\n"));
      current = [];
      while (index < lines.length && lines[index].trim() === "") {
        index += 1;
      }
      if (index < lines.length && /^>(?: |$)/.test(lines[index])) {
        continue;
      }
      break;
    }
    break;
  }

  if (current.length) {
    quotes.push(current.join("\n"));
  }
  if (!quotes.length) {
    return { quotes: [], body: raw };
  }
  const body = lines.slice(index).join("\n");
  return { quotes, body };
}

const EXCLUDED_SELECTION_SELECTOR = [
  ".message-author",
  ".message-references",
  ".user-actions",
  ".code-block-header",
  ".code-toolbar",
  "button",
  "input",
  "textarea",
  "select",
  "[contenteditable='true']",
].join(", ");

function elementOfNode(node) {
  if (!node) return null;
  return node.nodeType === 1 ? node : node.parentElement;
}

export function isSelectableMessageRange(range, container) {
  if (!range || range.collapsed || !container) return false;
  const startEl = elementOfNode(range.startContainer);
  const endEl = elementOfNode(range.endContainer);
  if (!startEl || !endEl) return false;
  if (!container.contains(startEl) || !container.contains(endEl)) return false;
  const startBody = startEl.closest(".message-body");
  const endBody = endEl.closest(".message-body");
  if (!startBody || startBody !== endBody || !container.contains(startBody)) {
    return false;
  }
  if (
    startEl.closest(EXCLUDED_SELECTION_SELECTOR) ||
    endEl.closest(EXCLUDED_SELECTION_SELECTOR)
  ) {
    return false;
  }
  return true;
}

export function computeSelectionPopoverPosition(
  selectionRect,
  stageRect,
  popoverSize = { width: 112, height: 34 },
) {
  const gap = 8;
  const margin = 8;
  const stageWidth = Math.max(stageRect?.width || 0, popoverSize.width + margin * 2);
  const stageHeight = Math.max(stageRect?.height || 0, popoverSize.height + margin * 2);
  const relLeft = (selectionRect?.left || 0) - (stageRect?.left || 0);
  const relTop = (selectionRect?.top || 0) - (stageRect?.top || 0);
  const relBottom = (selectionRect?.bottom || 0) - (stageRect?.top || 0);
  const centerX = relLeft + (selectionRect?.width || 0) / 2;
  const maxLeft = Math.max(margin, stageWidth - popoverSize.width - margin);
  const left = Math.min(Math.max(margin, centerX - popoverSize.width / 2), maxLeft);

  const aboveTop = relTop - popoverSize.height - gap;
  const belowTop = relBottom + gap;
  const placement = aboveTop >= margin ? "above" : "below";
  const top =
    placement === "above"
      ? aboveTop
      : Math.min(belowTop, Math.max(margin, stageHeight - popoverSize.height - margin));

  return {
    left: Math.round(left),
    top: Math.round(top),
    placement,
  };
}
