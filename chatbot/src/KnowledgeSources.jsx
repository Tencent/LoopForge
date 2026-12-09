import React, { useEffect, useMemo, useRef, useState } from "react";
import HarnessIcon from "./HarnessIcon";
import { buildKnowledgeSummary } from "./knowledge-citations.js";
import { uiText } from "./display-copy.js";

const DEFAULT_REF_LIMIT = 6;

function formatDocMeta(doc, useCitedLocators = false) {
  const source = doc.sourceName || doc.sourceId;
  const locators = useCitedLocators
    ? doc.citedLocators?.length
      ? doc.citedLocators
      : doc.locators
    : doc.locators;
  const parts = [];
  if (source && source !== doc.label) parts.push(uiText(`知识库：${source}`, `Knowledge base: ${source}`));
  if (locators?.length) parts.push(uiText(`片段：${locators.join("、")}`, `Excerpts: ${locators.join(", ")}`));
  return parts.join(" · ");
}

function docStatusLabel(doc) {
  if (doc.used) return uiText(`[${doc.citeIndex}] 已用于回答`, `[${doc.citeIndex}] Cited in the reply`);
  if (doc.readFull) return uiText("已读正文 · 未引用", "Read in full · Uncited");
  return uiText("仅检索未采用", "Retrieved · Unused");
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
  if (allContentFailed) return uiText("知识库检索调用失败，未能获取可用文档", "The knowledge search failed and returned no usable documents.");
  if (referencedCount > 0) {
    return uiText("未显式标注具体引用文档（以下为本轮检索/读取的候选文档）", "The reply contains no explicit citations. The retrieved documents are listed below.");
  }
  if (hasUnstructuredOnly) {
    return uiText("已检索到非结构化内容，未显式标注引用文档", "The search retrieved unstructured content without explicit citations.");
  }
  if (hasCatalogOnly) return uiText("仅执行了知识库目录查询，未读取具体文档", "The search only looked up the knowledge catalog.");
  return uiText("本次检索未命中可用文档", "The search found no usable documents.");
}

export default function KnowledgeSources({
  knowledgeReads = [],
  text = "",
  summary: precomputedSummary = null,
  highlightedIndex = null,
  containerRef = null,
  title = uiText("知识库来源", "Knowledge sources"),
  usedLabel = uiText("实际用于回答", "Cited in the reply"),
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
          {uiText(
            `实际使用 ${usedDocs.length} 篇 · 检索读取 ${referencedDocs.length} 篇`,
            `Cited: ${usedDocs.length} · Retrieved: ${referencedDocs.length}`,
          )}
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
                        <span className="knowledge-doc-name" title={doc.label} data-i18n-skip="">
                          <HarnessIcon
                            name="doc"
                            size={12}
                            interactive={false}
                          />
                          <span>{doc.label}</span>
                        </span>
                        {meta ? (
                          <span className="knowledge-doc-meta" title={meta} data-i18n-skip="">
                            {meta}
                          </span>
                        ) : null}
                      </span>
                      {doc.readFull ? (
                        <span className="knowledge-doc-tag is-read">
                          {uiText("已读正文", "Read in full")}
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
                {uiText(`本轮检索/读取文档（${referencedDocs.length}）`, `Retrieved documents (${referencedDocs.length})`)}
              </div>
              <ul className="knowledge-doc-list">
                {visibleRefs.map((doc) => {
                  const meta = formatDocMeta(doc, false);
                  return (
                    <li key={doc.key} className="knowledge-doc-row">
                      <span className="knowledge-doc-main">
                        <span className="knowledge-doc-name" title={doc.label} data-i18n-skip="">
                          <HarnessIcon
                            name="doc"
                            size={12}
                            interactive={false}
                          />
                          <span>{doc.label}</span>
                        </span>
                        {meta ? (
                          <span className="knowledge-doc-meta" title={meta} data-i18n-skip="">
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
                  {expandedRefs
                    ? uiText("收起", "Collapse")
                    : uiText(`展开其余 ${hiddenCount} 篇`, `Show ${hiddenCount} more`)}
                </button>
              ) : null}
            </div>
          ) : null}

          <details className="knowledge-reads knowledge-reads-trace">
            <summary>{uiText(`检索调用明细 · ${knowledgeReads.length}`, `Search calls (${knowledgeReads.length})`)}</summary>
            {knowledgeReads.map((read) => {
              const citedEvs = (read.evidences || []).filter((ev) => ev.cited);
              const evText = citedEvs.length
                ? uiText(`引用 ${citedEvs.length} 条`, `Cited: ${citedEvs.length}`)
                : read.evidences?.length
                  ? uiText(`命中 ${read.evidences.length} 条`, `Matches: ${read.evidences.length}`)
                  : read.targets?.length
                    ? uiText(`命中：${read.targets.join("、")}`, `Matches: ${read.targets.join(", ")}`)
                    : "";
              return (
                <p key={read.id} data-i18n-skip="">
                  {[
                    read.serverId,
                    read.query ? `${read.tool} ("${read.query}")` : read.tool,
                    evText,
                    read.status,
                    read.cited ? uiText("回答已引用", "Cited in the reply") : "",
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
