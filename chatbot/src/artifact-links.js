import { createContext } from "react";

// Provides artifact lookup and preview opening inside LOOP node transcripts,
// activity traces, and markdown replies so generated files can be opened
// directly where they were created as well as from the deliverables summary
// and side panel.
export const ArtifactLinks = createContext(null);

function normalizePath(value) {
  return String(value || "")
    .trim()
    .replace(/^['"`(<\[]+|['"`.,;:!?)>\]]+$/g, "")
    .replace(/^file:\/\//i, "")
    .replace(/^\/+workspace\//, "")
    .replace(/^\.\//, "");
}

function basename(path) {
  const clean = normalizePath(path);
  const slash = clean.lastIndexOf("/");
  return slash >= 0 ? clean.slice(slash + 1) : clean;
}

export function matchArtifactForPath(raw, artifacts = []) {
  const candidate = normalizePath(raw);
  if (!candidate || !artifacts?.length || /\s/.test(candidate)) return null;
  const exact = artifacts.find(
    (item) =>
      normalizePath(item.path) === candidate ||
      normalizePath(item.name) === candidate,
  );
  if (exact) return exact;
  if (!candidate.includes("/")) {
    const byBase = artifacts.filter(
      (item) => basename(item.path || item.name) === candidate,
    );
    if (byBase.length === 1) return byBase[0];
  }
  return null;
}

// Transcript text is not a path list: "cp plan.md.bak x" or "cat drafts/old-plan.md"
// must not light up plan.md. Split the text into shell-ish tokens on separators that
// really separate a path argument (whitespace, quotes, brackets, pipes, ...) so a
// match has to be the whole token, never a substring of a longer name.
function stepTextTokens(raw) {
  return String(raw || "")
    .split(/[\s"'`()[\]{}<>=;:|,，。：；、（）【】「」《》]+/)
    .map(normalizePath)
    .filter((token) => token && !/\s/.test(token));
}

export function matchArtifactForStep(step, artifacts = []) {
  if (!step || !artifacts?.length) return null;
  const tokens = new Set(
    stepTextTokens([step.detail, step.text, step.output].filter(Boolean).join(" ")),
  );
  if (!tokens.size) return null;
  const exact = matchStepTokens(tokens, artifacts);
  if (exact) return exact;

  // Chinese action text commonly touches the path. Try the path that follows
  // the verb only after testing the entire token (it can itself be a filename).
  const afterVerb = new Set();
  for (const token of tokens) {
    const match = token.match(/^(?:请|已|正在|将)?(?:写入|读取|查看|打开|生成|保存|编辑|修改|更新|导出|创建)(.+)$/u);
    if (match) afterVerb.add(normalizePath(match[1]));
  }
  return matchStepTokens(afterVerb, artifacts);
}

function matchStepTokens(tokens, artifacts) {
  const tokenHits = (want) =>
    tokens.has(want) || [...tokens].some((token) => token.endsWith(`/${want}`));
  for (const artifact of artifacts) {
    const path = normalizePath(artifact.path || artifact.name);
    if (path && tokenHits(path)) return artifact;
  }
  const baseMatches = [];
  for (const artifact of artifacts) {
    const base = basename(artifact.path || artifact.name);
    if (base && base.includes(".") && tokenHits(base)) baseMatches.push(artifact);
  }
  return baseMatches.length === 1 ? baseMatches[0] : null;
}
