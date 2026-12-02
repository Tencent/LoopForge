import React, { useEffect, useMemo, useRef, useState } from "react";
import HarnessIcon from "./HarnessIcon";
import { t } from "./i18n.js";
import { buildKnowledgeSummary } from "./knowledge-citations.js";

const DEFAULT_REF_LIMIT = 6;

function formatDocMeta(doc, useCitedLocators = false) {
  const source = doc.sourceName || doc.sourceId;
  const locators = useCitedLocators
    ? doc.citedLocators?.length
      ? doc.citedLocators
      : doc.locators
    : doc.locators;
  const parts = [];
  if (source && source !== doc.label) parts.push(t(`知识库：${source}`, `Knowledge base: ${source}`));
  if (locators?.length) parts.push(t(`片段：${locators.join("、")}`, `Passages: ${locators.join(", ")}`));
  return parts.join(" · ");
}

function docStatusLabel(doc) {
  if (doc.used) return t(`[${doc.citeIndex}] 已用于回答`, `[${doc.citeIndex}] Used in answer`);
  if (doc.readFull) return t("已读正文 · 未引用", "Full text read · Not cited");
  return t("仅检索未采用", "Retrieved only · Not used");
}

function docStatusClass(doc) {
  if (doc.used) return "is-used";
  if (doc.readFull) return "is-read";
  return "is-retrieved";
}

function emptyUsedMessage({
  allContentFailed,
  hasUnstructuredOnly,
  referencedCount,
  hasCatalogOnly,
}) {
  if (allContentFailed) return t("知识库检索调用失败，未能获取可用文档", "Knowledge base search failed; no documents were available.");
  if (referencedCount > 0) {
    return t("未显式标注具体引用文档（以下为本轮检索/读取的候选文档）", "No specific sources were cited (candidates retrieved or read are shown below).");
  }
  if (hasUnstructuredOnly) {
    return t("已检索到非结构化内容，未显式标注引用文档", "Unstructured content was retrieved; no sources were explicitly cited.");
  }
  if (hasCatalogOnly) return t("仅执行了知识库目录查询，未读取具体文档", "Only the knowledge base catalog was queried; no documents were read.");
  return t("本次检索未命中可用文档", "No available documents matched this search.");
}

export default function KnowledgeSources({
  knowledgeReads = [],
  text = "",
  summary: precomputedSummary = null,
  highlightedIndex = null,
  containerRef = null,
  title = t("知识库来源", "Knowledge sources"),
  usedLabel = t("实际用于回答", "Used in answer"),
  defaultOpen = false,
}) {
  const [open, setOpen] = useState(defaultOpen);
  const [expandedRefs, setExpandedRefs] = useState(false);
  const localRef = useRef(null);
  const setSectionRef = (node) => {
    localRef.current = node;
    if (typeof containerRef === "function") {
      containerRef(node);
    } else if (containerRef && typeof containerRef === "object") {
      containerRef.current = node;
    }
  };
  const summary = useMemo(
    () => precomputedSummary || buildKnowledgeSummary(knowledgeReads, [text]),
    [precomputedSummary, knowledgeReads, text],
  );

  useEffect(() => {
    if (highlightedIndex != null) {
      setOpen(true);
    }
  }, [highlightedIndex]);

  useEffect(() => {
    if (!open || highlightedIndex == null) return;
    const row = localRef.current?.querySelector?.(
      `[data-cite-index="${highlightedIndex}"]`,
    );
    row?.scrollIntoView?.({ behavior: "smooth", block: "nearest" });
  }, [open, highlightedIndex]);

  if (!Array.isArray(knowledgeReads) || knowledgeReads.length === 0) {
    return null;
  }

  const {
    usedDocs,
    referencedDocs,
    hasCatalogOnly,
    allContentFailed,
    hasUnstructuredOnly,
  } = summary;
  const visibleRefs = expandedRefs
    ? referencedDocs
    : referencedDocs.slice(0, DEFAULT_REF_LIMIT);
  const hiddenCount = Math.max(0, referencedDocs.length - DEFAULT_REF_LIMIT);

  return (
    <section
      className={`knowledge-sources ${open ? "is-open" : "is-collapsed"}`}
      aria-label={title}
      ref={setSectionRef}
    >
      <button
        type="button"
        className="knowledge-sources-head knowledge-sources-toggle"
        aria-expanded={open}
        onClick={() => setOpen((v) => !v)}
      >
        <span className="knowledge-sources-title">
          <span
            className={`knowledge-sources-chevron ${open ? "is-open" : ""}`}
            aria-hidden="true"
          >
            ▸
          </span>
          <HarnessIcon name="layers" size={13} interactive={false} />
          <span>{title}</span>
        </span>
        <span className="knowledge-sources-counts">
          {t(`实际使用 ${usedDocs.length} 篇 · 检索读取 ${referencedDocs.length} 篇`, `Used ${usedDocs.length} · Retrieved or read ${referencedDocs.length}`)}
        </span>
      </button>

      {open ? (
        <div className="knowledge-sources-drawer">
          <div className="knowledge-sources-group">
            <div className="knowledge-sources-label">{usedLabel}</div>
            {usedDocs.length > 0 ? (
              <ol className="knowledge-doc-list">
                {usedDocs.map((doc) => {
                  const meta = formatDocMeta(doc, true);
                  return (
                    <li
                      key={doc.key}
                      className={`knowledge-doc-row is-used-row ${
                        highlightedIndex === doc.citeIndex
                          ? "is-highlighted"
                          : ""
                      }`}
                      data-cite-index={doc.citeIndex}
                    >
                      <span className="knowledge-doc-index">
                        [{doc.citeIndex}]
                      </span>
                      <span className="knowledge-doc-main">
                        <span className="knowledge-doc-name" title={doc.label}>
                          <HarnessIcon
                            name="doc"
                            size={12}
                            interactive={false}
                          />
                          <span>{doc.label}</span>
                        </span>
                        {meta ? (
                          <span className="knowledge-doc-meta" title={meta}>
                            {meta}
                          </span>
                        ) : null}
                      </span>
                      {doc.readFull ? (
                        <span className="knowledge-doc-tag is-read">
                          {t("已读正文", "Full text read")}
                        </span>
                      ) : null}
                    </li>
                  );
                })}
              </ol>
            ) : (
              <p className="knowledge-sources-empty">
                {emptyUsedMessage({
                  allContentFailed,
                  hasUnstructuredOnly,
                  referencedCount: referencedDocs.length,
                  hasCatalogOnly,
                })}
              </p>
            )}
          </div>

          {referencedDocs.length > 0 ? (
            <div className="knowledge-sources-group">
              <div className="knowledge-sources-label">
                {t(`本轮检索/读取文档（${referencedDocs.length}）`, `Documents retrieved or read (${referencedDocs.length})`)}
              </div>
              <ul className="knowledge-doc-list">
                {visibleRefs.map((doc) => {
                  const meta = formatDocMeta(doc, false);
                  return (
                    <li key={doc.key} className="knowledge-doc-row">
                      <span className="knowledge-doc-main">
                        <span className="knowledge-doc-name" title={doc.label}>
                          <HarnessIcon
                            name="doc"
                            size={12}
                            interactive={false}
                          />
                          <span>{doc.label}</span>
                        </span>
                        {meta ? (
                          <span className="knowledge-doc-meta" title={meta}>
                            {meta}
                          </span>
                        ) : null}
                      </span>
                      <span
                        className={`knowledge-doc-tag ${docStatusClass(doc)}`}
                      >
                        {docStatusLabel(doc)}
                      </span>
                    </li>
                  );
                })}
              </ul>
              {hiddenCount > 0 ? (
                <button
                  type="button"
                  className="knowledge-sources-more"
                  onClick={() => setExpandedRefs((v) => !v)}
                >
                  {expandedRefs ? t("收起", "Show less") : t(`展开其余 ${hiddenCount} 篇`, `Show ${hiddenCount} more`)}
                </button>
              ) : null}
            </div>
          ) : null}

          <details className="knowledge-reads knowledge-reads-trace">
            <summary>{t(`检索调用明细 · ${knowledgeReads.length}`, `Search details · ${knowledgeReads.length}`)}</summary>
            {knowledgeReads.map((read) => {
              const citedEvs = (read.evidences || []).filter((ev) => ev.cited);
              const evText = citedEvs.length
                ? t(`引用 ${citedEvs.length} 条`, `Cited ${citedEvs.length}`)
                : read.evidences?.length
                  ? t(`命中 ${read.evidences.length} 条`, `Matched ${read.evidences.length}`)
                  : read.targets?.length
                    ? t(`命中：${read.targets.join("、")}`, `Matched: ${read.targets.join(", ")}`)
                    : "";
              return (
                <p key={read.id}>
                  {[
                    read.serverId,
                    read.query ? `${read.tool} ("${read.query}")` : read.tool,
                    evText,
                    read.status,
                    read.cited ? t("回答已引用", "Cited in answer") : "",
                    read.warning,
                  ]
                    .filter(Boolean)
                    .join(" · ")}
                </p>
              );
            })}
          </details>
        </div>
      ) : null}
    </section>
  );
}
