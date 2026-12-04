import { chatT } from "./locale";
import React, {
  createContext,
  useContext,
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
} from "react";
import Markdown, { defaultUrlTransform } from "react-markdown";
import remarkGfm from "remark-gfm";
import { createPortal } from "react-dom";
import DOMPurify from "dompurify";
import HarnessIcon from "./HarnessIcon";
import KnowledgeSources from "./KnowledgeSources";
import SlidingTabs from "./SlidingTabs";
import { attachmentURL, attachmentThumbnailURL, visibleText } from "./api";
import { definitionTarget } from "./platform.js";
import {
  AgentBrowserLinks,
  agentBrowserTarget,
  remarkWorkspaceLinks,
  reservedExampleAddress,
} from "./agent-browser-links.js";
import {
  buildKnowledgeSummary,
  collapseAdjacentDuplicateCitations,
  extractCitedIdsInOrder,
  filterKnowledgeReadsForAttempt,
  formatTextForCopy,
  knowledgeCitePrefix,
  maskIncompleteStreamingCitation,
  remarkKnowledgeCitations,
} from "./knowledge-citations.js";
import "./agent-browser.css";
import {
  imageRetryDelay,
  initialImageStatus,
  retryImageURL,
  shouldAutoRetryImage,
} from "./image-load.js";
import {
  presentationPages,
  presentationTitle,
  exportPresentation,
} from "./presentation.js";
import {
  formatLineRange,
  highlightCodeNodes,
  parseCodeBlockMeta,
  splitPathParts,
} from "./code-block.js";
import "./artifact-preview.css";

const Check = (props) => <HarnessIcon name="check" {...props} />;
const Copy = (props) => <HarnessIcon name="copy" {...props} />;
const Download = (props) => <HarnessIcon name="download" {...props} />;
const ImageOff = (props) => <HarnessIcon name="image-off" {...props} />;
const Refresh = (props) => <HarnessIcon name="refresh" {...props} />;
const Spinner = (props) => <HarnessIcon name="spinner" {...props} />;
const FileText = (props) => <HarnessIcon name="doc" {...props} />;
const X = (props) => <HarnessIcon name="close" {...props} />;

export function safeSVG(source) {
  return DOMPurify.sanitize(source, {
    USE_PROFILES: { svg: true, svgFilters: true },
    FORBID_TAGS: ["script", "foreignObject", "animate", "set"],
    FORBID_ATTR: ["href", "xlink:href"],
  });
}
export function download(name, content, type = "text/plain") {
  const url = URL.createObjectURL(new Blob([content], { type }));
  const a = document.createElement("a");
  a.href = url;
  a.download = name;
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}
export function CopyButton({ value, label = chatT("复制", "Sao chép"), className = "" }) {
  const [copied, setCopied] = useState(false);
  async function copy() {
    try {
      if (navigator.clipboard?.writeText)
        await navigator.clipboard.writeText(value);
      else {
        const text = document.createElement("textarea");
        text.value = value;
        document.body.append(text);
        text.select();
        document.execCommand("copy");
        text.remove();
      }
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    } catch {
      setCopied(false);
    }
  }
  return (
    <button
      className={`icon-button ${className}`}
      type="button"
      aria-label={copied ? chatT("已复制", "Đã sao chép") : label}
      title={copied ? chatT("已复制", "Đã sao chép") : label}
      onClick={copy}
    >
      {copied ? <Check size={15} /> : <Copy size={15} />}
    </button>
  );
}
export function Diagram({ source }) {
  const [result, setResult] = useState({ svg: "", error: "" });
  const id = useId().replace(/[^a-z0-9]/gi, "");
  useEffect(() => {
    let current = true;
    (async () => {
      try {
        const { default: mermaid } = await import("mermaid");
        mermaid.initialize({
          startOnLoad: false,
          securityLevel: "strict",
          htmlLabels: false,
          flowchart: { htmlLabels: false },
          theme:
            document.documentElement.dataset.theme === "dark"
              ? "dark"
              : "neutral",
          fontFamily: "system-ui, sans-serif",
        });
        const rendered = await mermaid.render(`diagram-${id}`, source);
        if (current)
          setResult({
            svg: DOMPurify.sanitize(rendered.svg, {
              USE_PROFILES: { svg: true },
              FORBID_TAGS: ["script", "foreignObject"],
            }),
            error: "",
          });
      } catch {
        if (current)
          setResult({
            svg: "",
            error: chatT("图表语法需要调整，原始定义保留在下方。", "Cần điều chỉnh cú pháp sơ đồ; định nghĩa gốc được giữ bên dưới."),
          });
      }
    })();
    return () => {
      current = false;
    };
  }, [source, id]);
  return result.svg ? (
    <div className="diagram" data-i18n-skip="" dangerouslySetInnerHTML={{ __html: result.svg }} />
  ) : (
    <div className="diagram-loading">
      {result.error || chatT("正在绘制图表…", "Đang vẽ sơ đồ…")}
      {result.error ? <pre data-i18n-skip="">{source}</pre> : null}
    </div>
  );
}
export function Slides({ source }) {
  const [page, setPage] = useState(0);
  const [exporting, setExporting] = useState(false),
    [error, setError] = useState("");
  const slides = presentationPages(source);
  const currentPage = Math.min(page, Math.max(0, slides.length - 1));
  return (
    <div className="slides">
      <div
        className={`slide ${currentPage === 0 ? "slide-cover" : ""}`}
        aria-label={chatT(`幻灯片 ${currentPage + 1}`, `Trang chiếu ${currentPage + 1}`)}
      >
        <div data-i18n-skip="">
          <div className="slide-eyebrow">{presentationTitle(source)}</div>
          <Markdown remarkPlugins={[remarkGfm]}>{slides[currentPage]}</Markdown>
        </div>
        <small className="slide-page">
          {currentPage + 1} / {slides.length}
        </small>
      </div>
      <div className="slide-controls">
        <button
          disabled={!currentPage}
          onClick={() => setPage(currentPage - 1)}
        >
          {chatT("上一页", "Trang trước")}
        </button>
        <span>
          {currentPage + 1} / {slides.length}
        </span>
        <button
          disabled={currentPage === slides.length - 1}
          onClick={() => setPage(currentPage + 1)}
        >
          {chatT("下一页", "Trang sau")}
        </button>
        <button
          className="slide-export"
          disabled={exporting}
          onClick={async () => {
            setExporting(true);
            setError("");
            try {
              await exportPresentation(source);
            } catch {
              setError(chatT("PPT 导出失败，请重试；内容已保留。", "Xuất PPT thất bại, hãy thử lại; nội dung đã được giữ."));
            } finally {
              setExporting(false);
            }
          }}
        >
          <Download size={14} />
          {exporting ? chatT("正在导出…", "Đang xuất…") : chatT("下载 PowerPoint", "Tải PowerPoint")}
        </button>
      </div>
      {error ? (
        <p role="alert" className="error">
          {error}
        </p>
      ) : null}
    </div>
  );
}
export function CodeBlock({
  language = "",
  source = "",
  filePath = "",
  rawFilePath = "",
  startLine = null,
  endLine = null,
  isReference = false,
}) {
  const meta = useMemo(() => {
    if (filePath || isReference) {
      const normalizedLang = String(language || "").toLowerCase();
      return {
        language: normalizedLang,
        filePath,
        rawPath: rawFilePath || filePath,
        startLine,
        endLine,
        isReference,
        visual:
          !isReference &&
          ["svg", "mermaid", "html", "slides", "ppt"].includes(normalizedLang),
      };
    }
    return parseCodeBlockMeta(language);
  }, [language, filePath, rawFilePath, startLine, endLine, isReference]);

  const [preview, setPreview] = useState(meta.visual);
  useEffect(() => {
    setPreview(meta.visual);
  }, [meta.visual]);

  const highlighted = useMemo(
    () =>
      preview && meta.visual
        ? null
        : highlightCodeNodes(source, meta.language),
    [preview, meta.visual, meta.language, source],
  );

  const lineRange = formatLineRange(meta.startLine, meta.endLine);
  const pathParts = meta.filePath ? splitPathParts(meta.filePath) : null;
  const fullTitle = meta.filePath
    ? `${meta.rawPath || meta.filePath}${lineRange ? `:${lineRange}` : ""}`
    : meta.language || chatT("文本", "Văn bản");

  return (
    <div className="code-block">
      <div className="code-toolbar">
        <span className="code-toolbar-title" title={fullTitle}>
          {pathParts ? (
            <>
              <FileText size={12} className="code-toolbar-icon" />
              <span className="code-toolbar-ref">
                {pathParts.dir ? (
                  <span className="code-toolbar-dir">{pathParts.dir}</span>
                ) : null}
                <span className="code-toolbar-file">{pathParts.file}</span>
                {lineRange ? (
                  <span className="code-toolbar-lines">:{lineRange}</span>
                ) : null}
              </span>
            </>
          ) : (
            meta.language || chatT("文本", "Văn bản")
          )}
        </span>
        <div className="code-toolbar-actions">
          {pathParts && meta.language ? (
            <span className="code-toolbar-lang">{meta.language}</span>
          ) : null}
          {meta.visual ? (
            <button type="button" onClick={() => setPreview(!preview)}>
              {preview ? chatT("查看源码", "Xem mã nguồn") : chatT("预览", "Xem trước")}
            </button>
          ) : null}
          <CopyButton value={source} label={chatT("复制代码", "Sao chép mã")} />
        </div>
      </div>
      {preview && meta.language === "svg" ? (
        <div
          className="svg-preview"
          dangerouslySetInnerHTML={{ __html: safeSVG(source) }}
        />
      ) : preview && meta.language === "mermaid" ? (
        <Diagram source={source} />
      ) : preview && meta.language === "html" ? (
        <iframe
          title={chatT("HTML 产物预览", "Xem trước đầu ra HTML")}
          className="html-preview"
          sandbox="allow-scripts"
          key={source}
          src="/chatbot/preview.html"
          onLoad={(event) =>
            event.currentTarget.contentWindow?.postMessage(
              { type: "agentflow-html-preview", source },
              "*",
            )
          }
        />
      ) : preview && ["slides", "ppt"].includes(meta.language) ? (
        <Slides source={source} />
      ) : (
        <pre>
          <code
            className={
              highlighted ? `hljs language-${highlighted.language}` : undefined
            }
          >
            {highlighted ? highlighted.nodes : source}
          </code>
        </pre>
      )}
    </div>
  );
}
const MarkdownAssets = createContext({
  assets: [],
  projectId: "",
  knowledgeReads: [],
  knowledgeSummary: null,
  citationsEnabled: false,
  streamingCiteOrder: null,
  onCitationClick: null,
});
// Set inside a link so inline code there does not become a nested control.
const InsideLink = createContext(false);
// file:///workspace/... survives URL sanitizing only to be opened in the Agent
// browser; it is never rendered as an href.
const markdownURL = (url) =>
  /^file:\/\/\/workspace\//i.test(url) ||
  String(url || "").startsWith(knowledgeCitePrefix)
    ? url
    : defaultUrlTransform(url);
function AgentBrowserLink({ target, open, children }) {
  return (
    <InsideLink.Provider value>
      <button
        type="button"
        className="agent-browser-link"
        title={chatT(`在 Agent 浏览器中打开 ${target}`, `Mở ${target} trong trình duyệt tác tử`)}
        onClick={() => open(target)}
      >
        {children}
        <HarnessIcon
          name="stage-browser"
          size={12}
          className="agent-browser-link-icon"
        />
      </button>
    </InsideLink.Provider>
  );
}
function ExampleAddress({ children }) {
  return <InsideLink.Provider value><span className="example-address">
    {children} <small>{chatT("示例地址", "Địa chỉ ví dụ", "Example address")}</small>
  </span></InsideLink.Provider>;
}
const markdownComponents = {
  pre: ({ children }) => <>{children}</>,
  code: ({ node, className, children }) => {
    const { assets, projectId } = useContext(MarkdownAssets);
    const openInBrowser = useContext(AgentBrowserLinks);
    const insideLink = useContext(InsideLink);
    const raw = String(children).replace(/\n$/, "");
    const source = raw.replace(/^(?:[ \t]*\r?\n)+(?=[ \t]*\S)/, "");
    const rawLang =
      String(className || "")
        .split(/\s+/)
        .find((c) => c.startsWith("language-"))
        ?.slice("language-".length) || "";
    const rawMeta = node?.data?.meta ? String(node.data.meta).trim() : "";
    const parsed = parseCodeBlockMeta(rawLang, rawMeta);
    const hasFenceInfo = Boolean(rawLang || rawMeta);
    if (!insideLink && !hasFenceInfo && !source.includes("\n") && reservedExampleAddress(source))
      return <ExampleAddress><code>{source}</code></ExampleAddress>;
    const browserTarget =
      openInBrowser && !insideLink && !hasFenceInfo && !source.includes("\n")
        ? agentBrowserTarget(source)
        : "";
    if (browserTarget)
      return (
        <AgentBrowserLink target={browserTarget} open={openInBrowser}>
          <code>{source}</code>
        </AgentBrowserLink>
      );
    if (!insideLink && !hasFenceInfo && !source.includes("\n") && /^file:\/\//i.test(source))
      return <code title={chatT("请在对话产物里打开已发布的文件", "Mở tệp đã xuất bản trong phần đầu ra của cuộc trò chuyện", "Open the published file in conversation artifacts")}>{source}</code>;
    const target =
      !hasFenceInfo && !source.includes("\n")
        ? assets
            .map((a) => definitionTarget(a, projectId))
            .find((a) => a?.id === source)
        : null;
    if (target)
      return (
        <a
          className="definition-code-link"
          href={target.href}
          target="_blank"
          rel="noopener noreferrer"
          title={target.label}
        >
          <code>{children}</code>
        </a>
      );
    return hasFenceInfo || source.includes("\n") ? (
      <CodeBlock
        language={parsed.language}
        source={source}
        filePath={parsed.filePath}
        rawFilePath={parsed.rawPath}
        startLine={parsed.startLine}
        endLine={parsed.endLine}
        isReference={parsed.isReference}
      />
    ) : (
      <code>{children}</code>
    );
  },
  a: ({ href, children }) => {
    const {
      knowledgeReads,
      knowledgeSummary,
      citationsEnabled,
      streamingCiteOrder,
      onCitationClick,
    } = useContext(MarkdownAssets);
    const openInBrowser = useContext(AgentBrowserLinks);
    if (!href) return <span>{children}</span>;
    if (citationsEnabled && String(href || "").startsWith(knowledgeCitePrefix)) {
      const citeId = href.slice(knowledgeCitePrefix.length);
      const hasReads = Array.isArray(knowledgeReads) && knowledgeReads.length > 0;
      if (hasReads) {
        const entry = knowledgeSummary?.byCiteId?.get(citeId);
        if (!entry) {
          return (
            <sup
              className="knowledge-cite-sup is-unresolved"
              title={chatT("未匹配到有效知识库证据","Không tìm thấy bằng chứng tri thức phù hợp","No matching knowledge evidence")}
            >
              ?
            </sup>
          );
        }
        const tooltip = [
          entry.doc.sourceName || entry.doc.sourceId,
          entry.doc.label,
          entry.locator,
        ]
          .filter(Boolean)
          .join(" · ");
        return (
          <sup className="knowledge-cite-wrap">
            <button
              type="button"
              className="knowledge-cite-sup"
              data-cite-index={entry.citeIndex}
              title={tooltip || entry.doc.label}
              aria-label={chatT(`引用 [${entry.citeIndex}] ${entry.doc.label}`,`Trích dẫn [${entry.citeIndex}] ${entry.doc.label}`,`Citation [${entry.citeIndex}] ${entry.doc.label}`)}
              onClick={() => onCitationClick?.(entry.citeIndex)}
            >
              {entry.citeIndex}
            </button>
          </sup>
        );
      }
      const streamNum = streamingCiteOrder?.get(citeId) || "?";
      return (
        <sup
          className="knowledge-cite-sup is-streaming"
          title={chatT("知识库引用（生成完成后显示文档详情）","Trích dẫn tri thức (chi tiết hiển thị sau khi tạo xong)","Knowledge citation (details after generation)")}
        >
          {streamNum}
        </sup>
      );
    }
    const target = openInBrowser ? agentBrowserTarget(href) : "";
    if (target)
      return (
        <AgentBrowserLink target={target} open={openInBrowser}>
          {children}
        </AgentBrowserLink>
      );
    if (reservedExampleAddress(href)) return <ExampleAddress>{children}</ExampleAddress>;
    if (/^file:/i.test(href || ""))
      return <span title={chatT("请在对话产物里打开已发布的文件", "Mở tệp đã xuất bản trong phần đầu ra của cuộc trò chuyện", "Open the published file in conversation artifacts")}>{children}</span>;
    return (
      <InsideLink.Provider value>
        <a href={href} target="_blank" rel="noopener noreferrer">
          {children}
        </a>
      </InsideLink.Provider>
    );
  },
  img: ({ src, alt }) =>
    src?.startsWith("/api/assistant/attachments/") ? (
      <ZoomableImage src={src} alt={alt || chatT("图片", "Hình ảnh")} />
    ) : (
      <span className="unavailable-image">
        {alt || chatT("图片", "Hình ảnh")} · {chatT("请在产物中查看", "Vui lòng xem trong sản phẩm đầu ra")}
      </span>
    ),
  table: ({ children }) => (
    <div className="table-scroll">
      <table>{children}</table>
    </div>
  ),
};
const emptyAssets = [];
export function RichContent({
  message,
  assets = emptyAssets,
  projectId = "",
  knowledgeReads = [],
  knowledgeSummary: precomputedSummary = null,
  citationsEnabled = false,
  streaming = false,
  onCitationClick = null,
}) {
  const rawText = typeof message === "string" ? message : visibleText(message);
  const hasReads = Array.isArray(knowledgeReads) && knowledgeReads.length > 0;
  const enableCites = hasReads || citationsEnabled;
  const text = useMemo(
    () =>
      streaming && enableCites
        ? maskIncompleteStreamingCitation(rawText)
        : rawText,
    [rawText, streaming, enableCites],
  );
  const knowledgeSummary = useMemo(() => {
    if (!hasReads) return null;
    if (precomputedSummary) return precomputedSummary;
    return buildKnowledgeSummary(knowledgeReads, [text], {
      live: streaming,
    });
  }, [hasReads, precomputedSummary, knowledgeReads, text, streaming]);
  const displayText = useMemo(
    () =>
      hasReads && knowledgeSummary
        ? collapseAdjacentDuplicateCitations(text, knowledgeSummary)
        : text,
    [hasReads, knowledgeSummary, text],
  );
  const streamingCiteOrder = useMemo(() => {
    if (!enableCites || hasReads) return null;
    const ids = extractCitedIdsInOrder([text]);
    const map = new Map();
    ids.forEach((id, idx) => map.set(id, idx + 1));
    return map;
  }, [enableCites, hasReads, text]);
  const plugins = useMemo(() => {
    if (!enableCites) return [remarkGfm, remarkWorkspaceLinks];
    const resolveDocKey = (citeId) => {
      const entry = knowledgeSummary?.byCiteId?.get(citeId);
      if (entry?.citeIndex) return `cite:${entry.citeIndex}`;
      return `id:${citeId}`;
    };
    return [
      remarkGfm,
      remarkWorkspaceLinks,
      [remarkKnowledgeCitations, { resolveDocKey }],
    ];
  }, [enableCites, knowledgeSummary]);
  const contextValue = useMemo(
    () => ({
      assets,
      projectId,
      knowledgeReads,
      knowledgeSummary,
      citationsEnabled: enableCites,
      streamingCiteOrder,
      onCitationClick,
    }),
    [
      assets,
      projectId,
      knowledgeReads,
      knowledgeSummary,
      enableCites,
      streamingCiteOrder,
      onCitationClick,
    ],
  );
  const markdown = useMemo(
    () => (
      <Markdown
        remarkPlugins={plugins}
        components={markdownComponents}
        urlTransform={markdownURL}
      >
        {displayText}
      </Markdown>
    ),
    [plugins, displayText],
  );
  return (
    <MarkdownAssets.Provider value={contextValue}>
      <div className="markdown" data-i18n-skip="">{markdown}</div>
    </MarkdownAssets.Provider>
  );
}

// Full-window viewer shared by chat images, artifact previews and LOOP node
// files. Double-click an image to open; Esc closes.
export function ImageLightbox({ src, alt, onClose }) {
  useEffect(() => {
    const onKey = (e) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);
  return createPortal(
    <div
      className="image-lightbox"
      role="dialog"
      aria-modal="true"
      aria-label={chatT(`查看大图 ${alt || ""}`, `Xem ảnh lớn ${alt || ""}`)}
      onClick={onClose}
    >
      <img src={src} alt={alt} onClick={(e) => e.stopPropagation()} />
      <button
        type="button"
        className="icon-button image-lightbox-close"
        aria-label={chatT("关闭大图", "Đóng ảnh lớn")}
        onClick={onClose}
      >
        <X size={18} />
      </button>
    </div>,
    document.body,
  );
}

export function ZoomableImage({ src, fullSrc = src, alt, className }) {
  const [zoom, setZoom] = useState(false);
  return (
    <>
      <img
        className={className}
        src={src}
        alt={alt}
        title={chatT("双击查看大图", "Nhấp đúp để xem ảnh lớn")}
        onDoubleClick={() => setZoom(true)}
      />
      {zoom ? (
        <ImageLightbox src={fullSrc} alt={alt} onClose={() => setZoom(false)} />
      ) : null}
    </>
  );
}

export function Attachment({ attachment, sessionId, onOpen, localPreviewURL }) {
  const image = attachment.mimeType?.startsWith("image/");
  const [zoom, setZoom] = useState(false);
  const [status, setStatus] = useState("loading");
  const [attempt, setAttempt] = useState(0);
  const img = useRef(null);
  const retriedAt = useRef(-Infinity);
  const url = attachmentURL(attachment, sessionId);
  const [failedLocalURL, setFailedLocalURL] = useState(null);
  const local = localPreviewURL && localPreviewURL !== failedLocalURL ? localPreviewURL : null;
  const src = local || retryImageURL(attachmentThumbnailURL(url, attachment.mimeType), attempt);
  // While a silent reload is pending the failure notice stays hidden, so the
  // first fetch of a just-sent message never flashes an error.
  const retrying = image && shouldAutoRetryImage(status, attempt);
  const shown = retrying ? "loading" : status;
  const failed = image && shown === "error";
  useEffect(() => {
    if (image) setStatus(initialImageStatus(img.current));
  }, [image, src]);
  // The just-sent message is on screen before its transcript (and the
  // attachment entry inside it) reaches the server. Reload quietly first so the
  // user does not see a failure they would fix by refreshing the page.
  useEffect(() => {
    if (!image || !shouldAutoRetryImage(status, attempt)) return undefined;
    const timer = setTimeout(() => {
      setStatus("loading");
      setAttempt((n) => n + 1);
    }, imageRetryDelay(attempt));
    return () => clearTimeout(timer);
  }, [image, status, attempt]);
  const retry = (e) => {
    e.preventDefault();
    e.stopPropagation();
    retriedAt.current = e.timeStamp;
    setStatus("loading");
    setAttempt((n) => n + 1);
  };
  // The retry control unmounts on its first click, so the rest of a double-click lands on the card.
  const continuesRetry = (e) =>
    e.detail > 1 && e.timeStamp - retriedAt.current < 1000;
  return (
    <>
      <button
        type="button"
        className={image ? "message-image" : "attachment-chip"}
        // The card shows no caption, so the hover title names the file.
        title={
          image
            ? `${attachment.name}\n${failed ? chatT("单击在产物栏打开", "Nhấp để mở trong thanh đầu ra") : chatT("单击查看大图", "Nhấp để xem ảnh lớn")}`
            : undefined
        }
        onClick={(e) => {
          if (continuesRetry(e)) return;
          if (image && !failed) {
            setZoom(true);
            return;
          }
          onOpen({
            ...attachment,
            url,
            kind: "attachment",
            source: chatT("会话附件", "Tệp đính kèm cuộc trò chuyện"),
          });
        }}
      >
        {image ? (
          <span
            className="message-image-frame"
            data-status={shown}
            aria-busy={shown === "loading" || undefined}
          >
            <img
              key={attempt}
              ref={img}
              src={src}
              alt={attachment.name}
              onLoad={() => setStatus("loaded")}
              onError={() => {
                if (local) {
                  setFailedLocalURL(local);
                  setStatus("loading");
                } else {
                  setStatus("error");
                }
              }}
            />
            {shown === "loading" ? (
              <span className="message-image-placeholder">
                <Spinner size={22} motion="busy" />
                <span className="message-image-hidden-label">{chatT("图片加载中", "Đang tải hình ảnh")}</span>
              </span>
            ) : null}
            {failed ? (
              <span className="message-image-placeholder">
                <ImageOff size={22} />
                <span>{chatT("图片加载失败", "Tải hình ảnh thất bại")}</span>
                <span
                  className="message-image-retry"
                  role="button"
                  tabIndex={0}
                  aria-label={chatT("重试加载图片", "Thử tải lại hình ảnh")}
                  onClick={retry}
                  onDoubleClick={(e) => e.stopPropagation()}
                  onKeyDown={(e) => {
                    if (e.key === "Enter" || e.key === " ") retry(e);
                  }}
                >
                  <Refresh size={14} />
                  <span>{chatT("重试", "Thử lại")}</span>
                </span>
              </span>
            ) : null}
          </span>
        ) : (
          <>
            <FileText size={18} />
            <span data-i18n-skip="">{attachment.name}</span>
          </>
        )}
      </button>
      {zoom ? (
        <ImageLightbox
          src={local || url}
          alt={attachment.name}
          onClose={() => setZoom(false)}
        />
      ) : null}
    </>
  );
}
// Larger files are offered for download instead of being read into the page.
const PREVIEW_MAX_BYTES = 5 * 1024 * 1024;
// Deliverables without a declared type are stored as Markdown, so the body
// decides: NUL bytes or a mostly undecodable start mean binary content.
function looksBinary(content) {
  if (content.includes("\u0000")) return true;
  const head = content.slice(0, 65536);
  return (head.match(/\uFFFD/g) || []).length > head.length * 0.1;
}
export function ArtifactPreview({ artifact, knowledgeReads = [], attempt }) {
  const [text, setText] = useState("");
  const [error, setError] = useState("");
  const [mode, setMode] = useState("preview");
  const [highlightedCite, setHighlightedCite] = useState(null);
  const sourcesRef = useRef(null);
  const highlightTimer = useRef(null);
  useEffect(() => () => window.clearTimeout(highlightTimer.current), []);
  const handleCitationClick = (citeIndex) => {
    setHighlightedCite(citeIndex);
    window.clearTimeout(highlightTimer.current);
    highlightTimer.current = window.setTimeout(
      () => setHighlightedCite(null),
      2000,
    );
  };
  const readable =
    !artifact?.mimeType ||
    /^(text\/|application\/(json|javascript|xml))/.test(artifact.mimeType);
  const oversized =
    Boolean(artifact?.url) && (artifact?.size || 0) > PREVIEW_MAX_BYTES;
  // An attached HTML file (e.g. a demo from the workspace) previews in the same
  // script-only sandbox as an html code block.
  const kind =
    artifact?.kind === "attachment" &&
    /^text\/html\b/i.test(artifact.mimeType || "")
      ? "html"
      : artifact?.kind;
  useEffect(() => {
    let current = true;
    setText("");
    setError("");
    setMode("preview");
    if (
      readable &&
      artifact?.id?.startsWith("local-attachment-") &&
      /^data:[^,]*;base64,/.test(artifact.localDataUrl || "")
    ) {
      try {
        const encoded = artifact.localDataUrl.slice(
          artifact.localDataUrl.indexOf(",") + 1,
        );
        const bytes = Uint8Array.from(atob(encoded), (character) =>
          character.charCodeAt(0),
        );
        setText(new TextDecoder().decode(bytes));
      } catch {
        setError(chatT("文件读取失败", "Đọc tệp thất bại"));
      }
      return () => {
        current = false;
      };
    }
    if (artifact?.url && readable && !oversized)
      fetch(artifact.url)
        .then((r) => {
          if (!r.ok) throw Error(chatT("文件读取失败", "Đọc tệp thất bại"));
          return r.text();
        })
        .then((value) => {
          if (current) setText(value);
        })
        .catch((e) => {
          if (current) setError(e.message);
        });
    return () => {
      current = false;
    };
  }, [artifact?.id, artifact?.url, artifact?.localDataUrl, readable, oversized]);
  if (!artifact) return null;
  const source = artifact.url ? text : (artifact.content ?? text);
  const binary = Boolean(artifact.url) && looksBinary(text);
  const hasSource =
    typeof source === "string" && source.length > 0 && !error && !binary;
  const isMarkdown =
    artifact.mimeType?.startsWith("text/markdown") ||
    ["markdown", "md"].includes(artifact.language?.toLowerCase()) ||
    /\.mdx?$/i.test(artifact.name || "");
  const canPreview =
    hasSource &&
    (["svg", "mermaid", "html", "slides", "ppt"].includes(kind) || isMarkdown);
  const filteredReads = useMemo(
    () =>
      filterKnowledgeReadsForAttempt(
        knowledgeReads,
        attempt ?? artifact?.attempt,
      ),
    [knowledgeReads, attempt, artifact?.attempt],
  );
  const artSummary = useMemo(() => {
    if (!filteredReads.length || !isMarkdown || !hasSource) return null;
    return buildKnowledgeSummary(filteredReads, [source], {
      scopeToTexts: true,
    });
  }, [filteredReads, isMarkdown, hasSource, source]);
  const copyValue =
    mode === "preview" && isMarkdown && filteredReads.length > 0
      ? formatTextForCopy(source, filteredReads, artSummary)
      : source;
  return (
    <article className="artifact-preview">
      <header className="artifact-preview-header">
        <div className="artifact-preview-file-row">
          <FileText size={17} />
          <div className="artifact-preview-file-identity">
            <p className="artifact-preview-file-name" data-i18n-skip="" title={artifact.name}>
              {artifact.name}
            </p>
            {artifact.source ? (
              <p className="artifact-preview-file-meta">{artifact.source}</p>
            ) : null}
          </div>
        </div>
        <div className="artifact-preview-toolbar" aria-label={chatT("产物工具栏", "Thanh công cụ đầu ra")}>
          {canPreview ? (
            <SlidingTabs
              className="artifact-preview-view-options"
              aria-label={chatT("产物显示方式", "Chế độ hiển thị đầu ra")}
            >
              <button
                type="button"
                role="tab"
                className={mode === "preview" ? "is-selected" : ""}
                aria-selected={mode === "preview"}
                onClick={() => setMode("preview")}
              >
                {chatT("预览", "Xem trước")}
              </button>
              <button
                type="button"
                role="tab"
                className={mode === "source" ? "is-selected" : ""}
                aria-selected={mode === "source"}
                onClick={() => setMode("source")}
              >
                {chatT("源码", "Mã nguồn")}
              </button>
            </SlidingTabs>
          ) : null}
          <div
            className="artifact-preview-actions"
            role="group"
            aria-label={chatT("产物操作", "Thao tác đầu ra")}
          >
            {hasSource ? (
              <CopyButton
                className="artifact-preview-icon-action"
                value={copyValue}
                label={chatT("复制正文", "Sao chép nội dung")}
              />
            ) : null}
            {artifact.url ? (
              <a
                className="icon-button artifact-preview-icon-action"
                aria-label={chatT("下载文件", "Tải tệp xuống")}
                title={chatT("下载文件", "Tải tệp xuống")}
                href={artifact.url}
                download={artifact.name}
              >
                <Download size={15} />
              </a>
            ) : (
              <button
                type="button"
                className="icon-button artifact-preview-icon-action"
                aria-label={chatT("下载文件", "Tải tệp xuống")}
                title={chatT("下载文件", "Tải tệp xuống")}
                onClick={() =>
                  ["slides", "ppt"].includes(artifact.kind)
                    ? exportPresentation(source)
                    : download(
                        artifact.name,
                        artifact.kind === "svg" ? safeSVG(source) : source,
                        artifact.mimeType,
                      )
                }
              >
                <Download size={15} />
              </button>
            )}
          </div>
        </div>
      </header>
      <div className="artifact-preview-stage">
        {error ? (
          <p className="error">{error}</p>
        ) : artifact.mimeType?.startsWith("image/") && artifact.url ? (
          <ZoomableImage
            className="artifact-image"
            src={attachmentThumbnailURL(artifact.url, artifact.mimeType)}
            fullSrc={artifact.url}
            alt={artifact.name}
          />
        ) : oversized ? (
          <p className="muted">{chatT("文件较大，不在页面内预览，可通过右上角下载查看。","Tệp quá lớn để xem trước trên trang. Hãy tải xuống bằng nút ở góc trên bên phải.","File too large to preview. Download it from the top right.")}</p>
        ) : binary ? (
          <p className="muted">{chatT("此类型文件可通过右上角下载查看。","Hãy tải loại tệp này xuống bằng nút ở góc trên bên phải để xem.","Download this file type from the top right to view it.")}</p>
        ) : mode === "source" && canPreview ? (
          <pre className="artifact-source" data-i18n-skip="">
            <code>{source}</code>
          </pre>
        ) : artifact.kind === "svg" ? (
          <div
            className="svg-preview"
            data-i18n-skip=""
            dangerouslySetInnerHTML={{ __html: safeSVG(source) }}
          />
        ) : artifact.kind === "mermaid" ? (
          <Diagram source={source} />
        ) : kind === "html" ? (
          <iframe
            title={chatT("HTML 产物预览", "Xem trước đầu ra HTML")}
            className="html-preview"
            sandbox="allow-scripts"
            key={source}
            src="/chatbot/preview.html"
            onLoad={(event) =>
              event.currentTarget.contentWindow?.postMessage(
                { type: "agentflow-html-preview", source },
                "*",
              )
            }
          />
        ) : ["slides", "ppt"].includes(artifact.kind) ? (
          <Slides source={source} />
        ) : artifact.url && !readable ? (
          <p className="muted">{chatT("此类型文件可通过右上角下载查看。", "Có thể tải loại tệp này ở góc trên bên phải để xem.")}</p>
        ) : isMarkdown ? (
          <>
            <RichContent
              message={source}
              knowledgeReads={filteredReads}
              knowledgeSummary={artSummary}
              onCitationClick={handleCitationClick}
            />
            {filteredReads.length > 0 ? (
              <KnowledgeSources
                knowledgeReads={filteredReads}
                summary={artSummary}
                highlightedIndex={highlightedCite}
                containerRef={sourcesRef}
                title={chatT("产物引用来源","Nguồn trích dẫn của đầu ra","Artifact citations")}
                usedLabel={chatT("实际用于产出","Đã dùng để tạo đầu ra","Used in artifact")}
              />
            ) : null}
          </>
        ) : (
          <pre className="artifact-source" data-i18n-skip={source ? "" : undefined}>{source || chatT("正在加载…", "Đang tải…")}</pre>
        )}
      </div>
    </article>
  );
}
