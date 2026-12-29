// 需求输入与详情共用的附件、图片、Markdown 与 HTML 原型辅助模块。
const REQ_ATTACHMENT_MAX_FILES = 12;
const REQ_ATTACHMENT_MAX_BYTES = 10 * 1024 * 1024;
const REQ_ATTACHMENT_TOTAL_BYTES = 30 * 1024 * 1024;
const REQ_IMAGE_MIME_TYPES = new Set(['image/png', 'image/jpeg', 'image/webp', 'image/gif']);
const REQ_TEXT_PREVIEW_EXTS = new Set([
  'txt', 'json', 'yaml', 'yml', 'csv', 'xml', 'sql', 'log',
  'env', 'toml', 'ini', 'css', 'js', 'ts', 'go', 'py', 'java',
]);

function reqAttachmentExt(name) {
  const clean = String(name || '').trim().toLowerCase();
  const idx = clean.lastIndexOf('.');
  if (idx < 0 || idx === clean.length - 1) return '';
  return clean.slice(idx + 1).replace(/[^a-z0-9]/g, '');
}

function classifyReqFile(file) {
  const mime = String(file?.type || '').toLowerCase();
  if (REQ_IMAGE_MIME_TYPES.has(mime)) return 'image';
  const ext = reqAttachmentExt(file?.name);
  if (ext === 'html' || ext === 'htm' || mime === 'text/html') return 'html';
  if (ext === 'md' || ext === 'markdown' || mime === 'text/markdown') return 'markdown';
  if (['png', 'jpg', 'jpeg', 'webp', 'gif'].includes(ext) && (!mime || mime.startsWith('image/'))) return 'image';
  return 'file';
}

function reqAttachmentKindLabel(kind) {
  switch (kind) {
    case 'image': return '图片';
    case 'html': return 'HTML 原型';
    case 'markdown': return 'Markdown';
    default: return '附件';
  }
}

function reqAttachmentBadgeText(name, kind) {
  if (kind === 'html') return 'HTML 原型';
  if (kind === 'markdown') return 'MD';
  if (kind === 'image') return '图片';
  const ext = reqAttachmentExt(name).toUpperCase();
  return ext ? ext.slice(0, 6) : 'FILE';
}

function formatAttachmentSize(bytes) {
  const n = Number(bytes) || 0;
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(n < 10 * 1024 ? 1 : 0)} KB`;
  return `${(n / (1024 * 1024)).toFixed(1)} MB`;
}

function isTextPreviewableAttachment(name, kind) {
  if (kind === 'markdown' || kind === 'html') return true;
  return REQ_TEXT_PREVIEW_EXTS.has(reqAttachmentExt(name));
}

function issueAttachmentURL(issueId, attachmentId, params) {
  const base = `/api/issues/${encodeURIComponent(issueId)}/attachments/${encodeURIComponent(attachmentId)}`;
  if (!params) return base;
  const qs = new URLSearchParams(params).toString();
  return qs ? `${base}?${qs}` : base;
}

function mountSandboxedHtmlFrame(frame, opts) {
  if (!frame) return;
  if (opts?.url) {
    frame.setAttribute('sandbox', 'allow-scripts allow-forms');
    frame.setAttribute('referrerpolicy', 'no-referrer');
    frame.src = opts.url;
    return;
  }
  const source = String(opts?.source || '');
  frame.setAttribute('sandbox', 'allow-scripts');
  frame.setAttribute('referrerpolicy', 'no-referrer');
  frame.onload = () => {
    try {
      frame.contentWindow?.postMessage({ type: 'agentflow-html-preview', source }, '*');
    } catch {}
  };
  frame.src = '/chatbot/preview.html';
}

function validateReqAttachmentAddition(existingList, incomingFiles) {
  const accepted = [];
  let error = '';
  let count = (existingList || []).length;
  let totalBytes = (existingList || []).reduce((sum, item) => sum + (Number(item?.size ?? item?.file?.size) || 0), 0);
  for (const file of Array.from(incomingFiles || [])) {
    if (!file) continue;
    const size = Number(file.size) || 0;
    if (size === 0) {
      error = '不能上传空文件';
      continue;
    }
    if (count >= REQ_ATTACHMENT_MAX_FILES) {
      error = `每条需求最多添加 ${REQ_ATTACHMENT_MAX_FILES} 个附件`;
      break;
    }
    if (size > REQ_ATTACHMENT_MAX_BYTES) {
      error = '单个附件最多 10 MB';
      continue;
    }
    if (totalBytes + size > REQ_ATTACHMENT_TOTAL_BYTES) {
      error = '需求附件合计最多 30 MB';
      continue;
    }
    const kind = classifyReqFile(file);
    accepted.push({
      file,
      name: file.name || (kind === 'image' ? 'image.png' : 'attachment'),
      kind,
      size,
      url: kind === 'image' && typeof URL !== 'undefined' && URL.createObjectURL ? URL.createObjectURL(file) : '',
    });
    count++;
    totalBytes += size;
  }
  return { accepted, error };
}

function reqAssetIcon(name, size = 14) {
  return `<svg class="agent-icon harness-icon" data-icon="${name}" width="${size}" height="${size}" aria-hidden="true"></svg>`;
}

function hydrateReqAssetIcons(root) {
  if (root) window.AgentFlowHarnessIcons?.hydrate?.(root);
}

async function resolveReqAssetText(item) {
  if (typeof item?.text === 'string') return item.text;
  if (item?.file && typeof item.file.text === 'function') return await item.file.text();
  if (item?.textUrl) {
    const resp = await fetch(item.textUrl, { credentials: 'same-origin' });
    if (!resp.ok) throw new Error('无法读取附件内容');
    return await resp.text();
  }
  return '';
}

function ensureReqAssetPreviewModal() {
  let modal = document.getElementById('reqAssetPreviewModal');
  if (modal) return modal;
  const useDialog = typeof HTMLDialogElement !== 'undefined' && typeof document.createElement === 'function';
  modal = document.createElement(useDialog ? 'dialog' : 'div');
  modal.id = 'reqAssetPreviewModal';
  modal.className = 'modal req-asset-preview-modal';
  modal.innerHTML = `
    <div class="modal-card req-asset-preview-card" role="dialog" aria-modal="true" aria-labelledby="reqAssetPreviewTitle">
      <header class="req-asset-preview-head">
        <div class="req-asset-preview-meta">
          <span id="reqAssetPreviewBadge" class="req-asset-kind-pill"></span>
          <h3 id="reqAssetPreviewTitle"></h3>
          <span id="reqAssetPreviewSize" class="req-asset-size"></span>
        </div>
        <div id="reqAssetPreviewTools" class="req-asset-preview-tools"></div>
        <button type="button" class="hui-icon-btn" data-close-asset-preview aria-label="关闭预览">${reqAssetIcon('close', 16)}</button>
      </header>
      <div id="reqAssetPreviewBody" class="req-asset-preview-body"></div>
    </div>
  `;
  modal.addEventListener('click', e => {
    if (e.target === modal || e.target.closest?.('[data-close-asset-preview]')) closeReqAssetPreview();
  });
  modal.addEventListener('close', () => {
    modal.classList.remove('open');
    const body = modal.querySelector('#reqAssetPreviewBody');
    if (body) body.replaceChildren();
  });
  document.body.appendChild(modal);
  hydrateReqAssetIcons(modal);
  return modal;
}

let reqAssetPreviewEscBound = false;
function closeReqAssetPreview() {
  const modal = document.getElementById('reqAssetPreviewModal');
  if (!modal) return;
  modal.classList.remove('open');
  if (typeof modal.close === 'function' && modal.open) {
    modal.close();
  }
  const body = modal.querySelector('#reqAssetPreviewBody');
  if (body) body.replaceChildren();
}

async function openReqAssetPreview(item) {
  if (!item) return;
  const modal = ensureReqAssetPreviewModal();
  if (!reqAssetPreviewEscBound) {
    reqAssetPreviewEscBound = true;
    document.addEventListener('keydown', e => {
      if (e.key === 'Escape' && document.getElementById('reqAssetPreviewModal')?.classList.contains('open')) {
        e.stopPropagation();
        closeReqAssetPreview();
      }
    });
  }
  const kind = item.kind || 'file';
  modal.querySelector('#reqAssetPreviewBadge').textContent = reqAttachmentBadgeText(item.name, kind);
  modal.querySelector('#reqAssetPreviewBadge').dataset.kind = kind;
  modal.querySelector('#reqAssetPreviewTitle').textContent = item.name || reqAttachmentKindLabel(kind);
  modal.querySelector('#reqAssetPreviewSize').textContent = item.size ? formatAttachmentSize(item.size) : '';
  const tools = modal.querySelector('#reqAssetPreviewTools');
  const body = modal.querySelector('#reqAssetPreviewBody');
  tools.replaceChildren();
  body.replaceChildren();
  modal.classList.add('open');
  if (typeof modal.showModal === 'function' && !modal.open) {
    try { modal.showModal(); } catch {}
  }

  const downloadHref = item.downloadUrl || '';
  const addDownloadTool = () => {
    if (!downloadHref) return;
    const a = document.createElement('a');
    a.className = 'button ghost small';
    a.href = downloadHref;
    a.download = item.name || 'attachment';
    a.innerHTML = `${reqAssetIcon('download', 13)}下载`;
    tools.appendChild(a);
  };

  if (kind === 'image') {
    if (item.url) {
      const openBtn = document.createElement('a');
      openBtn.className = 'button ghost small';
      openBtn.href = item.url;
      openBtn.target = '_blank';
      openBtn.rel = 'noopener noreferrer';
      openBtn.innerHTML = `${reqAssetIcon('preview-expand', 13)}新窗口`;
      tools.appendChild(openBtn);
    }
    addDownloadTool();
    body.innerHTML = `<div class="req-asset-image-stage"><img src="${escapeHTML(item.url || '')}" alt="${escapeHTML(item.name || '图片')}"></div>`;
    hydrateReqAssetIcons(tools);
    return;
  }

  if (kind === 'html') {
    let mode = 'preview';
    let viewport = 'desktop';
    let cachedSource = typeof item.text === 'string' ? item.text : null;

    const modeBtn = document.createElement('button');
    modeBtn.type = 'button';
    modeBtn.className = 'button ghost small';
    modeBtn.textContent = '查看源码';

    const vpGroup = document.createElement('div');
    vpGroup.className = 'req-proto-vp-group';
    vpGroup.innerHTML = `
      <button type="button" class="button quiet small is-active" data-vp="desktop" title="桌面视口">${reqAssetIcon('monitor', 13)}桌面</button>
      <button type="button" class="button quiet small" data-vp="tablet" title="平板视口">平板</button>
      <button type="button" class="button quiet small" data-vp="mobile" title="手机视口">${reqAssetIcon('mobile', 13)}手机</button>
    `;

    const copyBtn = document.createElement('button');
    copyBtn.type = 'button';
    copyBtn.className = 'button ghost small';
    copyBtn.innerHTML = `${reqAssetIcon('copy', 13)}复制 HTML`;

    tools.append(vpGroup, modeBtn, copyBtn);
    addDownloadTool();
    hydrateReqAssetIcons(tools);

    const renderHtmlStage = async () => {
      body.innerHTML = '<div class="req-asset-loading">正在加载 HTML 原型…</div>';
      if (mode === 'preview') {
        vpGroup.hidden = false;
        modeBtn.textContent = '查看源码';
        const wrap = document.createElement('div');
        wrap.className = `req-proto-stage is-${viewport}`;
        const frame = document.createElement('iframe');
        frame.className = 'req-proto-frame';
        frame.title = item.name || 'HTML 原型预览';
        wrap.appendChild(frame);
        body.replaceChildren(wrap);
        if (item.previewUrl) {
          mountSandboxedHtmlFrame(frame, { url: item.previewUrl });
        } else {
          if (cachedSource === null) cachedSource = await resolveReqAssetText(item);
          mountSandboxedHtmlFrame(frame, { source: cachedSource });
        }
      } else {
        vpGroup.hidden = true;
        modeBtn.textContent = '交互预览';
        if (cachedSource === null) cachedSource = await resolveReqAssetText(item);
        const pre = document.createElement('pre');
        pre.className = 'req-asset-code';
        const code = document.createElement('code');
        code.textContent = cachedSource;
        pre.appendChild(code);
        body.replaceChildren(pre);
      }
    };

    vpGroup.querySelectorAll('[data-vp]').forEach(btn => {
      btn.onclick = () => {
        viewport = btn.dataset.vp;
        vpGroup.querySelectorAll('[data-vp]').forEach(b => b.classList.toggle('is-active', b === btn));
        const stage = body.querySelector('.req-proto-stage');
        if (stage) stage.className = `req-proto-stage is-${viewport}`;
      };
    });
    modeBtn.onclick = () => {
      mode = mode === 'preview' ? 'source' : 'preview';
      renderHtmlStage().catch(err => { body.innerHTML = `<div class="req-asset-error">${escapeHTML(err.message)}</div>`; });
    };
    copyBtn.onclick = async () => {
      try {
        if (cachedSource === null) cachedSource = await resolveReqAssetText(item);
        await navigator.clipboard.writeText(cachedSource);
        toast('已复制 HTML 源码', 'ok');
      } catch (err) { toast('复制失败：' + (err?.message || ''), 'err'); }
    };
    renderHtmlStage().catch(err => { body.innerHTML = `<div class="req-asset-error">${escapeHTML(err.message)}</div>`; });
    return;
  }

  if (kind === 'markdown') {
    let mode = 'preview';
    let text = '';
    const modeBtn = document.createElement('button');
    modeBtn.type = 'button';
    modeBtn.className = 'button ghost small';
    modeBtn.textContent = '查看源码';
    const copyBtn = document.createElement('button');
    copyBtn.type = 'button';
    copyBtn.className = 'button ghost small';
    copyBtn.innerHTML = `${reqAssetIcon('copy', 13)}复制 Markdown`;
    tools.append(modeBtn, copyBtn);
    addDownloadTool();
    hydrateReqAssetIcons(tools);
    body.innerHTML = '<div class="req-asset-loading">正在加载 Markdown…</div>';
    try {
      text = await resolveReqAssetText(item);
    } catch (err) {
      body.innerHTML = `<div class="req-asset-error">${escapeHTML(err.message)}</div>`;
      return;
    }
    const renderMdStage = () => {
      if (mode === 'preview') {
        modeBtn.textContent = '查看源码';
        const div = document.createElement('div');
        div.className = 'req-asset-md markdown-body';
        div.innerHTML = typeof renderRequirementMarkdown === 'function' ? renderRequirementMarkdown(text) : `<pre>${escapeHTML(text)}</pre>`;
        body.replaceChildren(div);
        enhanceMarkdownHtmlBlocks(div);
      } else {
        modeBtn.textContent = '渲染预览';
        const pre = document.createElement('pre');
        pre.className = 'req-asset-code';
        const code = document.createElement('code');
        code.textContent = text;
        pre.appendChild(code);
        body.replaceChildren(pre);
      }
    };
    modeBtn.onclick = () => { mode = mode === 'preview' ? 'source' : 'preview'; renderMdStage(); };
    copyBtn.onclick = async () => {
      try { await navigator.clipboard.writeText(text); toast('已复制 Markdown 内容', 'ok'); }
      catch (err) { toast('复制失败', 'err'); }
    };
    renderMdStage();
    return;
  }

  // Previewable plain-text file
  addDownloadTool();
  hydrateReqAssetIcons(tools);
  body.innerHTML = '<div class="req-asset-loading">正在加载文件内容…</div>';
  try {
    const text = await resolveReqAssetText(item);
    const pre = document.createElement('pre');
    pre.className = 'req-asset-code';
    const code = document.createElement('code');
    code.textContent = text;
    pre.appendChild(code);
    body.replaceChildren(pre);
  } catch (err) {
    body.innerHTML = `<div class="req-asset-error">${escapeHTML(err.message)}</div>`;
  }
}

function openHtmlPrototypeComposer(onCreate) {
  let modal = document.getElementById('reqHtmlProtoModal');
  if (!modal) {
    modal = document.createElement('div');
    modal.id = 'reqHtmlProtoModal';
    modal.className = 'modal req-html-proto-modal';
    modal.innerHTML = `
      <div class="modal-card req-html-proto-card" role="dialog" aria-modal="true" aria-labelledby="reqHtmlProtoTitle">
        <header class="req-asset-preview-head">
          <div class="req-asset-preview-meta">
            <span class="req-asset-kind-pill" data-kind="html">HTML 原型</span>
            <h3 id="reqHtmlProtoTitle">添加 HTML 原型</h3>
          </div>
          <div class="req-asset-preview-tools">
            <button type="button" id="reqHtmlProtoTogglePreview" class="button ghost small" aria-pressed="false">${reqAssetIcon('eye', 13)}实时预览</button>
          </div>
          <button type="button" class="hui-icon-btn" data-close-html-proto aria-label="关闭">${reqAssetIcon('close', 16)}</button>
        </header>
        <div class="req-html-proto-body">
          <label class="req-html-proto-name">
            <span>原型文件名</span>
            <input id="reqHtmlProtoName" class="input" type="text" value="prototype.html" placeholder="例如：checkout-prototype.html" autocomplete="off">
          </label>
          <textarea id="reqHtmlProtoCode" class="req-html-proto-code" rows="12" placeholder="粘贴或编写 HTML 原型代码，例如：&#10;&lt;!doctype html&gt;&#10;&lt;html&gt;&#10;  &lt;body&gt;...&lt;/body&gt;&#10;&lt;/html&gt;"></textarea>
          <div id="reqHtmlProtoPreviewWrap" class="req-proto-stage is-desktop" hidden>
            <iframe id="reqHtmlProtoFrame" class="req-proto-frame" title="HTML 原型预览"></iframe>
          </div>
        </div>
        <footer class="req-html-proto-foot">
          <span class="req-foot-note">预览在隔离沙箱中运行；保存后 AI 与团队成员均可查看和预览此原型</span>
          <button type="button" class="button ghost" data-close-html-proto>取消</button>
          <button type="button" id="reqHtmlProtoConfirm" class="button primary">添加原型</button>
        </footer>
      </div>
    `;
    modal.addEventListener('click', e => {
      if (e.target === modal || e.target.closest?.('[data-close-html-proto]')) {
        modal.classList.remove('open');
      }
    });
    document.body.appendChild(modal);
    hydrateReqAssetIcons(modal);
  }

  const nameInput = modal.querySelector('#reqHtmlProtoName');
  const codeInput = modal.querySelector('#reqHtmlProtoCode');
  const previewToggle = modal.querySelector('#reqHtmlProtoTogglePreview');
  const previewWrap = modal.querySelector('#reqHtmlProtoPreviewWrap');
  const frame = modal.querySelector('#reqHtmlProtoFrame');
  const confirmBtn = modal.querySelector('#reqHtmlProtoConfirm');

  nameInput.value = 'prototype.html';
  codeInput.value = '';
  previewWrap.hidden = true;
  codeInput.hidden = false;
  previewToggle.setAttribute('aria-pressed', 'false');
  previewToggle.innerHTML = `${reqAssetIcon('eye', 13)}实时预览`;
  hydrateReqAssetIcons(previewToggle);

  previewToggle.onclick = () => {
    const show = previewWrap.hidden;
    previewWrap.hidden = !show;
    codeInput.hidden = show;
    previewToggle.setAttribute('aria-pressed', String(show));
    previewToggle.innerHTML = show ? `${reqAssetIcon('edit', 13)}返回代码` : `${reqAssetIcon('eye', 13)}实时预览`;
    hydrateReqAssetIcons(previewToggle);
    if (show) {
      mountSandboxedHtmlFrame(frame, { source: codeInput.value || '<p style="font-family:sans-serif;color:#666;padding:16px">暂无 HTML 内容</p>' });
    }
  };

  confirmBtn.onclick = () => {
    const code = codeInput.value.trim();
    if (!code) {
      codeInput.hidden = false;
      previewWrap.hidden = true;
      codeInput.focus();
      return toast('请先输入 HTML 原型代码');
    }
    let name = (nameInput.value || '').trim().replace(/[\\/]/g, '_') || 'prototype.html';
    if (!/\.html?$/i.test(name)) name += '.html';
    const file = new File([code], name, { type: 'text/html;charset=utf-8' });
    modal.classList.remove('open');
    onCreate?.(file);
  };

  modal.classList.add('open');
  setTimeout(() => codeInput.focus(), 0);
}

function parseMarkdownHtmlBlockMeta(rawLang) {
  const text = String(rawLang || '').trim();
  if (!text) return null;
  const parts = text.split(/\s+/);
  const lang = (parts[0] || '').toLowerCase();
  if (lang !== 'html' && lang !== 'htm') return null;
  let filename = '';
  for (const part of parts.slice(1)) {
    const match = part.match(/^(?:filename|file|title)=["']?([^"']+)["']?$/i);
    if (match && match[1]) {
      filename = match[1].trim();
      break;
    }
  }
  return { lang, filename };
}

function htmlBlockLooksInteractive(source, filename) {
  if (filename) return true;
  const text = String(source || '');
  return /(<!doctype\s+html|<html[\s>]|<body[\s>]|<style[\s>]|<script[\s>]|<form[\s>]|<button[\s>]|<input[\s>]|on[a-z]+\s*=)/i.test(text);
}

// 将 Markdown 渲染结果中的 ```html 代码块增强为可交互预览的 HTML 原型块。
function enhanceMarkdownHtmlBlocks(root) {
  if (!root || typeof root.querySelectorAll !== 'function') return;
  let protoIndex = 0;
  root.querySelectorAll('.md-code-block[data-lang]').forEach(block => {
    const meta = parseMarkdownHtmlBlockMeta(block.dataset.lang);
    if (!meta) return;
    if (block.dataset.htmlEnhanced === '1') return;
    block.dataset.htmlEnhanced = '1';
    const pre = block.querySelector('pre');
    const codeEl = pre?.querySelector('code');
    const source = codeEl?.textContent || '';
    if (!source.trim()) return;
    protoIndex += 1;
    const idx = protoIndex;
    const label = meta.filename ? `HTML 原型 · ${meta.filename}` : 'HTML 原型';
    const modalName = meta.filename || `inline-prototype-${idx}.html`;

    let header = block.querySelector('.md-code-header');
    if (!header) {
      header = document.createElement('div');
      header.className = 'md-code-header';
      header.innerHTML = `<span class="md-code-lang">${escapeHTML(label)}</span>`;
      block.prepend(header);
    } else {
      const langEl = header.querySelector('.md-code-lang');
      if (langEl) langEl.textContent = label;
    }
    const actions = document.createElement('div');
    actions.className = 'md-html-actions';
    const toggleBtn = document.createElement('button');
    toggleBtn.type = 'button';
    toggleBtn.className = 'md-html-btn';
    toggleBtn.textContent = '预览原型';
    const expandBtn = document.createElement('button');
    expandBtn.type = 'button';
    expandBtn.className = 'md-html-btn';
    expandBtn.textContent = '放大预览';
    actions.append(toggleBtn, expandBtn);
    header.appendChild(actions);

    let frameWrap = null;
    let showing = false;
    const setShowing = next => {
      showing = !!next;
      toggleBtn.textContent = showing ? '查看源码' : '预览原型';
      toggleBtn.classList.toggle('is-active', showing);
      if (pre) pre.hidden = showing;
      if (showing) {
        if (!frameWrap) {
          frameWrap = document.createElement('div');
          frameWrap.className = 'md-html-preview-wrap';
          const frame = document.createElement('iframe');
          frame.className = 'md-html-preview-frame';
          frame.title = meta.filename || `HTML 原型预览 ${idx}`;
          frameWrap.appendChild(frame);
          block.appendChild(frameWrap);
          mountSandboxedHtmlFrame(frame, { source });
        }
        frameWrap.hidden = false;
      } else if (frameWrap) {
        frameWrap.hidden = true;
      }
    };
    toggleBtn.onclick = () => setShowing(!showing);
    expandBtn.onclick = () => {
      openReqAssetPreview({
        kind: 'html',
        name: modalName,
        text: source,
        size: new Blob([source]).size,
      });
    };
    if (htmlBlockLooksInteractive(source, meta.filename)) {
      setShowing(true);
    }
  });
  enhanceMarkdownMermaidBlocks(root);
}

function parseMarkdownMermaidBlockMeta(dataLang) {
  const raw = String(dataLang || '').trim();
  if (!raw) return null;
  const parts = raw.split(/\s+/);
  const lang = (parts[0] || '').toLowerCase();
  if (lang !== 'mermaid') return null;
  let filename = '';
  for (const part of parts.slice(1)) {
    const match = part.match(/^(?:filename|file|title)=["']?([^"']+)["']?$/i);
    if (match && match[1]) {
      filename = match[1].trim();
      break;
    }
  }
  return { lang, filename };
}

let markdownMermaidDiagramSeq = 0;

// 将 Markdown 渲染结果中的 ```mermaid 代码块增强为内嵌 Mermaid 图表，并保留源码切换与降级显示。
function enhanceMarkdownMermaidBlocks(root, opts = {}) {
  if (!root || typeof root.querySelectorAll !== 'function') return;
  const loadRenderer = typeof opts.loadRenderer === 'function'
    ? opts.loadRenderer
    : () => import('/chatbot/render-diagram.js');
  root.querySelectorAll('.md-code-block[data-lang]').forEach(block => {
    const meta = parseMarkdownMermaidBlockMeta(block.dataset.lang);
    if (!meta) return;
    if (block.dataset.mermaidEnhanced === '1') return;
    block.dataset.mermaidEnhanced = '1';
    const pre = block.querySelector('pre');
    const codeEl = pre?.querySelector('code');
    const source = codeEl?.textContent || '';
    if (!source.trim()) return;

    block.classList.add('is-mermaid');
    const heading = block.previousElementSibling?.matches?.('h1,h2,h3,h4,h5,h6')
      ? block.previousElementSibling.textContent.trim()
      : '';
    const title = meta.filename || heading || reqAttText('架构图', 'Diagram');
    const label = meta.filename ? `Mermaid · ${meta.filename}` : 'Mermaid';

    let header = block.querySelector('.md-code-header');
    if (!header) {
      header = document.createElement('div');
      header.className = 'md-code-header';
      header.innerHTML = `<span class="md-code-lang">${escapeHTML(label)}</span>`;
      block.prepend(header);
    } else {
      const langEl = header.querySelector('.md-code-lang');
      if (langEl) langEl.textContent = label;
    }

    const actions = document.createElement('div');
    actions.className = 'md-html-actions';
    const toggleBtn = document.createElement('button');
    toggleBtn.type = 'button';
    toggleBtn.className = 'md-html-btn is-active';
    toggleBtn.textContent = reqAttText('查看源码', 'View source');
    actions.append(toggleBtn);
    const copyBtn = header.querySelector('.md-code-copy');
    if (copyBtn) header.insertBefore(actions, copyBtn);
    else header.appendChild(actions);

    const figure = document.createElement('figure');
    figure.className = 'artifact-mermaid';
    figure.setAttribute('data-i18n-skip', '');
    const status = document.createElement('span');
    status.className = 'artifact-mermaid-status';
    status.setAttribute('role', 'status');
    status.textContent = reqAttText('正在绘制图表…', 'Rendering diagram…');
    figure.appendChild(status);
    block.appendChild(figure);

    let showingDiagram = true;
    const setShowingDiagram = next => {
      showingDiagram = !!next;
      toggleBtn.textContent = showingDiagram
        ? reqAttText('查看源码', 'View source')
        : reqAttText('查看图表', 'View diagram');
      toggleBtn.classList.toggle('is-active', showingDiagram);
      figure.hidden = !showingDiagram;
      if (pre) pre.hidden = showingDiagram;
    };
    toggleBtn.onclick = () => setShowingDiagram(!showingDiagram);
    setShowingDiagram(true);

    const diagramId = `artifact-diagram-${++markdownMermaidDiagramSeq}`;
    Promise.resolve()
      .then(() => loadRenderer())
      .then(mod => {
        if (!mod || typeof mod.renderDiagram !== 'function') {
          throw new Error('renderDiagram unavailable');
        }
        return mod.renderDiagram(diagramId, source);
      })
      .then(async svg => {
        if (!block.isConnected || !svg) return;
        const img = new Image();
        img.alt = title;
        img.src = 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(svg);
        if (typeof img.decode === 'function') {
          try { await img.decode(); } catch {}
        }
        if (!block.isConnected) return;
        if (typeof DOMParser === 'function') {
          const parsed = new DOMParser().parseFromString(svg, 'image/svg+xml');
          const box = parsed?.documentElement?.viewBox?.baseVal;
          if (box && box.width > 0 && box.height > 0) {
            img.width = Math.ceil(box.width);
            img.height = Math.ceil(box.height);
            img.style.minWidth = `${Math.min(Math.ceil(box.width * 0.85), 960)}px`;
          }
        }
        figure.replaceChildren(img);
      })
      .catch(() => {
        if (!block.isConnected) return;
        status.className = 'artifact-mermaid-error';
        status.textContent = reqAttText('图表未能渲染，已保留源码供核对。', 'Could not render diagram; source is shown below.');
        figure.replaceChildren(status);
        figure.hidden = false;
        if (pre) pre.hidden = false;
        showingDiagram = false;
        toggleBtn.hidden = true;
      });
  });
}

const reqAttText = (zh, en) => (typeof lfT === 'function' ? lfT(zh, en) : zh);

function renderReqAttachmentTray(listEl, items, opts = {}) {
  if (!listEl) return;
  const list = items || [];
  listEl.hidden = !list.length;
  if (!list.length) {
    listEl.replaceChildren();
    return;
  }
  const disabled = !!opts.disabled;
  listEl.innerHTML = list.map((item, index) => {
    const kind = item.kind || 'file';
    const name = escapeHTML(item.name || reqAttachmentKindLabel(kind));
    const size = formatAttachmentSize(item.size);
    const rawName = item.name || reqAttachmentKindLabel(kind);
    const remove = `<button type="button" class="req-att-remove" data-remove-att="${index}" aria-label="${escapeHTML(reqAttText(`移除 ${rawName}`, `Remove ${rawName}`))}" data-i18n-skip-attrs="aria-label"${disabled ? ' disabled' : ''}>${reqAssetIcon('close', 12)}</button>`;
    if (kind === 'image' && item.url) {
      return `<li class="req-att-card is-image" data-kind="image">
        <button type="button" class="req-att-thumb-btn" data-preview-att="${index}" aria-label="${escapeHTML(reqAttText(`预览图片 ${rawName}`, `Preview image ${rawName}`))}" data-i18n-skip-attrs="aria-label">
          <img src="${escapeHTML(item.url)}" alt="${name}" data-i18n-skip-attrs="alt">
        </button>
        <div class="req-att-info">
          <span class="req-att-name" title="${name}" data-i18n-skip data-i18n-skip-attrs="title">${name}</span>
          <span class="req-att-meta">${size}</span>
        </div>
        ${remove}
      </li>`;
    }
    const badge = escapeHTML(reqAttachmentBadgeText(item.name, kind));
    const iconName = kind === 'html' ? 'globe' : (kind === 'markdown' ? 'doc' : 'paperclip');
    const canPreview = kind === 'html' || kind === 'markdown' || isTextPreviewableAttachment(item.name, kind);
    const previewBtn = canPreview ? `<button type="button" class="req-att-act" data-preview-att="${index}"${disabled ? ' disabled' : ''}>${kind === 'html' ? '预览原型' : '预览'}</button>` : '';
    const insertBtn = (kind === 'markdown' && typeof opts.onInsertMarkdown === 'function')
      ? `<button type="button" class="req-att-act" data-insert-md="${index}"${disabled ? ' disabled' : ''}>填入描述</button>`
      : '';
    return `<li class="req-att-card is-${escapeHTML(kind)}" data-kind="${escapeHTML(kind)}">
      <span class="req-att-icon">${reqAssetIcon(iconName, 16)}</span>
      <div class="req-att-info">
        <div class="req-att-title-row">
          <span class="req-att-name" title="${name}" data-i18n-skip data-i18n-skip-attrs="title">${name}</span>
          <span class="req-asset-kind-pill" data-kind="${escapeHTML(kind)}">${badge}</span>
        </div>
        <div class="req-att-actions-row">
          <span class="req-att-meta">${size}</span>
          ${previewBtn}${insertBtn}
        </div>
      </div>
      ${remove}
    </li>`;
  }).join('');

  listEl.querySelectorAll('[data-preview-att]').forEach(btn => {
    btn.onclick = () => {
      const idx = Number(btn.dataset.previewAtt);
      const item = list[idx];
      if (item) openReqAssetPreview(item);
    };
  });
  listEl.querySelectorAll('[data-insert-md]').forEach(btn => {
    btn.onclick = () => {
      const idx = Number(btn.dataset.insertMd);
      if (list[idx]) opts.onInsertMarkdown?.(list[idx], idx);
    };
  });
  listEl.querySelectorAll('[data-remove-att]').forEach(btn => {
    btn.onclick = () => {
      const idx = Number(btn.dataset.removeAtt);
      opts.onRemove?.(idx);
    };
  });
  hydrateReqAssetIcons(listEl);
}
