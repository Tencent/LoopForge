const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

function loadScript(ctx, relPath) {
  const code = fs.readFileSync(path.join(__dirname, relPath), "utf8");
  vm.runInContext(code, ctx, { filename: relPath });
}

class FakeFile {
  constructor(parts, name, opts = {}) {
    this._body = parts.map(p => (typeof p === "string" ? p : String(p))).join("");
    this.name = name;
    this.type = opts.type || "";
    this.size = opts.size !== undefined ? opts.size : Buffer.byteLength(this._body);
  }
  async text() { return this._body; }
}

const ctx = {
  URL: {
    createObjectURL: f => `blob:mock/${encodeURIComponent(f.name || "file")}`,
    revokeObjectURL: () => {},
  },
  File: FakeFile,
  Blob: class { constructor(parts) { this.size = Buffer.byteLength(parts.join("")); } },
  URLSearchParams,
  escapeHTML: s => String(s || "").replace(/[&<>"]/g, c => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", "\"": "&quot;" }[c])),
  toast: () => {},
  document: { getElementById: () => null, addEventListener: () => {} },
  window: {},
};
vm.createContext(ctx);
loadScript(ctx, "app/issue-attachments.js");

// 1. File classification across image, Markdown, HTML prototype, and general attachments.
assert.equal(ctx.classifyReqFile({ name: "shot.png", type: "image/png" }), "image");
assert.equal(ctx.classifyReqFile({ name: "prd.md", type: "text/markdown" }), "markdown");
assert.equal(ctx.classifyReqFile({ name: "PRD.MARKDOWN", type: "" }), "markdown");
assert.equal(ctx.classifyReqFile({ name: "prototype.html", type: "text/html" }), "html");
assert.equal(ctx.classifyReqFile({ name: "mock.htm", type: "" }), "html");
assert.equal(ctx.classifyReqFile({ name: "design.pdf", type: "application/pdf" }), "file");
assert.equal(ctx.classifyReqFile({ name: "icon.svg", type: "image/svg+xml" }), "file");

// 2. Badges & human-readable sizes.
assert.equal(ctx.reqAttachmentBadgeText("proto.html", "html"), "HTML 原型");
assert.equal(ctx.reqAttachmentBadgeText("spec.md", "markdown"), "MD");
assert.equal(ctx.reqAttachmentBadgeText("report.pdf", "file"), "PDF");
assert.equal(ctx.formatAttachmentSize(512), "512 B");
assert.equal(ctx.formatAttachmentSize(2048), "2.0 KB");
assert.equal(ctx.formatAttachmentSize(2 * 1024 * 1024), "2.0 MB");

// 3. Validation enforces empty file, 10MB per-file, 30MB total, and 12-file count limits.
{
  const emptyRes = ctx.validateReqAttachmentAddition([], [new FakeFile([""], "empty.txt", { size: 0 })]);
  assert.equal(emptyRes.accepted.length, 0);
  assert.match(emptyRes.error, /空文件/);

  const hugeRes = ctx.validateReqAttachmentAddition([], [new FakeFile(["x"], "huge.zip", { size: 11 * 1024 * 1024 })]);
  assert.equal(hugeRes.accepted.length, 0);
  assert.match(hugeRes.error, /10 MB/);

  const existing = Array.from({ length: 12 }, (_, i) => ({ name: `f${i}.txt`, size: 100 }));
  const countRes = ctx.validateReqAttachmentAddition(existing, [new FakeFile(["ok"], "extra.txt")]);
  assert.equal(countRes.accepted.length, 0);
  assert.match(countRes.error, /12 个附件/);

  const existingBig = [
    { name: "a.bin", size: 9 * 1024 * 1024 },
    { name: "b.bin", size: 9 * 1024 * 1024 },
    { name: "c.bin", size: 9 * 1024 * 1024 },
  ];
  const totalRes = ctx.validateReqAttachmentAddition(existingBig, [new FakeFile(["x"], "d.bin", { size: 5 * 1024 * 1024 })]);
  assert.equal(totalRes.accepted.length, 0);
  assert.match(totalRes.error, /30 MB/);

  const okRes = ctx.validateReqAttachmentAddition([], [
    new FakeFile(["# Title"], "spec.md", { type: "text/markdown" }),
    new FakeFile(["<h1>Proto</h1>"], "page.html", { type: "text/html" }),
    new FakeFile(["png"], "ui.png", { type: "image/png" }),
  ]);
  assert.equal(okRes.error, "");
  assert.equal(okRes.accepted.length, 3);
  assert.deepEqual(Array.from(okRes.accepted, a => a.kind), ["markdown", "html", "image"]);
  assert.equal(okRes.accepted[2].url, "blob:mock/ui.png");
}

// 4. Sandboxed HTML frame never sets allow-same-origin.
{
  const attrs = {};
  let posted = null;
  const frame = {
    setAttribute(k, v) { attrs[k] = v; },
    contentWindow: { postMessage(msg, target) { posted = { msg, target }; } },
  };
  ctx.mountSandboxedHtmlFrame(frame, { source: "<h1>Hello</h1>" });
  assert.equal(attrs.sandbox, "allow-scripts");
  assert.equal(frame.src, "/chatbot/preview.html");
  frame.onload();
  assert.equal(posted.target, "*");
  assert.equal(posted.msg.type, "agentflow-html-preview");
  assert.equal(posted.msg.source, "<h1>Hello</h1>");

  const serverAttrs = {};
  const serverFrame = { setAttribute(k, v) { serverAttrs[k] = v; } };
  ctx.mountSandboxedHtmlFrame(serverFrame, { url: "/api/issues/i1/attachments/a1?preview=1" });
  assert.equal(serverAttrs.sandbox, "allow-scripts allow-forms");
  assert.equal(serverFrame.src, "/api/issues/i1/attachments/a1?preview=1");
}

// 5. Attachment URL builder encodes issue & attachment IDs cleanly.
assert.equal(
  ctx.issueAttachmentURL("issue/1", "att 2", { preview: "1" }),
  "/api/issues/issue%2F1/attachments/att%202?preview=1",
);

console.log("issue_attachments_test.js passed");

// 4. Escape closes the attachment modals from the capture phase before globals
// (issue drawer / requirement composer) see it.
{
  const listeners = [];
  const classes = id => new Set(id === "reqAssetPreviewModal" ? ["modal", "open"] : []);
  const openSet = classes("reqAssetPreviewModal");
  const els = {
    reqAssetPreviewModal: { classList: { contains: c => openSet.has(c), remove: c => openSet.delete(c) }, querySelector: () => null },
    reqHtmlProtoModal: null,
  };
  const escCtx = {
    window: {},
    document: {
      getElementById: id => (id === "reqAssetPreviewModal" ? els.reqAssetPreviewModal : null),
      addEventListener: (type, fn, capture) => { if (type === "keydown") listeners.push({ fn, capture }); },
      body: { appendChild: () => {} },
    },
  };
  vm.createContext(escCtx);
  loadScript(escCtx, "app/issue-attachments.js");
  escCtx.bindReqAssetEscape();
  escCtx.bindReqAssetEscape();
  assert.equal(listeners.length, 1, "Escape listener bound once");
  assert.equal(listeners[0].capture, true, "Escape listener runs in the capture phase");
  let reachedGlobal = false;
  const fakeEvent = { key: "Escape", defaultPrevented: false, preventDefault() { this.defaultPrevented = true; }, stopPropagation() {}, stopImmediatePropagation() { this.immediate = true; } };
  listeners[0].fn(fakeEvent);
  if (!fakeEvent.immediate) reachedGlobal = true;
  assert.equal(fakeEvent.immediate, true, "Escape does not bubble to the global drawer/composer handler");
  assert.equal(reachedGlobal, false);
  assert.equal(openSet.has("open"), false, "preview modal closed");
  // Other keys are left to the rest of the app.
  const other = { key: "a", defaultPrevented: false, preventDefault() { this.defaultPrevented = true; }, stopImmediatePropagation() { this.immediate = true; } };
  listeners[0].fn(other);
  assert.equal(other.defaultPrevented, false);
  assert.equal(other.immediate, undefined);
}

// 5. Attachment modals stack above the issue drawer (z-index 2000).
{
  const css = fs.readFileSync(path.join(__dirname, "platform.css"), "utf8");
  const drawer = css.match(/\.drawer\{[^}]*z-index:(\d+)/);
  const overlay = css.match(/\.req-asset-preview-modal\.modal,\.req-html-proto-modal\.modal\{z-index:(\d+)/);
  assert.ok(drawer && overlay, "drawer and attachment modal z-index declarations exist");
  assert.ok(Number(overlay[1]) > Number(drawer[1]), "attachment modals stack above the drawer");
}

console.log("issue-attachments: Escape + stacking checks passed");
