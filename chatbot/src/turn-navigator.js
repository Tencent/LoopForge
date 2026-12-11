import {
  confirmationCaption,
  isProposalTimeout,
  parseReply,
  visibleText,
} from "./api.js";
import {
  activityForReply,
  finalReply,
  hasTextSegments,
  streamingAnswerOpen,
} from "./activity.js";
import { actionName, draftName } from "./platform.js";
import { knowledgeCitePattern } from "./knowledge-citations.js";
import { uiText } from "./display-copy.js";

const MAX_PROMPT_CHARS = 220;
const MAX_PREVIEW_CHARS = 320;

function truncateChars(text, limit) {
  const chars = Array.from(text);
  if (chars.length <= limit) return text;
  return `${chars.slice(0, limit).join("")}…`;
}

function collapseWhitespace(text) {
  return String(text || "").replace(/\s+/g, " ").trim();
}

export function stripMarkdownForPreview(source = "") {
  let text = String(source || "");
  if (!text.trim()) return "";
  text = text
    .replace(knowledgeCitePattern, "")
    .replace(/!\[[^\]]*\]\([^)]*\)/g, "")
    .replace(/!\[[^\]]*\]\)/g, "")
    .replace(/```[^\n]*\n?([\s\S]*?)```/g, (_, body) => ` ${body} `)
    // Each repeat starts at "(", so the target splits only one way and an unclosed
    // target fails in linear time; (?:[^()\s]+|...)* backtracked exponentially.
    .replace(/\[([^\]]+)\]\([^()\s]*(?:\([^)]*\)[^()\s]*)*\)/g, "$1")
    .replace(/^#{1,6}\s+/gm, "")
    .replace(/^\s{0,3}>\s?/gm, "")
    .replace(/^\s*(?:[-*+]|\d+\.)\s+/gm, "")
    .replace(/`([^`]+)`/g, "$1")
    .replace(/\*\*([^*]+)\*\*/g, "$1")
    .replace(/__([^_]+)__/g, "$1")
    .replace(/~~([^~]+)~~/g, "$1")
    .replace(/(^|[\s(「『（【])\*([^*\n]+)\*(?=[\s).,!?:;」』）】]|$)/g, "$1$2")
    .replace(/(^|[\s(「『（【])_([^_\n]+)_(?=[\s).,!?:;」』）】]|$)/g, "$1$2");
  return collapseWhitespace(text);
}

export function summarizeUserPrompt(message) {
  const cleaned = collapseWhitespace(message?.content || "");
  if (cleaned) return { text: truncateChars(cleaned, MAX_PROMPT_CHARS), fallback: false };

  const attachmentNames = (message?.attachments || [])
    .map((item) => collapseWhitespace(item?.name))
    .filter(Boolean);
  if (attachmentNames.length) {
    return { text: truncateChars(attachmentNames.join("、"), MAX_PROMPT_CHARS), fallback: false };
  }
  if (message?.attachments?.length) return { text: "上传的文件", fallback: true };

  const referenceNames = (message?.references || [])
    .map((ref) => collapseWhitespace(ref?.name || ref?.id))
    .filter(Boolean)
    .map((name) => `@${name}`);
  if (referenceNames.length) {
    return { text: truncateChars(referenceNames.join(" "), MAX_PROMPT_CHARS), fallback: false };
  }

  return { text: "（空消息）", fallback: true };
}

function parseReplyPayload(message) {
  const raw = typeof message?.content === "string" ? message.content.trim() : "";
  if (raw.startsWith("{")) {
    try {
      const value = JSON.parse(raw);
      if (value && typeof value === "object" && !Array.isArray(value)) {
        return {
          message: typeof value.message === "string" ? value.message : "",
          drafts: Array.isArray(value.drafts) ? value.drafts : [],
          stopped: !!value.stopped,
        };
      }
    } catch {
      // Malformed JSON falls through to parseReply's plain-text fallback.
    }
  }
  return parseReply(message);
}

function summarizeReplyMessage(message, generation, live) {
  if (!message || message.role !== "assistant") {
    return { text: "", fallback: false, isProse: false };
  }
  const reply = parseReplyPayload(message);
  const steps = activityForReply(message, generation, live?.activity);
  const prose = hasTextSegments(steps)
    ? finalReply(reply.message, steps)
    : visibleText({ ...message, content: reply.message });
  const stripped = stripMarkdownForPreview(prose || "");
  if (stripped) {
    return { text: truncateChars(stripped, MAX_PREVIEW_CHARS), fallback: false, isProse: true };
  }

  if (reply.stopped) {
    return { text: "已停止，以上是停止前的内容。", fallback: true, isProse: false };
  }
  const firstDraft = (reply.drafts || []).find(
    (d) => !d.proposal || !["expired", "declined", "muted"].includes(d.decision),
  );
  if (firstDraft) {
    const label =
      draftName(firstDraft) ||
      (firstDraft.tool ? actionName(firstDraft.tool) : "");
    if (label) {
      return {
        text: truncateChars(label, MAX_PREVIEW_CHARS),
        fallback: false,
        isProse: false,
      };
    }
  }
  if (message.failure) {
    const detail = collapseWhitespace(
      message.failure.summary || message.failure.message || "",
    );
    return detail
      ? { text: truncateChars(detail, MAX_PREVIEW_CHARS), fallback: false, isProse: false }
      : { text: "生成失败", fallback: true, isProse: false };
  }
  if (message.unfinished) {
    return {
      text: truncateChars(
        uiText(`本轮未完成 · ${collapseWhitespace(message.unfinished)}`, `Unfinished turn · ${collapseWhitespace(message.unfinished)}`),
        MAX_PREVIEW_CHARS,
      ),
      fallback: false,
      isProse: false,
    };
  }
  return { text: "", fallback: false, isProse: false };
}

function summarizeLiveReply(live) {
  if (!live) return "";
  const steps = live.activity || [];
  const textual = hasTextSegments(steps);
  const answer =
    live.draftMessage ||
    (textual
      ? streamingAnswerOpen(steps)
        ? finalReply(live.answer, steps)
        : ""
      : live.answer);
  const stripped = stripMarkdownForPreview(answer || "");
  return stripped ? truncateChars(stripped, MAX_PREVIEW_CHARS) : "";
}

export function extractConversationTurns(
  messages = [],
  { messageBase = 0, live = null, busy = false, generation = null } = {},
) {
  const turns = [];
  for (let i = 0; i < messages.length; i += 1) {
    const message = messages[i];
    if (message?.role !== "user") continue;
    const prev = messages[i - 1];
    if (isProposalTimeout(message, prev) || confirmationCaption(message, prev)) {
      continue;
    }

    let nextUserIndex = messages.length;
    for (let j = i + 1; j < messages.length; j += 1) {
      const candidate = messages[j];
      if (
        candidate?.role === "user" &&
        !isProposalTimeout(candidate, messages[j - 1]) &&
        !confirmationCaption(candidate, messages[j - 1])
      ) {
        nextUserIndex = j;
        break;
      }
    }

    const assistantParts = [];
    for (let j = i + 1; j < nextUserIndex; j += 1) {
      if (messages[j]?.role === "assistant") {
        const summary = summarizeReplyMessage(messages[j], generation, live);
        if (summary.text) assistantParts.push(summary);
      }
    }

    const prompt = summarizeUserPrompt(message);
    const isLastTurn = nextUserIndex === messages.length;
    const streaming = Boolean(busy || generation?.status === "running");
    const proseParts = assistantParts.filter((part) => part.isProse);
    const replyEntry =
      proseParts.at(-1) ||
      assistantParts.at(-1) ||
      { text: "", fallback: false };
    let replyPreview = replyEntry.text;
    let replyFallback = replyEntry.fallback;
    let replyPending = false;
    if (!replyPreview && isLastTurn && streaming) {
      replyPreview = summarizeLiveReply(live);
      if (!replyPreview) replyPending = true;
    }

    turns.push({
      id: `turn-${messageBase + i}`,
      turnNumber: turns.length + 1,
      localIndex: i,
      messageIndex: messageBase + i,
      endMessageIndex: messageBase + nextUserIndex - 1,
      promptText: prompt.text,
      promptFallback: prompt.fallback,
      replyPreview,
      replyFallback,
      replyPending,
    });
  }
  return turns;
}

export function tickProximity(index, focalIndex) {
  if (focalIndex < 0) return 3;
  return Math.min(3, Math.abs(index - focalIndex));
}

export function findActiveTurnIndex(
  turns,
  positions,
  { scrollTop = 0, scrollHeight = 0, clientHeight = 0 } = {},
) {
  if (!turns?.length) return -1;
  if (turns.length === 1) return 0;

  const rendered = [];
  for (let i = 0; i < turns.length; i += 1) {
    const pos = positions.get(turns[i].localIndex);
    if (pos && Number.isFinite(pos.top)) {
      rendered.push({ turnIndex: i, top: pos.top });
    }
  }
  if (!rendered.length) return turns.length - 1;

  const maxScroll = Math.max(0, scrollHeight - clientHeight);
  const distanceFromBottom = Math.max(0, maxScroll - scrollTop);
  const bottomBlend =
    maxScroll > 0 && distanceFromBottom < 80
      ? Math.max(0, Math.min(1, 1 - distanceFromBottom / 80))
      : maxScroll === 0
        ? 1
        : 0;

  const baseAnchor = Math.min(180, Math.max(72, clientHeight * 0.34));
  const bottomAnchor = Math.max(baseAnchor, clientHeight - 72);
  const anchorY = baseAnchor + (bottomAnchor - baseAnchor) * bottomBlend;

  let active = rendered[0].turnIndex;
  for (const entry of rendered) {
    if (entry.top <= anchorY) {
      active = entry.turnIndex;
    } else {
      break;
    }
  }
  return active;
}
