import React, { useEffect, useMemo, useRef, useState } from "react";
import { chatT } from "./locale";
import HarnessIcon from "./HarnessIcon";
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
  if (source && source !== doc.label) parts.push(chatT(`知识库：${source}`,`Kho tri thức: ${source}`,`Knowledge base: ${source}`));
  if (locators?.length) parts.push(chatT(`片段：${locators.join("、")}`,`Đoạn: ${locators.join(", ")}`,`Excerpts: ${locators.join(", ")}`));
  return parts.join(" · ");
}

function docStatusLabel(doc) {
  if (doc.used) return chatT(`[${doc.citeIndex}] 已用于回答`,`[${doc.citeIndex}] Đã dùng để trả lời`,`[${doc.citeIndex}] Used in answer`);
  if (doc.readFull) return chatT("已读正文 · 未引用","Đã đọc toàn văn · Chưa trích dẫn","Full text read · Not cited");
  return chatT("仅检索未采用","Chỉ truy xuất · Chưa sử dụng","Retrieved only · Not used");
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
  if (allContentFailed) return chatT("知识库检索调用失败，未能获取可用文档","Truy xuất kho tri thức thất bại, không lấy được tài liệu khả dụng","Knowledge retrieval failed; no usable documents");
  if (referencedCount > 0) {
    return chatT("未显式标注具体引用文档（以下为本轮检索/读取的候选文档）","Không có trích dẫn tài liệu cụ thể (dưới đây là tài liệu được tìm/đọc trong lượt này)","No explicit citation (candidate documents retrieved/read this turn)");
  }
  if (hasUnstructuredOnly) {
    return chatT("已检索到非结构化内容，未显式标注引用文档","Đã truy xuất nội dung phi cấu trúc, không nêu tài liệu trích dẫn","Unstructured content retrieved with no explicit document citation");
  }
  if (hasCatalogOnly) return chatT("仅执行了知识库目录查询，未读取具体文档","Chỉ truy vấn danh mục kho tri thức, chưa đọc tài liệu","Only catalog queried; no documents read");
  return chatT("本次检索未命中可用文档","Không tìm thấy tài liệu khả dụng","No usable documents found");
}

export default function KnowledgeSources({
  knowledgeReads = [],
  text = "",
  summary: precomputedSummary = null,
  highlightedIndex = null,
  containerRef = null,
  title = chatT("知识库来源","Nguồn tri thức","Knowledge sources"),
  usedLabel = chatT("实际用于回答","Đã dùng để trả lời","Used in answer"),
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
          {chatT(`实际使用 ${usedDocs.length} 篇 · 检索读取 ${referencedDocs.length} 篇`,`Đã dùng ${usedDocs.length} tài liệu · Đã tìm/đọc ${referencedDocs.length} tài liệu`,`Used ${usedDocs.length} · Retrieved/read ${referencedDocs.length}`)}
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
                          {chatT("已读正文","Đã đọc toàn văn","Full text read")}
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
                {chatT(`本轮检索/读取文档（${referencedDocs.length}）`,`Tài liệu tìm/đọc trong lượt này (${referencedDocs.length})`,`Documents retrieved/read this turn (${referencedDocs.length})`)}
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
                  {expandedRefs ? chatT("收起","Thu gọn","Collapse") : chatT(`展开其余 ${hiddenCount} 篇`,`Hiện ${hiddenCount} tài liệu còn lại`,`Show ${hiddenCount} more`)}
                </button>
              ) : null}
            </div>
          ) : null}

          <details className="knowledge-reads knowledge-reads-trace">
            <summary>{chatT(`检索调用明细 · ${knowledgeReads.length}`,`Chi tiết lượt truy xuất · ${knowledgeReads.length}`,`Retrieval details · ${knowledgeReads.length}`)}</summary>
            {knowledgeReads.map((read) => {
              const citedEvs = (read.evidences || []).filter((ev) => ev.cited);
              const evText = citedEvs.length
                ? chatT(`引用 ${citedEvs.length} 条`,`Trích dẫn ${citedEvs.length} mục`,`Cited ${citedEvs.length}`)
                : read.evidences?.length
                  ? chatT(`命中 ${read.evidences.length} 条`,`Tìm thấy ${read.evidences.length} mục`,`Found ${read.evidences.length}`)
                  : read.targets?.length
                    ? chatT(`命中：${read.targets.join("、")}`,`Tìm thấy: ${read.targets.join(", ")}`,`Found: ${read.targets.join(", ")}`)
                    : "";
              return (
                <p key={read.id}>
                  {[
                    read.serverId,
                    read.query ? `${read.tool} ("${read.query}")` : read.tool,
                    evText,
                    read.status,
                    read.cited ? chatT("回答已引用","Đã được trích dẫn trong câu trả lời","Cited in answer") : "",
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
